package service

import (
	"context"
	"crypto/md5"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"strings"
	"time"

	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	MaxActiveWanderingSpawns = 15
	WanderingSpawnTTL        = 5 * time.Hour

	MaxWalkStreakBonusPct = 50
	WeeklyBuffDuration    = 7 * 24 * time.Hour
	WeeklyProjectCoins    = 25
	WeeklyProjectEra      = 30
)

type wanderingTemplate struct {
	Kind      string
	Title     string
	Resources domain.Resources
	Coins     int
	Era       int
}

var wanderingTemplates = []wanderingTemplate{
	{
		Kind:      "merchant_cart",
		Title:     "Stranded Merchant Cart",
		Resources: domain.Resources{Food: 5},
		Coins:     15,
		Era:       5,
	},
	{
		Kind:      "storm_driftwood",
		Title:     "Storm Driftwood",
		Resources: domain.Resources{Wood: 18, Stone: 10},
		Coins:     0,
		Era:       5,
	},
	{
		Kind:      "wandering_scholar",
		Title:     "Wandering Scholar",
		Resources: domain.Resources{Science: 8},
		Coins:     6,
		Era:       6,
	},
}

func rollWanderingSpawn(rng *rand.Rand) wanderingTemplate {
	// Weighted pick: ~45% classic events, ~55% luck-rolled fairy-tale events.
	roll := rng.Intn(100)
	if roll < 15 {
		return wanderingTemplates[0]
	}
	if roll < 30 {
		return wanderingTemplates[1]
	}
	if roll < 45 {
		return wanderingTemplates[2]
	}

	// Luck tier: 55% common, 35% Lucky!, 10% Jackpot!
	tierRoll := rng.Intn(100)
	suffix := ""
	tier := 0
	if tierRoll >= 90 {
		tier = 2
		suffix = " (Jackpot!)"
	} else if tierRoll >= 55 {
		tier = 1
		suffix = " (Lucky!)"
	}

	kindRoll := rng.Intn(4)
	switch kindRoll {
	case 0:
		switch tier {
		case 2:
			return wanderingTemplate{Kind: "lucky_leprechaun", Title: "Lucky Leprechaun" + suffix, Resources: domain.Resources{Science: 10}, Coins: 50, Era: 15}
		case 1:
			return wanderingTemplate{Kind: "lucky_leprechaun", Title: "Lucky Leprechaun" + suffix, Resources: domain.Resources{Science: 5}, Coins: 30, Era: 10}
		default:
			return wanderingTemplate{Kind: "lucky_leprechaun", Title: "Lucky Leprechaun", Resources: domain.Resources{Science: 2}, Coins: 15, Era: 6}
		}
	case 1:
		switch tier {
		case 2:
			return wanderingTemplate{Kind: "golden_goose", Title: "Golden Goose" + suffix, Resources: domain.Resources{Food: 35}, Coins: 45, Era: 15}
		case 1:
			return wanderingTemplate{Kind: "golden_goose", Title: "Golden Goose" + suffix, Resources: domain.Resources{Food: 22}, Coins: 26, Era: 10}
		default:
			return wanderingTemplate{Kind: "golden_goose", Title: "Golden Goose", Resources: domain.Resources{Food: 12}, Coins: 12, Era: 6}
		}
	case 2:
		switch tier {
		case 2:
			return wanderingTemplate{Kind: "lost_caravan", Title: "Lost Supply Caravan" + suffix, Resources: domain.Resources{Wood: 40, Stone: 35, Food: 25, Science: 8}, Coins: 30, Era: 15}
		case 1:
			return wanderingTemplate{Kind: "lost_caravan", Title: "Lost Supply Caravan" + suffix, Resources: domain.Resources{Wood: 25, Stone: 20, Food: 18, Science: 4}, Coins: 18, Era: 10}
		default:
			return wanderingTemplate{Kind: "lost_caravan", Title: "Lost Supply Caravan", Resources: domain.Resources{Wood: 15, Stone: 12, Food: 10}, Coins: 10, Era: 6}
		}
	default:
		switch tier {
		case 2:
			return wanderingTemplate{Kind: "mysterious_peddler", Title: "Mysterious Peddler" + suffix, Resources: domain.Resources{Science: 28}, Coins: 35, Era: 15}
		case 1:
			return wanderingTemplate{Kind: "mysterious_peddler", Title: "Mysterious Peddler" + suffix, Resources: domain.Resources{Science: 16}, Coins: 20, Era: 10}
		default:
			return wanderingTemplate{Kind: "mysterious_peddler", Title: "Mysterious Peddler", Resources: domain.Resources{Science: 8}, Coins: 10, Era: 6}
		}
	}
}

type dailyContractSpec struct {
	Slot      int
	Kind      string
	Title     string
	Target    int
	Resources domain.Resources
	Coins     int
	Era       int
}

type weeklyProjectSpec struct {
	Title       string
	Description string
	Wood        int
	Stone       int
	Food        int
	WalkM       int
}

var weeklyProjectTemplates = []weeklyProjectSpec{
	{Title: "Canal Lock Restoration", Description: "Reinforce the Pijnacker–Delft sluices for +25% harvests.", Wood: 200, Stone: 120, Food: 150, WalkM: 10000},
	{Title: "Grand Harvest Fair", Description: "Stock the square stalls to boost every harvest by +25%.", Wood: 160, Stone: 100, Food: 200, WalkM: 10000},
	{Title: "Polder Windmill Refit", Description: "Repair the timber sails to gain +25% harvest yields for 7 days.", Wood: 220, Stone: 140, Food: 120, WalkM: 10000},
	{Title: "Watchers' Supply Convoy", Description: "Push supplies along the dike road for a 7-day +25% harvest buff.", Wood: 180, Stone: 120, Food: 160, WalkM: 12000},
}

// ClaimWanderingResponse is returned after claiming a timed wandering spawn.
type ClaimWanderingResponse struct {
	SpawnID         string               `json:"spawn_id"`
	Kind            string               `json:"kind"`
	Title           string               `json:"title"`
	ResourcesGained domain.Resources     `json:"resources_gained"`
	CoinsGained     int                  `json:"coins_gained"`
	EraScoreGained  int                  `json:"era_score_gained"`
	Player          domain.PlayerProfile `json:"player"`
}

// ClaimContractResponse is returned after claiming a completed daily contract.
type ClaimContractResponse struct {
	ContractID      string               `json:"contract_id"`
	Title           string               `json:"title"`
	ResourcesGained domain.Resources     `json:"resources_gained"`
	CoinsGained     int                  `json:"coins_gained"`
	EraScoreGained  int                  `json:"era_score_gained"`
	Player          domain.PlayerProfile `json:"player"`
}

// ContributeProjectRequest offers player resources toward the weekly faction project.
type ContributeProjectRequest struct {
	Wood  int `json:"wood"`
	Stone int `json:"stone"`
	Food  int `json:"food"`
}

// ContributeProjectResponse is returned after contributing to the weekly faction project.
type ContributeProjectResponse struct {
	Applied       domain.Resources        `json:"applied"`
	Completed     bool                    `json:"completed"`
	WeeklyProject domain.WeeklyProjectDTO `json:"weekly_project"`
	Player        domain.PlayerProfile    `json:"player"`
}

func isoWeekKey(t time.Time) string {
	y, w := t.UTC().ISOWeek()
	return fmt.Sprintf("%04d-W%02d", y, w)
}

// NextISOWeekStart returns the next Monday 00:00:00 UTC rollover time after t.
func NextISOWeekStart(t time.Time) time.Time {
	u := t.UTC()
	dayStart := time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
	daysUntilMonday := (8 - int(dayStart.Weekday())) % 7
	if daysUntilMonday == 0 {
		daysUntilMonday = 7
	}
	return dayStart.AddDate(0, 0, daysUntilMonday)
}

