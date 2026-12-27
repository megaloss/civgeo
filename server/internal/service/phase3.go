package service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"math/rand"
	"net/http"
	"sort"
	"time"

	"civ-server/internal/domain"
	"civ-server/internal/geo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	TrailDuration          = 90 * time.Minute
	TrailRewardCoins       = 20
	TrailRewardScience     = 12
	TrailRewardEra         = 20
	TrailRewardEachRes     = 10
	StormCooldownDuration  = 24 * time.Hour
	StormWeekendCooldown   = 6 * time.Hour
	StormTTL               = 48 * time.Hour
	StormMaxActiveWeekday  = 1
	StormMaxActiveWeekend  = 3
	StormMaxActiveFaction  = 3
	StormRewardCoins       = 15
	StormRewardEra         = 15
	StormStewardBonusFood  = 15
)

// CalamityScheduleForTime scales calamity frequency for weekends vs working days in Europe/Amsterdam time.
func CalamityScheduleForTime(now time.Time) (cooldown time.Duration, maxActive int) {
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		loc = time.FixedZone("CET", 3600)
	}
	wd := now.In(loc).Weekday()
	if wd == time.Saturday || wd == time.Sunday {
		return StormWeekendCooldown, StormMaxActiveWeekend
	}
	return StormCooldownDuration, StormMaxActiveWeekday
}

type calamityChoice struct {
	Kind  string
	Title string
}

func PickCalamityForStructure(structureKind string, seed int64) (calamityKind, title string) {
	choices := map[string][]calamityChoice{
		"academy": {
			{Kind: "lice_outbreak", Title: "Royal Head Lice Outbreak"},
			{Kind: "ink_gremlins", Title: "Runaway Ink Gremlins"},
		},
		"farm": {
			{Kind: "locust_swarm", Title: "Hungry Polder Locusts"},
			{Kind: "cabbage_gnomes", Title: "Cabbage-Stealing Gnomes"},
		},
		"workshop": {
			{Kind: "beaver_dam", Title: "Beaver Dam in the Waterwheel"},
			{Kind: "gale_sails", Title: "Gale-Twisted Sails"},
		},
		"harbor": {
			{Kind: "duck_blockade", Title: "Grumpy Duck Blockade"},
			{Kind: "driftwood_jam", Title: "Driftwood Lock Jam"},
		},
		"watchtower": {
			{Kind: "polder_storm", Title: "Polder Storm"},
		},
		"power_plant": {
			{Kind: "lightning_gremlins", Title: "Lightning Gremlins"},
			{Kind: "boiler_jam", Title: "Sooty Boiler Jam"},
		},
	}
	list := choices[structureKind]
	if len(list) == 0 {
		return "polder_storm", "Polder Storm"
	}
	idx := int(seed % int64(len(list)))
	if idx < 0 {
		idx = -idx
	}
	return list[idx].Kind, list[idx].Title
}

// CalamityResolutionMessage returns a funny fairy-tale story explaining how the player fixed the calamity.
func CalamityResolutionMessage(calamityKind string) string {
	switch calamityKind {
	case "lice_outbreak":
		return "Combed every royal curl with chamomile tea & rosemary soap — the students are itchy no more!"
	case "ink_gremlins":
		return "Lured the runaway ink gremlins back into a corked jar with shiny sugar cubes!"
	case "locust_swarm":
		return "Rattled copper pots and summoned a choir of hungry polder frogs to chase off the locusts!"
	case "cabbage_gnomes":
		return "Baked a warm honey pie — the gnomes returned every cabbage and promised to behave!"
	case "beaver_dam":
		return "Negotiated a relocation deal with the beavers using three prime birch branches!"
	case "gale_sails":
		return "Re-knotted the windmill ropes and folded the sails before the next gust could blow!"
	case "duck_blockade":
		return "Signed a historic breadcrumb peace treaty — the grumpy ducks waddled aside in salute!"
	case "driftwood_jam":
		return "Hauled tangled logs and soggy reeds out of the canal lock with a heroic tug!"
	case "lightning_gremlins":
		return "Grounded the mischievous Lightning Gremlins inside a copper teapot and restarted the dynamos!"
	case "boiler_jam":
		return "Swept the chimney flue clean and tossed in fresh kindling — steam pressure is roaring again!"
	default:
		return "Boarded the shutters, braced the timbers, and weathered the Polder Storm like a legend!"
	}
}

type trailCandidate struct {
	H3Index     string
	TerrainType string
	Lat         float64
	Lon         float64
}

// ResolveStormResponse is returned after clearing an active fairy-tale calamity.
type ResolveStormResponse struct {
	StormID           string               `json:"storm_id"`
	Title             string               `json:"title"`
	CalamityKind      string               `json:"calamity_kind,omitempty"`
	ResolutionMessage string               `json:"resolution_message,omitempty"`
	CoinsGained       int                  `json:"coins_gained"`
	EraScoreGained    int                  `json:"era_score_gained"`
	StewardBonusFood  int                  `json:"steward_bonus_food"`
	Player           domain.PlayerProfile `json:"player"`
}

