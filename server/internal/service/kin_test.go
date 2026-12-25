package service

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
)

func TestKinHelpersAndEvolutionTiers(t *testing.T) {
	if len(ListKinOptions()) != 6 {
		t.Fatalf("expected 6 kin options, got %d", len(ListKinOptions()))
	}
	for _, k := range []string{"elf", "dwarf", "halfling", "riverkin", "arcankin", "orc"} {
		if !IsValidKin(k) {
			t.Fatalf("expected %q to be valid kin", k)
		}
	}
	if IsValidKin("goblin") {
		t.Fatal("expected goblin to be invalid")
	}

	tierCases := []struct {
		era  int
		want int
	}{
		{1, 1}, {2, 1}, {3, 2}, {4, 2}, {5, 3}, {6, 3}, {7, 4},
	}
	for _, tc := range tierCases {
		if got := AvatarTierForEra(tc.era); got != tc.want {
			t.Fatalf("era %d: want tier %d, got %d", tc.era, tc.want, got)
		}
	}
	if got := AvatarSpriteKey("arcankin", 7); got != "kin_arcankin_t4" {
		t.Fatalf("expected kin_arcankin_t4, got %s", got)
	}
	if got := AvatarSpriteKey("", 3); got != "" {
		t.Fatalf("expected empty sprite key for unset kin, got %s", got)
	}

	// Woodland Elves
	if got := ApplyKinWalkDistance(100, "elf"); math.Abs(got-110) > 1e-6 {
		t.Fatalf("elf walk distance: got %v, want 110", got)
	}
	if res, ok := ApplyKinHarvestBonus("tree_oak", domain.Resources{Food: 1, Wood: 5}, "elf"); !ok || res.Wood != 6 {
		t.Fatalf("elf tree chop: got %+v ok=%v", res, ok)
	}

	// Hearth Dwarves
	if res, ok := ApplyKinHarvestBonus("rock_quarry", domain.Resources{Stone: 5}, "dwarf"); !ok || res.Stone != 6 {
		t.Fatalf("dwarf quarry: got %+v ok=%v", res, ok)
	}
	bp := ApplyKinBlueprintCost(domain.Resources{Wood: 30, Stone: 15, Food: 20}, "dwarf")
	if bp.Wood != 27 || bp.Stone != 13 || bp.Food != 20 {
		t.Fatalf("dwarf blueprint discount: got %+v", bp)
	}

	// Polder Halflings
	if res, ok := ApplyKinHarvestBonus("food_wheat", domain.Resources{Food: 6}, "halfling"); !ok || res.Food != 7 {
		t.Fatalf("halfling food node: got %+v ok=%v", res, ok)
	}
	if got := ApplyKinFarmFoodBonus(10, "halfling"); got != 11 {
		t.Fatalf("halfling farm food: got %d, want 11", got)
	}
	if got := KinGranaryOrNPCBonusCoins("halfling"); got != 1 {
		t.Fatalf("halfling trade coin bonus: got %d, want 1", got)
	}

	// Riverkin
	_, eraJackpot, title, _ := RollFishingCatchForKin(0.86, "riverkin")
	if eraJackpot != 8 || title != "Golden Koi & Canal Relic" {
		t.Fatalf("riverkin jackpot expected at 0.86, got era=%d title=%q", eraJackpot, title)
	}
	if got := ApplyKinTrailOrWanderingCoins(20, "riverkin"); got != 22 {
		t.Fatalf("riverkin coins: got %d, want 22", got)
	}

	// Arcankin
	if res, ok := ApplyKinHarvestBonus("civic_study", domain.Resources{Science: 4}, "arcankin"); !ok || res.Science != 5 {
		t.Fatalf("arcankin civic_study: got %+v ok=%v", res, ok)
	}
	if got := ApplyKinFirstHexScience(4, "arcankin"); got != 5 {
		t.Fatalf("arcankin first-hex science: got %d, want 5", got)
	}
	if got := ApplyKinTechScienceCost(100, "arcankin"); got != 95 {
		t.Fatalf("arcankin tech cost: got %d, want 95", got)
	}

	// Vanguard Orcs
	era, coins := ApplyKinVanguardRewards(20, 15, "orc")
	if era != 23 || coins != 20 {
		t.Fatalf("orc vanguard rewards: got era=%d coins=%d, want 23/20", era, coins)
	}
}