// ScaleWeeklyProjectTargets scales template targets to activePlayers (clamped [2,12])
// relative to a 5-player baseline, rounded to nearest 5 resources / 500m walk.
func ScaleWeeklyProjectTargets(tpl weeklyProjectSpec, activePlayers int) (wood, stone, food, walkM int) {
	if activePlayers < 2 {
		activePlayers = 2
	}
	if activePlayers > 12 {
		activePlayers = 12
	}
	scale := float64(activePlayers) / 5.0
	round5 := func(base int) int {
		v := int(math.Round((float64(base)*scale)/5.0)) * 5
		if v < 40 {
			return 40
		}
		return v
	}
	round500 := func(base int) int {
		v := int(math.Round((float64(base)*scale)/500.0)) * 500
		if v < 4000 {
			return 4000
		}
		return v
	}
	return round5(tpl.Wood), round5(tpl.Stone), round5(tpl.Food), round500(tpl.WalkM)
}

// WeeklyProjectSalvage computes the 66% refund returned when a weekly project expires unfinished.
func WeeklyProjectSalvage(wood, stone, food int) domain.Resources {
	salv := func(v int) int {
		if v <= 0 {
			return 0
		}
		return int(math.Round(float64(v) * 0.66))
	}
	return domain.Resources{
		Wood:  salv(wood),
		Stone: salv(stone),
		Food:  salv(food),
	}
}

func utcDayDate(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

// StreakBonusPercent returns +10% per consecutive day capped at +50% (starts at 0% on day 1).
func StreakBonusPercent(streakDays int) int {
	if streakDays <= 1 {
		return 0
	}
	pct := (streakDays - 1) * 10
	if pct > MaxWalkStreakBonusPct {
		return MaxWalkStreakBonusPct
	}
	return pct
}

// ApplyPercentBonus increases each positive resource component by pct% (rounded up).
func ApplyPercentBonus(r domain.Resources, pct int) domain.Resources {
	if pct <= 0 {
		return r
	}
	scale := func(v int) int {
		if v <= 0 {
			return 0
		}
		return int(math.Ceil(float64(v) * float64(100+pct) / 100.0))
	}
	return domain.Resources{
		Food:    scale(r.Food),
		Wood:    scale(r.Wood),
		Stone:   scale(r.Stone),
		Coal:    scale(r.Coal),
		Science: scale(r.Science),
	}
}

// ComputeNextWalkStreak updates streak_days with 1 free rain-day grace per ISO week.
func ComputeNextWalkStreak(currentStreak int, lastActiveDay *time.Time, graceUsedWeek *string, now time.Time) (int, time.Time, *string, int) {
	today := utcDayDate(now)
	week := isoWeekKey(today)
	if lastActiveDay == nil {
		return 1, today, graceUsedWeek, StreakBonusPercent(1)
	}
	last := utcDayDate(*lastActiveDay)
	daysSince := int(today.Sub(last).Hours() / 24)
	switch {
	case daysSince <= 0:
		if currentStreak < 1 {
			currentStreak = 1
		}
		return currentStreak, today, graceUsedWeek, StreakBonusPercent(currentStreak)
	case daysSince == 1:
		next := currentStreak + 1
		return next, today, graceUsedWeek, StreakBonusPercent(next)
	case daysSince == 2 && (graceUsedWeek == nil || *graceUsedWeek != week):
		// One free rain-day grace per ISO week keeps the streak alive.
		gw := week
		next := currentStreak + 1
		return next, today, &gw, StreakBonusPercent(next)
	default:
		return 1, today, graceUsedWeek, StreakBonusPercent(1)
	}
}

// BuildDailyContractSpecs deterministically selects 3 mini-goals for a player on a given UTC day.
func BuildDailyContractSpecs(playerID string, day time.Time) []dailyContractSpec {
	sum := md5.Sum([]byte(playerID + ":" + utcDayDate(day).Format("2006-01-02")))
	idx := int(binary.BigEndian.Uint32(sum[:4]) % 3)

	rotating := []dailyContractSpec{
		{Slot: 3, Kind: "deposit_food", Title: "Feed the Granary (15 Food)", Target: 15, Resources: domain.Resources{Science: 4}, Coins: 12, Era: 8},
		{Slot: 3, Kind: "claim_wandering", Title: "Claim 1 Wandering Event", Target: 1, Resources: domain.Resources{Science: 4}, Coins: 12, Era: 8},
		{Slot: 3, Kind: "contribute_structure", Title: "Contribute to a Co-op Build or Project", Target: 1, Resources: domain.Resources{Science: 4}, Coins: 12, Era: 8},
	}

	return []dailyContractSpec{
		{Slot: 1, Kind: "walk_meters", Title: "Walk 3,000m Outdoors", Target: 3000, Resources: domain.Resources{Wood: 8}, Coins: 15, Era: 10},
		{Slot: 2, Kind: "harvest_nodes", Title: "Harvest 2 Resource Nodes", Target: 2, Resources: domain.Resources{Food: 6}, Coins: 10, Era: 5},
		rotating[idx],
	}
}

// WeeklyProjectTemplate picks the rotating co-op project for an ISO week key.
func WeeklyProjectTemplate(weekKey string) weeklyProjectSpec {
	sum := md5.Sum([]byte("civgeo-weekly:" + weekKey))
	idx := int(binary.BigEndian.Uint32(sum[:4]) % uint32(len(weeklyProjectTemplates)))
	return weeklyProjectTemplates[idx]
}

// EnsureWanderingSpawns clears expired spawns and keeps up to MaxActiveWanderingSpawns active on non-water hexes.
func EnsureWanderingSpawns(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	if pool == nil {
		return nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin wandering spawn tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM wandering_spawns WHERE expires_at <= $1`, now); err != nil {
		return fmt.Errorf("prune expired wandering spawns: %w", err)
	}

	var activeCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM wandering_spawns WHERE expires_at > $1`, now).Scan(&activeCount); err != nil {
		return fmt.Errorf("count wandering spawns: %w", err)
	}
	needed := MaxActiveWanderingSpawns - activeCount
	if needed <= 0 {
		return tx.Commit(ctx)
	}

	var hasPublicPaths bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM hexes WHERE has_public_path = TRUE)`).Scan(&hasPublicPaths); err != nil {
		return fmt.Errorf("check public paths for wandering spawns: %w", err)
	}

	// Pick non-water, unoccupied hexes without existing spawns, prioritizing hexes visited in the last 7 days.
	rows, err := tx.Query(ctx, `
		SELECT h.h3_index
		FROM hexes h
		WHERE h.terrain_type <> 'water'
		  AND (NOT $2 OR h.has_public_path = TRUE)
		  AND NOT EXISTS (SELECT 1 FROM structures s WHERE s.h3_index = h.h3_index)
		  AND NOT EXISTS (SELECT 1 FROM wandering_spawns w WHERE w.h3_index = h.h3_index)
		ORDER BY
		  CASE
		    WHEN EXISTS (SELECT 1 FROM hex_discoveries hd WHERE hd.h3_index = h.h3_index AND hd.last_visited_at >= now() - interval '7 days') THEN 0
		    WHEN EXISTS (SELECT 1 FROM hex_discoveries hd WHERE hd.h3_index = h.h3_index) THEN 1
		    WHEN h.is_frontier THEN 2
		    ELSE 3
		  END,
		  random()
		LIMIT $1
	`, needed, hasPublicPaths)
	if err != nil {
		return fmt.Errorf("pick wandering spawn hexes: %w", err)
	}
	var cells []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			rows.Close()
			return err
		}
		cells = append(cells, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	for _, cell := range cells {
		tpl := rollWanderingSpawn(rng)
		rawRes, _ := json.Marshal(tpl.Resources)
		if _, err := tx.Exec(ctx, `
			INSERT INTO wandering_spawns (h3_index, kind, title, reward_resources, reward_coins, reward_era, spawned_at, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, cell, tpl.Kind, tpl.Title, rawRes, tpl.Coins, tpl.Era, now, now.Add(WanderingSpawnTTL)); err != nil {
			return fmt.Errorf("insert wandering spawn: %w", err)
		}
	}
	return tx.Commit(ctx)
}