func trailTerrainScore(t string) int {
	switch t {
	case "park":
		return 3
	case "forest":
		return 2
	case "farmland":
		return 1
	default:
		return 0
	}
}

func bearingDeg(lat1, lon1, lat2, lon2 float64) float64 {
	rad := math.Pi / 180.0
	p1 := lat1 * rad
	p2 := lat2 * rad
	dl := (lon2 - lon1) * rad
	y := math.Sin(dl) * math.Cos(p2)
	x := math.Cos(p1)*math.Sin(p2) - math.Sin(p1)*math.Cos(p2)*math.Cos(dl)
	deg := math.Atan2(y, x) * (180.0 / math.Pi)
	if deg < 0 {
		deg += 360.0
	}
	return deg
}

func signedAngleDiffDeg(base, target float64) float64 {
	d := math.Mod(target-base+540.0, 360.0) - 180.0
	return d
}

func bfsPaths(start string, allowed map[string]trailCandidate) (map[string]int, map[string]string) {
	dist := map[string]int{start: 0}
	parent := map[string]string{}
	queue := []string{start}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		d := dist[cur]
		nbs, err := geo.GridDisk(cur, 1)
		if err != nil {
			continue
		}
		sort.Strings(nbs)
		for _, nb := range nbs {
			if nb == cur {
				continue
			}
			if _, ok := allowed[nb]; !ok {
				continue
			}
			if _, seen := dist[nb]; seen {
				continue
			}
			dist[nb] = d + 1
			parent[nb] = cur
			queue = append(queue, nb)
		}
	}
	return dist, parent
}

func reconstructBFSChain(from, to string, parent map[string]string) []string {
	if from == to {
		return []string{from}
	}
	if _, ok := parent[to]; !ok {
		return nil
	}
	var rev []string
	cur := to
	for {
		rev = append(rev, cur)
		if cur == from {
			break
		}
		p, ok := parent[cur]
		if !ok {
			return nil
		}
		cur = p
	}
	out := make([]string, len(rev))
	for i := range rev {
		out[i] = rev[len(rev)-1-i]
	}
	return out
}

func findTrailAnchor(startH3 string, candMap map[string]trailCandidate) (trailCandidate, bool) {
	if c, ok := candMap[startH3]; ok {
		return c, true
	}
	keys := make([]string, 0, len(candMap))
	for k := range candMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		d, err := geo.GridDistance(startH3, k)
		if err == nil && d <= 1 {
			return candMap[k], true
		}
	}
	return trailCandidate{}, false
}

// SelectTrailLoop picks 3 distinct beacons deterministically (seed 0) forming a curved clockwise
// or counter-clockwise loop over the BFS-connected public-path component anchored within k <= 1 of
// startH3, and returns the waypoints alongside the connected polyline route_points (anchor -> B1 -> B2 -> B3).
func SelectTrailLoop(startH3 string, candidates []trailCandidate) ([]domain.TrailWaypointDTO, []domain.LatLng) {
	return SelectTrailLoopWithSeed(startH3, candidates, 0)
}

