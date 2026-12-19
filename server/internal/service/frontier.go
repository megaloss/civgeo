package service

import (
	"context"
	"fmt"
	"math"

	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	FrontierRimDiskK      = 3
	ExpansionHalfSpanLat  = 0.0090
	ExpansionHalfSpanLon  = 0.0145
)

// ExpansionBBox represents a WGS84 bounding box for a ~2x2 km sector import.
type ExpansionBBox struct {
	MinLat float64
	MinLon float64
	MaxLat float64
	MaxLon float64
}

// ExpansionPlan describes the target sector bounding box and cardinal direction for a frontier trigger.
type ExpansionPlan struct {
	CenterH3  string
	Direction string
	BBox      ExpansionBBox
}

// BBoxesOverlap reports whether two WGS84 bounding boxes share interior/boundary area.
func BBoxesOverlap(a, b ExpansionBBox) bool {
	return a.MinLat <= b.MaxLat && a.MaxLat >= b.MinLat &&
		a.MinLon <= b.MaxLon && a.MaxLon >= b.MinLon
}

// CompassDirection maps a lat/lon offset vector (dLat, dLon) to an 8-way cardinal label.
func CompassDirection(dLat, dLon float64) string {
	if dLat == 0 && dLon == 0 {
		return "Frontier"
	}
	deg := math.Atan2(dLon, dLat) * 180.0 / math.Pi
	if deg < 0 {
		deg += 360.0
	}
	dirs := []string{"North", "Northeast", "East", "Southeast", "South", "Southwest", "West", "Northwest"}
	idx := int(math.Floor((deg+22.5)/45.0)) % 8
	return dirs[idx]
}

// ComputeFrontierExpansion computes a ~2x2 km expansion bounding box shifted toward missing GridDisk(cell, 3) neighbors.
func ComputeFrontierExpansion(centerH3 string, existingCells map[string]struct{}) (ExpansionPlan, bool) {
	origin, err := geo.CellCenter(centerH3)
	if err != nil {
		return ExpansionPlan{}, false
	}
	disk, err := geo.GridDisk(centerH3, FrontierRimDiskK)
	if err != nil {
		return ExpansionPlan{}, false
	}

	var sumDLat, sumDLon float64
	missingCount := 0
	for _, cell := range disk {
		if _, ok := existingCells[cell]; ok {
			continue
		}
		pt, cErr := geo.CellCenter(cell)
		if cErr != nil {
			continue
		}
		sumDLat += pt.Lat - origin.Lat
		sumDLon += pt.Lon - origin.Lon
		missingCount++
	}
	if missingCount == 0 {
		return ExpansionPlan{}, false
	}

	avgDLat := sumDLat / float64(missingCount)
	avgDLon := sumDLon / float64(missingCount)
	norm := math.Hypot(avgDLat, avgDLon)
	var uLat, uLon float64
	if norm > 1e-12 {
		uLat = avgDLat / norm
		uLon = avgDLon / norm
	}

	sectorCenterLat := origin.Lat + ExpansionHalfSpanLat*uLat
	sectorCenterLon := origin.Lon + ExpansionHalfSpanLon*uLon

	return ExpansionPlan{
		CenterH3:  centerH3,
		Direction: CompassDirection(uLat, uLon),
		BBox: ExpansionBBox{
			MinLat: sectorCenterLat - ExpansionHalfSpanLat,
			MinLon: sectorCenterLon - ExpansionHalfSpanLon,
			MaxLat: sectorCenterLat + ExpansionHalfSpanLat,
			MaxLon: sectorCenterLon + ExpansionHalfSpanLon,
		},
	}, true
}