// queryVisibleWanderingSpawns returns unclaimed, non-expired wandering spawns strictly inside viewer's active cells.
func queryVisibleWanderingSpawns(ctx context.Context, q querier, playerID string, visible map[string]struct{}) ([]domain.WanderingSpawnDTO, error) {
	if len(visible) == 0 {
		return []domain.WanderingSpawnDTO{}, nil
	}
	cells := make([]string, 0, len(visible))
	for c := range visible {
		cells = append(cells, c)
	}
	rows, err := q.Query(ctx, `
		SELECT w.id::text, w.h3_index, w.kind, w.title, w.reward_resources, w.reward_coins, w.reward_era, w.expires_at
		FROM wandering_spawns w
		WHERE w.expires_at > now()
		  AND w.h3_index = ANY($1)
		  AND NOT EXISTS (
		      SELECT 1 FROM wandering_spawn_claims c
		      WHERE c.spawn_id = w.id AND c.player_id = $2
		  )
		ORDER BY w.expires_at ASC
	`, cells, playerID)
	if err != nil {
		return nil, fmt.Errorf("query visible wandering spawns: %w", err)
	}
	defer rows.Close()

	out := make([]domain.WanderingSpawnDTO, 0)
	for rows.Next() {
		var dto domain.WanderingSpawnDTO
		var rawRes []byte
		if err := rows.Scan(&dto.ID, &dto.H3Index, &dto.Kind, &dto.Title, &rawRes, &dto.RewardCoins, &dto.RewardEra, &dto.ExpiresAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(rawRes, &dto.RewardResources)
		if center, cErr := geo.CellCenter(dto.H3Index); cErr == nil {
			dto.Lat = center.Lat
			dto.Lon = center.Lon
		}
		out = append(out, dto)
	}
	return out, rows.Err()
}

func ensureDailyContractsTx(ctx context.Context, q querier, playerID string, now time.Time) error {
	day := utcDayDate(now)
	for _, spec := range BuildDailyContractSpecs(playerID, day) {
		rawRes, _ := json.Marshal(spec.Resources)
		if _, err := q.Exec(ctx, `
			INSERT INTO daily_contracts (player_id, contract_day, slot, kind, title, target, progress, reward_resources, reward_coins, reward_era)
			VALUES ($1, $2, $3, $4, $5, $6, 0, $7, $8, $9)
			ON CONFLICT (player_id, contract_day, slot) DO NOTHING
		`, playerID, day, spec.Slot, spec.Kind, spec.Title, spec.Target, rawRes, spec.Coins, spec.Era); err != nil {
			return fmt.Errorf("ensure daily contract slot %d: %w", spec.Slot, err)
		}
	}
	return nil
}

func incrementDailyContractTx(ctx context.Context, q querier, playerID, kind string, delta int, now time.Time) error {
	if delta <= 0 {
		return nil
	}
	if err := ensureDailyContractsTx(ctx, q, playerID, now); err != nil {
		return err
	}
	day := utcDayDate(now)
	_, err := q.Exec(ctx, `
		UPDATE daily_contracts
		SET progress = LEAST(target, progress + $1)
		WHERE player_id = $2
		  AND contract_day = $3
		  AND kind = $4
		  AND claimed_at IS NULL
	`, delta, playerID, day, kind)
	return err
}

func ensureWeeklyProjectTx(ctx context.Context, q querier, factionID string, now time.Time) (string, error) {
	wk := isoWeekKey(now)
	tpl := WeeklyProjectTemplate(wk)
	var activePlayers int
	_ = q.QueryRow(ctx, `
		SELECT COUNT(*) FROM players
		WHERE faction_id = $1 AND last_location_at >= $2
	`, factionID, now.Add(-ActivePlayerWindow)).Scan(&activePlayers)
	tW, tS, tF, tM := ScaleWeeklyProjectTargets(tpl, activePlayers)
	if _, err := q.Exec(ctx, `
		INSERT INTO faction_weekly_projects (faction_id, week_key, title, description, target_wood, target_stone, target_food, target_walk_m)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (faction_id, week_key) DO NOTHING
	`, factionID, wk, tpl.Title, tpl.Description, tW, tS, tF, tM); err != nil {
		return "", fmt.Errorf("ensure weekly project: %w", err)
	}
	var id string
	if err := q.QueryRow(ctx, `SELECT id::text FROM faction_weekly_projects WHERE faction_id = $1 AND week_key = $2`, factionID, wk).Scan(&id); err != nil {
		return "", err
	}
	return id, nil
}

func (s *WorldService) expirePreviousWeeklyProjects(ctx context.Context, factionID, currentWeekKey string, now time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	pRows, err := tx.Query(ctx, `
		SELECT id::text, title
		FROM faction_weekly_projects
		WHERE faction_id = $1 AND week_key < $2 AND status = 'active'
		FOR UPDATE
	`, factionID, currentWeekKey)
	if err != nil {
		return err
	}
	type expProj struct{ id, title string }
	var expired []expProj
	for pRows.Next() {
		var p expProj
		if sErr := pRows.Scan(&p.id, &p.title); sErr != nil {
			pRows.Close()
			return sErr
		}
		expired = append(expired, p)
	}
	pRows.Close()
	if err := pRows.Err(); err != nil {
		return err
	}
	if len(expired) == 0 {
		return tx.Commit(ctx)
	}

	for _, p := range expired {
		cRows, cErr := tx.Query(ctx, `
			SELECT player_id::text, wood, stone, food
			FROM faction_weekly_contributions
			WHERE project_id = $1 AND reward_claimed = FALSE
			FOR UPDATE
		`, p.id)
		if cErr != nil {
			return cErr
		}
		type cRow struct {
			pid         string
			w, s, f     int
		}
		var contribs []cRow
		for cRows.Next() {
			var c cRow
			if sErr := cRows.Scan(&c.pid, &c.w, &c.s, &c.f); sErr != nil {
				cRows.Close()
				return sErr
			}
			contribs = append(contribs, c)
		}
		cRows.Close()
		if err := cRows.Err(); err != nil {
			return err
		}
		for _, c := range contribs {
			salv := WeeklyProjectSalvage(c.w, c.s, c.f)
			if salv.HasPositive() {
				var pRaw []byte
				if err := tx.QueryRow(ctx, `SELECT resources FROM players WHERE id = $1 FOR UPDATE`, c.pid).Scan(&pRaw); err == nil {
					var pr domain.Resources
					_ = json.Unmarshal(pRaw, &pr)
					updRaw, _ := json.Marshal(pr.Add(salv))
					if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1 WHERE id = $2`, updRaw, c.pid); err != nil {
						return err
					}
				}
			}
			if _, err := tx.Exec(ctx, `
				UPDATE faction_weekly_contributions SET reward_claimed = TRUE WHERE project_id = $1 AND player_id = $2
			`, p.id, c.pid); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE faction_weekly_projects SET status = 'expired' WHERE id = $1`, p.id); err != nil {
			return err
		}
		_, _ = insertRegionEvent(ctx, tx, "", "WeeklyProjectExpired", map[string]any{
			"faction_id": factionID,
			"title":      p.title,
		})
	}
	return tx.Commit(ctx)
}

func hasActiveWeeklyHarvestBuff(ctx context.Context, q querier, factionID string, now time.Time) (bool, error) {
	var active bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM faction_weekly_projects
			WHERE faction_id = $1 AND status = 'completed' AND buff_expires_at > $2
		)
	`, factionID, now).Scan(&active)
	return active, err
}

func checkAndCompleteWeeklyProjectTx(ctx context.Context, tx pgx.Tx, projectID, factionID string, now time.Time) (bool, error) {
	var status string
	var tW, tS, tF, tM, pW, pS, pF, pM int
	var title string
	if err := tx.QueryRow(ctx, `
		SELECT title, status, target_wood, target_stone, target_food, target_walk_m,
		       progress_wood, progress_stone, progress_food, progress_walk_m
		FROM faction_weekly_projects
		WHERE id = $1
		FOR UPDATE
	`, projectID).Scan(&title, &status, &tW, &tS, &tF, &tM, &pW, &pS, &pF, &pM); err != nil {
		return false, err
	}
	if status == "completed" || pW < tW || pS < tS || pF < tF || pM < tM {
		return false, nil
	}

	buffUntil := now.Add(WeeklyBuffDuration)
	if _, err := tx.Exec(ctx, `
		UPDATE faction_weekly_projects
		SET status = 'completed', completed_at = $1, buff_expires_at = $2
		WHERE id = $3
	`, now, buffUntil, projectID); err != nil {
		return false, err
	}

	rows, err := tx.Query(ctx, `
		SELECT player_id::text
		FROM faction_weekly_contributions
		WHERE project_id = $1 AND reward_claimed = FALSE
		FOR UPDATE
	`, projectID)
	if err != nil {
		return false, err
	}
	var recipients []string
	for rows.Next() {
		var pid string
		if err := rows.Scan(&pid); err != nil {
			rows.Close()
			return false, err
		}
		recipients = append(recipients, pid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}

	ref := projectID
	for _, pid := range recipients {
		if _, err := tx.Exec(ctx, `
			UPDATE players SET coins = coins + $1, era_score = era_score + $2 WHERE id = $3
		`, WeeklyProjectCoins, WeeklyProjectEra, pid); err != nil {
			return false, err
		}
		if _, err := grantEraRewards(ctx, tx, pid); err != nil {
			return false, err
		}
		if err := recordCoinLedger(ctx, tx, pid, WeeklyProjectCoins, "weekly_project", &ref); err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE faction_weekly_contributions SET reward_claimed = TRUE WHERE project_id = $1 AND player_id = $2
		`, projectID, pid); err != nil {
			return false, err
		}
	}

	_, _ = insertRegionEvent(ctx, tx, "", "WeeklyProjectCompleted", map[string]any{
		"faction_id": factionID,
		"title":      title,
		"era_gained": WeeklyProjectEra,
	})
	return true, nil
}

