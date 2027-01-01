package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
	"github.com/jackc/pgx/v5"
)

const (
	TavernHomeMinDistanceK = 3 // disk radius 3 must contain no Home Hut (enforces k > 3)
	TavernSpacingRadiusK   = 3 // disk radius 3 must contain no other tavern (enforces k > 3)
	TavernVisitCooldown    = 24 * time.Hour
	TavernOwnerDailyCap    = 30
	TavernVisitorCoins     = 1
	TavernVisitorEra       = 2
)

// TavernOwnerCoinsForLevel returns the pending Coins credited to a tavern's Steward per unique visitor.
func TavernOwnerCoinsForLevel(level int) int {
	switch {
	case level >= 3:
		return 10
	case level == 2:
		return 7
	default:
		return 4
	}
}

// TavernLevelTitle returns the display title for a tavern at a given level.
func TavernLevelTitle(level int) string {
	switch {
	case level >= 3:
		return "Wayfarer's Guildhall"
	case level == 2:
		return "Grand Tavern"
	default:
		return "Roadside Inn"
	}
}

func validateTavernPlacementTx(ctx context.Context, tx pgx.Tx, h3Index, excludeStructureID string) error {
	var terrainType string
	var hasPublicPath bool
	if err := tx.QueryRow(ctx, `SELECT terrain_type, has_public_path FROM hexes WHERE h3_index = $1`, h3Index).Scan(&terrainType, &hasPublicPath); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return newAppError(http.StatusNotFound, "hex_not_found", "target hex does not exist")
		}
		return err
	}
	if terrainType == "water" {
		return newAppError(http.StatusBadRequest, "invalid_terrain", "Roadside Inns must be built on land next to a public path")
	}

	var anyPublicPaths bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM hexes WHERE has_public_path = TRUE)`).Scan(&anyPublicPaths); err != nil {
		return err
	}
	if anyPublicPaths && !hasPublicPath {
		return newAppError(http.StatusBadRequest, "tavern_requires_public_path", "Roadside Inns must be placed on a hex with a public walking or cycling path")
	}

	if homeDisk, hdErr := geo.GridDisk(h3Index, TavernHomeMinDistanceK); hdErr == nil {
		var nearHome bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM structures
				WHERE h3_index = ANY($1)
				  AND kind = 'hut'
				  AND status IN ('under_construction', 'active')
			)
		`, homeDisk).Scan(&nearHome); err != nil {
			return err
		}
		if nearHome {
			return newAppError(http.StatusBadRequest, "too_close_to_home", "Roadside Inns must be placed at least 4 hexes away from any Home Hut (k > 3)")
		}
	}

	if spaceDisk, sdErr := geo.GridDisk(h3Index, TavernSpacingRadiusK); sdErr == nil {
		var otherTavern bool
		if excludeStructureID != "" {
			err := tx.QueryRow(ctx, `
				SELECT EXISTS(
					SELECT 1 FROM structures
					WHERE id <> $1
					  AND h3_index = ANY($2)
					  AND kind = 'tavern'
					  AND status IN ('under_construction', 'active', 'upgrading')
				)
			`, excludeStructureID, spaceDisk).Scan(&otherTavern)
			if err != nil {
				return err
			}
		} else {
			err := tx.QueryRow(ctx, `
				SELECT EXISTS(
					SELECT 1 FROM structures
					WHERE h3_index = ANY($1)
					  AND kind = 'tavern'
					  AND status IN ('under_construction', 'active', 'upgrading')
				)
			`, spaceDisk).Scan(&otherTavern)
			if err != nil {
				return err
			}
		}
		if otherTavern {
			return newAppError(http.StatusConflict, "tavern_too_close", "another Roadside Inn already exists within 3 hexes")
		}
	}
	return nil
}

