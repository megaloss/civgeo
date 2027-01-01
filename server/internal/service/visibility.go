package service

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"time"

	"civ-server/internal/domain"
	"civ-server/internal/geo"
)

var regionEventCellFields = []string{"h3_index", "old_h3", "new_h3", "center_h3"}

// regionEventPublicFields is the complete non-location payload whitelist for
// each event type API clients may receive. Actor, structure, finding, job, and
// contributor identifiers are deliberately excluded, even on a visible cell.
var regionEventPublicFields = map[string][]string{
	"MilestoneReached":            {"milestones", "walked_meters"},
	"FindingClaimed":              {"kind", "claim_mode", "title", "sprite_key"},
	"WanderingClaimed":            {"kind", "title"},
	"WeeklyProjectCompleted":      {"title", "era_gained"},
	"WeeklyProjectExpired":        {"title"},
	"TavernVisited":               {"title", "steward_username"},
	"TrailCompleted":              {"coins_gained", "science_gained", "resources_each", "era_gained"},
	"PolderStormStarted":          {"title"},
	"PolderStormResolved":         {"title", "resolution_message"},
	"TechResearched":              {"tech_id", "title", "era"},
	"StructureStarted":            {"kind"},
	"StructureContributed":        {"kind"},
	"StructureCompleted":          {"kind"},
	"StructureUpgradeStarted":     {"kind"},
	"StructureUpgraded":           {"kind", "new_level", "title"},
	"StructureCollected":          {"kind"},
	"AutopilotHarvest":            {"count"},
	"HarvestFestivalStarted":      {},
	"RelicSynthesized":            {"title", "sprite_key"},
	"WonderCompleted":             {"title", "sprite_key"},
	"StructureBlueprintCancelled": {"kind"},
	"StructureDemolished":         {"kind"},
	"StructureSold":               {"kind"},
	"StructureRelocated":          {"kind"},
	"FrontierChartingStarted":     {"kind", "direction"},
	"FrontierExpanded":            {"direction", "new_hex_count", "era_score_gained"},
	"StructureRegressed":          {"kind", "reason"},
	"StructureDecayed":            {"kind", "reason"},
	"HomeUpgraded":                {"new_level", "title"},
	"RelicSlotted":                {"slot_index", "relic_title", "buff_name"},
	"FarmHarvested":               {"food_harvested", "steward_bonus"},
	"GranaryDeposited":            {"food_deposited", "era_gained"},
	"FamineStarted":               {"population"},
}

func knownRegionEventTypes() []string {
	types := make([]string, 0, len(regionEventPublicFields))
	for eventType := range regionEventPublicFields {
		types = append(types, eventType)
	}
	sort.Strings(types)
	return types
}