func recordWalkEngagementTx(ctx context.Context, tx pgx.Tx, playerID, factionID string, creditedMeters float64, now time.Time) (int, int, error) {
	if creditedMeters <= 0 {
		return 0, 0, nil
	}
	var curStreak int
	var lastDay *time.Time
	var graceWeek *string
	if err := tx.QueryRow(ctx, `
		SELECT streak_days, streak_last_active_day, streak_grace_used_week
		FROM players WHERE id = $1
	`, playerID).Scan(&curStreak, &lastDay, &graceWeek); err != nil {
		return 0, 0, err
	}
	nextStreak, nextDay, nextGrace, bonusPct := ComputeNextWalkStreak(curStreak, lastDay, graceWeek, now)
	if _, err := tx.Exec(ctx, `
		UPDATE players
		SET streak_days = $1, streak_last_active_day = $2, streak_grace_used_week = $3
		WHERE id = $4
	`, nextStreak, nextDay, nextGrace, playerID); err != nil {
		return 0, 0, err
	}

	metersInt := int(math.Round(creditedMeters))
	if metersInt > 0 {
		if err := incrementDailyContractTx(ctx, tx, playerID, "walk_meters", metersInt, now); err != nil {
			return 0, 0, err
		}
		projID, err := ensureWeeklyProjectTx(ctx, tx, factionID, now)
		if err != nil {
			return 0, 0, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE faction_weekly_projects
			SET progress_walk_m = LEAST(target_walk_m, progress_walk_m + $1)
			WHERE id = $2 AND status = 'active'
		`, metersInt, projID); err != nil {
			return 0, 0, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO faction_weekly_contributions (project_id, player_id, walk_m)
			VALUES ($1, $2, $3)
			ON CONFLICT (project_id, player_id) DO UPDATE SET walk_m = faction_weekly_contributions.walk_m + $3
		`, projID, playerID, metersInt); err != nil {
			return 0, 0, err
		}
		if _, err := checkAndCompleteWeeklyProjectTx(ctx, tx, projID, factionID, now); err != nil {
			return 0, 0, err
		}
	}
	return nextStreak, bonusPct, nil
}

// FormatChronicleEntry produces a concise player-facing line for the Town Chronicle feed.
func FormatChronicleEntry(eventType string, payload map[string]any) string {
	str := func(k string) string {
		v, _ := payload[k].(string)
		return v
	}
	num := func(k string) int {
		switch v := payload[k].(type) {
		case float64:
			return int(v)
		case int:
			return v
		default:
			return 0
		}
	}
	who := str("username")
	if who == "" {
		who = "A settler"
	}
	switch eventType {
	case "FindingClaimed":
		if title := str("title"); title != "" {
			return fmt.Sprintf("%s discovered %s", who, title)
		}
		return fmt.Sprintf("%s claimed a %s", who, strings.ReplaceAll(str("kind"), "_", " "))
	case "WanderingClaimed":
		return fmt.Sprintf("%s met %s", who, str("title"))
	case "WeeklyProjectCompleted":
		return fmt.Sprintf("Faction completed %s! (+25%s harvests for 7d)", str("title"), "%")
	case "WeeklyProjectExpired":
		return fmt.Sprintf("Faction's %s ended unfinished — 66%% of donated supplies salvaged.", str("title"))
	case "TavernVisited":
		return fmt.Sprintf("%s stopped by %s's %s!", who, str("steward_username"), str("title"))
	case "TrailCompleted":
		return fmt.Sprintf("%s completed a 3-Beacon Expedition Trail!", who)
	case "PolderStormStarted":
		return fmt.Sprintf("%s — first rescuer earns hero rewards!", str("title"))
	case "PolderStormResolved":
		if msg := str("resolution_message"); msg != "" {
			return fmt.Sprintf("%s fixed %s — %s", who, str("title"), msg)
		}
		return fmt.Sprintf("%s cleared %s!", who, str("title"))
	case "TechResearched":
		return fmt.Sprintf("%s researched %s (Era %d)", who, str("title"), num("era"))
	case "StructureCompleted":
		return fmt.Sprintf("%s completed a %s", who, str("kind"))
	case "StructureUpgradeStarted":
		return fmt.Sprintf("%s started upgrading a %s", who, str("kind"))
	case "StructureUpgraded":
		return fmt.Sprintf("%s upgraded %s to Lv.%d %s", who, str("kind"), num("new_level"), str("title"))
	case "StructureCollected":
		return fmt.Sprintf("%s collected output from a %s", who, str("kind"))
	case "AutopilotHarvest":
		return fmt.Sprintf("%s's Autopilot harvested %d node(s)", who, num("count"))
	case "HarvestFestivalStarted":
		return fmt.Sprintf("%s launched a 24h Harvest Festival! (+25%% Era & Coins)", who)
	case "RelicSynthesized":
		return fmt.Sprintf("%s synthesized %s from the archives!", who, str("title"))
	case "WonderCompleted":
		return fmt.Sprintf("Faction completed the Wonder: %s!", str("title"))
	case "StructureStarted":
		return fmt.Sprintf("%s started a %s blueprint", who, str("kind"))
	case "FrontierExpanded":
		return fmt.Sprintf("New frontier lands charted to the %s (+%d hexes)", str("direction"), num("new_hex_count"))
	case "HomeUpgraded":
		return fmt.Sprintf("%s upgraded Home to Lv.%d %s", who, num("new_level"), str("title"))
	case "RelicSlotted":
		return fmt.Sprintf("%s mounted %s (%s)", who, str("relic_title"), str("buff_name"))
	case "GranaryDeposited":
		return fmt.Sprintf("%s fed %d Food to the Granary", who, num("food_deposited"))
	case "FarmHarvested":
		return fmt.Sprintf("%s harvested %d Food from a Polder Farm", who, num("food_harvested"))
	case "FamineStarted":
		return "Faction Granary ran empty — Famine grace started"
	case "StructureDecayed":
		return fmt.Sprintf("A %s decayed during Famine", str("kind"))
	case "StructureRegressed":
		return fmt.Sprintf("A %s regressed after contributor inactivity", str("kind"))
	case "MilestoneReached":
		return fmt.Sprintf("%s reached a walking milestone (%dm)", who, num("walked_meters"))
	default:
		return strings.ReplaceAll(eventType, "_", " ")
	}
}

