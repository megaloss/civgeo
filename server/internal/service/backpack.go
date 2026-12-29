package service

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"civ-server/internal/domain"
)

// BackpackCapForHomeLevel returns the shared physical resource cap (Food + Wood + Stone)
// for a player based on their personal Home Hut level.
func BackpackCapForHomeLevel(homeLevel int) int {
	switch {
	case homeLevel >= 6:
		return 1000
	case homeLevel == 5:
		return 800
	case homeLevel == 4:
		return 600
	case homeLevel == 3:
		return 450
	case homeLevel == 2:
		return 350
	default:
		return 250
	}
}

// PhysicalResourceTotal returns the combined Food + Wood + Stone + Coal count (Science is uncapped).
func PhysicalResourceTotal(r domain.Resources) int {
	total := 0
	if r.Food > 0 {
		total += r.Food
	}
	if r.Wood > 0 {
		total += r.Wood
	}
	if r.Stone > 0 {
		total += r.Stone
	}
	if r.Coal > 0 {
		total += r.Coal
	}
	return total
}

// ClampGainToBackpack allocates physical gains (Food, Wood, Stone, Coal) up to the remaining
// backpack capacity. Science is always uncapped and passes through untouched.
func ClampGainToBackpack(current, gain domain.Resources, cap int) (applied, dropped domain.Resources) {
	applied.Science = gain.Science
	if cap <= 0 {
		applied.Food = gain.Food
		applied.Wood = gain.Wood
		applied.Stone = gain.Stone
		applied.Coal = gain.Coal
		return applied, dropped
	}
	remaining := cap - PhysicalResourceTotal(current)
	if remaining < 0 {
		remaining = 0
	}
	alloc := func(v int) (int, int) {
		if v <= 0 {
			return 0, 0
		}
		if remaining <= 0 {
			return 0, v
		}
		if v <= remaining {
			remaining -= v
			return v, 0
		}
		take := remaining
		remaining = 0
		return take, v - take
	}
	applied.Food, dropped.Food = alloc(gain.Food)
	applied.Wood, dropped.Wood = alloc(gain.Wood)
	applied.Stone, dropped.Stone = alloc(gain.Stone)
	applied.Coal, dropped.Coal = alloc(gain.Coal)
	return applied, dropped
}

func loadPlayerHomeLevel(ctx context.Context, q querier, homeStructureID *string) int {
	if homeStructureID == nil || *homeStructureID == "" {
		return 0
	}
	var level int
	if err := q.QueryRow(ctx, `SELECT level FROM structures WHERE id = $1`, *homeStructureID).Scan(&level); err != nil {
		return 0
	}
	return level
}

// FitsInBackpack reports whether adding gain's physical resources (Food + Wood + Stone + Coal)
// stays within the player's Backpack cap. Pure Science gains always fit.
func FitsInBackpack(current, gain domain.Resources, cap int) bool {
	gainPhysical := PhysicalResourceTotal(gain)
	if gainPhysical <= 0 || cap <= 0 {
		return true
	}
	return PhysicalResourceTotal(current)+gainPhysical <= cap
}

func loadPlayerBackpackCap(ctx context.Context, q querier, playerID string, now time.Time) int {
	var homeID *string
	if err := q.QueryRow(ctx, `SELECT home_structure_id::text FROM players WHERE id = $1`, playerID).Scan(&homeID); err != nil {
		return BackpackCapForHomeLevel(0)
	}
	cap := BackpackCapForHomeLevel(loadPlayerHomeLevel(ctx, q, homeID))
	if buffs, _, err := loadPlayerActiveBuffs(ctx, q, playerID, nil, now); err == nil {
		cap += buffs.BackpackCapBonus
	}
	return cap
}

func checkBackpackFits(ctx context.Context, q querier, playerID string, current, gain domain.Resources, now time.Time) error {
	if PhysicalResourceTotal(gain) <= 0 {
		return nil
	}
	cap := loadPlayerBackpackCap(ctx, q, playerID, now)
	if !FitsInBackpack(current, gain, cap) {
		return newAppError(
			http.StatusConflict,
			"backpack_full",
			fmt.Sprintf("Backpack full (%d/%d) — deposit resources in a Warehouse or spend them first", PhysicalResourceTotal(current), cap),
		)
	}
	return nil
}
