package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"sort"
	"sync"

	"civ-server/internal/geo"
)

const tileSizePx = 256

var (
	fogMaskColor = color.RGBA{R: 0xD8, G: 0xD2, B: 0xC4, A: 0xFF} // #D8D2C4 opaque neutral fog
	solidFogOnce sync.Once
	solidFogData []byte
)

// SolidFogPNG returns a pre-encoded 256x256 opaque #D8D2C4 PNG used when no active hex intersects a tile.
func SolidFogPNG() []byte {
	solidFogOnce.Do(func() {
		img := image.NewRGBA(image.Rect(0, 0, tileSizePx, tileSizePx))
		draw.Draw(img, img.Bounds(), &image.Uniform{C: fogMaskColor}, image.Point{}, draw.Src)
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		_ = enc.Encode(&buf, img)
		solidFogData = buf.Bytes()
	})
	return solidFogData
}

// TileBounds returns the WGS84 bounding box (minLat, minLon, maxLat, maxLon) of a Web Mercator slippy tile.
func TileBounds(z, x, y int) (minLat, minLon, maxLat, maxLon float64) {
	n := math.Pow(2, float64(z))
	minLon = float64(x)/n*360.0 - 180.0
	maxLon = float64(x+1)/n*360.0 - 180.0
	maxLat = tileYToLat(float64(y), n)
	minLat = tileYToLat(float64(y+1), n)
	return minLat, minLon, maxLat, maxLon
}

func tileYToLat(y, n float64) float64 {
	rad := math.Atan(math.Sinh(math.Pi * (1.0 - 2.0*y/n)))
	return rad * 180.0 / math.Pi
}

// LatLonToTilePixel converts a WGS84 point to floating-point pixel coordinates inside tile (z, x, y).
func LatLonToTilePixel(lat, lon float64, z, x, y int) (px, py float64) {
	n := math.Pow(2, float64(z))
	fx := (lon+180.0)/360.0*n - float64(x)
	latRad := lat * math.Pi / 180.0
	fy := (1.0-math.Log(math.Tan(latRad)+1.0/math.Cos(latRad))/math.Pi)/2.0*n - float64(y)
	return fx * float64(tileSizePx), fy * float64(tileSizePx)
}

// IntersectingVisibleCells returns visible H3 cells whose center falls within the tile bbox plus hex margin.
func IntersectingVisibleCells(z, x, y int, visibleCells map[string]struct{}) []string {
	if len(visibleCells) == 0 {
		return nil
	}
	minLat, minLon, maxLat, maxLon := TileBounds(z, x, y)
	// H3 res-10 outer radius is ~66 m (~0.0006 deg lat / ~0.001 deg lon at 52 N).
	// Use a generous margin so corner/edge overlaps are never clipped.
	const latMargin = 0.003
	const lonMargin = 0.005
	var out []string
	for cell := range visibleCells {
		center, err := geo.CellCenter(cell)
		if err != nil {
			continue
		}
		if center.Lat >= minLat-latMargin && center.Lat <= maxLat+latMargin &&
			center.Lon >= minLon-lonMargin && center.Lon <= maxLon+lonMargin {
			out = append(out, cell)
		}
	}
	return out
}