// GetSocialHub loads streak, daily contracts, weekly faction project, strict-fog-safe Chronicle, and leaderboards.
func (s *WorldService) GetSocialHub(ctx context.Context, playerID string) (domain.SocialHubResponse, error) {
	now := time.Now().UTC()
	var factionID string
	var streakDays int
	var lastActiveDay *time.Time
	var graceWeek *string
	if err := s.pool.QueryRow(ctx, `
		SELECT faction_id::text, streak_days, streak_last_active_day, streak_grace_used_week
		FROM players WHERE id = $1
	`, playerID).Scan(&factionID, &streakDays, &lastActiveDay, &graceWeek); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.SocialHubResponse{}, newAppError(http.StatusNotFound, "player_not_found", "player does not exist")
		}
		return domain.SocialHubResponse{}, err
	}

	if err := ensureDailyContractsTx(ctx, s.pool, playerID, now); err != nil {
		return domain.SocialHubResponse{}, err
	}
	_ = s.expirePreviousWeeklyProjects(ctx, factionID, isoWeekKey(now), now)
	projID, err := ensureWeeklyProjectTx(ctx, s.pool, factionID, now)
	if err != nil {
		return domain.SocialHubResponse{}, err
	}

	today := utcDayDate(now)
	week := isoWeekKey(today)
	activeToday := lastActiveDay != nil && utcDayDate(*lastActiveDay).Equal(today)
	var lastDayStr *string
	if lastActiveDay != nil {
		s := utcDayDate(*lastActiveDay).Format("2006-01-02")
		lastDayStr = &s
	}
	streak := domain.WalkStreakDTO{
		Days:          streakDays,
		BonusPct:      StreakBonusPercent(streakDays),
		ActiveToday:   activeToday,
		GraceUsedWeek: graceWeek != nil && *graceWeek == week,
		LastActiveDay: lastDayStr,
	}

	// Daily contracts
	cRows, err := s.pool.Query(ctx, `
		SELECT id::text, slot, kind, title, target, progress, reward_resources, reward_coins, reward_era, claimed_at
		FROM daily_contracts
		WHERE player_id = $1 AND contract_day = $2
		ORDER BY slot ASC
	`, playerID, today)
	if err != nil {
		return domain.SocialHubResponse{}, err
	}
	contracts := make([]domain.DailyContractDTO, 0, 3)
	for cRows.Next() {
		var c domain.DailyContractDTO
		var rawRes []byte
		if err := cRows.Scan(&c.ID, &c.Slot, &c.Kind, &c.Title, &c.Target, &c.Progress, &rawRes, &c.RewardCoins, &c.RewardEra, &c.ClaimedAt); err != nil {
			cRows.Close()
			return domain.SocialHubResponse{}, err
		}
		_ = json.Unmarshal(rawRes, &c.RewardResources)
		c.Completed = c.Progress >= c.Target
		c.Claimed = c.ClaimedAt != nil
		contracts = append(contracts, c)
	}
	cRows.Close()
	if err := cRows.Err(); err != nil {
		return domain.SocialHubResponse{}, err
	}

	// Weekly project + last 4 past weekly projects
	wp, err := loadWeeklyProjectDTO(ctx, s.pool, projID, playerID, now)
	if err != nil {
		return domain.SocialHubResponse{}, err
	}
	pastProjects, _ := loadPastWeeklyProjects(ctx, s.pool, factionID, playerID, isoWeekKey(now), 4)

	// Strict-fog-safe Chronicle (recent events on active cells or faction-wide milestones / own events)
	visibleCells, _ := loadStructureActionVisibility(ctx, s.pool, playerID)
	evRows, err := s.pool.Query(ctx, `
		SELECT seq, event_type, payload, created_at
		FROM region_events
		ORDER BY seq DESC
		LIMIT 60
	`)
	if err != nil {
		return domain.SocialHubResponse{}, err
	}
	chronicle := make([]domain.ChronicleEntryDTO, 0, 20)
	for evRows.Next() {
		var seq int64
		var evType string
		var rawPayload []byte
		var createdAt time.Time
		if err := evRows.Scan(&seq, &evType, &rawPayload, &createdAt); err != nil {
			evRows.Close()
			return domain.SocialHubResponse{}, err
		}
		var payload map[string]any
		if err := json.Unmarshal(rawPayload, &payload); err != nil {
			continue
		}
		cell, _ := payload["h3_index"].(string)
		actorID, _ := payload["player_id"].(string)
		facID, _ := payload["faction_id"].(string)
		allowed := false
		if cell != "" {
			_, allowed = visibleCells[cell]
		} else if (evType == "WeeklyProjectCompleted" || evType == "WeeklyProjectExpired") && facID == factionID {
			allowed = true
		} else if evType == "FamineStarted" || evType == "FrontierExpanded" {
			allowed = true
		} else if actorID == playerID {
			allowed = true
		}
		if !allowed {
			continue
		}
		chronicle = append(chronicle, domain.ChronicleEntryDTO{
			Seq:       seq,
			EventType: evType,
			Summary:   FormatChronicleEntry(evType, payload),
			CreatedAt: createdAt,
		})
		if len(chronicle) >= 20 {
			break
		}
	}
	evRows.Close()

	// Friendly faction leaderboards
	lbs, err := loadFactionLeaderboards(ctx, s.pool, factionID, playerID)
	if err != nil {
		return domain.SocialHubResponse{}, err
	}

	pStats, fStats := loadPlayerAndFactionStats(ctx, s.pool, playerID, factionID)

	return domain.SocialHubResponse{
		Streak:             streak,
		Contracts:          contracts,
		WeeklyProject:      wp,
		PastWeeklyProjects: pastProjects,
		Chronicle:          chronicle,
		Leaderboards:       lbs,
		PlayerStats:        pStats,
		FactionStats:       fStats,
	}, nil
}

