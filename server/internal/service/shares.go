package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"civ-server/internal/domain"
	"civ-server/internal/geo"
)

const (
	FamineInactiveCutoff  = 7 * 24 * time.Hour
	LapsedPlayerCutoff    = 30 * 24 * time.Hour
	LapsedSweepInterval   = 24 * time.Hour
	GranaryFedScoreWeight = 1.5
)

// ShareRecord represents one player's equity stake on a structure.
type ShareRecord struct {
	StructureID    string
	PlayerID       string
	Username       string
	Wood           int
	Stone          int
	Food           int
	GranaryFoodFed int
	LastLocationAt *time.Time
	UpdatedAt      time.Time
}

// MaintenanceScore computes a contributor's total equity score on a structure.
func MaintenanceScore(wood, stone, food, granaryFoodFed int) float64 {
	// Convert before addition so extreme stored values cannot wrap signed int.
	return float64(wood) + float64(stone) + float64(food) + float64(granaryFoodFed)*GranaryFedScoreWeight
}

// ComputeStructureShares ranks contributors by MaintenanceScore and designates the top scorer (> 0) as Steward.
func ComputeStructureShares(
	shares []ShareRecord,
	viewerPlayerID string,
) (
	stewardID *string,
	stewardUsername *string,
	stewardScore float64,
	myScore float64,
	myPercent float64,
	ranked []domain.StructureShareDTO,
) {
	totalScore := 0.0
	type item struct {
		rec   ShareRecord
		score float64
	}
	var items []item
	for _, r := range shares {
		sc := MaintenanceScore(r.Wood, r.Stone, r.Food, r.GranaryFoodFed)
		if sc <= 0 {
			continue
		}
		totalScore += sc
		items = append(items, item{rec: r, score: sc})
	}
	if len(items) == 0 {
		return nil, nil, 0, 0, 0, nil
	}

	sort.Slice(items, func(i, j int) bool {
		if math.Abs(items[i].score-items[j].score) > 1e-9 {
			return items[i].score > items[j].score
		}
		if !items[i].rec.UpdatedAt.Equal(items[j].rec.UpdatedAt) {
			return items[i].rec.UpdatedAt.Before(items[j].rec.UpdatedAt)
		}
		return items[i].rec.PlayerID < items[j].rec.PlayerID
	})

	ranked = make([]domain.StructureShareDTO, 0, len(items))
	for _, it := range items {
		pct := (it.score / totalScore) * 100.0
		ranked = append(ranked, domain.StructureShareDTO{
			PlayerID:         it.rec.PlayerID,
			Username:         it.rec.Username,
			Wood:             it.rec.Wood,
			Stone:            it.rec.Stone,
			Food:             it.rec.Food,
			GranaryFoodFed:   it.rec.GranaryFoodFed,
			MaintenanceScore: it.score,
			SharePercent:     pct,
		})
		if it.rec.PlayerID == viewerPlayerID {
			myScore = it.score
			myPercent = pct
		}
	}

	sid := items[0].rec.PlayerID
	sname := items[0].rec.Username
	return &sid, &sname, items[0].score, myScore, myPercent, ranked
}

// ApplyStewardHarvestBonus boosts each positive yield component by +20% (rounded up, min +1).
func ApplyStewardHarvestBonus(base domain.Resources) (domain.Resources, bool) {
	boosted := domain.Resources{
		Food:    boostInt20(base.Food),
		Wood:    boostInt20(base.Wood),
		Stone:   boostInt20(base.Stone),
		Coal:    boostInt20(base.Coal),
		Science: boostInt20(base.Science),
	}
	return boosted, boosted != base
}

// ApplyStewardFoodBonus boosts a positive Food harvest by +20% (rounded up, min +1).
func ApplyStewardFoodBonus(baseFood int) (int, bool) {
	if baseFood <= 0 {
		return 0, false
	}
	return boostInt20(baseFood), true
}

func boostInt20(v int) int {
	if v <= 0 {
		return 0
	}
	add := int(math.Ceil(float64(v) * 0.20))
	if add < 1 {
		add = 1
	}
	return v + add
}

// SplitHourlyScienceWithStewards splits population Science 50% to connected Stewards
// (weighted 1/k on overlapping vision hexes) and 50% evenly across active 72h players.
func SplitHourlyScienceWithStewards(
	pop int,
	structures []domain.StructureDTO,
	stewardByStructure map[string]string,
	connectedByPlayer map[string]map[string]bool,
	activePlayerIDs []string,
) map[string]float64 {
	totalSci := float64(pop) * SciencePerCitizenHr
	out := make(map[string]float64)
	if totalSci <= 0 {
		return out
	}

	stewardBudget := totalSci * 0.50
	poolBudget := totalSci * 0.50

	hexCoverers := make(map[string][]string)
	for _, st := range structures {
		if st.Status != "active" || st.VisionRadius < 0 {
			continue
		}
		stewID := stewardByStructure[st.ID]
		if stewID == "" || !connectedByPlayer[stewID][st.ID] {
			continue
		}
		disk, err := geo.GridDisk(st.H3Index, st.VisionRadius)
		if err != nil {
			continue
		}
		for _, cell := range disk {
			hexCoverers[cell] = append(hexCoverers[cell], stewID)
		}
	}

	weights := make(map[string]float64)
	totalWeight := 0.0
	for _, coverers := range hexCoverers {
		k := float64(len(coverers))
		for _, stewID := range coverers {
			w := 1.0 / k
			weights[stewID] += w
			totalWeight += w
		}
	}

	if totalWeight > 0 {
		for pid, w := range weights {
			out[pid] += stewardBudget * (w / totalWeight)
		}
	} else {
		poolBudget += stewardBudget
	}

	if len(activePlayerIDs) > 0 && poolBudget > 0 {
		shareEach := poolBudget / float64(len(activePlayerIDs))
		for _, pid := range activePlayerIDs {
			out[pid] += shareEach
		}
	}
	return out
}

