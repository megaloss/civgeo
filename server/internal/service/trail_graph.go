package service

import (
	"container/heap"
	"math"
	"math/rand"
	"sort"

	"civ-server/internal/domain"
	"civ-server/internal/geo"
)

const (
	graphAnchorMaxSnapM = 200.0
	graphRetracePenalty = 2.5
	graphBBoxLatDelta   = 0.022
	graphBBoxLonDelta   = 0.034
)

type pathNode struct {
	ID          int64
	Lat         float64
	Lon         float64
	H3Index     string
	TerrainType string
}

type pathEdge struct {
	From    int64
	To      int64
	LengthM float64
	Coords  []domain.LatLng
}

type edgeKey struct {
	a, b int64
}

func makeEdgeKey(u, v int64) edgeKey {
	if u < v {
		return edgeKey{a: u, b: v}
	}
	return edgeKey{a: v, b: u}
}

type graphAdjEdge struct {
	to      int64
	key     edgeKey
	lengthM float64
	coords  []domain.LatLng
	reverse bool
}

type dijkstraItem struct {
	nodeID int64
	cost   float64
}

type dijkstraPQ []dijkstraItem

func (pq dijkstraPQ) Len() int           { return len(pq) }
func (pq dijkstraPQ) Less(i, j int) bool { return pq[i].cost < pq[j].cost }
func (pq dijkstraPQ) Swap(i, j int)      { pq[i], pq[j] = pq[j], pq[i] }
func (pq *dijkstraPQ) Push(x any)        { *pq = append(*pq, x.(dijkstraItem)) }
func (pq *dijkstraPQ) Pop() any {
	old := *pq
	n := len(old)
	item := old[n-1]
	*pq = old[:n-1]
	return item
}

func dijkstraFrom(
	startID int64,
	adj map[int64][]graphAdjEdge,
	penalized map[edgeKey]bool,
) (map[int64]float64, map[int64]int64, map[int64]graphAdjEdge) {
	bestCost := map[int64]float64{startID: 0}
	rawDist := map[int64]float64{startID: 0}
	parentNode := map[int64]int64{}
	parentEdge := map[int64]graphAdjEdge{}

	pq := &dijkstraPQ{{nodeID: startID, cost: 0}}
	heap.Init(pq)

	for pq.Len() > 0 {
		cur := heap.Pop(pq).(dijkstraItem)
		if cur.cost > bestCost[cur.nodeID] {
			continue
		}
		for _, e := range adj[cur.nodeID] {
			mult := 1.0
			if penalized[e.key] {
				mult = graphRetracePenalty
			}
			nextCost := cur.cost + e.lengthM*mult
			prev, seen := bestCost[e.to]
			if seen && nextCost >= prev {
				continue
			}
			bestCost[e.to] = nextCost
			rawDist[e.to] = rawDist[cur.nodeID] + e.lengthM
			parentNode[e.to] = cur.nodeID
			parentEdge[e.to] = e
			heap.Push(pq, dijkstraItem{nodeID: e.to, cost: nextCost})
		}
	}
	return rawDist, parentNode, parentEdge
}

func reconstructEdgePath(
	from, to int64,
	parentNode map[int64]int64,
	parentEdge map[int64]graphAdjEdge,
) ([]edgeKey, []domain.LatLng) {
	if from == to {
		return nil, nil
	}
	if _, ok := parentNode[to]; !ok {
		return nil, nil
	}
	var revEdges []graphAdjEdge
	cur := to
	for cur != from {
		e, ok := parentEdge[cur]
		if !ok {
			return nil, nil
		}
		revEdges = append(revEdges, e)
		p, ok := parentNode[cur]
		if !ok {
			return nil, nil
		}
		cur = p
	}
	keys := make([]edgeKey, 0, len(revEdges))
	pts := make([]domain.LatLng, 0, len(revEdges)*4)
	for i := len(revEdges) - 1; i >= 0; i-- {
		e := revEdges[i]
		keys = append(keys, e.key)
		seg := e.coords
		if len(seg) == 0 {
			continue
		}
		if e.reverse {
			for j := len(seg) - 1; j >= 0; j-- {
				if len(pts) > 0 && j == len(seg)-1 {
					continue
				}
				pts = append(pts, seg[j])
			}
		} else {
			for j := 0; j < len(seg); j++ {
				if len(pts) > 0 && j == 0 {
					continue
				}
				pts = append(pts, seg[j])
			}
		}
	}
	return keys, pts
}

