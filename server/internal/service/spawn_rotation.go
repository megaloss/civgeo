package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"time"

	"civ-server/internal/domain"
	"civ-server/internal/geo"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// spawnRotationZone uses fixed CET (UTC+1, matching relicResetZone, no DST).
var spawnRotationZone = time.FixedZone("CET", 3600)

const (
	spawnRotationHourCET = 5
	minHexesForAutoRotate = 50
)

var emptyYieldsJSON = []byte(`{"food":0,"wood":0,"stone":0,"science":0}`)

var naturalNodeKinds = []string{
	"tree_oak",
	"tree_pine",
	"rock_boulder",
	"rock_quarry",
	"ore_coal",
	"food_wheat",
	"food_cow",
	"food_berries",
}

var resourceNodeYields = map[string]domain.Resources{
	"tree_oak":     {Food: 1, Wood: 5},
	"tree_pine":    {Wood: 6},
	"rock_boulder": {Stone: 5},
	"rock_quarry":  {Stone: 6},
	"ore_coal":     {Coal: 5},
	"food_wheat":   {Food: 6},
	"food_cow":     {Food: 6},
	"food_berries": {Food: 5},
	"food_fish":    {Food: 4},
}

// MostRecentDailyFishRotation returns the most recent 05:00:00 CET timestamp <= now (in UTC).
func MostRecentDailyFishRotation(now time.Time) time.Time {
	cet := now.In(spawnRotationZone)
	candidate := time.Date(cet.Year(), cet.Month(), cet.Day(), spawnRotationHourCET, 0, 0, 0, spawnRotationZone)
	if candidate.After(cet) {
		candidate = candidate.AddDate(0, 0, -1)
	}
	return candidate.UTC()
}

// MostRecentWeeklyNodeRotation returns the most recent Sunday 05:00:00 CET timestamp <= now (in UTC).
func MostRecentWeeklyNodeRotation(now time.Time) time.Time {
	cet := now.In(spawnRotationZone)
	daysSinceSunday := int(cet.Weekday()) // time.Sunday == 0
	candidate := time.Date(cet.Year(), cet.Month(), cet.Day()-daysSinceSunday, spawnRotationHourCET, 0, 0, 0, spawnRotationZone)
	if candidate.After(cet) {
		candidate = candidate.AddDate(0, 0, -7)
	}
	return candidate.UTC()
}

// EnsureSpawnRotations runs daily fishing spot rotation (05:00 CET) and weekly natural node
// rotation (Sunday 05:00 CET) whenever due. Synthetic small test DBs (< 50 hexes) are skipped.
func EnsureSpawnRotations(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	if pool == nil {
		return nil
	}
	var hexCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM hexes`).Scan(&hexCount); err != nil {
		return fmt.Errorf("count hexes for spawn rotation: %w", err)
	}
	if hexCount < minHexesForAutoRotate {
		return nil
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin spawn rotation tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var lastFish, lastNode *time.Time
	err = tx.QueryRow(ctx, `
		SELECT last_fish_rotation_at, last_node_rotation_at
		FROM economy_config
		WHERE id = 1
		FOR UPDATE
	`).Scan(&lastFish, &lastNode)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("lock economy_config for spawn rotation: %w", err)
	}

	dailyDue := MostRecentDailyFishRotation(now)
	weeklyDue := MostRecentWeeklyNodeRotation(now)

	fishDue := lastFish == nil || lastFish.Before(dailyDue)
	nodeDue := lastNode == nil || lastNode.Before(weeklyDue)
	if !fishDue && !nodeDue {
		return tx.Commit(ctx)
	}

	if fishDue {
		if _, err := rotateFishingSpotsTx(ctx, tx, rand.Int63()|1); err != nil {
			return fmt.Errorf("rotate fishing spots: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE economy_config SET last_fish_rotation_at = $1 WHERE id = 1`, now.UTC()); err != nil {
			return fmt.Errorf("update last_fish_rotation_at: %w", err)
		}
	}
	if nodeDue {
		if _, err := rotateNaturalNodesTx(ctx, tx, rand.Int63()|1); err != nil {
			return fmt.Errorf("rotate natural resource nodes: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE economy_config SET last_node_rotation_at = $1 WHERE id = 1`, now.UTC()); err != nil {
			return fmt.Errorf("update last_node_rotation_at: %w", err)
		}
	}
	return tx.Commit(ctx)
}

