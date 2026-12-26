package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/eventbus"
)

func TestV023RelicDailyExpiryCET(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()

	cfg := config.Config{VisionRadius: 2, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}
	bus := eventbus.NewInMemoryBus(nil)
	authSvc := NewAuthService(pool, "test-secret")
	structSvc := NewStructureService(pool, cfg, bus)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const lat = 52.1850
	const lon = 4.6350
	homeH3 := insertEraLocationHex(t, ctx, pool, "v023-test-region", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")

	reg, err := authSvc.Register(ctx, "v023_p_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	playerID := reg.Player.ID

	var hutID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, level, vision_radius, build_radius, cost, progress, completed_at)
		VALUES ($1, $2, $3, 'hut', 'active', 3, 5, 12, '{}'::jsonb, '{}'::jsonb, now())
		RETURNING id::text
	`, homeH3, reg.Player.FactionID, playerID).Scan(&hutID); err != nil {
		t.Fatalf("insert lv3 hut: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		UPDATE players
		SET home_structure_id = $2,
		    last_h3 = $3,
		    last_lat = $4,
		    last_lon = $5,
		    last_location_at = now(),
		    verified_location_at = now(),
		    last_reported_h3 = $3,
		    last_reported_lat = $4,
		    last_reported_lon = $5,
		    last_reported_at = now(),
		    location_revalidation_required = FALSE
		WHERE id = $1
	`, playerID, hutID, homeH3, lat, lon); err != nil {
		t.Fatalf("update player home & verified loc: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
		VALUES ($1, $2, now())
		ON CONFLICT DO NOTHING
	`, playerID, homeH3); err != nil {
		t.Fatalf("insert discovery: %v", err)
	}

	var f1, f2, c1, c2 string
	if err := pool.QueryRow(ctx, `
		INSERT INTO findings (h3_index, lat, lon, kind, claim_mode, title, sprite_key, reward)
		VALUES ($1, $2, $3, 'ancient_ruin', 'per_player', 'Old Kettle Shrine', 'relic_copper_kettle', '{}'::jsonb)
		RETURNING id::text
	`, homeH3, lat, lon).Scan(&f1); err != nil {
		t.Fatalf("insert finding 1: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO findings (h3_index, lat, lon, kind, claim_mode, title, sprite_key, reward)
		VALUES ($1, $2, $3, 'rare_relic', 'exclusive', 'Sky Boots Vault', 'relic_winged_boots', '{}'::jsonb)
		RETURNING id::text
	`, homeH3, lat, lon).Scan(&f2); err != nil {
		t.Fatalf("insert finding 2: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO finding_claims (finding_id, player_id) VALUES ($1, $2) RETURNING id::text
	`, f1, playerID).Scan(&c1); err != nil {
		t.Fatalf("insert claim 1: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO finding_claims (finding_id, player_id) VALUES ($1, $2) RETURNING id::text
	`, f2, playerID).Scan(&c2); err != nil {
		t.Fatalf("insert claim 2: %v", err)
	}

	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM player_relic_slots WHERE player_id = $1`, playerID)
		_, _ = pool.Exec(bg, `DELETE FROM finding_claims WHERE player_id = $1`, playerID)
		_, _ = pool.Exec(bg, `DELETE FROM findings WHERE id = ANY($1)`, []string{f1, f2})
		_, _ = pool.Exec(bg, `DELETE FROM structures WHERE id = $1`, hutID)
		_, _ = pool.Exec(bg, `DELETE FROM players WHERE id = $1`, playerID)
	})

	// Slot relic 1 (copper kettle: +75 backpack cap).
	slotRes, err := structSvc.SlotRelic(ctx, playerID, 1, c1)
	if err != nil {
		t.Fatalf("slot relic 1: %v", err)
	}
	if len(slotRes.SlottedRelics) != 1 || slotRes.SlottedRelics[0].BuffType != "backpack_cap_bonus" {
		t.Fatalf("unexpected slotted relic: %+v", slotRes.SlottedRelics)
	}
	if slotRes.Player.BackpackCap != BackpackCapForHomeLevel(3)+75 {
		t.Fatalf("expected backpack cap %d with copper kettle, got %d", BackpackCapForHomeLevel(3)+75, slotRes.Player.BackpackCap)
	}
	wantExp := NextRelicDailyReset(slotRes.SlottedRelics[0].SlottedAt)
	if !slotRes.SlottedRelics[0].ExpiresAt.Equal(wantExp) {
		t.Fatalf("expected expires_at %s, got %s", wantExp, slotRes.SlottedRelics[0].ExpiresAt)
	}

	// Mid-day swap before 06:00 CET must return 429 slot_swap_cooldown.
	_, err = structSvc.SlotRelic(ctx, playerID, 1, c2)
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Status != http.StatusTooManyRequests || appErr.Code != "slot_swap_cooldown" {
		t.Fatalf("expected 429 slot_swap_cooldown mid-day, got %v", err)
	}

	// Simulate 06:00 CET passing by backdating expires_at.
	if _, err := pool.Exec(ctx, `
		UPDATE player_relic_slots SET expires_at = now() - interval '1 minute' WHERE player_id = $1
	`, playerID); err != nil {
		t.Fatalf("backdate expires_at: %v", err)
	}

	// Slotting relic 2 now succeeds automatically and releases relic 1 back to Available (consumed_for IS NULL).
	slotRes2, err := structSvc.SlotRelic(ctx, playerID, 1, c2)
	if err != nil {
		t.Fatalf("slot relic 2 after expiry: %v", err)
	}
	if len(slotRes2.SlottedRelics) != 1 || slotRes2.SlottedRelics[0].BuffType != "tech_walk_pct" {
		t.Fatalf("unexpected relic 2 slot: %+v", slotRes2.SlottedRelics)
	}
	var consumed1 *string
	if err := pool.QueryRow(ctx, `SELECT consumed_for FROM finding_claims WHERE id = $1`, c1).Scan(&consumed1); err != nil {
		t.Fatalf("check c1 consumed_for: %v", err)
	}
	if consumed1 != nil {
		t.Fatalf("expected relic 1 released back to Available (NULL), got %v", *consumed1)
	}
}