// processTavernVisitsTx triggers co-op hospitality payouts when a verified walker passes
// within k <= 1 of another player's active tavern (once per visitor per 24h per Inn).
func processTavernVisitsTx(
	ctx context.Context,
	tx pgx.Tx,
	visitorID, visitorUsername, factionID, currentH3 string,
	now time.Time,
) (string, int, int, []eventbus.Event, error) {
	if currentH3 == "" {
		return "", 0, 0, nil, nil
	}
	nearDisk, err := geo.GridDisk(currentH3, 1)
	if err != nil {
		return "", 0, 0, nil, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT s.id::text, s.h3_index, s.builder_id::text, s.level, h.parent_h3
		FROM structures s
		JOIN hexes h ON h.h3_index = s.h3_index
		WHERE s.faction_id = $1
		  AND s.kind = 'tavern'
		  AND s.status = 'active'
		  AND s.h3_index = ANY($2)
	`, factionID, nearDisk)
	if err != nil {
		return "", 0, 0, nil, err
	}
	type tavernRow struct {
		id, h3, builderID, parentH3 string
		level                       int
	}
	var taverns []tavernRow
	for rows.Next() {
		var r tavernRow
		if sErr := rows.Scan(&r.id, &r.h3, &r.builderID, &r.level, &r.parentH3); sErr != nil {
			rows.Close()
			return "", 0, 0, nil, sErr
		}
		taverns = append(taverns, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", 0, 0, nil, err
	}
	if len(taverns) == 0 {
		return "", 0, 0, nil, nil
	}

	cooldownCutoff := now.Add(-TavernVisitCooldown)
	var visitMsg string
	totalCoins := 0
	totalEra := 0
	var events []eventbus.Event

	for _, t := range taverns {
		stewardID, err := resolveMajorOwnerID(ctx, tx, t.id, t.builderID)
		if err != nil || stewardID == "" || stewardID == visitorID {
			continue
		}
		var lastVisit time.Time
		vErr := tx.QueryRow(ctx, `
			SELECT visited_at FROM tavern_visits WHERE structure_id = $1 AND visitor_id = $2
		`, t.id, visitorID).Scan(&lastVisit)
		if vErr == nil && lastVisit.After(cooldownCutoff) {
			continue
		}
		if vErr != nil && !errors.Is(vErr, pgx.ErrNoRows) {
			return "", 0, 0, nil, vErr
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO tavern_visits (structure_id, visitor_id, visited_at)
			VALUES ($1, $2, $3)
			ON CONFLICT (structure_id, visitor_id) DO UPDATE SET visited_at = $3
		`, t.id, visitorID, now); err != nil {
			return "", 0, 0, nil, err
		}

		minted, err := getDailyCoinMint(ctx, tx, stewardID, "tavern_visit")
		if err == nil {
			rem := TavernOwnerDailyCap - minted
			ownerGain := TavernOwnerCoinsForLevel(t.level)
			if ownerGain > rem {
				ownerGain = rem
			}
			if ownerGain > 0 {
				if _, err := tx.Exec(ctx, `
					UPDATE structures SET tax_coins_pending = tax_coins_pending + $1 WHERE id = $2
				`, ownerGain, t.id); err != nil {
					return "", 0, 0, nil, err
				}
				if err := addDailyCoinMint(ctx, tx, stewardID, "tavern_visit", ownerGain); err != nil {
					return "", 0, 0, nil, err
				}
			}
		}

		ref := t.id
		if _, err := tx.Exec(ctx, `
			UPDATE players SET coins = coins + $1, era_score = era_score + $2 WHERE id = $3
		`, TavernVisitorCoins, TavernVisitorEra, visitorID); err != nil {
			return "", 0, 0, nil, err
		}
		if err := recordCoinLedger(ctx, tx, visitorID, TavernVisitorCoins, "tavern_hospitality", &ref); err != nil {
			return "", 0, 0, nil, err
		}
		totalCoins += TavernVisitorCoins
		totalEra += TavernVisitorEra

		var stewardName string
		_ = tx.QueryRow(ctx, `SELECT username FROM players WHERE id = $1`, stewardID).Scan(&stewardName)
		if stewardName == "" {
			stewardName = "a teammate"
		}
		title := TavernLevelTitle(t.level)
		if visitMsg == "" {
			visitMsg = fmt.Sprintf("Stopped by %s's %s! (+%dc, +%d Era)", stewardName, title, TavernVisitorCoins, TavernVisitorEra)
		}
		ev, evErr := insertRegionEvent(ctx, tx, t.parentH3, "TavernVisited", map[string]any{
			"structure_id":     t.id,
			"h3_index":         t.h3,
			"title":            title,
			"steward_username": stewardName,
			"player_id":        visitorID,
			"username":         visitorUsername,
		})
		if evErr == nil {
			events = append(events, ev)
		}
	}
	return visitMsg, totalCoins, totalEra, events, nil
}