// loadVisibleWorldCells builds the server-side authorization set for map
// details: recent personal discoveries plus connected active faction vision.
// Internal territory and economy calculations still use the unfiltered set.
func loadVisibleWorldCells(
	ctx context.Context,
	q querier,
	playerID string,
	structures []domain.StructureDTO,
	connectedIDs map[string]bool,
	shroudHours int,
) (map[string]struct{}, error) {
	visible := make(map[string]struct{})
	for _, st := range structures {
		if st.Status != "active" {
			continue
		}
		if !connectedIDs[st.ID] {
			// Keep a stormed Watchtower's own single hex (k=0) visible so players
			// can see the Polder Storm badge explaining why the chain broke.
			if isWatchtowerStormDisabled(st) {
				visible[st.H3Index] = struct{}{}
			}
			continue
		}
		disk, err := geo.GridDisk(st.H3Index, st.VisionRadius)
		if err != nil {
			return nil, fmt.Errorf("structure vision disk: %w", err)
		}
		for _, cell := range disk {
			visible[cell] = struct{}{}
		}
	}

	rows, err := q.Query(ctx, `
		SELECT h3_index
		FROM hex_discoveries
		WHERE player_id = $1
		  AND last_visited_at >= now() - make_interval(hours => $2)
	`, playerID, shroudHours)
	if err != nil {
		return nil, fmt.Errorf("query active personal discoveries: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var cell string
		if err := rows.Scan(&cell); err != nil {
			return nil, err
		}
		visible[cell] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return visible, nil
}

// loadStructureActionVisibility builds the same requester-specific fog set used
// by world responses. It deliberately does not treat GPS proximity as vision.
func loadStructureActionVisibility(ctx context.Context, q querier, playerID string) (map[string]struct{}, error) {
	var factionID string
	var homeStructureID *string
	var beaconExpiresAt *time.Time
	if err := q.QueryRow(ctx, `
		SELECT faction_id::text, home_structure_id::text, beacon_buff_expires_at
		FROM players WHERE id = $1
	`, playerID).Scan(&factionID, &homeStructureID, &beaconExpiresAt); err != nil {
		return nil, fmt.Errorf("load action visibility player: %w", err)
	}
	territory, structures, _, err := loadPlayerTerritory(ctx, q, playerID, factionID, homeStructureID, false)
	if err != nil {
		return nil, err
	}
	buffs, _, err := loadPlayerActiveBuffs(ctx, q, playerID, beaconExpiresAt, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	return loadVisibleWorldCells(ctx, q, playerID, structures, territory.ConnectedIDs, 72+buffs.ShroudMemoryHours)
}

// authorizeVisibleStructureAction rejects serialization or mutation of an
// existing structure whose cell is outside the requester's active vision.
func authorizeVisibleStructureAction(ctx context.Context, q querier, playerID string, target domain.StructureDTO) error {
	return authorizeVisibleCellAction(ctx, q, playerID, target.H3Index)
}

func authorizeVisibleCellAction(ctx context.Context, q querier, playerID, h3Index string) error {
	visible, err := loadStructureActionVisibility(ctx, q, playerID)
	if err != nil {
		return err
	}
	if _, ok := visible[h3Index]; !ok {
		return newAppError(http.StatusForbidden, "structure_hidden", "structure details are outside your active vision")
	}
	return nil
}

// structureActionCellVisible is the non-error form for covered Remote Logistics.
func structureActionCellVisible(ctx context.Context, q querier, playerID string, target domain.StructureDTO) (bool, error) {
	err := authorizeVisibleStructureAction(ctx, q, playerID, target)
	if err == nil {
		return true, nil
	}
	if appErr, ok := err.(*AppError); ok && appErr.Code == "structure_hidden" {
		return false, nil
	}
	return false, err
}

func visibleCellList(cells map[string]struct{}) []string {
	list := make([]string, 0, len(cells))
	for cell := range cells {
		list = append(list, cell)
	}
	return list
}

func intersectVisibleCells(candidates []string, visible map[string]struct{}) []string {
	list := make([]string, 0, len(candidates))
	for _, cell := range candidates {
		if _, ok := visible[cell]; ok {
			list = append(list, cell)
		}
	}
	return list
}

// filterVisibleTerritory removes hidden structure and zone details before API
// serialization. Boundary polygons are omitted when any territory source is
// hidden, because a build-radius polygon can extend beyond active vision.
func filterVisibleTerritory(
	structures []domain.StructureDTO,
	territory domain.TerritoryDTO,
	visible map[string]struct{},
) ([]domain.StructureDTO, domain.TerritoryDTO) {
	filtered := make([]domain.StructureDTO, 0, len(structures))
	visibleIDs := make(map[string]struct{})
	for _, st := range structures {
		if _, ok := visible[st.H3Index]; !ok {
			continue
		}
		filtered = append(filtered, st)
		visibleIDs[st.ID] = struct{}{}
	}

	originalZoneCount := len(territory.Zones)
	rawConnected := make(map[string]bool, originalZoneCount)
	zones := make([]domain.TerritoryZoneDTO, 0, originalZoneCount)
	for _, zone := range territory.Zones {
		rawConnected[zone.StructureID] = zone.Connected
		if _, ok := visibleIDs[zone.StructureID]; !ok {
			continue
		}
		// Zone centers and Android-generated orphan rings describe the whole
		// build disk, not just the visible source cell. Fail closed when any
		// covered cell is outside active vision.
		if zone.BuildRadius > 0 && !territoryZoneFullyVisible(zone, visible) {
			continue
		}
		zones = append(zones, zone)
	}
	territory.Zones = zones
	if len(zones) != originalZoneCount || len(territory.BoundaryGeoJSON) > 0 && !territoryBoundaryFullyVisible(territory, visible) {
		territory.BoundaryGeoJSON = nil
	}
	if territory.HomeStructureID != nil {
		if _, ok := visibleIDs[*territory.HomeStructureID]; !ok {
			territory.HasHome = false
			territory.HomeStructureID = nil
			territory.Zones = []domain.TerritoryZoneDTO{}
			territory.BoundaryGeoJSON = nil
		}
	}
	for i := range filtered {
		if !territory.HasHome {
			filtered[i].Connected = false
		} else if conn, ok := rawConnected[filtered[i].ID]; ok {
			filtered[i].Connected = conn
		}
		filtered[i].InTerritory = visibleTerritoryContainsHex(territory, filtered[i].H3Index)
	}
	return filtered, territory
}

func territoryZoneFullyVisible(zone domain.TerritoryZoneDTO, visible map[string]struct{}) bool {
	if zone.BuildRadius <= 0 {
		return true
	}
	disk, err := geo.GridDisk(zone.CenterH3, zone.BuildRadius)
	if err != nil {
		return false
	}
	for _, cell := range disk {
		if _, ok := visible[cell]; !ok {
			return false
		}
	}
	return true
}

// territoryBoundaryFullyVisible prevents a visible Home/source from exposing
// hidden cells through its larger build-radius polygon. Unknown cells fail closed.
func territoryBoundaryFullyVisible(territory domain.TerritoryDTO, visible map[string]struct{}) bool {
	for _, zone := range territory.Zones {
		if !zone.Connected || zone.Status != "active" || zone.BuildRadius <= 0 {
			continue
		}
		if !territoryZoneFullyVisible(zone, visible) {
			return false
		}
	}
	return true
}

// visibleTerritoryContainsHex evaluates outward-facing territory flags using
// only zones authorized for serialization. Action validation still uses the
// complete server-side territory graph separately.
func visibleTerritoryContainsHex(territory domain.TerritoryDTO, h3Index string) bool {
	if !territory.HasHome || h3Index == "" {
		return false
	}
	for _, zone := range territory.Zones {
		if !zone.Connected || zone.Status != "active" || zone.BuildRadius <= 0 {
			continue
		}
		dist, err := geo.GridDistance(zone.CenterH3, h3Index)
		if err == nil && dist <= zone.BuildRadius {
			return true
		}
	}
	return false
}

func publicRegionEventPayload(eventType string, payload map[string]any) (map[string]any, bool) {
	fields, ok := regionEventPublicFields[eventType]
	if !ok {
		return nil, false
	}
	public := make(map[string]any, len(fields)+len(regionEventCellFields))
	for _, key := range regionEventCellFields {
		if value, exists := payload[key]; exists {
			public[key] = value
		}
	}
	for _, key := range fields {
		if value, exists := payload[key]; exists {
			public[key] = value
		}
	}
	return public, true
}

// filterVisibleRegionEvents drops events tied to any hidden cell and replaces
// every retained payload with its event-type whitelist. Events without an H3
// are returned only to their actor, never broadcast by parent.
func filterVisibleRegionEvents(events []domain.RegionEventDTO, playerID string, visible map[string]struct{}) []domain.RegionEventDTO {
	filtered := make([]domain.RegionEventDTO, 0, len(events))
	for _, ev := range events {
		visibleEvent := true
		hasCell := false
		for _, key := range regionEventCellFields {
			cell, _ := ev.Payload[key].(string)
			if cell == "" {
				continue
			}
			hasCell = true
			if _, ok := visible[cell]; !ok {
				visibleEvent = false
				break
			}
		}
		if !visibleEvent {
			continue
		}
		if !hasCell {
			actor, _ := ev.Payload["player_id"].(string)
			if actor != playerID {
				continue
			}
		}
		public, ok := publicRegionEventPayload(ev.EventType, ev.Payload)
		if !ok {
			continue
		}
		ev.Payload = public
		filtered = append(filtered, ev)
	}
	return filtered
}

// regionEventCursor never advances beyond the last event actually returned.
// An empty page retains the request cursor so later visible rows are not skipped.
func regionEventCursor(sinceSeq int64, events []domain.RegionEventDTO) int64 {
	if len(events) == 0 || events[len(events)-1].Seq <= sinceSeq {
		return sinceSeq
	}
	return events[len(events)-1].Seq
}
