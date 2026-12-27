package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"civ-server/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	PioneerEraThreshold    = 100
	FounderEraThreshold    = 300
	GovernorEraThreshold   = 1000
	SovereignEraThreshold  = 2500
	LuminaryEraThreshold   = 5000
	EternalEraThreshold    = 10000
	StarlightEraThreshold  = 20000
	MythicEraThreshold     = 40000
	CelestialEraThreshold  = 75000
	AscensionBaseThreshold = 100000
	AscensionStep          = 25000
	MaxAscensionCheckTiers = 40
)

type eraRewardSpec struct {
	era       int
	threshold int
	name      string
	reward    domain.Resources
	coins     int
}

var eraRewardSpecs = []eraRewardSpec{
	{era: 2, threshold: PioneerEraThreshold, name: "Pioneer", reward: domain.Resources{Science: 10, Wood: 10, Stone: 10}},
	{era: 3, threshold: FounderEraThreshold, name: "Founder", reward: domain.Resources{Science: 25, Food: 20, Wood: 20, Stone: 20}},
	{era: 4, threshold: GovernorEraThreshold, name: "Governor", reward: domain.Resources{Science: 50}, coins: 30},
	{era: 5, threshold: SovereignEraThreshold, name: "Sovereign", reward: domain.Resources{Science: 100}, coins: 50},
	{era: 6, threshold: LuminaryEraThreshold, name: "Luminary", reward: domain.Resources{Science: 150}, coins: 80},
	{era: 7, threshold: EternalEraThreshold, name: "Eternal", reward: domain.Resources{Science: 250}, coins: 120},
	{era: 8, threshold: StarlightEraThreshold, name: "Starlight", reward: domain.Resources{Science: 350}, coins: 180},
	{era: 9, threshold: MythicEraThreshold, name: "Mythic", reward: domain.Resources{Science: 500}, coins: 250},
	{era: 10, threshold: CelestialEraThreshold, name: "Celestial", reward: domain.Resources{Science: 750}, coins: 400},
}

func romanNumeral(n int) string {
	vals := []int{10, 9, 5, 4, 1}
	syms := []string{"X", "IX", "V", "IV", "I"}
	if n <= 0 {
		return "I"
	}
	if n > 39 {
		return fmt.Sprintf("%d", n)
	}
	out := ""
	for i, v := range vals {
		for n >= v {
			out += syms[i]
			n -= v
		}
	}
	return out
}