// SelectTrailLoopWithSeed behaves like SelectTrailLoop, except a non-zero seed randomizes the
// preferred bearing, loop direction (CW/CCW), and choice among top valid loops.
func SelectTrailLoopWithSeed(startH3 string, candidates []trailCandidate, seed int64) ([]domain.TrailWaypointDTO, []domain.LatLng) {
	if len(candidates) == 0 {
		return nil, nil
	}
	var rng *rand.Rand
	prefBearing := 0.0
	if seed != 0 {
		rng = rand.New(rand.NewSource(seed))
		prefBearing = rng.Float64() * 360.0
	}
	candMap := make(map[string]trailCandidate, len(candidates))
	for _, c := range candidates {
		candMap[c.H3Index] = c
	}
	anchor, ok := findTrailAnchor(startH3, candMap)
	if !ok {
		return nil, nil
	}

	anchorDist, anchorParent := bfsPaths(anchor.H3Index, candMap)
	comp := make(map[string]trailCandidate, len(anchorDist))
	compList := make([]trailCandidate, 0, len(anchorDist))
	for h := range anchorDist {
		c := candMap[h]
		comp[h] = c
		if h != anchor.H3Index {
			compList = append(compList, c)
		}
	}
	if len(compList) < 3 {
		return nil, nil
	}
	sort.Slice(compList, func(i, j int) bool {
		return compList[i].H3Index < compList[j].H3Index
	})

	type loopChoice struct {
		b1, b2, b3 trailCandidate
		score      float64
	}

	searchLoop := func(
		b1Min, b1Max int,
		b2Min, b2Max int,
		b2AngMin, b2AngMax float64,
		b3Min, b3Max int,
		b3AngMin, b3AngMax float64,
	) *loopChoice {
		var b1Pool []trailCandidate
		for _, c := range compList {
			d := anchorDist[c.H3Index]
			if d >= b1Min && d <= b1Max {
				b1Pool = append(b1Pool, c)
			}
		}
		if len(b1Pool) == 0 {
			return nil
		}
		if rng != nil {
			b1Jitter := make(map[string]float64, len(b1Pool))
			for _, c := range b1Pool {
				angDiff := math.Abs(signedAngleDiffDeg(prefBearing, bearingDeg(anchor.Lat, anchor.Lon, c.Lat, c.Lon)))
				b1Jitter[c.H3Index] = float64(trailTerrainScore(c.TerrainType))*60.0 -
					angDiff*1.2 -
					math.Abs(float64(anchorDist[c.H3Index])-5.0)*10.0 +
					rng.Float64()*80.0
			}
			sort.Slice(b1Pool, func(i, j int) bool {
				si, sj := b1Jitter[b1Pool[i].H3Index], b1Jitter[b1Pool[j].H3Index]
				if si != sj {
					return si > sj
				}
				return b1Pool[i].H3Index < b1Pool[j].H3Index
			})
			if len(b1Pool) > 14 {
				b1Pool = b1Pool[:14]
			}
		} else {
			sort.Slice(b1Pool, func(i, j int) bool {
				ti, tj := trailTerrainScore(b1Pool[i].TerrainType), trailTerrainScore(b1Pool[j].TerrainType)
				if ti != tj {
					return ti > tj
				}
				di := math.Abs(float64(anchorDist[b1Pool[i].H3Index]) - 5.0)
				dj := math.Abs(float64(anchorDist[b1Pool[j].H3Index]) - 5.0)
				if di != dj {
					return di < dj
				}
				return b1Pool[i].H3Index < b1Pool[j].H3Index
			})
			if len(b1Pool) > 10 {
				b1Pool = b1Pool[:10]
			}
		}

		sides := []float64{1.0, -1.0}
		if rng != nil && rng.Intn(2) == 1 {
			sides[0], sides[1] = -1.0, 1.0
		}

		var best *loopChoice
		var loopCandidates []loopChoice
		for _, b1 := range b1Pool {
			baseAng := bearingDeg(anchor.Lat, anchor.Lon, b1.Lat, b1.Lon)
			b1Dist, _ := bfsPaths(b1.H3Index, comp)
			for _, side := range sides {
				var b2Best *trailCandidate
				b2BestScore := -1e9
				for i := range compList {
					c := compList[i]
					if c.H3Index == b1.H3Index {
						continue
					}
					d := b1Dist[c.H3Index]
					if d < b2Min || d > b2Max {
						continue
					}
					ang := side * signedAngleDiffDeg(baseAng, bearingDeg(anchor.Lat, anchor.Lon, c.Lat, c.Lon))
					if ang < b2AngMin || ang > b2AngMax {
						continue
					}
					sc := float64(trailTerrainScore(c.TerrainType))*80.0 -
						math.Abs(ang-65.0)*1.5 -
						math.Abs(float64(d)-7.0)*12.0 +
						float64(anchorDist[c.H3Index])*6.0
					if rng != nil {
						sc += rng.Float64() * 90.0
					}
					if sc > b2BestScore {
						b2BestScore = sc
						cc := c
						b2Best = &cc
					}
				}
				if b2Best == nil {
					continue
				}
				b2Dist, _ := bfsPaths(b2Best.H3Index, comp)
				for i := range compList {
					b3 := compList[i]
					if b3.H3Index == b1.H3Index || b3.H3Index == b2Best.H3Index {
						continue
					}
					d := b2Dist[b3.H3Index]
					if d < b3Min || d > b3Max {
						continue
					}
					ang := side * signedAngleDiffDeg(baseAng, bearingDeg(anchor.Lat, anchor.Lon, b3.Lat, b3.Lon))
					if ang < b3AngMin || ang > b3AngMax {
						continue
					}
					endMeters := geo.HaversineMeters(anchor.Lat, anchor.Lon, b3.Lat, b3.Lon)
					sc := float64(trailTerrainScore(b1.TerrainType)+trailTerrainScore(b2Best.TerrainType)+trailTerrainScore(b3.TerrainType))*70.0 +
						b2BestScore*0.4 -
						math.Abs(ang-125.0)*1.2 -
						math.Abs(endMeters-300.0)*0.8 -
						math.Abs(float64(d)-4.5)*10.0
					if rng != nil {
						sc += rng.Float64() * 90.0
						loopCandidates = append(loopCandidates, loopChoice{b1: b1, b2: *b2Best, b3: b3, score: sc})
					} else if best == nil || sc > best.score {
						best = &loopChoice{b1: b1, b2: *b2Best, b3: b3, score: sc}
					}
				}
			}
		}
		if rng != nil && len(loopCandidates) > 0 {
			sort.Slice(loopCandidates, func(i, j int) bool { return loopCandidates[i].score > loopCandidates[j].score })
			topK := len(loopCandidates)
			if topK > 8 {
				topK = 8
			}
			chosen := loopCandidates[rng.Intn(topK)]
			return &chosen
		}
		return best
	}

	picked := searchLoop(4, 6, 5, 9, 40, 90, 3, 6, 95, 155)
	if picked == nil {
		picked = searchLoop(2, 8, 3, 10, 25, 115, 2, 8, 75, 175)
	}

	var chosen []trailCandidate
	if picked != nil {
		chosen = []trailCandidate{picked.b1, picked.b2, picked.b3}
	} else {
		// Last-resort spread selection inside the connected component.
		chosen = make([]trailCandidate, 0, 3)
		for len(chosen) < 3 {
			var best *trailCandidate
			bestScore := -1.0
			for i := range compList {
				cand := compList[i]
				dup := false
				minDist := 1e9
				for _, prev := range chosen {
					if prev.H3Index == cand.H3Index {
						dup = true
						break
					}
					d := geo.HaversineMeters(prev.Lat, prev.Lon, cand.Lat, cand.Lon)
					if d < minDist {
						minDist = d
					}
				}
				if dup {
					continue
				}
				sc := float64(trailTerrainScore(cand.TerrainType)) * 120.0
				if len(chosen) == 0 {
					sc += float64(anchorDist[cand.H3Index]) * 20.0
				} else {
					sc += minDist
				}
				if sc > bestScore {
					bestScore = sc
					c := cand
					best = &c
				}
			}
			if best == nil {
				break
			}
			chosen = append(chosen, *best)
		}
	}

	if len(chosen) < 3 {
		return nil, nil
	}

	labels := []string{"Northlight Beacon", "Polder Cairn", "Wayfarer's Post"}
	out := make([]domain.TrailWaypointDTO, len(chosen))
	for i, c := range chosen {
		out[i] = domain.TrailWaypointDTO{
			Step:    i + 1,
			H3Index: c.H3Index,
			Label:   labels[i%len(labels)],
			Lat:     c.Lat,
			Lon:     c.Lon,
		}
	}

	// Build shortest connected BFS polyline: anchor -> B1 -> B2 -> B3.
	chain := reconstructBFSChain(anchor.H3Index, chosen[0].H3Index, anchorParent)
	_, b1Parent := bfsPaths(chosen[0].H3Index, comp)
	if seg := reconstructBFSChain(chosen[0].H3Index, chosen[1].H3Index, b1Parent); len(seg) > 1 {
		chain = append(chain, seg[1:]...)
	}
	_, b2Parent := bfsPaths(chosen[1].H3Index, comp)
	if seg := reconstructBFSChain(chosen[1].H3Index, chosen[2].H3Index, b2Parent); len(seg) > 1 {
		chain = append(chain, seg[1:]...)
	}

	routePoints := make([]domain.LatLng, 0, len(chain))
	for _, h := range chain {
		if c, exists := comp[h]; exists {
			routePoints = append(routePoints, domain.LatLng{Lat: c.Lat, Lon: c.Lon})
		}
	}
	return out, routePoints
}