func buildPathAdjacency(nodes map[int64]pathNode, edges []pathEdge) map[int64][]graphAdjEdge {
	adj := make(map[int64][]graphAdjEdge, len(nodes))
	for _, e := range edges {
		if e.From == e.To || e.LengthM <= 0 {
			continue
		}
		if _, ok := nodes[e.From]; !ok {
			continue
		}
		if _, ok := nodes[e.To]; !ok {
			continue
		}
		coords := e.Coords
		if len(coords) < 2 {
			u := nodes[e.From]
			v := nodes[e.To]
			coords = []domain.LatLng{{Lat: u.Lat, Lon: u.Lon}, {Lat: v.Lat, Lon: v.Lon}}
		}
		key := makeEdgeKey(e.From, e.To)
		adj[e.From] = append(adj[e.From], graphAdjEdge{
			to:      e.To,
			key:     key,
			lengthM: e.LengthM,
			coords:  coords,
			reverse: false,
		})
		adj[e.To] = append(adj[e.To], graphAdjEdge{
			to:      e.From,
			key:     key,
			lengthM: e.LengthM,
			coords:  coords,
			reverse: true,
		})
	}
	for nid := range adj {
		list := adj[nid]
		sort.Slice(list, func(i, j int) bool { return list[i].to < list[j].to })
		adj[nid] = list
	}
	return adj
}

// SelectGraphTrailLoop picks 3 distinct road/path-snapped waypoints deterministically (seed 0)
// forming a curved clockwise or counter-clockwise walking loop over the real OSM walkable graph,
// returning the exact street/path polyline route_points (anchor -> B1 -> B2 -> B3).
func SelectGraphTrailLoop(
	startLat, startLon float64,
	nodes map[int64]pathNode,
	edges []pathEdge,
) ([]domain.TrailWaypointDTO, []domain.LatLng) {
	return SelectGraphTrailLoopWithSeed(startLat, startLon, nodes, edges, 0)
}

