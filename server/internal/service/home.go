package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"net/http"
	"strings"
	"time"

	"civ-server/internal/domain"
	"civ-server/internal/geo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	MaxHomeLevel        = 4
	RelicSwapCooldown   = 24 * time.Hour
	BeaconBuffDuration  = 30 * time.Minute
	BeaconRangeHexes    = 5
	HomeStrideRangeHex  = 5
	HomeUpgradeEraBonus = 25
)

// HomeTierSpec defines upgrade cost, build radius, and Relic Display slots for each Home Hut tier.
type HomeTierSpec struct {
	Level         int
	Title         string
	ScienceCost   int
	RelicCount    int
	MinRareRelics int
	BuildRadius   int
	RelicSlots    int
}

var homeTierSpecs = map[int]HomeTierSpec{
	1: {Level: 1, Title: "Settler's Hut", BuildRadius: 8, RelicSlots: 0},
	2: {Level: 2, Title: "Homestead", ScienceCost: 30, RelicCount: 1, MinRareRelics: 0, BuildRadius: 8, RelicSlots: 0},
	3: {Level: 3, Title: "Lodge", ScienceCost: 75, RelicCount: 2, MinRareRelics: 0, BuildRadius: 12, RelicSlots: 1},
	4: {Level: 4, Title: "Citadel", ScienceCost: 150, RelicCount: 3, MinRareRelics: 1, BuildRadius: 12, RelicSlots: 2},
}

// HomeTierSpecFor returns the tier definition for a Home Hut level (clamped to 1..4).
func HomeTierSpecFor(level int) HomeTierSpec {
	if level < 1 {
		level = 1
	}
	if level > MaxHomeLevel {
		level = MaxHomeLevel
	}
	return homeTierSpecs[level]
}

// BuildHomeTierInfo returns UI-ready tier metadata and next upgrade requirements.
func BuildHomeTierInfo(level int) *domain.HomeTierInfoDTO {
	if level <= 0 {
		return nil
	}
	cur := HomeTierSpecFor(level)
	dto := &domain.HomeTierInfoDTO{
		Level:       cur.Level,
		Title:       cur.Title,
		BuildRadius: cur.BuildRadius,
		RelicSlots:  cur.RelicSlots,
	}
	if cur.Level < MaxHomeLevel {
		next := HomeTierSpecFor(cur.Level + 1)
		nextLvl := next.Level
		dto.NextLevel = &nextLvl
		dto.NextTitle = next.Title
		dto.NextScienceCost = next.ScienceCost
		dto.NextRelicCount = next.RelicCount
		dto.NextMinRareRelics = next.MinRareRelics
	}
	return dto
}

// RelicBuffSpec describes the deterministic passive buff derived for a relic finding.
type RelicBuffSpec struct {
	Type        string
	Name        string
	Description string
	Value       float64
}

// DeriveRelicBuff deterministically assigns one of the 4 relic buffs from kind and title/findingID.
func DeriveRelicBuff(findingID, kind, title string) RelicBuffSpec {
	isRare := kind == "rare_relic"
	lower := strings.ToLower(title)

	bucket := -1
	switch {
	case containsAny(lower, "park", "arboretum", "heempark", "molen", "polder", "dolfijn", "neushoorn", "tuin", "bos", "farm"):
		bucket = 1
	case containsAny(lower, "sloot", "brug", "bridge", "canal", "gracht", "paal", "sluis", "kade", "water"):
		bucket = 2
	case containsAny(lower, "kerk", "christ", "church", "school", "library", "bibliotheek", "raadhuis", "stadhuis", "museum", "zwang", "jut"):
		bucket = 3
	case containsAny(lower, "monument", "toren", "tower", "marken", "tegel"):
		bucket = 0
	default:
		h := fnv.New32a()
		_, _ = h.Write([]byte(findingID))
		bucket = int(h.Sum32() % 4)
	}

	return specForRelicBucket(bucket, isRare)
}

