package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"civ-server/internal/domain"
	"civ-server/internal/geo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// WarehouseCapForLevel returns the per-player locker capacity (Food + Wood + Stone)
// for a Warehouse structure at the given level.
func WarehouseCapForLevel(level int) int {
	if level >= 2 {
		return 1200
	}
	return 600
}

// WarehouseTransferResponse is returned after depositing to or withdrawing from a Warehouse locker.
type WarehouseTransferResponse struct {
	Structure   domain.StructureDTO  `json:"structure"`
	Transferred domain.Resources     `json:"transferred"`
	Player      domain.PlayerProfile `json:"player"`
}

func warehouseHasStoredItems(ctx context.Context, q querier, structureID string) (bool, error) {
	var has bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM warehouse_lockers
			WHERE structure_id = $1
			  AND (
			      COALESCE((stored_resources->>'food')::int, 0) +
			      COALESCE((stored_resources->>'wood')::int, 0) +
			      COALESCE((stored_resources->>'stone')::int, 0) +
			      COALESCE((stored_resources->>'coal')::int, 0)
			  ) > 0
		)
	`, structureID).Scan(&has)
	if err != nil {
		return false, fmt.Errorf("check warehouse stored items: %w", err)
	}
	return has, nil
}

// populateWarehouseLockers attaches per-player locker balances, capacities, and non-empty
// guards onto any warehouse entries in structures.
func populateWarehouseLockers(ctx context.Context, q querier, playerID string, structures []domain.StructureDTO) error {
	var ids []string
	idxByID := make(map[string]int)
	for i := range structures {
		if structures[i].Kind != "warehouse" {
			continue
		}
		structures[i].WarehouseCap = WarehouseCapForLevel(structures[i].Level)
		empty := domain.Resources{}
		structures[i].MyStoredResources = &empty
		structures[i].MyStoredTotal = 0
		structures[i].HasStoredItems = false
		ids = append(ids, structures[i].ID)
		idxByID[structures[i].ID] = i
	}
	if len(ids) == 0 {
		return nil
	}

	rows, err := q.Query(ctx, `
		SELECT structure_id::text, player_id::text, stored_resources
		FROM warehouse_lockers
		WHERE structure_id = ANY($1::uuid[])
	`, ids)
	if err != nil {
		return fmt.Errorf("query warehouse lockers: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var sid, pid string
		var raw []byte
		if err := rows.Scan(&sid, &pid, &raw); err != nil {
			return err
		}
		idx, ok := idxByID[sid]
		if !ok {
			continue
		}
		var res domain.Resources
		if err := json.Unmarshal(raw, &res); err != nil {
			return err
		}
		total := PhysicalResourceTotal(res)
		if total > 0 {
			structures[idx].HasStoredItems = true
		}
		if pid == playerID {
			copyRes := domain.Resources{Food: res.Food, Wood: res.Wood, Stone: res.Stone, Coal: res.Coal}
			structures[idx].MyStoredResources = &copyRes
			structures[idx].MyStoredTotal = total
		}
	}
	return rows.Err()
}

// DepositWarehouse moves physical resources (Food/Wood/Stone) from the player's backpack
// into their private locker at an active same-faction Warehouse within k <= 1.
func (s *StructureService) DepositWarehouse(ctx context.Context, playerID, structureID string, amount domain.Resources) (WarehouseTransferResponse, error) {
	return s.transferWarehouse(ctx, playerID, structureID, amount, true)
}

// WithdrawWarehouse moves physical resources (Food/Wood/Stone) from the player's private locker
// back into their backpack at an active same-faction Warehouse within k <= 1.
func (s *StructureService) WithdrawWarehouse(ctx context.Context, playerID, structureID string, amount domain.Resources) (WarehouseTransferResponse, error) {
	return s.transferWarehouse(ctx, playerID, structureID, amount, false)
}

func (s *StructureService) transferWarehouse(
	ctx context.Context,
	playerID, structureID string,
	amount domain.Resources,
	isDeposit bool,
) (WarehouseTransferResponse, error) {
	if _, err := uuid.Parse(structureID); err != nil {
		return WarehouseTransferResponse{}, newAppError(http.StatusBadRequest, "invalid_structure_id", "structure id must be a UUID")
	}
	if amount.HasNegative() {
		return WarehouseTransferResponse{}, newAppError(http.StatusBadRequest, "invalid_amount", "transfer quantities must be non-negative")
	}
	if amount.Science > 0 {
		return WarehouseTransferResponse{}, newAppError(http.StatusBadRequest, "science_not_storable", "Science is uncapped and cannot be stored in a Warehouse")
	}
	transferTotal := PhysicalResourceTotal(amount)
	if transferTotal <= 0 {
		return WarehouseTransferResponse{}, newAppError(http.StatusBadRequest, "invalid_amount", "specify at least 1 Food, Wood, or Stone")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WarehouseTransferResponse{}, fmt.Errorf("begin warehouse tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st, _, err := s.lockStructureForLifecycle(ctx, tx, structureID)
	if err != nil {
		return WarehouseTransferResponse{}, err
	}
	if st.Kind != "warehouse" {
		return WarehouseTransferResponse{}, newAppError(http.StatusBadRequest, "not_warehouse", "this structure is not a Warehouse")
	}
	if st.Status != "active" {
		return WarehouseTransferResponse{}, newAppError(http.StatusConflict, "structure_not_active", "complete Warehouse construction first")
	}

	var factionID string
	var playerResRaw []byte
	var lastH3, homeID *string
	if err := tx.QueryRow(ctx, `
		SELECT faction_id::text, resources, home_structure_id::text,
		       CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END
		FROM players WHERE id = $1 FOR UPDATE
	`, playerID).Scan(&factionID, &playerResRaw, &homeID, &lastH3); err != nil {
		return WarehouseTransferResponse{}, fmt.Errorf("lock player for warehouse transfer: %w", err)
	}
	if factionID != st.FactionID {
		return WarehouseTransferResponse{}, newAppError(http.StatusForbidden, "wrong_faction", "you can only use your faction's Warehouses")
	}
	if lastH3 == nil || *lastH3 == "" {
		return WarehouseTransferResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before using a Warehouse")
	}
	dist, dErr := geo.GridDistance(*lastH3, st.H3Index)
	if dErr != nil || dist > s.cfg.InteractionRadius {
		return WarehouseTransferResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to access your Warehouse locker")
	}
	if err := authorizeVisibleStructureAction(ctx, tx, playerID, st); err != nil {
		return WarehouseTransferResponse{}, err
	}

	var playerRes domain.Resources
	if err := json.Unmarshal(playerResRaw, &playerRes); err != nil {
		return WarehouseTransferResponse{}, err
	}

	var lockerRaw []byte
	err = tx.QueryRow(ctx, `
		SELECT stored_resources
		FROM warehouse_lockers
		WHERE structure_id = $1 AND player_id = $2
		FOR UPDATE
	`, st.ID, playerID).Scan(&lockerRaw)
	var lockerRes domain.Resources
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return WarehouseTransferResponse{}, fmt.Errorf("lock warehouse locker: %w", err)
		}
	} else {
		if err := json.Unmarshal(lockerRaw, &lockerRes); err != nil {
			return WarehouseTransferResponse{}, err
		}
	}

	lockerCap := WarehouseCapForLevel(st.Level)
	backpackCap := BackpackCapForHomeLevel(loadPlayerHomeLevel(ctx, tx, homeID))
	if buffs, _, bErr := loadPlayerActiveBuffs(ctx, tx, playerID, nil, time.Now().UTC()); bErr == nil {
		backpackCap += buffs.BackpackCapBonus
	}
	var nextPlayerRes, nextLockerRes domain.Resources
	if isDeposit {
		if !playerRes.CanAfford(amount) {
			return WarehouseTransferResponse{}, newAppError(http.StatusBadRequest, "insufficient_resources", "not enough resources in your backpack")
		}
		if PhysicalResourceTotal(lockerRes)+transferTotal > lockerCap {
			return WarehouseTransferResponse{}, newAppError(
				http.StatusConflict,
				"warehouse_full",
				fmt.Sprintf("your Warehouse locker only has %d free capacity (limit %d)", max(0, lockerCap-PhysicalResourceTotal(lockerRes)), lockerCap),
			)
		}
		nextPlayerRes = playerRes.Sub(amount)
		nextLockerRes = lockerRes.Add(amount)
	} else {
		if !lockerRes.CanAfford(amount) {
			return WarehouseTransferResponse{}, newAppError(http.StatusBadRequest, "insufficient_locker_resources", "not enough resources in your Warehouse locker")
		}
		if PhysicalResourceTotal(playerRes)+transferTotal > backpackCap {
			return WarehouseTransferResponse{}, newAppError(
				http.StatusConflict,
				"backpack_full",
				fmt.Sprintf("your backpack only has %d free capacity (limit %d)", max(0, backpackCap-PhysicalResourceTotal(playerRes)), backpackCap),
			)
		}
		nextPlayerRes = playerRes.Add(amount)
		nextLockerRes = lockerRes.Sub(amount)
	}

	nextPlayerRaw, err := json.Marshal(nextPlayerRes)
	if err != nil {
		return WarehouseTransferResponse{}, err
	}
	nextLockerRaw, err := json.Marshal(nextLockerRes)
	if err != nil {
		return WarehouseTransferResponse{}, err
	}

	if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1 WHERE id = $2`, nextPlayerRaw, playerID); err != nil {
		return WarehouseTransferResponse{}, fmt.Errorf("update player resources for warehouse transfer: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO warehouse_lockers (structure_id, player_id, stored_resources, updated_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (structure_id, player_id) DO UPDATE
		SET stored_resources = EXCLUDED.stored_resources,
		    updated_at = now()
	`, st.ID, playerID, nextLockerRaw); err != nil {
		return WarehouseTransferResponse{}, fmt.Errorf("upsert warehouse locker: %w", err)
	}

	if err := populateStructureTerritoryAndShares(ctx, tx, playerID, factionID, homeID, &st); err != nil {
		return WarehouseTransferResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return WarehouseTransferResponse{}, fmt.Errorf("commit warehouse transfer: %w", err)
	}

	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return WarehouseTransferResponse{}, err
	}
	return WarehouseTransferResponse{
		Structure:   st,
		Transferred: amount,
		Player:      profile,
	}, nil
}
