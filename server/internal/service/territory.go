package service

import (
	"context"
	"encoding/json"
	"fmt"

	"civ-server/internal/domain"
	"civ-server/internal/geo"
)

// TerritoryResult holds the pure graph evaluation of a player's Home-connected territory.
type TerritoryResult struct {
	HasHome          bool
	HomeStructureID  *string
	ConnectedIDs     map[string]bool
	StakeIDs         map[string]bool
	ConnectedSources []domain.StructureDTO
	Zones            []domain.TerritoryZoneDTO
}

func isWatchtowerStormDisabled(st domain.StructureDTO) bool {
	return st.Kind == "watchtower" && st.ActiveCalamityID != nil && *st.ActiveCalamityID != ""
}

// EvaluatePlayerTerritory computes which structures belong to the player's connected
// build network starting from their active Home Hut.
func EvaluatePlayerTerritory(
	playerID string,
	homeStructureID *string,
	factionStructures []domain.StructureDTO,
	contributedIDs map[string]bool,
) TerritoryResult {
	res := TerritoryResult{
		HomeStructureID: homeStructureID,
		ConnectedIDs:    make(map[string]bool),
		StakeIDs:        make(map[string]bool),
		Zones:           []domain.TerritoryZoneDTO{},
	}

	homeID := ""
	if homeStructureID != nil {
		homeID = *homeStructureID
	}

	var homeStruct *domain.StructureDTO
	for i := range factionStructures {
		st := factionStructures[i]
		isHome := homeID != "" && st.ID == homeID && st.Kind == "hut" && st.Status == "active"
		isPlayerStake := isHome || (st.Kind != "hut" && contributedIDs[st.ID])
		if isPlayerStake {
			res.StakeIDs[st.ID] = true
		}
		if isHome {
			copySt := st
			homeStruct = &copySt
		}
	}

	if homeStruct != nil {
		res.HasHome = true
		res.ConnectedIDs[homeStruct.ID] = true
		queue := []domain.StructureDTO{*homeStruct}

		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]

			if cur.BuildRadius <= 0 {
				continue
			}

			for _, cand := range factionStructures {
				if (cand.Status != "active" && cand.Status != "upgrading") || res.ConnectedIDs[cand.ID] || !res.StakeIDs[cand.ID] {
					continue
				}
				if isWatchtowerStormDisabled(cand) {
					continue
				}
				dist, err := geo.GridDistance(cur.H3Index, cand.H3Index)
				if err != nil || dist > cur.BuildRadius {
					continue
				}
				res.ConnectedIDs[cand.ID] = true
				queue = append(queue, cand)
			}
		}
	}

	for _, st := range factionStructures {
		if !res.StakeIDs[st.ID] {
			continue
		}
		connected := res.ConnectedIDs[st.ID]
		if connected && (st.Status == "active" || st.Status == "upgrading") && st.BuildRadius > 0 {
			res.ConnectedSources = append(res.ConnectedSources, st)
		}
		if st.Status != "active" {
			continue
		}
		center, err := geo.CellCenter(st.H3Index)
		if err != nil {
			continue
		}
		res.Zones = append(res.Zones, domain.TerritoryZoneDTO{
			StructureID: st.ID,
			Kind:        st.Kind,
			CenterH3:    st.H3Index,
			Center:      center,
			BuildRadius: st.BuildRadius,
			Connected:   connected,
			Status:      st.Status,
		})
	}

	return res
}

// ContainsHex reports whether h3Index falls within any connected source's build radius.
func (r TerritoryResult) ContainsHex(h3Index string) bool {
	if !r.HasHome || h3Index == "" {
		return false
	}
	for _, src := range r.ConnectedSources {
		dist, err := geo.GridDistance(src.H3Index, h3Index)
		if err == nil && dist <= src.BuildRadius {
			return true
		}
	}
	return false
}

// ConnectedCells returns the deduplicated union of H3 hexes inside the player's connected build discs.
func (r TerritoryResult) ConnectedCells() []string {
	if !r.HasHome || len(r.ConnectedSources) == 0 {
		return nil
	}
	seen := make(map[string]struct{})
	for _, src := range r.ConnectedSources {
		disk, err := geo.GridDisk(src.H3Index, src.BuildRadius)
		if err != nil {
			continue
		}
		for _, cell := range disk {
			seen[cell] = struct{}{}
		}
	}
	cells := make([]string, 0, len(seen))
	for cell := range seen {
		cells = append(cells, cell)
	}
	return cells
}