func specForRelicBucket(bucket int, isRare bool) RelicBuffSpec {
	switch bucket {
	case 0:
		if isRare {
			return RelicBuffSpec{
				Type:        "fog_radius",
				Name:        "Cartographer's Lens",
				Description: "Expands personal fog-clearing disk from k=1 (7 hexes) to k=2 (19 hexes)",
				Value:       1,
			}
		}
		return RelicBuffSpec{
			Type:        "shroud_memory",
			Name:        "Cartographer's Lens",
			Description: "Extends personal Shroud memory from 72h to 120h",
			Value:       48,
		}
	case 1:
		if isRare {
			return RelicBuffSpec{
				Type:        "harvest_bonus",
				Name:        "Polder Plowshare",
				Description: "+2 bonus Food or Wood on fixed resource node and Farm harvests",
				Value:       2,
			}
		}
		return RelicBuffSpec{
			Type:        "harvest_bonus",
			Name:        "Polder Plowshare",
			Description: "+1 bonus Food or Wood on fixed resource node and Farm harvests",
			Value:       1,
		}
	case 2:
		if isRare {
			return RelicBuffSpec{
				Type:        "cycling_cap",
				Name:        "Canal Compass",
				Description: "Raises cycling 50%-credit speed ceiling from 7.0 m/s to 9.25 m/s",
				Value:       2.25,
			}
		}
		return RelicBuffSpec{
			Type:        "cycling_cap",
			Name:        "Canal Compass",
			Description: "Raises cycling 50%-credit speed ceiling from 7.0 m/s to 8.5 m/s",
			Value:       1.5,
		}
	default:
		if isRare {
			return RelicBuffSpec{
				Type:        "science_bonus",
				Name:        "Scholar's Astrolabe",
				Description: "+2 bonus Science on Civic Study harvests and +8 bonus Science on 2 km Expeditions",
				Value:       2,
			}
		}
		return RelicBuffSpec{
			Type:        "science_bonus",
			Name:        "Scholar's Astrolabe",
			Description: "+1 bonus Science on Civic Study harvests and +5 bonus Science on 2 km Expeditions",
			Value:       1,
		}
	}
}

func describeBuff(buffType string, buffValue float64, relicKind string) (string, string) {
	isRare := relicKind == "rare_relic"
	switch buffType {
	case "fog_radius":
		return specForRelicBucket(0, true).Name, specForRelicBucket(0, true).Description
	case "shroud_memory":
		return "Cartographer's Lens", fmt.Sprintf("Extends personal Shroud memory by +%.0fh", buffValue)
	case "harvest_bonus":
		return "Polder Plowshare", fmt.Sprintf("+%d bonus Food or Wood on fixed resource node and Farm harvests", int(math.Round(buffValue)))
	case "cycling_cap":
		return "Canal Compass", fmt.Sprintf("Raises cycling 50%%-credit speed ceiling to %.2f m/s", 7.0+buffValue)
	case "science_bonus":
		expBonus := 5
		if isRare || buffValue >= 2 {
			expBonus = 8
		}
		return "Scholar's Astrolabe", fmt.Sprintf("+%d bonus Science on Civic Study harvests and +%d bonus Science on 2 km Expeditions", int(math.Round(buffValue)), expBonus)
	default:
		return "Relic Buff", ""
	}
}

func containsAny(haystack string, needles ...string) bool {
	for _, n := range needles {
		if strings.Contains(haystack, n) {
			return true
		}
	}
	return false
}

// PlayerActiveBuffs aggregates active Relic Display Slot modifiers and Wayfarer's Beacon state.
type PlayerActiveBuffs struct {
	FogRadiusBonus         int
	ShroudMemoryHours      int
	HarvestBonus           int
	CyclingCapBonus        float64
	CivicStudyScienceBonus int
	ExpeditionScienceBonus int
	BeaconActive           bool
}