func loadPlayerAndFactionStats(ctx context.Context, q querier, playerID, factionID string) (*domain.PlayerStatsDTO, *domain.FactionStatsDTO) {
	ps := &domain.PlayerStatsDTO{
		RelicsTotal: len(RelicCatalog),
		TechsTotal:  countNonRepeatableTechs(),
	}
	var kin string
	if err := q.QueryRow(ctx, `
		SELECT username, COALESCE(kin, ''), era_score, walked_meters, streak_days
		FROM players WHERE id = $1
	`, playerID).Scan(&ps.Username, &kin, &ps.EraScore, &ps.WalkedMeters, &ps.StreakDays); err != nil {
		return nil, nil
	}
	ep := BuildEraProgress(ps.EraScore)
	ps.Era = ep.Era
	ps.EraName = ep.Name
	if spec, ok := GetKinSpec(kin); ok {
		ps.KinName = spec.Name
		ps.AvatarSpriteKey = AvatarSpriteKey(kin, ep.Era)
	}
	_ = q.QueryRow(ctx, `SELECT COUNT(*) FROM hex_discoveries WHERE player_id = $1`, playerID).Scan(&ps.HexesDiscovered)
	_ = q.QueryRow(ctx, `SELECT COUNT(*) FROM hexes WHERE first_discovered_by = $1`, playerID).Scan(&ps.FirstDiscoveries)
	_ = q.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE f.kind = 'rare_relic')
		FROM finding_claims fc
		JOIN findings f ON f.id = fc.finding_id
		WHERE fc.player_id = $1 AND f.kind IN ('ancient_ruin', 'rare_relic')
	`, playerID).Scan(&ps.RelicsCollected, &ps.RareRelicsCollected)
	_ = q.QueryRow(ctx, `SELECT COUNT(*) FROM player_techs WHERE player_id = $1`, playerID).Scan(&ps.TechsUnlocked)
	_ = q.QueryRow(ctx, `SELECT COUNT(*) FROM structures WHERE builder_id = $1`, playerID).Scan(&ps.StructuresBuilt)
	_ = q.QueryRow(ctx, `
		WITH ranked AS (
			SELECT s.id AS sid, ss.player_id,
			       ROW_NUMBER() OVER (PARTITION BY s.id ORDER BY (ss.wood + ss.stone + ss.food + ss.granary_food_fed * 1.5) DESC, ss.updated_at ASC, ss.player_id ASC) AS rn
			FROM structures s
			JOIN structure_shares ss ON ss.structure_id = s.id
			WHERE s.faction_id = $1 AND s.status IN ('active', 'upgrading') AND (ss.wood + ss.stone + ss.food + ss.granary_food_fed) > 0
		)
		SELECT COUNT(*) FROM ranked WHERE player_id = $2 AND rn = 1
	`, factionID, playerID).Scan(&ps.StructuresStewarded)
	_ = q.QueryRow(ctx, `SELECT COUNT(*) FROM polder_storms WHERE resolved_by = $1`, playerID).Scan(&ps.CalamitiesFixed)
	_ = q.QueryRow(ctx, `SELECT COUNT(*) FROM expedition_trails WHERE player_id = $1 AND status = 'completed'`, playerID).Scan(&ps.TrailsCompleted)
	_ = q.QueryRow(ctx, `SELECT COUNT(*) FROM player_daily_contracts WHERE player_id = $1 AND claimed_at IS NOT NULL`, playerID).Scan(&ps.ContractsCompleted)

	fs := &domain.FactionStatsDTO{}
	_ = q.QueryRow(ctx, `SELECT name, granary_food FROM factions WHERE id = $1`, factionID).Scan(&fs.FactionName, &fs.GranaryFood)
	_ = q.QueryRow(ctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE last_location_at >= now() - interval '72 hours'),
		       COALESCE(SUM(walked_meters), 0),
		       COALESCE(SUM(era_score), 0)
		FROM players WHERE faction_id = $1
	`, factionID).Scan(&fs.MemberCount, &fs.ActivePlayers72h, &fs.TotalWalkedMeters, &fs.TotalEraScore)
	_ = q.QueryRow(ctx, `SELECT COUNT(*) FROM structures WHERE faction_id = $1`, factionID).Scan(&fs.TotalStructures)
	_ = q.QueryRow(ctx, `
		SELECT COUNT(*) FROM finding_claims fc
		JOIN findings f ON f.id = fc.finding_id
		JOIN players p ON p.id = fc.player_id
		WHERE p.faction_id = $1 AND f.kind IN ('ancient_ruin', 'rare_relic')
	`, factionID).Scan(&fs.TotalRelics)
	_ = q.QueryRow(ctx, `SELECT COUNT(*) FROM faction_wonders WHERE faction_id = $1 AND completed_at IS NOT NULL`, factionID).Scan(&fs.WondersCompleted)
	_ = q.QueryRow(ctx, `SELECT COUNT(*) FROM polder_storms WHERE faction_id = $1 AND status = 'resolved'`, factionID).Scan(&fs.CalamitiesFixed)
	if econ, eErr := LoadFactionEconomy(ctx, q, factionID, nil); eErr == nil {
		fs.Population = econ.Population
		fs.HousingPopulation = econ.HousingPopulation
		fs.TerritoryPopulation = econ.TerritoryPopulation
		fs.UniqueVisionHexes = econ.UniqueVisionHexes
		fs.GranaryCap = econ.GranaryCap
	}
	return ps, fs
}

func loadWeeklyProjectDTO(ctx context.Context, q querier, projectID, playerID string, now time.Time) (domain.WeeklyProjectDTO, error) {
	var wp domain.WeeklyProjectDTO
	var factionID string
	err := q.QueryRow(ctx, `
		SELECT p.id::text, p.faction_id::text, p.week_key, p.title, p.description,
		       p.target_wood, p.target_stone, p.target_food, p.target_walk_m,
		       p.progress_wood, p.progress_stone, p.progress_food, p.progress_walk_m,
		       p.status, p.completed_at, p.buff_expires_at,
		       COALESCE(c.wood, 0), COALESCE(c.stone, 0), COALESCE(c.food, 0), COALESCE(c.walk_m, 0)
		FROM faction_weekly_projects p
		LEFT JOIN faction_weekly_contributions c ON c.project_id = p.id AND c.player_id = $2
		WHERE p.id = $1
	`, projectID, playerID).Scan(
		&wp.ID, &factionID, &wp.WeekKey, &wp.Title, &wp.Description,
		&wp.TargetWood, &wp.TargetStone, &wp.TargetFood, &wp.TargetWalkM,
		&wp.ProgressWood, &wp.ProgressStone, &wp.ProgressFood, &wp.ProgressWalkM,
		&wp.Status, &wp.CompletedAt, &wp.BuffExpiresAt,
		&wp.MyWood, &wp.MyStone, &wp.MyFood, &wp.MyWalkM,
	)
	if err != nil {
		return wp, err
	}
	wp.HarvestBuffActive, _ = hasActiveWeeklyHarvestBuff(ctx, q, factionID, now)
	if wp.Status == "active" {
		resetsAt := NextISOWeekStart(now)
		wp.ResetsAt = &resetsAt
	}
	return wp, nil
}

func loadPastWeeklyProjects(ctx context.Context, q querier, factionID, playerID, currentWeekKey string, limit int) ([]domain.WeeklyProjectDTO, error) {
	rows, err := q.Query(ctx, `
		SELECT p.id::text, p.week_key, p.title, p.description,
		       p.target_wood, p.target_stone, p.target_food, p.target_walk_m,
		       p.progress_wood, p.progress_stone, p.progress_food, p.progress_walk_m,
		       p.status, p.completed_at, p.buff_expires_at,
		       COALESCE(c.wood, 0), COALESCE(c.stone, 0), COALESCE(c.food, 0), COALESCE(c.walk_m, 0)
		FROM faction_weekly_projects p
		LEFT JOIN faction_weekly_contributions c ON c.project_id = p.id AND c.player_id = $2
		WHERE p.faction_id = $1 AND p.week_key < $3
		ORDER BY p.week_key DESC
		LIMIT $4
	`, factionID, playerID, currentWeekKey, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.WeeklyProjectDTO, 0)
	for rows.Next() {
		var wp domain.WeeklyProjectDTO
		if err := rows.Scan(
			&wp.ID, &wp.WeekKey, &wp.Title, &wp.Description,
			&wp.TargetWood, &wp.TargetStone, &wp.TargetFood, &wp.TargetWalkM,
			&wp.ProgressWood, &wp.ProgressStone, &wp.ProgressFood, &wp.ProgressWalkM,
			&wp.Status, &wp.CompletedAt, &wp.BuffExpiresAt,
			&wp.MyWood, &wp.MyStone, &wp.MyFood, &wp.MyWalkM,
		); err != nil {
			return nil, err
		}
		out = append(out, wp)
	}
	return out, rows.Err()
}