func loadPlayerTerritory(
	ctx context.Context,
	q querier,
	playerID, factionID string,
	homeStructureID *string,
	includeGeoJSON bool,
) (TerritoryResult, []domain.StructureDTO, domain.TerritoryDTO, error) {
	structRows, err := q.Query(ctx, `
		SELECT id::text, h3_index, faction_id::text, builder_id::text, kind, status,
		       cost, progress, vision_radius, build_radius, level, stored_food, last_produced_at,
		       tax_coins_pending, is_for_sale, sale_price_coins, sale_resources_json, sole_funded,
		       created_at, completed_at
		FROM structures
		WHERE faction_id = $1
		ORDER BY created_at ASC
	`, factionID)
	if err != nil {
		return TerritoryResult{}, nil, domain.TerritoryDTO{}, fmt.Errorf("query faction structures: %w", err)
	}
	structures, err := scanStructureRows(structRows)
	structRows.Close()
	if err != nil {
		return TerritoryResult{}, nil, domain.TerritoryDTO{}, err
	}

	// Attach active calamities before BFS so a Watchtower under Polder Storm
	// breaks downstream territory connectivity and faction vision until fixed.
	if err := populateStructureExtras(ctx, q, structures); err != nil {
		return TerritoryResult{}, nil, domain.TerritoryDTO{}, err
	}

	contribRows, err := q.Query(ctx, `
		SELECT structure_id::text
		FROM structure_shares
		WHERE player_id = $1
		  AND (wood + stone + food + granary_food_fed) > 0
	`, playerID)
	if err != nil {
		return TerritoryResult{}, nil, domain.TerritoryDTO{}, fmt.Errorf("query player contributions: %w", err)
	}
	contributedIDs := make(map[string]bool)
	for contribRows.Next() {
		var sid string
		if err := contribRows.Scan(&sid); err != nil {
			contribRows.Close()
			return TerritoryResult{}, nil, domain.TerritoryDTO{}, err
		}
		contributedIDs[sid] = true
	}
	contribRows.Close()
	if err := contribRows.Err(); err != nil {
		return TerritoryResult{}, nil, domain.TerritoryDTO{}, err
	}

	res := EvaluatePlayerTerritory(playerID, homeStructureID, structures, contributedIDs)
	for i := range structures {
		structures[i].Connected = res.ConnectedIDs[structures[i].ID]
		structures[i].InTerritory = res.ContainsHex(structures[i].H3Index)
	}

	dto := domain.TerritoryDTO{
		HasHome:         res.HasHome,
		HomeStructureID: res.HomeStructureID,
		Zones:           res.Zones,
	}

	if includeGeoJSON && res.HasHome {
		cells := res.ConnectedCells()
		if len(cells) > 0 {
			var geoJSON *string
			if err := q.QueryRow(ctx, `
				SELECT ST_AsGeoJSON(ST_SimplifyPreserveTopology(ST_Union(geom), 0.00003))
				FROM hexes
				WHERE h3_index = ANY($1)
			`, cells).Scan(&geoJSON); err != nil {
				return TerritoryResult{}, nil, domain.TerritoryDTO{}, fmt.Errorf("union territory polygon: %w", err)
			}
			if geoJSON != nil && *geoJSON != "" {
				dto.BoundaryGeoJSON = json.RawMessage(*geoJSON)
			}
		}
	}

	return res, structures, dto, nil
}

// clipVisibleTerritoryBoundary computes the strictly active-visible subset of
// connected buildable territory cells (using only structures already in
// visibleStructures) and builds BoundaryGeoJSON solely from those active hexes
// so no fogged or shrouded cell is ever included or crossed.
func clipVisibleTerritoryBoundary(
	ctx context.Context,
	q querier,
	rawZones []domain.TerritoryZoneDTO,
	visibleStructures []domain.StructureDTO,
	visibleTerritory *domain.TerritoryDTO,
	visibleCells map[string]struct{},
) (map[string]struct{}, error) {
	inTerritorySet := make(map[string]struct{})
	if visibleTerritory == nil || !visibleTerritory.HasHome {
		if visibleTerritory != nil {
			visibleTerritory.BoundaryGeoJSON = nil
		}
		return inTerritorySet, nil
	}
	visibleIDs := make(map[string]struct{}, len(visibleStructures))
	for _, st := range visibleStructures {
		visibleIDs[st.ID] = struct{}{}
	}
	for _, zone := range rawZones {
		if !zone.Connected || zone.Status != "active" || zone.BuildRadius <= 0 {
			continue
		}
		if _, ok := visibleIDs[zone.StructureID]; !ok {
			continue
		}
		disk, err := geo.GridDisk(zone.CenterH3, zone.BuildRadius)
		if err != nil {
			continue
		}
		for _, cell := range disk {
			if _, ok := visibleCells[cell]; ok {
				inTerritorySet[cell] = struct{}{}
			}
		}
	}
	if len(inTerritorySet) == 0 {
		visibleTerritory.BoundaryGeoJSON = nil
		return inTerritorySet, nil
	}
	inTerritoryCells := make([]string, 0, len(inTerritorySet))
	for cell := range inTerritorySet {
		inTerritoryCells = append(inTerritoryCells, cell)
	}
	var geoJSON *string
	if err := q.QueryRow(ctx, `
		SELECT ST_AsGeoJSON(ST_SimplifyPreserveTopology(ST_Union(geom), 0.00003))
		FROM hexes
		WHERE h3_index = ANY($1)
	`, inTerritoryCells).Scan(&geoJSON); err != nil {
		return nil, fmt.Errorf("union clipped visible territory polygon: %w", err)
	}
	if geoJSON != nil && *geoJSON != "" {
		visibleTerritory.BoundaryGeoJSON = json.RawMessage(*geoJSON)
	} else {
		visibleTerritory.BoundaryGeoJSON = nil
	}
	return inTerritorySet, nil
}

// populateStructureTerritoryAndShares computes Connected, InTerritory, Steward/share
// fields, and InHomeRange on a single StructureDTO before returning it from mutations.
func populateStructureTerritoryAndShares(
	ctx context.Context,
	q querier,
	playerID, factionID string,
	homeID *string,
	st *domain.StructureDTO,
) error {
	terr, _, _, err := loadPlayerTerritory(ctx, q, playerID, factionID, homeID, false)
	if err != nil {
		return err
	}
	st.Connected = terr.ConnectedIDs[st.ID]
	st.InTerritory = terr.ContainsHex(st.H3Index)
	single := []domain.StructureDTO{*st}
	if err := attachStructureShares(ctx, q, playerID, single); err != nil {
		return err
	}
	if err := populateWarehouseLockers(ctx, q, playerID, single); err != nil {
		return err
	}
	if err := populateStructureExtras(ctx, q, single); err != nil {
		return err
	}
	annotateStructuresInHomeRange(playerID, single)
	*st = single[0]
	return nil
}