// ComputeActiveBuffs aggregates passive bonuses from slotted relics and active Wayfarer's Beacon state.
func ComputeActiveBuffs(slots []domain.SlottedRelicDTO, beaconExpiresAt *time.Time, now time.Time) PlayerActiveBuffs {
	var out PlayerActiveBuffs
	for _, sl := range slots {
		switch sl.BuffType {
		case "fog_radius":
			if int(math.Round(sl.BuffValue)) > out.FogRadiusBonus {
				out.FogRadiusBonus = int(math.Round(sl.BuffValue))
			}
		case "shroud_memory":
			out.ShroudMemoryHours += int(math.Round(sl.BuffValue))
		case "harvest_bonus":
			out.HarvestBonus += int(math.Round(sl.BuffValue))
		case "cycling_cap":
			out.CyclingCapBonus += sl.BuffValue
		case "science_bonus":
			sci := int(math.Round(sl.BuffValue))
			out.CivicStudyScienceBonus += sci
			if sl.RelicKind == "rare_relic" || sci >= 2 {
				out.ExpeditionScienceBonus += 8
			} else {
				out.ExpeditionScienceBonus += 5
			}
		}
	}
	if beaconExpiresAt != nil && beaconExpiresAt.After(now) {
		out.BeaconActive = true
	}
	return out
}

// ApplyBeaconEraBonus applies the +10% Wayfarer's Beacon Era Score multiplier (rounded up) when active.
func ApplyBeaconEraBonus(baseEra int, beaconActive bool) int {
	if baseEra <= 0 || !beaconActive {
		return baseEra
	}
	return int(math.Ceil(float64(baseEra) * 1.10))
}

func loadPlayerAvailableRelics(ctx context.Context, q querier, playerID string) ([]domain.RelicItemDTO, error) {
	rows, err := q.Query(ctx, `
		SELECT fc.id::text, f.id::text, f.kind, f.title, f.osm_id, f.sprite_key, fc.claimed_at
		FROM finding_claims fc
		JOIN findings f ON f.id = fc.finding_id
		WHERE fc.player_id = $1
		  AND fc.consumed_for IS NULL
		  AND f.kind IN ('ancient_ruin', 'rare_relic')
		ORDER BY fc.claimed_at ASC, f.id ASC
	`, playerID)
	if err != nil {
		return nil, fmt.Errorf("query available relics: %w", err)
	}
	defer rows.Close()

	items := []domain.RelicItemDTO{}
	for rows.Next() {
		var item domain.RelicItemDTO
		var landmarkName string
		var osmID, storedKey *string
		if err := rows.Scan(&item.ClaimID, &item.FindingID, &item.Kind, &landmarkName, &osmID, &storedKey, &item.ClaimedAt); err != nil {
			return nil, err
		}
		key := ResolveFindingSpriteKey(item.Kind, storedKey, osmID, item.FindingID)
		item.SpriteKey = key
		item.LandmarkName = landmarkName
		item.Title = FormatRelicTitle(key, landmarkName)
		spec := DeriveRelicBuff(item.FindingID, item.Kind, landmarkName)
		item.BuffType = spec.Type
		item.BuffName = spec.Name
		item.BuffDescription = spec.Description
		item.BuffValue = spec.Value
		items = append(items, item)
	}
	return items, rows.Err()
}

func loadPlayerSlottedRelics(ctx context.Context, q querier, playerID string) ([]domain.SlottedRelicDTO, error) {
	rows, err := q.Query(ctx, `
		SELECT s.slot_index, s.finding_claim_id::text, s.relic_kind, f.id::text, f.title, f.osm_id, f.sprite_key,
		       s.buff_type, s.buff_value, s.slotted_at
		FROM player_relic_slots s
		JOIN finding_claims fc ON fc.id = s.finding_claim_id
		JOIN findings f ON f.id = fc.finding_id
		WHERE s.player_id = $1
		ORDER BY s.slot_index ASC
	`, playerID)
	if err != nil {
		return nil, fmt.Errorf("query slotted relics: %w", err)
	}
	defer rows.Close()

	items := []domain.SlottedRelicDTO{}
	for rows.Next() {
		var item domain.SlottedRelicDTO
		var findingID, landmarkName string
		var osmID, storedKey *string
		if err := rows.Scan(
			&item.SlotIndex, &item.ClaimID, &item.RelicKind, &findingID, &landmarkName, &osmID, &storedKey,
			&item.BuffType, &item.BuffValue, &item.SlottedAt,
		); err != nil {
			return nil, err
		}
		key := ResolveFindingSpriteKey(item.RelicKind, storedKey, osmID, findingID)
		item.SpriteKey = key
		item.LandmarkName = landmarkName
		item.RelicTitle = FormatRelicTitle(key, landmarkName)
		item.BuffName, item.BuffDescription = describeBuff(item.BuffType, item.BuffValue, item.RelicKind)
		item.CanSwapAt = item.SlottedAt.Add(RelicSwapCooldown)
		items = append(items, item)
	}
	return items, rows.Err()
}