// MaskTilePNG overwrites every pixel outside active visible H3 polygons with opaque #D8D2C4 fog.
// When no visible cells intersect the tile, SolidFogPNG() is returned without decoding srcPNG.
func MaskTilePNG(srcPNG []byte, z, x, y int, visibleCells map[string]struct{}) ([]byte, error) {
	cells := IntersectingVisibleCells(z, x, y, visibleCells)
	if len(cells) == 0 {
		return SolidFogPNG(), nil
	}

	decoded, err := png.Decode(bytes.NewReader(srcPNG))
	if err != nil {
		return nil, fmt.Errorf("decode tile png: %w", err)
	}

	rgba := image.NewRGBA(image.Rect(0, 0, tileSizePx, tileSizePx))
	draw.Draw(rgba, rgba.Bounds(), &image.Uniform{C: fogMaskColor}, image.Point{}, draw.Src)

	// Normalize decoded bounds into 256x256 source RGBA.
	srcRGBA := image.NewRGBA(image.Rect(0, 0, tileSizePx, tileSizePx))
	draw.Draw(srcRGBA, srcRGBA.Bounds(), decoded, decoded.Bounds().Min, draw.Src)

	var mask [tileSizePx][tileSizePx]bool
	type pt struct{ x, y float64 }
	for _, cell := range cells {
		boundary, err := geo.CellBoundary(cell)
		if err != nil || len(boundary) < 3 {
			continue
		}
		poly := make([]pt, len(boundary))
		minY, maxY := float64(tileSizePx), -1.0
		for i, b := range boundary {
			px, py := LatLonToTilePixel(b.Lat, b.Lon, z, x, y)
			poly[i] = pt{x: px, y: py}
			if py < minY {
				minY = py
			}
			if py > maxY {
				maxY = py
			}
		}
		if maxY < 0 || minY >= float64(tileSizePx) {
			continue
		}
		yStart := int(math.Floor(minY))
		if yStart < 0 {
			yStart = 0
		}
		yEnd := int(math.Ceil(maxY))
		if yEnd >= tileSizePx {
			yEnd = tileSizePx - 1
		}

		xs := make([]float64, 0, len(poly))
		for py := yStart; py <= yEnd; py++ {
			scanY := float64(py) + 0.5
			xs = xs[:0]
			for i := 0; i < len(poly); i++ {
				j := (i + 1) % len(poly)
				y1, y2 := poly[i].y, poly[j].y
				if (y1 <= scanY && y2 > scanY) || (y2 <= scanY && y1 > scanY) {
					t := (scanY - y1) / (y2 - y1)
					xs = append(xs, poly[i].x+t*(poly[j].x-poly[i].x))
				}
			}
			if len(xs) < 2 {
				continue
			}
			sort.Float64s(xs)
			for k := 0; k+1 < len(xs); k += 2 {
				xStart := int(math.Floor(xs[k]))
				xEnd := int(math.Ceil(xs[k+1]))
				if xEnd < 0 || xStart >= tileSizePx {
					continue
				}
				if xStart < 0 {
					xStart = 0
				}
				if xEnd >= tileSizePx {
					xEnd = tileSizePx - 1
				}
				for px := xStart; px <= xEnd; px++ {
					mask[py][px] = true
				}
			}
		}
	}

	anyVisible := false
	for py := 0; py < tileSizePx; py++ {
		for px := 0; px < tileSizePx; px++ {
			if !mask[py][px] {
				continue
			}
			anyVisible = true
			off := rgba.PixOffset(px, py)
			copy(rgba.Pix[off:off+4], srcRGBA.Pix[off:off+4])
		}
	}
	if !anyVisible {
		return SolidFogPNG(), nil
	}

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, rgba); err != nil {
		return nil, fmt.Errorf("encode masked tile png: %w", err)
	}
	return buf.Bytes(), nil
}

// FilterPlacesGeoJSON keeps only Point features whose H3 resolution-10 cell is currently active for the viewer.
func FilterPlacesGeoJSON(raw []byte, visibleCells map[string]struct{}) ([]byte, error) {
	empty := []byte(`{"type":"FeatureCollection","features":[]}`)
	if len(visibleCells) == 0 || len(raw) == 0 {
		return empty, nil
	}
	var fc struct {
		Type     string            `json:"type"`
		Features []json.RawMessage `json:"features"`
	}
	if err := json.Unmarshal(raw, &fc); err != nil {
		return nil, fmt.Errorf("decode places geojson: %w", err)
	}
	kept := make([]json.RawMessage, 0, len(fc.Features))
	for _, fraw := range fc.Features {
		var feat struct {
			Geometry struct {
				Type        string    `json:"type"`
				Coordinates []float64 `json:"coordinates"`
			} `json:"geometry"`
		}
		if err := json.Unmarshal(fraw, &feat); err != nil {
			continue
		}
		if feat.Geometry.Type != "Point" || len(feat.Geometry.Coordinates) < 2 {
			continue
		}
		lon, lat := feat.Geometry.Coordinates[0], feat.Geometry.Coordinates[1]
		cell, err := geo.LatLngToCell(lat, lon)
		if err != nil {
			continue
		}
		if _, ok := visibleCells[cell]; ok {
			kept = append(kept, fraw)
		}
	}
	out := struct {
		Type     string            `json:"type"`
		Features []json.RawMessage `json:"features"`
	}{
		Type:     "FeatureCollection",
		Features: kept,
	}
	return json.Marshal(out)
}

// LoadVisibleCellsForPlayer returns the requesting player's active-visible H3 cell set
// (recent personal discoveries plus active Home-connected faction structure vision).
func (s *WorldService) LoadVisibleCellsForPlayer(ctx context.Context, playerID string) (map[string]struct{}, error) {
	return loadStructureActionVisibility(ctx, s.pool, playerID)
}