// EnsureFrontierFlagsPopulated backfills hexes.is_frontier on startup if no hexes are flagged yet.
func EnsureFrontierFlagsPopulated(ctx context.Context, pool *pgxpool.Pool) error {
	var flagged int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM hexes WHERE is_frontier = TRUE`).Scan(&flagged); err != nil {
		return fmt.Errorf("check frontier flags: %w", err)
	}
	if flagged > 0 {
		return nil
	}

	rows, err := pool.Query(ctx, `SELECT region_id, h3_index FROM hexes`)
	if err != nil {
		return fmt.Errorf("load hexes for frontier backfill: %w", err)
	}
	byRegion := make(map[string]map[string]struct{})
	for rows.Next() {
		var regionID, h3Idx string
		if err := rows.Scan(&regionID, &h3Idx); err != nil {
			rows.Close()
			return err
		}
		if byRegion[regionID] == nil {
			byRegion[regionID] = make(map[string]struct{})
		}
		byRegion[regionID][h3Idx] = struct{}{}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin frontier backfill tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for regionID, cells := range byRegion {
		frontier := make([]string, 0)
		for cell := range cells {
			disk, dErr := geo.GridDisk(cell, FrontierRimDiskK)
			if dErr != nil {
				continue
			}
			for _, nb := range disk {
				if _, ok := cells[nb]; !ok {
					frontier = append(frontier, cell)
					break
				}
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE hexes
			SET is_frontier = (h3_index = ANY($1))
			WHERE region_id = $2
		`, frontier, regionID); err != nil {
			return fmt.Errorf("update frontier flags for region %s: %w", regionID, err)
		}
	}

	return tx.Commit(ctx)
}

func maybeEnqueueFrontierExpansion(
	ctx context.Context,
	tx querier,
	st domain.StructureDTO,
	parentH3, playerID, username string,
) (*eventbus.Event, error) {
	if st.Kind != "watchtower" && st.Kind != "outpost" {
		return nil, nil
	}

	var isFrontier bool
	var regionSlug string
	if err := tx.QueryRow(ctx, `
		SELECT is_frontier, region_id
		FROM hexes
		WHERE h3_index = $1
	`, st.H3Index).Scan(&isFrontier, &regionSlug); err != nil {
		return nil, fmt.Errorf("check structure frontier hex: %w", err)
	}
	if !isFrontier {
		return nil, nil
	}

	disk, err := geo.GridDisk(st.H3Index, FrontierRimDiskK)
	if err != nil {
		return nil, fmt.Errorf("frontier disk: %w", err)
	}
	existingRows, err := tx.Query(ctx, `
		SELECT h3_index
		FROM hexes
		WHERE region_id = $1 AND h3_index = ANY($2)
	`, regionSlug, disk)
	if err != nil {
		return nil, fmt.Errorf("query frontier neighborhood: %w", err)
	}
	existingSet := make(map[string]struct{}, len(disk))
	for existingRows.Next() {
		var h3Idx string
		if err := existingRows.Scan(&h3Idx); err != nil {
			existingRows.Close()
			return nil, err
		}
		existingSet[h3Idx] = struct{}{}
	}
	existingRows.Close()
	if err := existingRows.Err(); err != nil {
		return nil, err
	}

	plan, ok := ComputeFrontierExpansion(st.H3Index, existingSet)
	if !ok {
		return nil, nil
	}

	var duplicate bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM map_expansion_jobs
			WHERE region_slug = $1
			  AND status IN ('pending', 'running')
			  AND bbox_min_lat <= $2
			  AND bbox_max_lat >= $3
			  AND bbox_min_lon <= $4
			  AND bbox_max_lon >= $5
		)
	`, regionSlug, plan.BBox.MaxLat, plan.BBox.MinLat, plan.BBox.MaxLon, plan.BBox.MinLon).Scan(&duplicate); err != nil {
		return nil, fmt.Errorf("check overlapping expansion jobs: %w", err)
	}
	if duplicate {
		return nil, nil
	}

	var jobID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO map_expansion_jobs (
			triggered_by_structure_id, region_slug, center_h3, direction,
			bbox_min_lat, bbox_min_lon, bbox_max_lat, bbox_max_lon
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id
	`, st.ID, regionSlug, plan.CenterH3, plan.Direction,
		plan.BBox.MinLat, plan.BBox.MinLon, plan.BBox.MaxLat, plan.BBox.MaxLon,
	).Scan(&jobID); err != nil {
		return nil, fmt.Errorf("insert map expansion job: %w", err)
	}

	ev, err := insertRegionEvent(ctx, tx, parentH3, "FrontierChartingStarted", map[string]any{
		"job_id":       jobID,
		"structure_id": st.ID,
		"h3_index":     st.H3Index,
		"kind":         st.Kind,
		"direction":    plan.Direction,
		"player_id":    playerID,
		"username":     username,
	})
	if err != nil {
		return nil, err
	}
	return &ev, nil
}