func loadPlayerCollectedRelics(ctx context.Context, q querier, playerID string) ([]domain.CollectedRelicDTO, error) {
	rows, err := q.Query(ctx, `
		SELECT fc.id::text, f.id::text, f.kind, f.title, f.osm_id, f.sprite_key, fc.claimed_at, fc.consumed_for
		FROM finding_claims fc
		JOIN findings f ON f.id = fc.finding_id
		WHERE fc.player_id = $1
		  AND f.kind IN ('ancient_ruin', 'rare_relic')
		ORDER BY fc.claimed_at DESC, f.id ASC
	`, playerID)
	if err != nil {
		return nil, fmt.Errorf("query collected relics: %w", err)
	}
	defer rows.Close()

	items := []domain.CollectedRelicDTO{}
	for rows.Next() {
		var item domain.CollectedRelicDTO
		var landmarkName string
		var osmID, storedKey *string
		if err := rows.Scan(
			&item.FindingClaimID, &item.FindingID, &item.Kind, &landmarkName, &osmID, &storedKey, &item.ClaimedAt, &item.ConsumedFor,
		); err != nil {
			return nil, err
		}
		key := ResolveFindingSpriteKey(item.Kind, storedKey, osmID, item.FindingID)
		item.SpriteKey = key
		item.LandmarkName = landmarkName
		item.RelicTitle = FormatRelicTitle(key, landmarkName)
		spec := DeriveRelicBuff(item.FindingID, item.Kind, landmarkName)
		item.BuffName = spec.Name
		item.BuffDesc = spec.Description
		items = append(items, item)
	}
	return items, rows.Err()
}

func loadPlayerActiveBuffs(ctx context.Context, q querier, playerID string, beaconExpiresAt *time.Time, now time.Time) (PlayerActiveBuffs, []domain.SlottedRelicDTO, error) {
	slots, err := loadPlayerSlottedRelics(ctx, q, playerID)
	if err != nil {
		return PlayerActiveBuffs{}, nil, err
	}
	return ComputeActiveBuffs(slots, beaconExpiresAt, now), slots, nil
}

func annotateStructuresInHomeRange(playerID string, structures []domain.StructureDTO) {
	var home *domain.StructureDTO
	for i := range structures {
		if structures[i].Kind == "hut" && structures[i].BuilderID == playerID && structures[i].Status == "active" {
			home = &structures[i]
			break
		}
	}
	if home == nil || home.BuildRadius <= 0 {
		return
	}
	for i := range structures {
		if structures[i].ID == home.ID {
			structures[i].InHomeRange = true
			continue
		}
		if dist, err := geo.GridDistance(home.H3Index, structures[i].H3Index); err == nil && dist <= home.BuildRadius {
			structures[i].InHomeRange = true
		}
	}
}

// UpgradeHomeResponse is returned after upgrading the player's Home Hut tier.
type UpgradeHomeResponse struct {
	HomeStructure   domain.StructureDTO    `json:"home_structure"`
	HomeTier        domain.HomeTierInfoDTO `json:"home_tier"`
	EraScoreGained  int                    `json:"era_score_gained"`
	AvailableRelics []domain.RelicItemDTO  `json:"available_relics"`
	Player          domain.PlayerProfile   `json:"player"`
}

// SlotRelicResponse is returned after placing or swapping a Relic into a Home Hut display slot.
type SlotRelicResponse struct {
	SlottedRelics   []domain.SlottedRelicDTO `json:"slotted_relics"`
	AvailableRelics []domain.RelicItemDTO    `json:"available_relics"`
	Player          domain.PlayerProfile     `json:"player"`
}

