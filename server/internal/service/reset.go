package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"civ-server/internal/domain"
	"github.com/jackc/pgx/v5"
)

const starterGranaryFood = 100.0

// ResetGranaryResult captures the post-reset faction granary stock and famine state transition.
type ResetGranaryResult struct {
	GranaryFood float64
	ClearFamine bool
	StartFamine bool
}

// ComputePostResetGranary computes the faction granary balance after a player resets.
// Solo/empty factions return to the 100.0 starter seed; active co-op factions deduct only
// the resetting player's proportional fed share and clamp to the surviving granary cap.
func ComputePostResetGranary(
	currentGranary float64,
	playerFed, otherFed, newCap int,
	hasOtherActiveMembers bool,
) ResetGranaryResult {
	if !hasOtherActiveMembers {
		return ResetGranaryResult{
			GranaryFood: starterGranaryFood,
			ClearFamine: true,
		}
	}

	val := currentGranary
	totalFed := playerFed + otherFed
	if playerFed > 0 && totalFed > 0 {
		val -= val * (float64(playerFed) / float64(totalFed))
	}
	if val < 0 {
		val = 0
	}
	if newCap > 0 && val > float64(newCap) {
		val = float64(newCap)
	}
	if val <= 1e-9 {
		return ResetGranaryResult{
			GranaryFood: 0,
			StartFamine: true,
		}
	}
	return ResetGranaryResult{
		GranaryFood: val,
		ClearFamine: true,
	}
}

// PickReplacementBuilder selects the top remaining shareholder (new Steward) when the original builder resets.
func PickReplacementBuilder(shares []ShareRecord, excludedPlayerID string) (string, bool) {
	var remaining []ShareRecord
	for _, r := range shares {
		if r.PlayerID == excludedPlayerID {
			continue
		}
		remaining = append(remaining, r)
	}
	stewardID, _, _, _, _, _ := ComputeStructureShares(remaining, "")
	if stewardID == nil || *stewardID == "" {
		return "", false
	}
	return *stewardID, true
}

// refundMarketListingsForRemoval cancels active listings on a solo Market before deletion
// and refunds 100% of escrowed resources to sellers other than the resetting player.
func refundMarketListingsForRemoval(
	ctx context.Context,
	tx pgx.Tx,
	marketStructureID, resettingPlayerID string,
) error {
	rows, err := tx.Query(ctx, `
		SELECT seller_id::text, resource, qty, finding_claim_id::text
		FROM market_listings
		WHERE structure_id = $1 AND status = 'active'
		FOR UPDATE
	`, marketStructureID)
	if err != nil {
		return fmt.Errorf("lock market listings for removal: %w", err)
	}

	refunds := make(map[string]domain.Resources)
	sellerSet := make(map[string]struct{})
	hasActive := false
	for rows.Next() {
		var sellerID, resource string
		var qty int
		var claimID *string
		if err := rows.Scan(&sellerID, &resource, &qty, &claimID); err != nil {
			rows.Close()
			return err
		}
		hasActive = true
		if resource == "relic" {
			if claimID != nil && *claimID != "" {
				_, _ = tx.Exec(ctx, `
					UPDATE finding_claims SET consumed_for = NULL, consumed_at = NULL
					WHERE id = $1 AND consumed_for = 'market_escrow'
				`, *claimID)
			}
			continue
		}
		if sellerID == resettingPlayerID {
			continue
		}
		refunds[sellerID] = addResourceAmount(refunds[sellerID], resource, qty)
		sellerSet[sellerID] = struct{}{}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if !hasActive {
		return nil
	}

	sellerIDs := make([]string, 0, len(sellerSet))
	for sid := range sellerSet {
		sellerIDs = append(sellerIDs, sid)
	}
	sort.Strings(sellerIDs)

	for _, sid := range sellerIDs {
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT resources FROM players WHERE id = $1 FOR UPDATE`, sid).Scan(&raw); err != nil {
			return fmt.Errorf("lock seller %s for market removal refund: %w", sid, err)
		}
		var res domain.Resources
		if err := json.Unmarshal(raw, &res); err != nil {
			return err
		}
		newRaw, err := json.Marshal(res.Add(refunds[sid]))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1 WHERE id = $2`, newRaw, sid); err != nil {
			return fmt.Errorf("refund escrowed resources to %s: %w", sid, err)
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE market_listings
		SET status = 'cancelled'
		WHERE structure_id = $1 AND status = 'active'
	`, marketStructureID); err != nil {
		return fmt.Errorf("cancel listings on deleted market: %w", err)
	}
	return nil
}