func TestKinPostgresRegistrationChoicePerksAndNearby(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()

	cfg := config.Config{
		VisionRadius:      2,
		InteractionRadius: 1,
		MaxAccuracyM:      100,
		MaxSpeedMPS:       35,
	}
	bus := eventbus.NewInMemoryBus(nil)
	authSvc := NewAuthService(pool, "test-secret")
	worldSvc := NewWorldService(pool, cfg, bus)
	structSvc := NewStructureService(pool, cfg, bus)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const lat = 52.1925
	const lon = 4.6025
	centerH3 := insertEraLocationHex(t, ctx, pool, "kin-test-region", lat, lon, `{"food":1,"wood":5,"stone":0,"science":0}`, "tree_oak")
	disk, err := geo.GridDisk(centerH3, 2)
	if err != nil {
		t.Fatalf("grid disk: %v", err)
	}
	parentH3, _ := geo.ParentCell(centerH3)
	for _, cell := range disk {
		if cell == centerH3 {
			continue
		}
		ctr, err := geo.CellCenter(cell)
		if err != nil {
			t.Fatalf("cell center: %v", err)
		}
		insertEraLocationHex(t, ctx, pool, "kin-test-region", ctr.Lat, ctr.Lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM structures WHERE h3_index = ANY($1)`, disk)
		_, _ = pool.Exec(bg, `DELETE FROM players WHERE username LIKE 'kin_%_' || $1`, suffix)
		_, _ = pool.Exec(bg, `UPDATE factions SET granary_food = 100 WHERE slug = 'settlers'`)
	})

	// 1. Register unset player, choose kin once, verify 409 on second choice.
	regUnset, err := authSvc.Register(ctx, "kin_unset_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register unset: %v", err)
	}
	if regUnset.Player.Kin != "" || regUnset.Player.AvatarSpriteKey != "" {
		t.Fatalf("expected unset kin initially, got %+v", regUnset.Player)
	}
	chosen, err := authSvc.ChooseKin(ctx, regUnset.Player.ID, "elf")
	if err != nil {
		t.Fatalf("choose kin elf: %v", err)
	}
	if chosen.Kin != "elf" || chosen.AvatarSpriteKey != "kin_elf_t1" {
		t.Fatalf("expected kin_elf_t1, got kin=%q sprite=%q", chosen.Kin, chosen.AvatarSpriteKey)
	}
	if _, err := authSvc.ChooseKin(ctx, regUnset.Player.ID, "dwarf"); err == nil {
		t.Fatal("expected 409 error when changing already chosen kin")
	}

	// 2. Register dwarf, arcankin, halfling directly with kin.
	dwarfReg, err := authSvc.RegisterWithKin(ctx, "kin_dw_"+suffix, "password123", "dwarf")
	if err != nil {
		t.Fatalf("register dwarf: %v", err)
	}
	if dwarfReg.Player.Kin != "dwarf" || dwarfReg.Player.AvatarSpriteKey != "kin_dwarf_t1" {
		t.Fatalf("unexpected dwarf profile: %+v", dwarfReg.Player)
	}

	// Elf tree_oak chop gets +1 Wood (base 5 -> 6).
	if _, err := pool.Exec(ctx, `
		UPDATE players
		SET last_h3 = $1, last_lat = $3, last_lon = $4, verified_location_at = now(), last_location_at = now(),
		    resources = '{"food":20,"wood":40,"stone":30,"science":120}'::jsonb
		WHERE id = $2
	`, centerH3, chosen.ID, lat, lon); err != nil {
		t.Fatalf("position elf: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
		VALUES ($1, $2, now())
		ON CONFLICT (player_id, h3_index) DO UPDATE SET last_visited_at = now()
	`, chosen.ID, centerH3); err != nil {
		t.Fatalf("discover hex: %v", err)
	}
	hRes, err := worldSvc.HarvestHex(ctx, chosen.ID, centerH3)
	if err != nil {
		t.Fatalf("elf harvest tree_oak: %v", err)
	}
	if hRes.Yields.Wood < 6 {
		t.Fatalf("expected elf wood >= 6, got %+v", hRes.Yields)
	}

	// Dwarf watchtower blueprint gets -10% Wood/Stone (30/15 -> 27/13).
	dwCtr, _ := geo.CellCenter(disk[1])
	if _, err := pool.Exec(ctx, `
		UPDATE players
		SET last_h3 = $1, last_lat = $3, last_lon = $4, verified_location_at = now(), last_location_at = now(),
		    resources = '{"food":20,"wood":60,"stone":60,"science":0}'::jsonb
		WHERE id = $2
	`, disk[1], dwarfReg.Player.ID, dwCtr.Lat, dwCtr.Lon); err != nil {
		t.Fatalf("position dwarf: %v", err)
	}
	for _, cell := range disk {
		_, _ = pool.Exec(ctx, `
			INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
			VALUES ($1, $2, now())
			ON CONFLICT (player_id, h3_index) DO UPDATE SET last_visited_at = now()
		`, dwarfReg.Player.ID, cell)
	}
	if _, err := structSvc.PlaceHome(ctx, dwarfReg.Player.ID, disk[1]); err != nil {
		t.Fatalf("dwarf place home: %v", err)
	}
	wtCell := ""
	for _, cell := range disk {
		if d, dErr := geo.GridDistance(disk[1], cell); dErr == nil && d >= 2 {
			wtCell = cell
			break
		}
	}
	if wtCell == "" {
		t.Fatal("could not find cell >= 2 hexes from dwarf home")
	}
	wtCtr, _ := geo.CellCenter(wtCell)
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_h3 = $1, last_lat = $3, last_lon = $4, verified_location_at = now(), last_location_at = now()
		WHERE id = $2
	`, wtCell, dwarfReg.Player.ID, wtCtr.Lat, wtCtr.Lon); err != nil {
		t.Fatalf("move dwarf to watchtower hex: %v", err)
	}
	wt, err := structSvc.Create(ctx, dwarfReg.Player.ID, wtCell, "watchtower")
	if err != nil {
		t.Fatalf("dwarf create watchtower: %v", err)
	}
	if wt.Cost.Wood != 27 || wt.Cost.Stone != 13 {
		t.Fatalf("expected dwarf watchtower cost 27W/13S, got %+v", wt.Cost)
	}

	// Arcankin tech Science discount (-5%).
	arcReg, err := authSvc.RegisterWithKin(ctx, "kin_arc_"+suffix, "password123", "arcankin")
	if err != nil {
		t.Fatalf("register arcankin: %v", err)
	}
	tree, err := worldSvc.GetTechTree(ctx, arcReg.Player.ID)
	if err != nil {
		t.Fatalf("get tech tree: %v", err)
	}
	foundAgri := false
	for _, node := range tree.Techs {
		if node.ID == "agriculture" {
			foundAgri = true
			if node.ScienceCost != 38 {
				t.Fatalf("expected arcankin agriculture science cost 38 (5%% off 40), got %d", node.ScienceCost)
			}
		}
	}
	if !foundAgri {
		t.Fatal("agriculture tech not found in tree")
	}

	// Halfling Granary deposit +1 Coin bonus.
	halfReg, err := authSvc.RegisterWithKin(ctx, "kin_hlf_"+suffix, "password123", "halfling")
	if err != nil {
		t.Fatalf("register halfling: %v", err)
	}
	hfCtr, _ := geo.CellCenter(disk[3])
	if _, err := pool.Exec(ctx, `
		UPDATE players
		SET last_h3 = $1, last_lat = $3, last_lon = $4, verified_location_at = now(), last_location_at = now(),
		    coins = 100, resources = '{"food":40,"wood":40,"stone":40,"science":0}'::jsonb
		WHERE id = $2
	`, disk[3], halfReg.Player.ID, hfCtr.Lat, hfCtr.Lon); err != nil {
		t.Fatalf("position halfling: %v", err)
	}
	for _, cell := range disk {
		_, _ = pool.Exec(ctx, `
			INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
			VALUES ($1, $2, now())
			ON CONFLICT (player_id, h3_index) DO UPDATE SET last_visited_at = now()
		`, halfReg.Player.ID, cell)
	}
	halfHome, err := structSvc.PlaceHome(ctx, halfReg.Player.ID, disk[3])
	if err != nil {
		t.Fatalf("halfling place home: %v", err)
	}
	_, _ = pool.Exec(ctx, `UPDATE factions SET granary_food = 10 WHERE id = $1`, halfReg.Player.FactionID)
	dep, err := structSvc.DepositFood(ctx, halfReg.Player.ID, halfHome.ID, 5)
	if err != nil {
		t.Fatalf("halfling deposit food: %v", err)
	}
	if dep.Player.Coins != 101 {
		t.Fatalf("expected halfling coins 101 after 5F deposit, got %d", dep.Player.Coins)
	}

	// queryNearbyPlayers returns avatar_sprite_key.
	nearby, err := worldSvc.queryNearbyPlayers(ctx, chosen.ID, []string{parentH3}, disk)
	if err != nil {
		t.Fatalf("query nearby players: %v", err)
	}
	sawDwarf := false
	for _, np := range nearby {
		if np.PlayerID == dwarfReg.Player.ID {
			sawDwarf = true
			if np.Kin != "dwarf" || np.AvatarSpriteKey != "kin_dwarf_t1" {
				t.Fatalf("expected nearby dwarf avatar kin_dwarf_t1, got %+v", np)
			}
		}
	}
	if !sawDwarf {
		t.Fatalf("expected dwarf in nearby players, got %+v", nearby)
	}
}