// SelectTrailWaypoints preserves compatibility by returning only waypoints from SelectTrailLoop.
func SelectTrailWaypoints(startH3 string, candidates []trailCandidate) []domain.TrailWaypointDTO {
	wps, _ := SelectTrailLoop(startH3, candidates)
	return wps
}

func loadActiveTrail(ctx context.Context, q querier, playerID string, now time.Time) (*domain.ExpeditionTrailDTO, error) {
	var t domain.ExpeditionTrailDTO
	var rawWP, rawRoute []byte
	err := q.QueryRow(ctx, `
		SELECT id::text, status, waypoints, COALESCE(route_points, '[]'::jsonb), current_step, started_at, expires_at, completed_at,
		       reward_coins, reward_science, reward_era
		FROM expedition_trails
		WHERE player_id = $1 AND status = 'active' AND expires_at > $2
		ORDER BY started_at DESC
		LIMIT 1
	`, playerID, now).Scan(
		&t.ID, &t.Status, &rawWP, &rawRoute, &t.CurrentStep, &t.StartedAt, &t.ExpiresAt, &t.CompletedAt,
		&t.RewardCoins, &t.RewardScience, &t.RewardEra,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(rawWP, &t.Waypoints); err != nil {
		return nil, err
	}
	if len(rawRoute) > 0 {
		if err := json.Unmarshal(rawRoute, &t.RoutePoints); err != nil {
			return nil, err
		}
	}
	return &t, nil
}

// StartExpeditionTrail starts a 3-beacon sequential walking loop around the player's verified position.
func (s *WorldService) StartExpeditionTrail(ctx context.Context, playerID string) (domain.ExpeditionTrailDTO, error) {
	now := time.Now().UTC()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.ExpeditionTrailDTO{}, err
	}
	defer tx.Rollback(ctx)

	var lastH3 *string
	var lastLat, lastLon *float64
	if err := tx.QueryRow(ctx, `
		SELECT CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END,
		       CASE WHEN `+freshVerifiedLocationSQL+` THEN last_lat ELSE NULL END,
		       CASE WHEN `+freshVerifiedLocationSQL+` THEN last_lon ELSE NULL END
		FROM players WHERE id = $1 FOR UPDATE
	`, playerID).Scan(&lastH3, &lastLat, &lastLon); err != nil {
		return domain.ExpeditionTrailDTO{}, err
	}
	if lastH3 == nil || *lastH3 == "" || lastLat == nil || lastLon == nil {
		return domain.ExpeditionTrailDTO{}, newAppError(http.StatusBadRequest, "location_required", "send a verified location before starting a trail")
	}

	_, _ = tx.Exec(ctx, `
		UPDATE expedition_trails SET status = 'expired'
		WHERE player_id = $1 AND status = 'active' AND expires_at <= $2
	`, playerID, now)

	if existing, err := loadActiveTrail(ctx, tx, playerID, now); err != nil {
		return domain.ExpeditionTrailDTO{}, err
	} else if existing != nil {
		return domain.ExpeditionTrailDTO{}, newAppError(http.StatusConflict, "trail_already_active", "you already have an active expedition trail")
	}

	var hasPathGraph bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public_path_nodes)`).Scan(&hasPathGraph); err != nil {
		return domain.ExpeditionTrailDTO{}, err
	}

	var waypoints []domain.TrailWaypointDTO
	var routePoints []domain.LatLng
	if hasPathGraph {
		minLat := *lastLat - graphBBoxLatDelta
		maxLat := *lastLat + graphBBoxLatDelta
		minLon := *lastLon - graphBBoxLonDelta
		maxLon := *lastLon + graphBBoxLonDelta
		nRows, err := tx.Query(ctx, `
			SELECT n.osm_node_id, n.lat, n.lon, n.h3_index, COALESCE(h.terrain_type, 'urban')
			FROM public_path_nodes n
			LEFT JOIN hexes h ON h.h3_index = n.h3_index
			WHERE n.lat BETWEEN $1 AND $2
			  AND n.lon BETWEEN $3 AND $4
		`, minLat, maxLat, minLon, maxLon)
		if err != nil {
			return domain.ExpeditionTrailDTO{}, err
		}
		nodes := make(map[int64]pathNode)
		nodeIDs := make([]int64, 0)
		for nRows.Next() {
			var n pathNode
			if err := nRows.Scan(&n.ID, &n.Lat, &n.Lon, &n.H3Index, &n.TerrainType); err != nil {
				nRows.Close()
				return domain.ExpeditionTrailDTO{}, err
			}
			nodes[n.ID] = n
			nodeIDs = append(nodeIDs, n.ID)
		}
		nRows.Close()
		if err := nRows.Err(); err != nil {
			return domain.ExpeditionTrailDTO{}, err
		}

		var edges []pathEdge
		if len(nodeIDs) >= 4 {
			eRows, err := tx.Query(ctx, `
				SELECT from_node_id, to_node_id, length_m, coords
				FROM public_path_edges
				WHERE from_node_id = ANY($1) AND to_node_id = ANY($1)
			`, nodeIDs)
			if err != nil {
				return domain.ExpeditionTrailDTO{}, err
			}
			for eRows.Next() {
				var e pathEdge
				var rawCoords []byte
				if err := eRows.Scan(&e.From, &e.To, &e.LengthM, &rawCoords); err != nil {
					eRows.Close()
					return domain.ExpeditionTrailDTO{}, err
				}
				var pairs [][]float64
				if err := json.Unmarshal(rawCoords, &pairs); err == nil {
					e.Coords = make([]domain.LatLng, 0, len(pairs))
					for _, p := range pairs {
						if len(p) >= 2 {
							e.Coords = append(e.Coords, domain.LatLng{Lat: p[0], Lon: p[1]})
						}
					}
				}
				edges = append(edges, e)
			}
			eRows.Close()
			if err := eRows.Err(); err != nil {
				return domain.ExpeditionTrailDTO{}, err
			}
		}

		routeSeed := rand.Int63() | 1
		waypoints, routePoints = SelectGraphTrailLoopWithSeed(*lastLat, *lastLon, nodes, edges, routeSeed)
		if len(waypoints) < 3 {
			return domain.ExpeditionTrailDTO{}, newAppError(http.StatusConflict, "insufficient_hexes", "not enough connected public roads or paths nearby to generate a safe trail loop")
		}
	} else {
		var hasPublicPaths bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM hexes WHERE has_public_path = TRUE)`).Scan(&hasPublicPaths); err != nil {
			return domain.ExpeditionTrailDTO{}, err
		}

		disk, err := geo.GridDisk(*lastH3, 10)
		if err != nil {
			return domain.ExpeditionTrailDTO{}, err
		}
		rows, err := tx.Query(ctx, `
			SELECT h3_index, terrain_type
			FROM hexes
			WHERE h3_index = ANY($1)
			  AND terrain_type <> 'water'
			  AND (NOT $2 OR has_public_path = TRUE)
		`, disk, hasPublicPaths)
		if err != nil {
			return domain.ExpeditionTrailDTO{}, err
		}
		var cands []trailCandidate
		for rows.Next() {
			var c trailCandidate
			if err := rows.Scan(&c.H3Index, &c.TerrainType); err != nil {
				rows.Close()
				return domain.ExpeditionTrailDTO{}, err
			}
			if ctr, cErr := geo.CellCenter(c.H3Index); cErr == nil {
				c.Lat = ctr.Lat
				c.Lon = ctr.Lon
				cands = append(cands, c)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return domain.ExpeditionTrailDTO{}, err
		}

		routeSeed := rand.Int63() | 1
		waypoints, routePoints = SelectTrailLoopWithSeed(*lastH3, cands, routeSeed)
		if len(waypoints) < 3 {
			return domain.ExpeditionTrailDTO{}, newAppError(http.StatusConflict, "insufficient_hexes", "not enough connected public paths nearby to generate a safe trail loop")
		}
	}
	rawWP, err := json.Marshal(waypoints)
	if err != nil {
		return domain.ExpeditionTrailDTO{}, err
	}
	rawRoute, err := json.Marshal(routePoints)
	if err != nil {
		return domain.ExpeditionTrailDTO{}, err
	}

	expiresAt := now.Add(TrailDuration)
	var trail domain.ExpeditionTrailDTO
	if err := tx.QueryRow(ctx, `
		INSERT INTO expedition_trails (player_id, status, waypoints, route_points, current_step, started_at, expires_at, reward_coins, reward_science, reward_era)
		VALUES ($1, 'active', $2, $3, 0, $4, $5, $6, $7, $8)
		RETURNING id::text, status, current_step, started_at, expires_at, reward_coins, reward_science, reward_era
	`, playerID, rawWP, rawRoute, now, expiresAt, TrailRewardCoins, TrailRewardScience, TrailRewardEra).Scan(
		&trail.ID, &trail.Status, &trail.CurrentStep, &trail.StartedAt, &trail.ExpiresAt,
		&trail.RewardCoins, &trail.RewardScience, &trail.RewardEra,
	); err != nil {
		return domain.ExpeditionTrailDTO{}, err
	}
	trail.Waypoints = waypoints
	trail.RoutePoints = routePoints

	if err := tx.Commit(ctx); err != nil {
		return domain.ExpeditionTrailDTO{}, err
	}
	return trail, nil
}