// BuildEraProgress derives HUD progress across Eras I–X plus Endless Ascension (100,000+ every +25,000).
func BuildEraProgress(score int) domain.EraProgress {
	if score < 0 {
		score = 0
	}
	if score >= AscensionBaseThreshold {
		ascIdx := (score - AscensionBaseThreshold) / AscensionStep // 0 -> Celestial II (Era 11)
		era := 11 + ascIdx
		start := AscensionBaseThreshold + ascIdx*AscensionStep
		end := start + AscensionStep
		pct := float64(score-start) * 100 / float64(AscensionStep)
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
		return domain.EraProgress{
			Era:               era,
			Name:              "Celestial " + romanNumeral(ascIdx+2),
			EraScore:          score,
			NextEra:           era + 1,
			NextEraName:       "Celestial " + romanNumeral(ascIdx+3),
			NextThreshold:     end,
			EraStartScore:     start,
			EraEndScore:       end,
			ScoreToNext:       end - score,
			ProgressPercent:   pct,
			ClaimedRewardEras: []int{},
		}
	}

	type eraBand struct {
		era       int
		name      string
		threshold int
	}
	bands := []eraBand{
		{era: 1, name: "Settler", threshold: 0},
		{era: 2, name: "Pioneer", threshold: PioneerEraThreshold},
		{era: 3, name: "Founder", threshold: FounderEraThreshold},
		{era: 4, name: "Governor", threshold: GovernorEraThreshold},
		{era: 5, name: "Sovereign", threshold: SovereignEraThreshold},
		{era: 6, name: "Luminary", threshold: LuminaryEraThreshold},
		{era: 7, name: "Eternal", threshold: EternalEraThreshold},
		{era: 8, name: "Starlight", threshold: StarlightEraThreshold},
		{era: 9, name: "Mythic", threshold: MythicEraThreshold},
		{era: 10, name: "Celestial", threshold: CelestialEraThreshold},
	}

	idx := 0
	for i := len(bands) - 1; i >= 0; i-- {
		if score >= bands[i].threshold {
			idx = i
			break
		}
	}
	cur := bands[idx]
	nextEra := 11
	nextName := "Celestial II"
	nextThreshold := AscensionBaseThreshold
	if idx < len(bands)-1 {
		nextEra = bands[idx+1].era
		nextName = bands[idx+1].name
		nextThreshold = bands[idx+1].threshold
	}
	span := nextThreshold - cur.threshold
	pct := 0.0
	if span > 0 {
		pct = float64(score-cur.threshold) * 100 / float64(span)
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return domain.EraProgress{
		Era:               cur.era,
		Name:              cur.name,
		EraScore:          score,
		NextEra:           nextEra,
		NextEraName:       nextName,
		NextThreshold:     nextThreshold,
		EraStartScore:     cur.threshold,
		EraEndScore:       nextThreshold,
		ScoreToNext:       nextThreshold - score,
		ProgressPercent:   pct,
		ClaimedRewardEras: []int{},
	}
}

// rewardsDueAtScore returns all unclaimed thresholds reached by score, in era order.
func rewardsDueAtScore(score int, claimed map[int]bool) []eraRewardSpec {
	due := make([]eraRewardSpec, 0, len(eraRewardSpecs))
	for _, spec := range eraRewardSpecs {
		if score >= spec.threshold && !claimed[spec.era] {
			due = append(due, spec)
		}
	}
	if score >= AscensionBaseThreshold {
		maxIdx := (score - AscensionBaseThreshold) / AscensionStep
		if maxIdx >= MaxAscensionCheckTiers {
			maxIdx = MaxAscensionCheckTiers - 1
		}
		for i := 0; i <= maxIdx; i++ {
			era := 11 + i
			if !claimed[era] {
				due = append(due, eraRewardSpec{
					era:       era,
					threshold: AscensionBaseThreshold + i*AscensionStep,
					name:      "Celestial " + romanNumeral(i+2),
					reward:    domain.Resources{Science: 250},
					coins:     150,
				})
			}
		}
	}
	return due
}

// grantEraRewards claims every reward reached by the player's current score.
// The caller must hold the player row lock and use the same transaction as the score update.
// The unique (player_id, era) claim is the final duplicate-reward guard.
func grantEraRewards(ctx context.Context, q querier, playerID string) ([]eraRewardSpec, error) {
	var score int
	var resourcesRaw, claimedRaw []byte
	if err := q.QueryRow(ctx, `
		SELECT era_score, resources,
		       COALESCE((SELECT jsonb_agg(era) FROM player_era_rewards WHERE player_id = $1), '[]'::jsonb)
		FROM players WHERE id = $1
	`, playerID).Scan(&score, &resourcesRaw, &claimedRaw); err != nil {
		return nil, fmt.Errorf("read player for era rewards: %w", err)
	}
	var resources domain.Resources
	if err := json.Unmarshal(resourcesRaw, &resources); err != nil {
		return nil, fmt.Errorf("decode resources for era rewards: %w", err)
	}
	var claimedEras []int
	if err := json.Unmarshal(claimedRaw, &claimedEras); err != nil {
		return nil, fmt.Errorf("decode era reward claims: %w", err)
	}
	claimed := make(map[int]bool, len(claimedEras))
	for _, era := range claimedEras {
		claimed[era] = true
	}

	granted := make([]eraRewardSpec, 0, len(eraRewardSpecs))
	for _, spec := range rewardsDueAtScore(score, claimed) {
		rewardRaw, err := json.Marshal(spec.reward)
		if err != nil {
			return nil, err
		}
		tag, err := q.Exec(ctx, `
			INSERT INTO player_era_rewards (player_id, era, reward)
			VALUES ($1, $2, $3)
			ON CONFLICT (player_id, era) DO NOTHING
		`, playerID, spec.era, rewardRaw)
		if err != nil {
			return nil, fmt.Errorf("claim era %d reward: %w", spec.era, err)
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		resources = resources.Add(spec.reward)
		granted = append(granted, spec)
	}
	if len(granted) > 0 {
		totalCoins := 0
		for _, spec := range granted {
			totalCoins += spec.coins
		}
		updatedRaw, err := json.Marshal(resources)
		if err != nil {
			return nil, err
		}
		if _, err := q.Exec(ctx, `UPDATE players SET resources = $1, coins = coins + $3 WHERE id = $2`, updatedRaw, playerID, totalCoins); err != nil {
			return nil, fmt.Errorf("grant era rewards: %w", err)
		}
		for _, spec := range granted {
			if spec.coins > 0 {
				ref := fmt.Sprintf("era_%d", spec.era)
				if err := recordCoinLedger(ctx, q, playerID, spec.coins, "era_reward", &ref); err != nil {
					return nil, err
				}
			}
		}
	}
	return granted, nil
}

// syncEraRewards catches existing accounts up on login, never on read-only bootstrap.
func syncEraRewards(ctx context.Context, pool *pgxpool.Pool, playerID string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin era reward sync: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var lockedID string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return newAppError(http.StatusNotFound, "player_not_found", "player does not exist")
		}
		return fmt.Errorf("lock player for era reward sync: %w", err)
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit era reward sync: %w", err)
	}
	return nil
}

// assert querier remains compatible with pgx transactions.
var _ querier = (pgx.Tx)(nil)
