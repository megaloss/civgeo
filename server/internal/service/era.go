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
	PioneerEraThreshold = 100
	FounderEraThreshold = 300
)

type eraRewardSpec struct {
	era       int
	threshold int
	name      string
	reward    domain.Resources
}

var eraRewardSpecs = []eraRewardSpec{
	{era: 2, threshold: PioneerEraThreshold, name: "Pioneer", reward: domain.Resources{Science: 10, Wood: 10, Stone: 10}},
	{era: 3, threshold: FounderEraThreshold, name: "Founder", reward: domain.Resources{Science: 25, Food: 20, Wood: 20, Stone: 20}},
}

// BuildEraProgress derives HUD progress without changing cumulative Era Score.
func BuildEraProgress(score int) domain.EraProgress {
	if score < 0 {
		score = 0
	}
	progress := domain.EraProgress{
		Era: 1, Name: "Settler", EraScore: score,
		NextEra: 2, NextEraName: "Pioneer", NextThreshold: PioneerEraThreshold,
		EraEndScore: PioneerEraThreshold, ClaimedRewardEras: []int{},
	}
	if score >= FounderEraThreshold {
		progress.Era = 3
		progress.Name = "Founder"
		progress.NextEra = 0
		progress.NextEraName = ""
		progress.NextThreshold = 0
		progress.ScoreToNext = 0
		progress.EraStartScore = FounderEraThreshold
		progress.EraEndScore = 0
		progress.ProgressPercent = 100
		return progress
	}
	if score >= PioneerEraThreshold {
		progress.Era = 2
		progress.Name = "Pioneer"
		progress.NextEra = 3
		progress.NextEraName = "Founder"
		progress.NextThreshold = FounderEraThreshold
		progress.EraStartScore = PioneerEraThreshold
		progress.EraEndScore = FounderEraThreshold
	}
	progress.ScoreToNext = progress.NextThreshold - score
	span := progress.NextThreshold - progress.EraStartScore
	if span > 0 {
		progress.ProgressPercent = float64(score-progress.EraStartScore) * 100 / float64(span)
	}
	if progress.ProgressPercent < 0 {
		progress.ProgressPercent = 0
	}
	if progress.ProgressPercent > 100 {
		progress.ProgressPercent = 100
	}
	return progress
}

// rewardsDueAtScore returns all unclaimed thresholds reached by score, in era order.
func rewardsDueAtScore(score int, claimed map[int]bool) []eraRewardSpec {
	due := make([]eraRewardSpec, 0, len(eraRewardSpecs))
	for _, spec := range eraRewardSpecs {
		if score >= spec.threshold && !claimed[spec.era] {
			due = append(due, spec)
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
		updatedRaw, err := json.Marshal(resources)
		if err != nil {
			return nil, err
		}
		if _, err := q.Exec(ctx, `UPDATE players SET resources = $1 WHERE id = $2`, updatedRaw, playerID); err != nil {
			return nil, fmt.Errorf("grant era rewards: %w", err)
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