// DeductFamineShares strips decayed build resources (and 40% of fed granary equity)
// first from inactive (> 7d) contributors, then spills proportionally to active contributors.
func DeductFamineShares(shares []ShareRecord, stripCost domain.Resources, now time.Time) []ShareRecord {
	if len(shares) == 0 {
		return nil
	}
	work := make([]ShareRecord, len(shares))
	copy(work, shares)

	var inactiveIdx, activeIdx []int
	totalGranaryFed := 0
	for i := range work {
		totalGranaryFed += work[i].GranaryFoodFed
		if work[i].LastLocationAt == nil || now.Sub(*work[i].LastLocationAt) > FamineInactiveCutoff {
			inactiveIdx = append(inactiveIdx, i)
		} else {
			activeIdx = append(activeIdx, i)
		}
	}

	stripAcrossGroups(work, inactiveIdx, activeIdx, stripCost.Wood,
		func(r *ShareRecord) int { return r.Wood },
		func(r *ShareRecord, v int) { r.Wood = v },
	)
	stripAcrossGroups(work, inactiveIdx, activeIdx, stripCost.Stone,
		func(r *ShareRecord) int { return r.Stone },
		func(r *ShareRecord, v int) { r.Stone = v },
	)
	stripAcrossGroups(work, inactiveIdx, activeIdx, stripCost.Food,
		func(r *ShareRecord) int { return r.Food },
		func(r *ShareRecord, v int) { r.Food = v },
	)

	granaryStrip := int(math.Floor(float64(totalGranaryFed) * (1.0 - DecayProgressRatio)))
	if granaryStrip > 0 {
		stripAcrossGroups(work, inactiveIdx, activeIdx, granaryStrip,
			func(r *ShareRecord) int { return r.GranaryFoodFed },
			func(r *ShareRecord, v int) { r.GranaryFoodFed = v },
		)
	}

	var out []ShareRecord
	for _, r := range work {
		if r.Wood > 0 || r.Stone > 0 || r.Food > 0 || r.GranaryFoodFed > 0 {
			out = append(out, r)
		}
	}
	return out
}

func stripAcrossGroups(
	work []ShareRecord,
	inactiveIdx, activeIdx []int,
	amount int,
	get func(*ShareRecord) int,
	set func(*ShareRecord, int),
) {
	if amount <= 0 {
		return
	}
	rem := stripGroup(work, inactiveIdx, amount, get, set)
	if rem > 0 {
		stripGroup(work, activeIdx, rem, get, set)
	}
}