func loadFactionLeaderboards(ctx context.Context, q querier, factionID, myID string) (domain.FactionLeaderboardsDTO, error) {
	run := func(sql string) ([]domain.LeaderboardEntryDTO, error) {
		rows, err := q.Query(ctx, sql, factionID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := make([]domain.LeaderboardEntryDTO, 0)
		rank := 1
		for rows.Next() {
			var e domain.LeaderboardEntryDTO
			if err := rows.Scan(&e.PlayerID, &e.Username, &e.Value); err != nil {
				return nil, err
			}
			e.Rank = rank
			e.IsMe = e.PlayerID == myID
			rank++
			out = append(out, e)
		}
		return out, rows.Err()
	}

	eraLB, err := run(`
		SELECT id::text, username, era_score::double precision
		FROM players WHERE faction_id = $1
		ORDER BY era_score DESC, username ASC LIMIT 10
	`)
	if err != nil {
		return domain.FactionLeaderboardsDTO{}, err
	}
	walkLB, err := run(`
		SELECT id::text, username, ROUND((walked_meters / 1000.0)::numeric, 2)::double precision
		FROM players WHERE faction_id = $1
		ORDER BY walked_meters DESC, username ASC LIMIT 10
	`)
	if err != nil {
		return domain.FactionLeaderboardsDTO{}, err
	}
	relicLB, err := run(`
		SELECT p.id::text, p.username, COUNT(fc.id)::double precision
		FROM players p
		LEFT JOIN finding_claims fc ON fc.player_id = p.id
		LEFT JOIN findings f ON f.id = fc.finding_id AND f.kind IN ('ancient_ruin', 'rare_relic')
		WHERE p.faction_id = $1
		GROUP BY p.id, p.username
		ORDER BY COUNT(f.id) DESC, p.username ASC LIMIT 10
	`)
	if err != nil {
		return domain.FactionLeaderboardsDTO{}, err
	}
	stewardLB, err := run(`
		WITH ranked AS (
			SELECT s.id AS sid, ss.player_id,
			       ROW_NUMBER() OVER (PARTITION BY s.id ORDER BY (ss.wood + ss.stone + ss.food + ss.granary_food_fed * 1.5) DESC, ss.updated_at ASC, ss.player_id ASC) AS rn
			FROM structures s
			JOIN structure_shares ss ON ss.structure_id = s.id
			WHERE s.faction_id = $1 AND s.status = 'active' AND (ss.wood + ss.stone + ss.food + ss.granary_food_fed) > 0
		)
		SELECT p.id::text, p.username, COUNT(r.sid)::double precision
		FROM players p
		LEFT JOIN ranked r ON r.player_id = p.id AND r.rn = 1
		WHERE p.faction_id = $1
		GROUP BY p.id, p.username
		ORDER BY COUNT(r.sid) DESC, p.username ASC LIMIT 10
	`)
	if err != nil {
		return domain.FactionLeaderboardsDTO{}, err
	}
	return domain.FactionLeaderboardsDTO{
		EraScore:          eraLB,
		WalkedKM:          walkLB,
		RelicCount:        relicLB,
		StewardStructures: stewardLB,
	}, nil
}

// ClaimWanderingSpawn claims a timed wandering spawn within k <= 1 on an active-visible cell.
func (s *WorldService) ClaimWanderingSpawn(ctx context.Context, playerID, spawnID string) (ClaimWanderingResponse, error) {
	if _, err := uuid.Parse(spawnID); err != nil {
		return ClaimWanderingResponse{}, newAppError(http.StatusBadRequest, "invalid_spawn_id", "spawn id must be a UUID")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ClaimWanderingResponse{}, err
	}
	defer tx.Rollback(ctx)

	var username string
	var playerH3 *string
	var resRaw []byte
	if err := tx.QueryRow(ctx, `
		SELECT username, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END, resources
		FROM players WHERE id = $1 FOR UPDATE
	`, playerID).Scan(&username, &playerH3, &resRaw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ClaimWanderingResponse{}, newAppError(http.StatusNotFound, "player_not_found", "player does not exist")
		}
		return ClaimWanderingResponse{}, err
	}
	if playerH3 == nil || *playerH3 == "" {
		return ClaimWanderingResponse{}, newAppError(http.StatusBadRequest, "location_required", "send a verified location first")
	}

	var spawnH3, kind, title string
	var rewardRaw []byte
	var rewardCoins, rewardEra int
	var expiresAt time.Time
	if err := tx.QueryRow(ctx, `
		SELECT h3_index, kind, title, reward_resources, reward_coins, reward_era, expires_at
		FROM wandering_spawns WHERE id = $1 FOR UPDATE
	`, spawnID).Scan(&spawnH3, &kind, &title, &rewardRaw, &rewardCoins, &rewardEra, &expiresAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ClaimWanderingResponse{}, newAppError(http.StatusNotFound, "spawn_not_found", "wandering event not found")
		}
		return ClaimWanderingResponse{}, err
	}
	now := time.Now().UTC()
	if !expiresAt.After(now) {
		return ClaimWanderingResponse{}, newAppError(http.StatusGone, "spawn_expired", "wandering event has moved on")
	}
	visible, err := loadStructureActionVisibility(ctx, tx, playerID)
	if err != nil {
		return ClaimWanderingResponse{}, err
	}
	if _, ok := visible[spawnH3]; !ok {
		return ClaimWanderingResponse{}, newAppError(http.StatusNotFound, "spawn_not_found", "wandering event not found")
	}
	dist, err := geo.GridDistance(*playerH3, spawnH3)
	if err != nil || dist > s.cfg.InteractionRadius {
		return ClaimWanderingResponse{}, newAppError(http.StatusForbidden, "too_far", "move closer (k <= 1) to interact")
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO wandering_spawn_claims (spawn_id, player_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING
	`, spawnID, playerID)
	if err != nil {
		return ClaimWanderingResponse{}, err
	}
	if tag.RowsAffected() == 0 {
		return ClaimWanderingResponse{}, newAppError(http.StatusConflict, "already_claimed", "you already claimed this event")
	}

	var curRes, gainRes domain.Resources
	_ = json.Unmarshal(resRaw, &curRes)
	_ = json.Unmarshal(rewardRaw, &gainRes)
	if buffs, _, bErr := loadPlayerActiveBuffs(ctx, tx, playerID, nil, now); bErr == nil {
		if buffs.WanderingBonusPct > 0 {
			gainRes = ApplyPercentBonus(gainRes, buffs.WanderingBonusPct)
			rewardCoins = applyPctBonus(rewardCoins, buffs.WanderingBonusPct)
		}
		if buffs.TrailWanderingEraPct > 0 {
			rewardCoins = applyPctBonus(rewardCoins, buffs.TrailWanderingEraPct)
			rewardEra = applyPctBonus(rewardEra, buffs.TrailWanderingEraPct)
		}
	}
	if playerKin, kErr := loadPlayerKin(ctx, tx, playerID); kErr == nil {
		rewardCoins = ApplyKinTrailOrWanderingCoins(rewardCoins, playerKin)
		if playerKin == "orc" {
			rewardEra, _ = ApplyKinVanguardRewards(rewardEra, 0, playerKin)
		}
	}
	newResRaw, _ := json.Marshal(curRes.Add(gainRes))
	if _, err := tx.Exec(ctx, `
		UPDATE players SET resources = $1, coins = coins + $2, era_score = era_score + $3 WHERE id = $4
	`, newResRaw, rewardCoins, rewardEra, playerID); err != nil {
		return ClaimWanderingResponse{}, err
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return ClaimWanderingResponse{}, err
	}
	if rewardCoins > 0 {
		ref := spawnID
		if err := recordCoinLedger(ctx, tx, playerID, rewardCoins, "wandering_spawn", &ref); err != nil {
			return ClaimWanderingResponse{}, err
		}
	}
	if err := incrementDailyContractTx(ctx, tx, playerID, "claim_wandering", 1, now); err != nil {
		return ClaimWanderingResponse{}, err
	}
	parentH3, _ := geo.ParentCell(spawnH3)
	ev, err := insertRegionEvent(ctx, tx, parentH3, "WanderingClaimed", map[string]any{
		"h3_index":  spawnH3,
		"kind":      kind,
		"title":     title,
		"player_id": playerID,
		"username":  username,
	})
	if err != nil {
		return ClaimWanderingResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ClaimWanderingResponse{}, err
	}
	if s.bus != nil {
		s.bus.Publish(ctx, ev)
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return ClaimWanderingResponse{}, err
	}
	return ClaimWanderingResponse{
		SpawnID:         spawnID,
		Kind:            kind,
		Title:           title,
		ResourcesGained: gainRes,
		CoinsGained:     rewardCoins,
		EraScoreGained:  rewardEra,
		Player:          profile,
	}, nil
}

// ClaimDailyContract claims rewards for a completed daily contract owned by the caller.
func (s *WorldService) ClaimDailyContract(ctx context.Context, playerID, contractID string) (ClaimContractResponse, error) {
	if _, err := uuid.Parse(contractID); err != nil {
		return ClaimContractResponse{}, newAppError(http.StatusBadRequest, "invalid_contract_id", "contract id must be a UUID")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ClaimContractResponse{}, err
	}
	defer tx.Rollback(ctx)

	var resRaw []byte
	if err := tx.QueryRow(ctx, `SELECT resources FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&resRaw); err != nil {
		return ClaimContractResponse{}, err
	}

	var ownerID, title string
	var target, progress, rewardCoins, rewardEra int
	var rewardRaw []byte
	var claimedAt *time.Time
	if err := tx.QueryRow(ctx, `
		SELECT player_id::text, title, target, progress, reward_resources, reward_coins, reward_era, claimed_at
		FROM daily_contracts WHERE id = $1 FOR UPDATE
	`, contractID).Scan(&ownerID, &title, &target, &progress, &rewardRaw, &rewardCoins, &rewardEra, &claimedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ClaimContractResponse{}, newAppError(http.StatusNotFound, "contract_not_found", "contract not found")
		}
		return ClaimContractResponse{}, err
	}
	if ownerID != playerID {
		return ClaimContractResponse{}, newAppError(http.StatusForbidden, "wrong_owner", "contract belongs to another player")
	}
	if claimedAt != nil {
		return ClaimContractResponse{}, newAppError(http.StatusConflict, "already_claimed", "contract already claimed")
	}
	if progress < target {
		return ClaimContractResponse{}, newAppError(http.StatusConflict, "contract_incomplete", "contract goal is not completed yet")
	}

	var curRes, gainRes domain.Resources
	_ = json.Unmarshal(resRaw, &curRes)
	_ = json.Unmarshal(rewardRaw, &gainRes)
	if buffs, _, bErr := loadPlayerActiveBuffs(ctx, tx, playerID, nil, time.Now().UTC()); bErr == nil && buffs.ContractCoinsBonus > 0 {
		rewardCoins += buffs.ContractCoinsBonus
	}
	if playerKin, kErr := loadPlayerKin(ctx, tx, playerID); kErr == nil && playerKin == "orc" {
		rewardEra, _ = ApplyKinVanguardRewards(rewardEra, 0, playerKin)
	}
	newResRaw, _ := json.Marshal(curRes.Add(gainRes))
	if _, err := tx.Exec(ctx, `UPDATE daily_contracts SET claimed_at = now() WHERE id = $1`, contractID); err != nil {
		return ClaimContractResponse{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE players SET resources = $1, coins = coins + $2, era_score = era_score + $3 WHERE id = $4
	`, newResRaw, rewardCoins, rewardEra, playerID); err != nil {
		return ClaimContractResponse{}, err
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return ClaimContractResponse{}, err
	}
	if rewardCoins > 0 {
		ref := contractID
		if err := recordCoinLedger(ctx, tx, playerID, rewardCoins, "daily_contract", &ref); err != nil {
			return ClaimContractResponse{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return ClaimContractResponse{}, err
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return ClaimContractResponse{}, err
	}
	return ClaimContractResponse{
		ContractID:      contractID,
		Title:           title,
		ResourcesGained: gainRes,
		CoinsGained:     rewardCoins,
		EraScoreGained:  rewardEra,
		Player:          profile,
	}, nil
}

// ContributeWeeklyProject deducts resources toward the faction's active weekly project and triggers completion rewards.
func (s *WorldService) ContributeWeeklyProject(ctx context.Context, playerID string, req ContributeProjectRequest) (ContributeProjectResponse, error) {
	if req.Wood < 0 || req.Stone < 0 || req.Food < 0 || (req.Wood == 0 && req.Stone == 0 && req.Food == 0) {
		return ContributeProjectResponse{}, newAppError(http.StatusBadRequest, "invalid_contribution", "provide positive wood, stone, or food")
	}
	now := time.Now().UTC()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ContributeProjectResponse{}, err
	}
	defer tx.Rollback(ctx)

	var factionID string
	var homeID *string
	var resRaw []byte
	if err := tx.QueryRow(ctx, `
		SELECT faction_id::text, home_structure_id::text, resources
		FROM players WHERE id = $1 FOR UPDATE
	`, playerID).Scan(&factionID, &homeID, &resRaw); err != nil {
		return ContributeProjectResponse{}, err
	}
	if homeID == nil || *homeID == "" {
		return ContributeProjectResponse{}, newAppError(http.StatusForbidden, "home_required", "build your Home Hut before contributing to weekly projects")
	}
	var curRes domain.Resources
	_ = json.Unmarshal(resRaw, &curRes)

	projID, err := ensureWeeklyProjectTx(ctx, tx, factionID, now)
	if err != nil {
		return ContributeProjectResponse{}, err
	}
	var status string
	var tW, tS, tF, pW, pS, pF int
	if err := tx.QueryRow(ctx, `
		SELECT status, target_wood, target_stone, target_food, progress_wood, progress_stone, progress_food
		FROM faction_weekly_projects WHERE id = $1 FOR UPDATE
	`, projID).Scan(&status, &tW, &tS, &tF, &pW, &pS, &pF); err != nil {
		return ContributeProjectResponse{}, err
	}
	if status == "completed" {
		return ContributeProjectResponse{}, newAppError(http.StatusConflict, "project_completed", "this week's project is already completed")
	}

	clamp := func(offer, avail, rem int) int {
		if offer <= 0 || avail <= 0 || rem <= 0 {
			return 0
		}
		v := offer
		if v > avail {
			v = avail
		}
		if v > rem {
			v = rem
		}
		return v
	}
	applied := domain.Resources{
		Wood:  clamp(req.Wood, curRes.Wood, tW-pW),
		Stone: clamp(req.Stone, curRes.Stone, tS-pS),
		Food:  clamp(req.Food, curRes.Food, tF-pF),
	}
	if !applied.HasPositive() {
		return ContributeProjectResponse{}, newAppError(http.StatusBadRequest, "nothing_needed", "offered resources are not needed or unavailable")
	}

	newResRaw, _ := json.Marshal(curRes.Sub(applied))
	if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1 WHERE id = $2`, newResRaw, playerID); err != nil {
		return ContributeProjectResponse{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE faction_weekly_projects
		SET progress_wood = progress_wood + $1,
		    progress_stone = progress_stone + $2,
		    progress_food = progress_food + $3
		WHERE id = $4
	`, applied.Wood, applied.Stone, applied.Food, projID); err != nil {
		return ContributeProjectResponse{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO faction_weekly_contributions (project_id, player_id, wood, stone, food)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (project_id, player_id) DO UPDATE
		SET wood = faction_weekly_contributions.wood + $3,
		    stone = faction_weekly_contributions.stone + $4,
		    food = faction_weekly_contributions.food + $5
	`, projID, playerID, applied.Wood, applied.Stone, applied.Food); err != nil {
		return ContributeProjectResponse{}, err
	}
	if err := incrementDailyContractTx(ctx, tx, playerID, "contribute_structure", 1, now); err != nil {
		return ContributeProjectResponse{}, err
	}
	completed, err := checkAndCompleteWeeklyProjectTx(ctx, tx, projID, factionID, now)
	if err != nil {
		return ContributeProjectResponse{}, err
	}
	wp, err := loadWeeklyProjectDTO(ctx, tx, projID, playerID, now)
	if err != nil {
		return ContributeProjectResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ContributeProjectResponse{}, err
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return ContributeProjectResponse{}, err
	}
	if completed && s.bus != nil {
		s.bus.Publish(ctx, eventbus.Event{Type: "WeeklyProjectCompleted", Payload: map[string]any{"title": wp.Title}})
	}
	return ContributeProjectResponse{
		Applied:       applied,
		Completed:     completed,
		WeeklyProject: wp,
		Player:        profile,
	}, nil
}