// SelectGraphTrailLoopWithSeed behaves like SelectGraphTrailLoop, except a non-zero seed rotates
// the preferred starting bearing, shuffles loop direction (CW/CCW), and picks randomly among top
// valid loops so repeated starts from the same hex produce varied routes.
func SelectGraphTrailLoopWithSeed(
	startLat, startLon float64,
	nodes map[int64]pathNode,
	edges []pathEdge,
	seed int64,
) ([]domain.TrailWaypointDTO, []domain.LatLng) {
	if len(nodes) < 4 || len(edges) == 0 {
		return nil, nil
	}
	var rng *rand.Rand
	prefBearing := 0.0
	if seed != 0 {
		rng = rand.New(rand.NewSource(seed))
		prefBearing = rng.Float64() * 360.0
	}

	// Snap to closest node within graphAnchorMaxSnapM.
	var anchor pathNode
	anchorFound := false
	bestAnchorDist := graphAnchorMaxSnapM + 1e-6
	nodeIDs := make([]int64, 0, len(nodes))
	for id := range nodes {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Slice(nodeIDs, func(i, j int) bool { return nodeIDs[i] < nodeIDs[j] })
	for _, id := range nodeIDs {
		n := nodes[id]
		d := geo.HaversineMeters(startLat, startLon, n.Lat, n.Lon)
		if d < bestAnchorDist {
			bestAnchorDist = d
			anchor = n
			anchorFound = true
		}
	}
	if !anchorFound {
		return nil, nil
	}

	adj := buildPathAdjacency(nodes, edges)
	anchorDist, anchorParent, anchorEdge := dijkstraFrom(anchor.ID, adj, nil)

	compList := make([]pathNode, 0, len(anchorDist))
	for id := range anchorDist {
		if id == anchor.ID {
			continue
		}
		compList = append(compList, nodes[id])
	}
	if len(compList) < 3 {
		return nil, nil
	}
	sort.Slice(compList, func(i, j int) bool { return compList[i].ID < compList[j].ID })

	type loopResult struct {
		b1, b2, b3 pathNode
		route      []domain.LatLng
		score      float64
	}

	searchLoop := func(
		b1MinM, b1MaxM float64,
		b2MinM, b2MaxM float64,
		b2AngMin, b2AngMax float64,
		b3MinM, b3MaxM float64,
		b3AngMin, b3AngMax float64,
		minTotalM float64,
		idealEndM float64,
	) *loopResult {
		var b1Pool []pathNode
		for _, n := range compList {
			d := anchorDist[n.ID]
			if d >= b1MinM && d <= b1MaxM {
				b1Pool = append(b1Pool, n)
			}
		}
		if len(b1Pool) == 0 {
			return nil
		}
		idealB1 := (b1MinM + b1MaxM) * 0.5
		idealB2 := (b2MinM + b2MaxM) * 0.5
		idealB3 := (b3MinM + b3MaxM) * 0.5
		if rng != nil {
			b1Jitter := make(map[int64]float64, len(b1Pool))
			for _, n := range b1Pool {
				angDiff := math.Abs(signedAngleDiffDeg(prefBearing, bearingDeg(anchor.Lat, anchor.Lon, n.Lat, n.Lon)))
				// Favor nodes near the randomly rotated bearing while keeping terrain/distance quality.
				b1Jitter[n.ID] = float64(trailTerrainScore(n.TerrainType))*60.0 -
					angDiff*1.2 -
					math.Abs(anchorDist[n.ID]-idealB1)*0.12 +
					rng.Float64()*80.0
			}
			sort.Slice(b1Pool, func(i, j int) bool {
				si, sj := b1Jitter[b1Pool[i].ID], b1Jitter[b1Pool[j].ID]
				if si != sj {
					return si > sj
				}
				return b1Pool[i].ID < b1Pool[j].ID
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
				di := math.Abs(anchorDist[b1Pool[i].ID] - idealB1)
				dj := math.Abs(anchorDist[b1Pool[j].ID] - idealB1)
				if di != dj {
					return di < dj
				}
				return b1Pool[i].ID < b1Pool[j].ID
			})
			if len(b1Pool) > 10 {
				b1Pool = b1Pool[:10]
			}
		}

		sides := []float64{1.0, -1.0}
		if rng != nil && rng.Intn(2) == 1 {
			sides[0], sides[1] = -1.0, 1.0
		}

		var best *loopResult
		var candidates []loopResult
		for _, b1 := range b1Pool {
			d1 := anchorDist[b1.ID]
			baseAng := bearingDeg(anchor.Lat, anchor.Lon, b1.Lat, b1.Lon)
			leg1Keys, leg1Pts := reconstructEdgePath(anchor.ID, b1.ID, anchorParent, anchorEdge)
			if len(leg1Pts) < 2 {
				continue
			}
			pen1 := make(map[edgeKey]bool, len(leg1Keys))
			for _, k := range leg1Keys {
				pen1[k] = true
			}
			b1Dist, b1Parent, b1Edge := dijkstraFrom(b1.ID, adj, pen1)

			for _, side := range sides {
				var b2Best *pathNode
				b2BestScore := -1e9
				for i := range compList {
					c := compList[i]
					if c.ID == b1.ID {
						continue
					}
					d, reachable := b1Dist[c.ID]
					if !reachable || d < b2MinM || d > b2MaxM {
						continue
					}
					ang := side * signedAngleDiffDeg(baseAng, bearingDeg(anchor.Lat, anchor.Lon, c.Lat, c.Lon))
					if ang < b2AngMin || ang > b2AngMax {
						continue
					}
					sc := float64(trailTerrainScore(c.TerrainType))*80.0 -
						math.Abs(ang-65.0)*1.5 -
						math.Abs(d-idealB2)*0.15 +
						anchorDist[c.ID]*0.05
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
				d2 := b1Dist[b2Best.ID]
				leg2Keys, leg2Pts := reconstructEdgePath(b1.ID, b2Best.ID, b1Parent, b1Edge)
				if len(leg2Pts) < 2 {
					continue
				}
				pen2 := make(map[edgeKey]bool, len(pen1)+len(leg2Keys))
				for k := range pen1 {
					pen2[k] = true
				}
				for _, k := range leg2Keys {
					pen2[k] = true
				}
				b2Dist, b2Parent, b2Edge := dijkstraFrom(b2Best.ID, adj, pen2)

				var b3Best *pathNode
				b3BestScore := -1e9
				for i := range compList {
					b3 := compList[i]
					if b3.ID == b1.ID || b3.ID == b2Best.ID {
						continue
					}
					d, reachable := b2Dist[b3.ID]
					if !reachable || d < b3MinM || d > b3MaxM {
						continue
					}
					if minTotalM > 0 && d1+d2+d < minTotalM {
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
						math.Abs(endMeters-idealEndM)*0.7 -
						math.Abs(d-idealB3)*0.12
					if rng != nil {
						sc += rng.Float64() * 90.0
					}
					if sc > b3BestScore {
						b3BestScore = sc
						cc := b3
						b3Best = &cc
					}
				}
				if b3Best == nil {
					continue
				}
				if rng == nil && best != nil && b3BestScore <= best.score {
					continue
				}
				_, leg3Pts := reconstructEdgePath(b2Best.ID, b3Best.ID, b2Parent, b2Edge)
				if len(leg3Pts) < 2 {
					continue
				}
				fullRoute := make([]domain.LatLng, 0, len(leg1Pts)+len(leg2Pts)+len(leg3Pts))
				fullRoute = append(fullRoute, leg1Pts...)
				fullRoute = append(fullRoute, leg2Pts[1:]...)
				fullRoute = append(fullRoute, leg3Pts[1:]...)
				res := loopResult{
					b1:    b1,
					b2:    *b2Best,
					b3:    *b3Best,
					route: fullRoute,
					score: b3BestScore,
				}
				if rng != nil {
					candidates = append(candidates, res)
				} else {
					best = &res
				}
			}
		}
		if rng != nil && len(candidates) > 0 {
			sort.Slice(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })
			topK := len(candidates)
			if topK > 8 {
				topK = 8
			}
			chosen := candidates[rng.Intn(topK)]
			return &chosen
		}
		return best
	}

	picked := searchLoop(900, 1400, 1000, 1500, 40, 95, 900, 1400, 95, 160, 3000.0, 550.0)
	if picked == nil {
		picked = searchLoop(200, 1600, 250, 1600, 25, 115, 200, 1600, 75, 175, 0.0, 450.0)
	}
	if picked == nil {
		// Last-resort connected spread fallback strictly over the real OSM graph.
		chosen := make([]pathNode, 0, 3)
		for len(chosen) < 3 {
			var bestNode *pathNode
			bestScore := -1e9
			for i := range compList {
				cand := compList[i]
				dup := false
				minDist := 1e9
				for _, prev := range chosen {
					if prev.ID == cand.ID {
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
				sc := float64(trailTerrainScore(cand.TerrainType)) * 100.0
				if len(chosen) == 0 {
					sc += anchorDist[cand.ID] * 0.2
				} else {
					sc += minDist
				}
				if rng != nil {
					sc += rng.Float64() * 120.0
				}
				if sc > bestScore {
					bestScore = sc
					cc := cand
					bestNode = &cc
				}
			}
			if bestNode == nil {
				break
			}
			chosen = append(chosen, *bestNode)
		}
		if len(chosen) < 3 {
			return nil, nil
		}
		k1, p1 := reconstructEdgePath(anchor.ID, chosen[0].ID, anchorParent, anchorEdge)
		pen1 := make(map[edgeKey]bool, len(k1))
		for _, k := range k1 {
			pen1[k] = true
		}
		_, b1P, b1E := dijkstraFrom(chosen[0].ID, adj, pen1)
		k2, p2 := reconstructEdgePath(chosen[0].ID, chosen[1].ID, b1P, b1E)
		pen2 := make(map[edgeKey]bool, len(pen1)+len(k2))
		for k := range pen1 {
			pen2[k] = true
		}
		for _, k := range k2 {
			pen2[k] = true
		}
		_, b2P, b2E := dijkstraFrom(chosen[1].ID, adj, pen2)
		_, p3 := reconstructEdgePath(chosen[1].ID, chosen[2].ID, b2P, b2E)
		if len(p1) < 2 || len(p2) < 2 || len(p3) < 2 {
			return nil, nil
		}
		route := make([]domain.LatLng, 0, len(p1)+len(p2)+len(p3))
		route = append(route, p1...)
		route = append(route, p2[1:]...)
		route = append(route, p3[1:]...)
		picked = &loopResult{b1: chosen[0], b2: chosen[1], b3: chosen[2], route: route}
	}

	labels := []string{"Northlight Beacon", "Polder Cairn", "Wayfarer's Post"}
	wps := []domain.TrailWaypointDTO{
		{Step: 1, H3Index: picked.b1.H3Index, Label: labels[0], Lat: picked.b1.Lat, Lon: picked.b1.Lon},
		{Step: 2, H3Index: picked.b2.H3Index, Label: labels[1], Lat: picked.b2.Lat, Lon: picked.b2.Lon},
		{Step: 3, H3Index: picked.b3.H3Index, Label: labels[2], Lat: picked.b3.Lat, Lon: picked.b3.Lon},
	}
	return wps, picked.route
}