func stripGroup(
	work []ShareRecord,
	indices []int,
	amount int,
	get func(*ShareRecord) int,
	set func(*ShareRecord, int),
) int {
	if amount <= 0 || len(indices) == 0 {
		return amount
	}
	totalHeld := 0
	for _, idx := range indices {
		totalHeld += get(&work[idx])
	}
	if totalHeld <= 0 {
		return amount
	}
	if amount >= totalHeld {
		for _, idx := range indices {
			set(&work[idx], 0)
		}
		return amount - totalHeld
	}

	// Sort copy of indices deterministically by held amount DESC, PlayerID ASC for rounding remainder.
	ordered := make([]int, 0, len(indices))
	for _, idx := range indices {
		if get(&work[idx]) > 0 {
			ordered = append(ordered, idx)
		}
	}
	sort.Slice(ordered, func(a, b int) bool {
		ha := get(&work[ordered[a]])
		hb := get(&work[ordered[b]])
		if ha != hb {
			return ha > hb
		}
		return work[ordered[a]].PlayerID < work[ordered[b]].PlayerID
	})

	stripped := 0
	for _, idx := range ordered {
		held := get(&work[idx])
		cut := (amount * held) / totalHeld
		if cut > held {
			cut = held
		}
		set(&work[idx], held-cut)
		stripped += cut
	}
	left := amount - stripped
	for left > 0 {
		progressed := false
		for _, idx := range ordered {
			if left == 0 {
				break
			}
			held := get(&work[idx])
			if held > 0 {
				set(&work[idx], held-1)
				left--
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}
	return 0
}

// DeductHalfShare removes 50% (rounded up) of each resource component in a lapsed player's share.
func DeductHalfShare(r ShareRecord) (remaining ShareRecord, deductedRes domain.Resources, deductedGranary int) {
	remaining = r
	dedW := halfCeil(r.Wood)
	dedS := halfCeil(r.Stone)
	dedF := halfCeil(r.Food)
	dedG := halfCeil(r.GranaryFoodFed)

	remaining.Wood -= dedW
	remaining.Stone -= dedS
	remaining.Food -= dedF
	remaining.GranaryFoodFed -= dedG

	return remaining, domain.Resources{Wood: dedW, Stone: dedS, Food: dedF}, dedG
}

func halfCeil(v int) int {
	if v <= 0 {
		return 0
	}
	return (v + 1) / 2
}

func upsertStructureShare(
	ctx context.Context,
	q querier,
	structureID, playerID string,
	res domain.Resources,
	granaryFoodFed int,
) error {
	if res.Wood == 0 && res.Stone == 0 && res.Food == 0 && granaryFoodFed == 0 {
		return nil
	}
	values := []int{res.Wood, res.Stone, res.Food, granaryFoodFed}
	for _, value := range values {
		if value < 0 || !fitsDatabaseInt(value) {
			return fmt.Errorf("structure share delta exceeds database integer range")
		}
	}
	tag, err := q.Exec(ctx, `
		INSERT INTO structure_shares (structure_id, player_id, wood, stone, food, granary_food_fed, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, now())
		ON CONFLICT (structure_id, player_id) DO UPDATE
		SET wood = (structure_shares.wood::bigint + EXCLUDED.wood::bigint)::int,
		    stone = (structure_shares.stone::bigint + EXCLUDED.stone::bigint)::int,
		    food = (structure_shares.food::bigint + EXCLUDED.food::bigint)::int,
		    granary_food_fed = (structure_shares.granary_food_fed::bigint + EXCLUDED.granary_food_fed::bigint)::int,
		    updated_at = now()
		WHERE structure_shares.wood::bigint + EXCLUDED.wood::bigint BETWEEN 0 AND 2147483647
		  AND structure_shares.stone::bigint + EXCLUDED.stone::bigint BETWEEN 0 AND 2147483647
		  AND structure_shares.food::bigint + EXCLUDED.food::bigint BETWEEN 0 AND 2147483647
		  AND structure_shares.granary_food_fed::bigint + EXCLUDED.granary_food_fed::bigint BETWEEN 0 AND 2147483647
	`, structureID, playerID, res.Wood, res.Stone, res.Food, granaryFoodFed)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("structure share update exceeds database integer range")
	}
	return nil
}

func attachStructureShares(
	ctx context.Context,
	q querier,
	viewerPlayerID string,
	structures []domain.StructureDTO,
) error {
	if len(structures) == 0 {
		return nil
	}
	ids := make([]string, len(structures))
	for i := range structures {
		ids[i] = structures[i].ID
	}

	rows, err := q.Query(ctx, `
		SELECT ss.structure_id::text, ss.player_id::text, p.username,
		       ss.wood, ss.stone, ss.food, ss.granary_food_fed, p.last_location_at, ss.updated_at
		FROM structure_shares ss
		JOIN players p ON p.id = ss.player_id
		WHERE ss.structure_id = ANY($1)
	`, ids)
	if err != nil {
		return fmt.Errorf("query structure shares: %w", err)
	}
	defer rows.Close()

	byStructure := make(map[string][]ShareRecord)
	for rows.Next() {
		var r ShareRecord
		if err := rows.Scan(
			&r.StructureID, &r.PlayerID, &r.Username,
			&r.Wood, &r.Stone, &r.Food, &r.GranaryFoodFed, &r.LastLocationAt, &r.UpdatedAt,
		); err != nil {
			return err
		}
		byStructure[r.StructureID] = append(byStructure[r.StructureID], r)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for i := range structures {
		st := &structures[i]
		sid, sname, sscore, myScore, myPct, list := ComputeStructureShares(byStructure[st.ID], viewerPlayerID)
		st.StewardID = sid
		st.StewardUsername = sname
		st.StewardScore = sscore
		st.MyShareScore = myScore
		st.MySharePercent = myPct
		st.Contributors = list
	}
	return nil
}

func isPlayerStewardCoveringHex(
	ctx context.Context,
	q querier,
	playerID, factionID string,
	homeStructureID *string,
	targetH3 string,
) (bool, error) {
	if homeStructureID == nil || *homeStructureID == "" {
		return false, nil
	}
	terrRes, structures, _, err := loadPlayerTerritory(ctx, q, playerID, factionID, homeStructureID, false)
	if err != nil {
		return false, err
	}
	if !terrRes.HasHome {
		return false, nil
	}
	if err := attachStructureShares(ctx, q, playerID, structures); err != nil {
		return false, err
	}
	for _, st := range structures {
		if st.Status != "active" || !terrRes.ConnectedIDs[st.ID] {
			continue
		}
		if st.StewardID == nil || *st.StewardID != playerID {
			continue
		}
		dist, err := geo.GridDistance(st.H3Index, targetH3)
		if err == nil && dist <= st.VisionRadius {
			return true, nil
		}
	}
	return false, nil
}