// CancelExpeditionTrail cancels the player's currently active trail, if any.
func (s *WorldService) CancelExpeditionTrail(ctx context.Context, playerID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE expedition_trails SET status = 'cancelled'
		WHERE player_id = $1 AND status = 'active'
	`, playerID)
	return err
}

func advanceExpeditionTrailTx(ctx context.Context, tx pgx.Tx, playerID, username, currentH3 string, now time.Time) (bool, error) {
	trail, err := loadActiveTrail(ctx, tx, playerID, now)
	if err != nil || trail == nil || trail.CurrentStep >= len(trail.Waypoints) {
		return false, err
	}
	wp := trail.Waypoints[trail.CurrentStep]
	dist, dErr := geo.GridDistance(currentH3, wp.H3Index)
	if dErr != nil || dist > 0 {
		return false, nil
	}
	visit := now
	trail.Waypoints[trail.CurrentStep].VisitedAt = &visit
	nextStep := trail.CurrentStep + 1
	rawWP, _ := json.Marshal(trail.Waypoints)

	if nextStep < len(trail.Waypoints) {
		if _, err := tx.Exec(ctx, `
			UPDATE expedition_trails SET waypoints = $1, current_step = $2 WHERE id = $3
		`, rawWP, nextStep, trail.ID); err != nil {
			return false, err
		}
		return false, nil
	}

	// Completed all 3 beacons — award Trail Chest!
	if _, err := tx.Exec(ctx, `
		UPDATE expedition_trails
		SET waypoints = $1, current_step = $2, status = 'completed', completed_at = $3
		WHERE id = $4
	`, rawWP, nextStep, now, trail.ID); err != nil {
		return false, err
	}

	var curRaw []byte
	if err := tx.QueryRow(ctx, `SELECT resources FROM players WHERE id = $1`, playerID).Scan(&curRaw); err != nil {
		return false, err
	}
	var curRes domain.Resources
	_ = json.Unmarshal(curRaw, &curRes)
	chest := domain.Resources{
		Food:    TrailRewardEachRes,
		Wood:    TrailRewardEachRes,
		Stone:   TrailRewardEachRes,
		Science: trail.RewardScience,
	}
	newResRaw, _ := json.Marshal(curRes.Add(chest))
	trailCoins := trail.RewardCoins
	trailEra := trail.RewardEra
	if tb, tbErr := loadPlayerTechBonuses(ctx, tx, playerID, now); tbErr == nil {
		trailCoins += tb.TrailCoinBonus
		if tb.GoldenAgeActive {
			trailCoins = applyPctBonus(trailCoins, 30)
			trailEra = applyPctBonus(trailEra, 30)
		}
	}
	if buffs, _, bErr := loadPlayerActiveBuffs(ctx, tx, playerID, nil, now); bErr == nil {
		if buffs.TrailCoinsBonus > 0 {
			trailCoins += buffs.TrailCoinsBonus
		}
		if buffs.TrailWanderingEraPct > 0 {
			trailCoins = applyPctBonus(trailCoins, buffs.TrailWanderingEraPct)
			trailEra = applyPctBonus(trailEra, buffs.TrailWanderingEraPct)
		}
	}
	if playerKin, kErr := loadPlayerKin(ctx, tx, playerID); kErr == nil {
		trailCoins = ApplyKinTrailOrWanderingCoins(trailCoins, playerKin)
		if playerKin == "orc" {
			trailEra, _ = ApplyKinVanguardRewards(trailEra, 0, playerKin)
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE players SET resources = $1, coins = coins + $2, era_score = era_score + $3 WHERE id = $4
	`, newResRaw, trailCoins, trailEra, playerID); err != nil {
		return false, err
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return false, err
	}
	ref := trail.ID
	if err := recordCoinLedger(ctx, tx, playerID, trailCoins, "expedition_trail", &ref); err != nil {
		return false, err
	}
	_, _ = insertRegionEvent(ctx, tx, "", "TrailCompleted", map[string]any{
		"player_id":      playerID,
		"username":       username,
		"coins_gained":   trailCoins,
		"science_gained": trail.RewardScience,
		"resources_each": TrailRewardEachRes,
		"era_gained":     trailEra,
	})
	return true, nil
}