// UpgradeHome advances the player's personal Home Hut to the next tier (2..4) within k <= 1.
func (s *StructureService) UpgradeHome(ctx context.Context, playerID string) (UpgradeHomeResponse, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return UpgradeHomeResponse{}, fmt.Errorf("begin upgrade home tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock order: structures -> players -> finding_claims
	var st domain.StructureDTO
	var costRaw, progressRaw []byte
	var parentH3 string
	err = tx.QueryRow(ctx, `
		SELECT st.id::text, st.h3_index, st.faction_id::text, st.builder_id::text, st.kind, st.status,
		       st.cost, st.progress, st.vision_radius, st.build_radius, st.level,
		       st.stored_food, st.last_produced_at, st.created_at, st.completed_at, h.parent_h3
		FROM structures st
		JOIN hexes h ON h.h3_index = st.h3_index
		WHERE st.builder_id = $1 AND st.kind = 'hut'
		FOR UPDATE OF st
	`, playerID).Scan(
		&st.ID, &st.H3Index, &st.FactionID, &st.BuilderID, &st.Kind, &st.Status,
		&costRaw, &progressRaw, &st.VisionRadius, &st.BuildRadius, &st.Level,
		&st.StoredFood, &st.LastProducedAt, &st.CreatedAt, &st.CompletedAt, &parentH3,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UpgradeHomeResponse{}, newAppError(http.StatusForbidden, "home_required", "build your Home Hut first before upgrading")
		}
		return UpgradeHomeResponse{}, fmt.Errorf("lock home hut: %w", err)
	}
	if err := json.Unmarshal(costRaw, &st.Cost); err != nil {
		return UpgradeHomeResponse{}, err
	}
	if err := json.Unmarshal(progressRaw, &st.Progress); err != nil {
		return UpgradeHomeResponse{}, err
	}
	if st.Status != "active" {
		return UpgradeHomeResponse{}, newAppError(http.StatusConflict, "structure_not_active", "Home Hut must be active to upgrade")
	}

	var username string
	var playerResRaw []byte
	var lastH3 *string
	var beaconExpiresAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT username, resources, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END, beacon_buff_expires_at
		FROM players
		WHERE id = $1
		FOR UPDATE
	`, playerID).Scan(&username, &playerResRaw, &lastH3, &beaconExpiresAt)
	if err != nil {
		return UpgradeHomeResponse{}, fmt.Errorf("lock player for home upgrade: %w", err)
	}
	if lastH3 == nil || *lastH3 == "" {
		return UpgradeHomeResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before upgrading your Home Hut")
	}
	dist, err := geo.GridDistance(*lastH3, st.H3Index)
	if err != nil || dist > s.cfg.InteractionRadius {
		return UpgradeHomeResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to your Home Hut to upgrade it")
	}
	if err := authorizeVisibleStructureAction(ctx, tx, playerID, st); err != nil {
		return UpgradeHomeResponse{}, err
	}

	if st.Level >= MaxHomeLevel {
		return UpgradeHomeResponse{}, newAppError(http.StatusConflict, "max_home_level", "Home Hut is already at max Level 4 (Citadel)")
	}
	nextTier := HomeTierSpecFor(st.Level + 1)

	var playerRes domain.Resources
	if err := json.Unmarshal(playerResRaw, &playerRes); err != nil {
		return UpgradeHomeResponse{}, err
	}
	if playerRes.Science < nextTier.ScienceCost {
		return UpgradeHomeResponse{}, newAppError(
			http.StatusBadRequest,
			"insufficient_resources",
			fmt.Sprintf("need %d Science to upgrade to %s", nextTier.ScienceCost, nextTier.Title),
		)
	}

	// Lock unconsumed relics owned by player.
	relicRows, err := tx.Query(ctx, `
		SELECT fc.id::text, f.kind
		FROM finding_claims fc
		JOIN findings f ON f.id = fc.finding_id
		WHERE fc.player_id = $1
		  AND fc.consumed_for IS NULL
		  AND f.kind IN ('ancient_ruin', 'rare_relic')
		ORDER BY fc.claimed_at ASC, f.id ASC
		FOR UPDATE OF fc
	`, playerID)
	if err != nil {
		return UpgradeHomeResponse{}, fmt.Errorf("lock available relics: %w", err)
	}
	var ancients, rares []string
	for relicRows.Next() {
		var cid, kind string
		if err := relicRows.Scan(&cid, &kind); err != nil {
			relicRows.Close()
			return UpgradeHomeResponse{}, err
		}
		if kind == "rare_relic" {
			rares = append(rares, cid)
		} else {
			ancients = append(ancients, cid)
		}
	}
	relicRows.Close()
	if err := relicRows.Err(); err != nil {
		return UpgradeHomeResponse{}, err
	}

	if len(rares) < nextTier.MinRareRelics || len(ancients)+len(rares) < nextTier.RelicCount {
		return UpgradeHomeResponse{}, newAppError(
			http.StatusBadRequest,
			"insufficient_relics",
			fmt.Sprintf("need %d relic(s) (at least %d rare relic) to upgrade to %s", nextTier.RelicCount, nextTier.MinRareRelics, nextTier.Title),
		)
	}

	// Consume required rare relics first, then ancient_ruin, then overflow rare_relic if needed.
	chosen := make([]string, 0, nextTier.RelicCount)
	for i := 0; i < nextTier.MinRareRelics; i++ {
		chosen = append(chosen, rares[i])
	}
	remRare := rares[nextTier.MinRareRelics:]
	needed := nextTier.RelicCount - len(chosen)
	for i := 0; i < len(ancients) && needed > 0; i++ {
		chosen = append(chosen, ancients[i])
		needed--
	}
	for i := 0; i < len(remRare) && needed > 0; i++ {
		chosen = append(chosen, remRare[i])
		needed--
	}

	if _, err := tx.Exec(ctx, `
		UPDATE finding_claims
		SET consumed_for = 'home_upgrade', consumed_at = now()
		WHERE id = ANY($1)
	`, chosen); err != nil {
		return UpgradeHomeResponse{}, fmt.Errorf("consume relics for home upgrade: %w", err)
	}

	newRes := playerRes.Sub(domain.Resources{Science: nextTier.ScienceCost})
	newResRaw, err := json.Marshal(newRes)
	if err != nil {
		return UpgradeHomeResponse{}, err
	}
	beaconActive := beaconExpiresAt != nil && beaconExpiresAt.After(time.Now().UTC())
	eraGain := ApplyBeaconEraBonus(HomeUpgradeEraBonus, beaconActive)

	if _, err := tx.Exec(ctx, `
		UPDATE players
		SET resources = $1, era_score = era_score + $2
		WHERE id = $3
	`, newResRaw, eraGain, playerID); err != nil {
		return UpgradeHomeResponse{}, fmt.Errorf("deduct science for home upgrade: %w", err)
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return UpgradeHomeResponse{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE structures
		SET level = $1, build_radius = $2
		WHERE id = $3
	`, nextTier.Level, nextTier.BuildRadius, st.ID); err != nil {
		return UpgradeHomeResponse{}, fmt.Errorf("update home hut level: %w", err)
	}
	st.Level = nextTier.Level
	st.BuildRadius = nextTier.BuildRadius
	st.Connected = true
	st.InTerritory = true
	st.InHomeRange = true

	ev, err := insertRegionEvent(ctx, tx, parentH3, "HomeUpgraded", map[string]any{
		"structure_id": st.ID,
		"h3_index":     st.H3Index,
		"new_level":    nextTier.Level,
		"title":        nextTier.Title,
		"player_id":    playerID,
		"username":     username,
	})
	if err != nil {
		return UpgradeHomeResponse{}, err
	}

	st.Connected = true
	st.InTerritory = true
	single := []domain.StructureDTO{st}
	if err := attachStructureShares(ctx, tx, playerID, single); err != nil {
		return UpgradeHomeResponse{}, err
	}
	st = single[0]

	availRelics, err := loadPlayerAvailableRelics(ctx, tx, playerID)
	if err != nil {
		return UpgradeHomeResponse{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return UpgradeHomeResponse{}, fmt.Errorf("commit upgrade home tx: %w", err)
	}

	s.bus.Publish(ctx, ev)

	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return UpgradeHomeResponse{}, err
	}

	return UpgradeHomeResponse{
		HomeStructure:   st,
		HomeTier:        *BuildHomeTierInfo(st.Level),
		EraScoreGained:  eraGain,
		AvailableRelics: availRelics,
		Player:          profile,
	}, nil
}