// RotateFishingSpots re-rolls food_fish locations across bank-adjacent water hexes.
func RotateFishingSpots(ctx context.Context, pool *pgxpool.Pool, seed int64) (int, error) {
	if pool == nil {
		return 0, nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	n, err := rotateFishingSpotsTx(ctx, tx, seed)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return n, nil
}

// RotateNaturalResourceNodes re-rolls tree/rock/wheat/cow/berry nodes across eligible land hexes
// while leaving civic_study, food_fish, structures, and findings untouched.
func RotateNaturalResourceNodes(ctx context.Context, pool *pgxpool.Pool, seed int64) (int, error) {
	if pool == nil {
		return 0, nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	n, err := rotateNaturalNodesTx(ctx, tx, seed)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return n, nil
}

type rotationHex struct {
	h3            string
	terrain       string
	hasPublicPath bool
	resourceNode  *string
}

func loadRotationState(ctx context.Context, tx pgx.Tx) ([]rotationHex, map[string]rotationHex, map[string]bool, bool, error) {
	rows, err := tx.Query(ctx, `
		SELECT h3_index, terrain_type, COALESCE(has_public_path, FALSE), resource_node
		FROM hexes
		ORDER BY h3_index ASC
	`)
	if err != nil {
		return nil, nil, nil, false, err
	}
	hexList := make([]rotationHex, 0)
	byID := make(map[string]rotationHex)
	hasPublicPaths := false
	for rows.Next() {
		var h rotationHex
		if err := rows.Scan(&h.h3, &h.terrain, &h.hasPublicPath, &h.resourceNode); err != nil {
			rows.Close()
			return nil, nil, nil, false, err
		}
		if h.hasPublicPath {
			hasPublicPaths = true
		}
		hexList = append(hexList, h)
		byID[h.h3] = h
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, nil, false, err
	}

	occupied := make(map[string]bool)
	sRows, err := tx.Query(ctx, `SELECT h3_index FROM structures`)
	if err != nil {
		return nil, nil, nil, false, err
	}
	for sRows.Next() {
		var h3 string
		if err := sRows.Scan(&h3); err != nil {
			sRows.Close()
			return nil, nil, nil, false, err
		}
		occupied[h3] = true
	}
	sRows.Close()
	if err := sRows.Err(); err != nil {
		return nil, nil, nil, false, err
	}

	fRows, err := tx.Query(ctx, `SELECT h3_index FROM findings`)
	if err != nil {
		return nil, nil, nil, false, err
	}
	for fRows.Next() {
		var h3 string
		if err := fRows.Scan(&h3); err != nil {
			fRows.Close()
			return nil, nil, nil, false, err
		}
		occupied[h3] = true
	}
	fRows.Close()
	if err := fRows.Err(); err != nil {
		return nil, nil, nil, false, err
	}
	return hexList, byID, occupied, hasPublicPaths, nil
}

func rotateFishingSpotsTx(ctx context.Context, tx pgx.Tx, seed int64) (int, error) {
	hexList, byID, occupied, hasPublicPaths, err := loadRotationState(ctx, tx)
	if err != nil {
		return 0, err
	}

	var pathBankEligible []string
	var anyBankEligible []string
	for _, h := range hexList {
		if h.terrain != "water" || occupied[h.h3] {
			continue
		}
		disk, err := geo.GridDisk(h.h3, 1)
		if err != nil {
			continue
		}
		hasBank := false
		hasPathBank := false
		for _, nb := range disk {
			if nb == h.h3 {
				continue
			}
			nHex, ok := byID[nb]
			if !ok || nHex.terrain == "water" {
				continue
			}
			hasBank = true
			if nHex.hasPublicPath {
				hasPathBank = true
			}
		}
		if hasBank {
			anyBankEligible = append(anyBankEligible, h.h3)
		}
		if hasPathBank {
			pathBankEligible = append(pathBankEligible, h.h3)
		}
	}

	eligible := anyBankEligible
	if hasPublicPaths && len(pathBankEligible) >= 10 {
		eligible = pathBankEligible
	}
	if len(eligible) == 0 {
		return 0, nil
	}

	target := int(math.Round(float64(len(eligible)) * 0.38))
	minTarget := 50
	if len(eligible) < minTarget {
		minTarget = len(eligible)
	}
	if target < minTarget {
		target = minTarget
	}
	if target > 80 {
		target = 80
	}
	if target < 1 {
		target = 1
	}

	rng := rand.New(rand.NewSource(seed))
	rng.Shuffle(len(eligible), func(i, j int) { eligible[i], eligible[j] = eligible[j], eligible[i] })

	chosen := make([]string, 0, target)
	chosenSet := make(map[string]bool, target)
	blocked := make(map[string]bool, len(eligible)*2)

	// Pass 1: space spots >= 2 hexes apart (k >= 2).
	for _, cell := range eligible {
		if len(chosen) >= target {
			break
		}
		if blocked[cell] {
			continue
		}
		chosen = append(chosen, cell)
		chosenSet[cell] = true
		if disk, err := geo.GridDisk(cell, 1); err == nil {
			for _, nb := range disk {
				blocked[nb] = true
			}
		}
	}
	// Pass 2: fill remaining target slots from any unchosen eligible bank-adjacent water hexes.
	for _, cell := range eligible {
		if len(chosen) >= target {
			break
		}
		if chosenSet[cell] {
			continue
		}
		chosen = append(chosen, cell)
		chosenSet[cell] = true
	}

	if _, err := tx.Exec(ctx, `
		UPDATE hexes
		SET resource_node = NULL, base_yields = $1::jsonb
		WHERE resource_node = 'food_fish'
	`, string(emptyYieldsJSON)); err != nil {
		return 0, err
	}

	fishYieldRaw, _ := json.Marshal(resourceNodeYields["food_fish"])
	if _, err := tx.Exec(ctx, `
		UPDATE hexes
		SET resource_node = 'food_fish', base_yields = $1::jsonb
		WHERE h3_index = ANY($2)
	`, string(fishYieldRaw), chosen); err != nil {
		return 0, err
	}
	return len(chosen), nil
}

func selectRotatedNaturalNode(terrain string, bucket, variant int) string {
	switch terrain {
	case "forest":
		if bucket < 72 {
			if variant < 55 {
				return "tree_oak"
			}
			if variant < 90 {
				return "tree_pine"
			}
			return "food_berries"
		}
	case "park":
		if bucket < 38 {
			if variant < 45 {
				return "tree_oak"
			}
			if variant < 70 {
				return "tree_pine"
			}
			return "food_berries"
		}
	case "farmland":
		if bucket < 14 {
			if variant < 40 {
				return "food_wheat"
			}
			if variant < 72 {
				return "food_cow"
			}
			if variant < 88 {
				return "food_berries"
			}
			return "tree_oak"
		}
	case "urban":
		if bucket < 16 {
			if variant < 24 {
				return "tree_oak"
			}
			if variant < 56 {
				return "rock_boulder"
			}
			if variant < 80 {
				return "rock_quarry"
			}
			return "ore_coal"
		}
	case "grassland":
		if bucket < 20 {
			if variant < 50 {
				return "food_cow"
			}
			return "food_berries"
		}
	}
	return ""
}

func rotateNaturalNodesTx(ctx context.Context, tx pgx.Tx, seed int64) (int, error) {
	hexList, _, occupied, hasPublicPaths, err := loadRotationState(ctx, tx)
	if err != nil {
		return 0, err
	}

	blocked := make(map[string]bool, len(occupied)*2)
	for h3 := range occupied {
		blocked[h3] = true
	}
	// Preserve civic_study anchors and keep a k=1 buffer around them.
	for _, h := range hexList {
		if h.resourceNode != nil && *h.resourceNode == "civic_study" {
			blocked[h.h3] = true
			if disk, err := geo.GridDisk(h.h3, 1); err == nil {
				for _, nb := range disk {
					blocked[nb] = true
				}
			}
		}
	}

	eligible := make([]rotationHex, 0, len(hexList))
	for _, h := range hexList {
		if h.terrain == "water" {
			continue
		}
		if h.resourceNode != nil && *h.resourceNode == "food_fish" {
			continue
		}
		if blocked[h.h3] {
			continue
		}
		if hasPublicPaths && !h.hasPublicPath {
			continue
		}
		eligible = append(eligible, h)
	}

	rng := rand.New(rand.NewSource(seed))
	rng.Shuffle(len(eligible), func(i, j int) { eligible[i], eligible[j] = eligible[j], eligible[i] })

	byKind := make(map[string][]string)
	totalPlaced := 0
	for _, h := range eligible {
		if blocked[h.h3] {
			continue
		}
		node := selectRotatedNaturalNode(h.terrain, rng.Intn(100), rng.Intn(100))
		if node == "" {
			continue
		}
		byKind[node] = append(byKind[node], h.h3)
		totalPlaced++
		if disk, err := geo.GridDisk(h.h3, 1); err == nil {
			for _, nb := range disk {
				blocked[nb] = true
			}
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE hexes
		SET resource_node = NULL, base_yields = $1::jsonb
		WHERE resource_node = ANY($2)
	`, string(emptyYieldsJSON), naturalNodeKinds); err != nil {
		return 0, err
	}

	for _, kind := range naturalNodeKinds {
		cells := byKind[kind]
		if len(cells) == 0 {
			continue
		}
		yieldRaw, _ := json.Marshal(resourceNodeYields[kind])
		if _, err := tx.Exec(ctx, `
			UPDATE hexes
			SET resource_node = $1, base_yields = $2::jsonb
			WHERE h3_index = ANY($3)
		`, kind, string(yieldRaw), cells); err != nil {
			return 0, err
		}
	}
	return totalPlaced, nil
}
