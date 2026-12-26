package service

import (
	"context"
	"encoding/json"
	"fmt"

	"civ-server/internal/domain"
)

func structureHasActiveCalamity(ctx context.Context, q querier, structureID string) (string, bool, error) {
	var title string
	err := q.QueryRow(ctx, `
		SELECT title
		FROM polder_storms
		WHERE structure_id = $1 AND status = 'active' AND expires_at > now()
		ORDER BY started_at ASC
		LIMIT 1
	`, structureID).Scan(&title)
	if err != nil {
		return "", false, nil
	}
	return title, true, nil
}

// populateStructureExtras attaches upgrade scaffolding state and active fairy-tale
// calamity info onto StructureDTO slices without widening core scan queries.
func populateStructureExtras(ctx context.Context, q querier, structures []domain.StructureDTO) error {
	if len(structures) == 0 {
		return nil
	}
	ids := make([]string, 0, len(structures))
	idxByID := make(map[string]int, len(structures))
	for i := range structures {
		ids = append(ids, structures[i].ID)
		idxByID[structures[i].ID] = i
	}

	// 1. Upgrade scaffolding columns
	uRows, err := q.Query(ctx, `
		SELECT id::text, upgrade_target_level, upgrade_cost, upgrade_progress,
		       COALESCE(upgrade_coin_cost, 0), COALESCE(upgrade_coin_progress, 0)
		FROM structures
		WHERE id = ANY($1::uuid[]) AND upgrade_target_level IS NOT NULL
	`, ids)
	if err != nil {
		return fmt.Errorf("query structure upgrade extras: %w", err)
	}
	for uRows.Next() {
		var id string
		var targetLv *int
		var costRaw, progRaw []byte
		var coinCost, coinProg int
		if sErr := uRows.Scan(&id, &targetLv, &costRaw, &progRaw, &coinCost, &coinProg); sErr != nil {
			uRows.Close()
			return sErr
		}
		idx, ok := idxByID[id]
		if !ok {
			continue
		}
		structures[idx].UpgradeTargetLevel = targetLv
		structures[idx].UpgradeCoinCost = coinCost
		structures[idx].UpgradeCoinProgress = coinProg
		if len(costRaw) > 0 && string(costRaw) != "null" {
			var c domain.Resources
			if json.Unmarshal(costRaw, &c) == nil {
				structures[idx].UpgradeCost = &c
			}
		}
		if len(progRaw) > 0 && string(progRaw) != "null" {
			var p domain.Resources
			if json.Unmarshal(progRaw, &p) == nil {
				structures[idx].UpgradeProgress = &p
			}
		}
	}
	uRows.Close()
	if err := uRows.Err(); err != nil {
		return err
	}

	// 2. Active fairy-tale calamities
	cRows, err := q.Query(ctx, `
		SELECT structure_id::text, id::text, COALESCE(calamity_kind, 'polder_storm'), title
		FROM polder_storms
		WHERE structure_id = ANY($1::uuid[]) AND status = 'active' AND expires_at > now()
		ORDER BY started_at ASC
	`, ids)
	if err != nil {
		return fmt.Errorf("query structure calamities: %w", err)
	}
	defer cRows.Close()
	for cRows.Next() {
		var sid, cid, ckind, title string
		if sErr := cRows.Scan(&sid, &cid, &ckind, &title); sErr != nil {
			return sErr
		}
		idx, ok := idxByID[sid]
		if !ok || structures[idx].ActiveCalamityID != nil {
			continue
		}
		cidCopy := cid
		ckindCopy := ckind
		titleCopy := title
		structures[idx].ActiveCalamityID = &cidCopy
		structures[idx].ActiveCalamityKind = &ckindCopy
		structures[idx].ActiveCalamityTitle = &titleCopy
	}
	return cRows.Err()
}