// SlotRelic mounts an unconsumed Relic into Home Hut Display Slot 1 (Lv.3+) or Slot 2 (Lv.4).
func (s *StructureService) SlotRelic(ctx context.Context, playerID string, slotIndex int, findingClaimID string) (SlotRelicResponse, error) {
	if slotIndex != 1 && slotIndex != 2 {
		return SlotRelicResponse{}, newAppError(http.StatusBadRequest, "invalid_slot_index", "slot_index must be 1 or 2")
	}
	if _, err := uuid.Parse(findingClaimID); err != nil {
		return SlotRelicResponse{}, newAppError(http.StatusBadRequest, "invalid_claim_id", "finding_claim_id must be a UUID")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SlotRelicResponse{}, fmt.Errorf("begin slot relic tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock order: structures -> players -> player_relic_slots -> finding_claims
	var hutID, hutH3, hutStatus, parentH3 string
	var hutLevel int
	err = tx.QueryRow(ctx, `
		SELECT st.id::text, st.h3_index, st.status, st.level, h.parent_h3
		FROM structures st
		JOIN hexes h ON h.h3_index = st.h3_index
		WHERE st.builder_id = $1 AND st.kind = 'hut'
		FOR UPDATE OF st
	`, playerID).Scan(&hutID, &hutH3, &hutStatus, &hutLevel, &parentH3)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SlotRelicResponse{}, newAppError(http.StatusForbidden, "home_required", "build your Home Hut first before slotting relics")
		}
		return SlotRelicResponse{}, fmt.Errorf("lock home hut for slotting: %w", err)
	}
	if hutStatus != "active" {
		return SlotRelicResponse{}, newAppError(http.StatusConflict, "structure_not_active", "Home Hut must be active to slot relics")
	}

	requiredLevel := 3
	if slotIndex == 2 {
		requiredLevel = 4
	}
	if hutLevel < requiredLevel {
		return SlotRelicResponse{}, newAppError(
			http.StatusForbidden,
			"slot_locked",
			fmt.Sprintf("upgrade your Home Hut to Level %d to unlock Relic Display Slot #%d", requiredLevel, slotIndex),
		)
	}

	var username string
	var lastH3 *string
	err = tx.QueryRow(ctx, `
		SELECT username, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END
		FROM players
		WHERE id = $1
		FOR UPDATE
	`, playerID).Scan(&username, &lastH3)
	if err != nil {
		return SlotRelicResponse{}, fmt.Errorf("lock player for slotting: %w", err)
	}
	if lastH3 == nil || *lastH3 == "" {
		return SlotRelicResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before slotting relics")
	}
	dist, err := geo.GridDistance(*lastH3, hutH3)
	if err != nil || dist > s.cfg.InteractionRadius {
		return SlotRelicResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to your Home Hut to change Relic Display slots")
	}

	// Check existing slot occupancy & 24h swap cooldown.
	var prevClaimID string
	var prevSlottedAt time.Time
	err = tx.QueryRow(ctx, `
		SELECT finding_claim_id::text, slotted_at
		FROM player_relic_slots
		WHERE player_id = $1 AND slot_index = $2
		FOR UPDATE
	`, playerID, slotIndex).Scan(&prevClaimID, &prevSlottedAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return SlotRelicResponse{}, fmt.Errorf("check existing relic slot: %w", err)
	}
	if err == nil {
		if prevClaimID == findingClaimID {
			return SlotRelicResponse{}, newAppError(http.StatusConflict, "relic_already_slotted", "this Relic is already mounted in that slot")
		}
		if time.Now().UTC().Before(prevSlottedAt.Add(RelicSwapCooldown)) {
			hoursLeft := int(math.Ceil(time.Until(prevSlottedAt.Add(RelicSwapCooldown)).Hours()))
			return SlotRelicResponse{}, newAppError(
				http.StatusTooManyRequests,
				"slot_swap_cooldown",
				fmt.Sprintf("Relic Display Slot #%d can be swapped in %d hour(s)", slotIndex, hoursLeft),
			)
		}
	}

	// Lock and validate target finding_claim.
	var claimPlayerID, findingID, relicKind, relicTitle string
	var consumedFor *string
	err = tx.QueryRow(ctx, `
		SELECT fc.player_id::text, fc.consumed_for, f.id::text, f.kind, f.title
		FROM finding_claims fc
		JOIN findings f ON f.id = fc.finding_id
		WHERE fc.id = $1
		FOR UPDATE OF fc
	`, findingClaimID).Scan(&claimPlayerID, &consumedFor, &findingID, &relicKind, &relicTitle)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SlotRelicResponse{}, newAppError(http.StatusNotFound, "relic_not_found", "claimed relic does not exist")
		}
		return SlotRelicResponse{}, fmt.Errorf("lock finding claim for slotting: %w", err)
	}
	if claimPlayerID != playerID {
		return SlotRelicResponse{}, newAppError(http.StatusNotFound, "relic_not_found", "claimed relic does not belong to you")
	}
	if relicKind != "ancient_ruin" && relicKind != "rare_relic" {
		return SlotRelicResponse{}, newAppError(http.StatusBadRequest, "not_a_relic", "only ancient ruins and rare relics can be slotted")
	}
	if consumedFor != nil {
		return SlotRelicResponse{}, newAppError(http.StatusConflict, "relic_unavailable", "this relic has already been consumed or slotted")
	}

	if prevClaimID != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE finding_claims
			SET consumed_for = NULL, consumed_at = NULL
			WHERE id = $1
		`, prevClaimID); err != nil {
			return SlotRelicResponse{}, fmt.Errorf("release previous slotted relic: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM player_relic_slots
			WHERE player_id = $1 AND slot_index = $2
		`, playerID, slotIndex); err != nil {
			return SlotRelicResponse{}, fmt.Errorf("clear previous relic slot: %w", err)
		}
	}

	spec := DeriveRelicBuff(findingID, relicKind, relicTitle)
	if _, err := tx.Exec(ctx, `
		UPDATE finding_claims
		SET consumed_for = 'relic_slot', consumed_at = now()
		WHERE id = $1
	`, findingClaimID); err != nil {
		return SlotRelicResponse{}, fmt.Errorf("mark relic slotted: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO player_relic_slots (player_id, slot_index, finding_claim_id, relic_kind, relic_title, buff_type, buff_value)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, playerID, slotIndex, findingClaimID, relicKind, relicTitle, spec.Type, spec.Value); err != nil {
		return SlotRelicResponse{}, fmt.Errorf("insert relic slot: %w", err)
	}

	ev, err := insertRegionEvent(ctx, tx, parentH3, "RelicSlotted", map[string]any{
		"structure_id": hutID,
		"h3_index":     hutH3,
		"slot_index":   slotIndex,
		"relic_title":  relicTitle,
		"buff_name":    spec.Name,
		"player_id":    playerID,
		"username":     username,
	})
	if err != nil {
		return SlotRelicResponse{}, err
	}

	slots, err := loadPlayerSlottedRelics(ctx, tx, playerID)
	if err != nil {
		return SlotRelicResponse{}, err
	}
	availRelics, err := loadPlayerAvailableRelics(ctx, tx, playerID)
	if err != nil {
		return SlotRelicResponse{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return SlotRelicResponse{}, fmt.Errorf("commit slot relic tx: %w", err)
	}

	s.bus.Publish(ctx, ev)

	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return SlotRelicResponse{}, err
	}

	return SlotRelicResponse{
		SlottedRelics:   slots,
		AvailableRelics: availRelics,
		Player:          profile,
	}, nil
}