// EnsurePolderStorms expires old storms and triggers at most one storm per 72h per faction on an active Watchtower or Farm.
func EnsurePolderStorms(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	if pool == nil {
		return nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE polder_storms SET status = 'expired'
		WHERE status = 'active' AND expires_at <= $1
	`, now); err != nil {
		return err
	}

	rows, err := tx.Query(ctx, `SELECT id::text FROM factions`)
	if err != nil {
		return err
	}
	var factionIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		factionIDs = append(factionIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	cooldown, maxActive := CalamityScheduleForTime(now)
	cutoff := now.Add(-cooldown)
	for _, fid := range factionIDs {
		var activeCount int
		var startedRecently bool
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FILTER (WHERE status = 'active' AND expires_at > $2),
			       COALESCE(BOOL_OR(started_at >= $3), FALSE)
			FROM polder_storms
			WHERE faction_id = $1
		`, fid, now, cutoff).Scan(&activeCount, &startedRecently); err != nil {
			return err
		}
		if activeCount >= maxActive || startedRecently {
			continue
		}
		var sid, h3Idx, kind string
		err := tx.QueryRow(ctx, `
			SELECT s.id::text, s.h3_index, s.kind
			FROM structures s
			WHERE s.faction_id = $1
			  AND s.status = 'active'
			  AND s.kind IN ('watchtower', 'farm', 'workshop', 'academy', 'harbor')
			  AND NOT EXISTS (
			      SELECT 1 FROM polder_storms ps
			      WHERE ps.structure_id = s.id AND ps.status = 'active' AND ps.expires_at > $2
			  )
			ORDER BY random()
			LIMIT 1
		`, fid, now).Scan(&sid, &h3Idx, &kind)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		calKind, title := PickCalamityForStructure(kind, now.UnixNano())
		if _, err := tx.Exec(ctx, `
			INSERT INTO polder_storms (faction_id, structure_id, h3_index, title, calamity_kind, status, reward_coins, reward_era, steward_bonus_food, started_at, expires_at)
			VALUES ($1, $2, $3, $4, $5, 'active', $6, $7, $8, $9, $10)
		`, fid, sid, h3Idx, title, calKind, StormRewardCoins, StormRewardEra, StormStewardBonusFood, now, now.Add(StormTTL)); err != nil {
			return err
		}
		parentH3, _ := geo.ParentCell(h3Idx)
		_, _ = insertRegionEvent(ctx, tx, parentH3, "PolderStormStarted", map[string]any{
			"faction_id": fid,
			"h3_index":   h3Idx,
			"title":      title,
		})
	}
	return tx.Commit(ctx)
}

