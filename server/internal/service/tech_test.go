package service

import (
	"context"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
)

func TestTechCatalogIntegrityAndBonuses(t *testing.T) {
	seen := make(map[string]bool, len(TechCatalog))
	for _, spec := range TechCatalog {
		if spec.ID == "" || spec.Title == "" || spec.ScienceCost <= 0 {
			t.Fatalf("invalid tech spec: %+v", spec)
		}
		if seen[spec.ID] {
			t.Fatalf("duplicate tech ID: %s", spec.ID)
		}
		seen[spec.ID] = true
		if spec.Era < 1 || spec.Era > 10 {
			t.Fatalf("tech %s has invalid era %d", spec.ID, spec.Era)
		}
	}
	for _, spec := range TechCatalog {
		for _, pre := range spec.Prereqs {
			if !seen[pre] {
				t.Fatalf("tech %s references unknown prereq %s", spec.ID, pre)
			}
		}
	}

	if req, ok := RequiredTechForStructure("hut"); ok || req != "" {
		t.Fatalf("hut should be unlocked at start, got %q/%v", req, ok)
	}
	if req, ok := RequiredTechForStructure("watchtower"); ok || req != "" {
		t.Fatalf("watchtower should be unlocked at start, got %q/%v", req, ok)
	}
	if req, ok := RequiredTechForStructure("farm"); !ok || req != "agriculture" {
		t.Fatalf("farm required tech = %q/%v, want agriculture", req, ok)
	}
	if req, ok := RequiredTechForStructure("outpost"); !ok || req != "masonry" {
		t.Fatalf("outpost required tech = %q/%v, want masonry", req, ok)
	}
	if req, ok := RequiredTechForStructure("market"); !ok || req != "currency_guilds" {
		t.Fatalf("market required tech = %q/%v, want currency_guilds", req, ok)
	}
	if req, ok := RequiredTechForStructure("monument"); !ok || req != "grand_architecture" {
		t.Fatalf("monument required tech = %q/%v, want grand_architecture", req, ok)
	}

	now := time.Now().UTC()
	exp := now.Add(12 * time.Hour)
	b := ComputePlayerTechBonuses(map[string]bool{
		"agriculture": true,
		"scouting":    true,
		"masonry":     true,
		"irrigation":  true,
		"cartography": true,
		"banking":     true,
	}, &exp, 3, now)
	if !b.GoldenAgeActive || b.FarmCapOverride != 180 || b.FogRadiusBonus != 1 || b.NPCTillCapBonus != 40 || b.TrailCoinBonus != 5 {
		t.Fatalf("unexpected bonuses: %+v", b)
	}
	boosted := ApplyTechHarvestBonus(domain.Resources{Food: 10, Wood: 10, Stone: 10, Science: 10}, b)
	if boosted.Food <= 10 || boosted.Wood <= 10 || boosted.Stone <= 10 || boosted.Science <= 10 {
		t.Fatalf("expected Golden Age + tech harvest boost, got %+v", boosted)
	}
}

func TestTechTreePostgresResearchGatingAndReset(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "tech-tree-test", 1200)
	const lat = 52.1615
	const lon = 4.5725
	cell := insertEraLocationHex(t, ctx, pool, "tech-tree-test-region", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	if _, err := pool.Exec(ctx, `
		UPDATE players
		SET resources = '{"food":200,"wood":100,"stone":100,"science":1500}'::jsonb,
		    coins = 200,
		    last_h3 = $2, last_lat = $3, last_lon = $4,
		    verified_location_at = now(), last_location_at = now()
		WHERE id = $1
	`, playerID, cell, lat, lon); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at) VALUES ($1, $2, now())`, playerID, cell); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{VisionRadius: 1, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}
	bus := eventbus.NewInMemoryBus(nil)
	world := NewWorldService(pool, cfg, bus)
	structures := NewStructureService(pool, cfg, bus)

	// Outpost gated behind masonry before researching.
	if _, err := structures.Create(ctx, playerID, cell, "outpost"); err == nil {
		t.Fatal("expected outpost to require masonry")
	} else {
		requireSecurityErrorCode(t, err, "tech_required")
	}

	// Cannot skip prerequisite: currency_guilds requires masonry.
	if _, err := world.ResearchTech(ctx, playerID, "currency_guilds"); err == nil {
		t.Fatal("expected currency_guilds to require masonry")
	} else {
		requireSecurityErrorCode(t, err, "prereq_required")
	}

	completeActiveWalk := func(techID string) ResearchTechResponse {
		t.Helper()
		r, rErr := world.ResearchTech(ctx, playerID, techID)
		if rErr != nil {
			t.Fatalf("start research %s failed: %v", techID, rErr)
		}
		if !r.Started || r.Player.ActiveResearch == nil {
			t.Fatalf("expected active research started for %s, got %+v", techID, r)
		}
		tx, tErr := pool.Begin(ctx)
		if tErr != nil {
			t.Fatal(tErr)
		}
		done, _, aErr := advanceActiveTechResearchTx(ctx, tx, playerID, "tester", r.Player.ActiveResearch.RequiredMeters, time.Now().UTC())
		if aErr != nil || done == "" {
			_ = tx.Rollback(ctx)
			t.Fatalf("advance research %s failed: done=%q err=%v", techID, done, aErr)
		}
		if cErr := tx.Commit(ctx); cErr != nil {
			t.Fatal(cErr)
		}
		return r
	}

	// Research masonry -> duplicate rejected.
	_ = completeActiveWalk("masonry")
	if _, err := world.ResearchTech(ctx, playerID, "masonry"); err == nil {
		t.Fatal("expected duplicate masonry research to fail")
	} else {
		requireSecurityErrorCode(t, err, "already_researched")
	}

	// Unlock currency_guilds -> deducts coins & logs ledger.
	_ = completeActiveWalk("currency_guilds")
	// Research grand_architecture -> antiquities -> repeatable golden_age.
	_ = completeActiveWalk("grand_architecture")
	_ = completeActiveWalk("antiquities")
	_ = completeActiveWalk("golden_age")
	gaPlayer, err := loadPlayerProfile(ctx, pool, playerID)
	if err != nil {
		t.Fatal(err)
	}
	if gaPlayer.GoldenAgeExpiresAt == nil || !gaPlayer.GoldenAgeExpiresAt.After(time.Now().UTC()) {
		t.Fatalf("expected active golden age after completing golden_age walk, got %+v", gaPlayer)
	}

	// Reset clears techs and golden age.
	afterReset, err := world.ResetPlayerProgress(ctx, playerID, ResetProgressRequest{})
	if err != nil {
		t.Fatalf("reset failed: %v", err)
	}
	if len(afterReset.Player.UnlockedTechs) != 0 || afterReset.Player.GoldenAgeExpiresAt != nil || afterReset.Player.FutureTechRank != 0 {
		t.Fatalf("reset did not clear tech state: %+v", afterReset.Player)
	}
}