func queryVisiblePolderStorms(ctx context.Context, q querier, factionID string, visible map[string]struct{}) ([]domain.PolderStormDTO, error) {
	if len(visible) == 0 {
		return []domain.PolderStormDTO{}, nil
	}
	cells := make([]string, 0, len(visible))
	for c := range visible {
		cells = append(cells, c)
	}
	rows, err := q.Query(ctx, `
		SELECT id::text, structure_id::text, h3_index, title, COALESCE(calamity_kind, 'polder_storm'), status,
		       reward_coins, reward_era, steward_bonus_food, started_at, expires_at
		FROM polder_storms
		WHERE faction_id = $1 AND status = 'active' AND expires_at > now() AND h3_index = ANY($2)
		ORDER BY expires_at ASC
	`, factionID, cells)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.PolderStormDTO, 0)
	for rows.Next() {
		var d domain.PolderStormDTO
		if err := rows.Scan(&d.ID, &d.StructureID, &d.H3Index, &d.Title, &d.CalamityKind, &d.Status, &d.RewardCoins, &d.RewardEra, &d.StewardBonusFood, &d.StartedAt, &d.ExpiresAt); err != nil {
			return nil, err
		}
		if c, cErr := geo.CellCenter(d.H3Index); cErr == nil {
			d.Lat = c.Lat
			d.Lon = c.Lon
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ResolvePolderStorm clears an active storm within k <= 1 on an active-visible cell and grants hero rewards + Stewardship equity.
func (s *WorldService) ResolvePolderStorm(ctx context.Context, playerID, stormID string) (ResolveStormResponse, error) {
	if _, err := uuid.Parse(stormID); err != nil {
		return ResolveStormResponse{}, newAppError(http.StatusBadRequest, "invalid_storm_id", "storm id must be a UUID")
	}
	now := time.Now().UTC()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ResolveStormResponse{}, err
	}
	defer tx.Rollback(ctx)

	var username, factionID string
	var playerH3 *string
	if err := tx.QueryRow(ctx, `
		SELECT username, faction_id::text, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END
		FROM players WHERE id = $1 FOR UPDATE
	`, playerID).Scan(&username, &factionID, &playerH3); err != nil {
		return ResolveStormResponse{}, err
	}
	if playerH3 == nil || *playerH3 == "" {
		return ResolveStormResponse{}, newAppError(http.StatusBadRequest, "location_required", "send a verified location first")
	}

	var stFactionID, structID, stormH3, title, calKind, status string
	var rCoins, rEra, rSteward int
	var expiresAt time.Time
	if err := tx.QueryRow(ctx, `
		SELECT faction_id::text, structure_id::text, h3_index, title, COALESCE(calamity_kind, 'polder_storm'), status,
		       reward_coins, reward_era, steward_bonus_food, expires_at
		FROM polder_storms WHERE id = $1 FOR UPDATE
	`, stormID).Scan(&stFactionID, &structID, &stormH3, &title, &calKind, &status, &rCoins, &rEra, &rSteward, &expiresAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ResolveStormResponse{}, newAppError(http.StatusNotFound, "storm_not_found", "storm not found")
		}
		return ResolveStormResponse{}, err
	}
	if stFactionID != factionID {
		return ResolveStormResponse{}, newAppError(http.StatusForbidden, "wrong_faction", "storm belongs to another faction")
	}
	if status != "active" || !expiresAt.After(now) {
		return ResolveStormResponse{}, newAppError(http.StatusConflict, "storm_inactive", "this storm has already ended")
	}
	visible, err := loadStructureActionVisibility(ctx, tx, playerID)
	if err != nil {
		return ResolveStormResponse{}, err
	}
	if _, ok := visible[stormH3]; !ok {
		return ResolveStormResponse{}, newAppError(http.StatusNotFound, "storm_not_found", "storm not found")
	}
	dist, err := geo.GridDistance(*playerH3, stormH3)
	if err != nil || dist > s.cfg.InteractionRadius {
		return ResolveStormResponse{}, newAppError(http.StatusForbidden, "too_far", "move closer (k <= 1) to repair the structure")
	}

	if playerKin, kErr := loadPlayerKin(ctx, tx, playerID); kErr == nil && playerKin == "orc" {
		rEra, rCoins = ApplyKinVanguardRewards(rEra, rCoins, playerKin)
	}
	if buffs, _, bErr := loadPlayerActiveBuffs(ctx, tx, playerID, nil, now); bErr == nil {
		rCoins += buffs.CalamityCoinsBonus
		rEra += buffs.CalamityEraBonus
	}
	if _, err := tx.Exec(ctx, `
		UPDATE polder_storms SET status = 'resolved', resolved_by = $1, resolved_at = $2 WHERE id = $3
	`, playerID, now, stormID); err != nil {
		return ResolveStormResponse{}, err
	}
	// Resume passive production cleanly if last_produced_at was unset.
	_, _ = tx.Exec(ctx, `
		UPDATE structures SET last_produced_at = COALESCE(last_produced_at, $2) WHERE id = $1
	`, structID, now)
	if _, err := tx.Exec(ctx, `
		UPDATE players SET coins = coins + $1, era_score = era_score + $2 WHERE id = $3
	`, rCoins, rEra, playerID); err != nil {
		return ResolveStormResponse{}, err
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return ResolveStormResponse{}, err
	}
	ref := stormID
	if err := recordCoinLedger(ctx, tx, playerID, rCoins, "polder_storm", &ref); err != nil {
		return ResolveStormResponse{}, err
	}
	if err := upsertStructureShare(ctx, tx, structID, playerID, domain.Resources{}, rSteward); err != nil {
		return ResolveStormResponse{}, err
	}
	if err := incrementDailyContractTx(ctx, tx, playerID, "contribute_structure", 1, now); err != nil {
		return ResolveStormResponse{}, err
	}
	parentH3, _ := geo.ParentCell(stormH3)
	resolutionMsg := CalamityResolutionMessage(calKind)
	ev, err := insertRegionEvent(ctx, tx, parentH3, "PolderStormResolved", map[string]any{
		"faction_id":         factionID,
		"h3_index":           stormH3,
		"title":              title,
		"calamity_kind":      calKind,
		"resolution_message": resolutionMsg,
		"player_id":          playerID,
		"username":           username,
	})
	if err != nil {
		return ResolveStormResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ResolveStormResponse{}, err
	}
	if s.bus != nil {
		s.bus.Publish(ctx, ev)
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return ResolveStormResponse{}, err
	}
	return ResolveStormResponse{
		StormID:           stormID,
		Title:             title,
		CalamityKind:      calKind,
		ResolutionMessage: resolutionMsg,
		CoinsGained:       rCoins,
		EraScoreGained:    rEra,
		StewardBonusFood:  rSteward,
		Player:            profile,
	}, nil
}
