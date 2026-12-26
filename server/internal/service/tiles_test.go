package service

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"testing"

	"civ-server/internal/geo"
)

func makeSolidPNG(c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: c}, image.Point{}, draw.Src)
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestMaskTilePNGMasksNonVisiblePixels(t *testing.T) {
	// Bright green source tile representing painted cel-art terrain.
	srcColor := color.RGBA{R: 0x33, G: 0xCC, B: 0x44, A: 0xFF}
	src := makeSolidPNG(srcColor)

	// Center of Pijnacker-Delft at zoom 15, selecting the tile containing the cell center.
	lat, lon := 52.016, 4.383
	cell, err := geo.LatLngToCell(lat, lon)
	if err != nil {
		t.Fatalf("LatLngToCell: %v", err)
	}
	center, _ := geo.CellCenter(cell)
	n := math.Pow(2, 15)
	tx := int((center.Lon + 180.0) / 360.0 * n)
	latRad := center.Lat * math.Pi / 180.0
	ty := int((1.0 - math.Log(math.Tan(latRad)+1.0/math.Cos(latRad))/math.Pi) / 2.0 * n)

	// 1. Zero visible cells -> solid #D8D2C4 fog PNG.
	maskedEmpty, err := MaskTilePNG(src, 15, tx, ty, nil)
	if err != nil {
		t.Fatalf("MaskTilePNG empty: %v", err)
	}
	imgEmpty, err := png.Decode(bytes.NewReader(maskedEmpty))
	if err != nil {
		t.Fatalf("decode empty masked png: %v", err)
	}
	r, g, b, _ := imgEmpty.At(128, 128).RGBA()
	if uint8(r>>8) != 0xD8 || uint8(g>>8) != 0xD2 || uint8(b>>8) != 0xC4 {
		t.Fatalf("expected solid fog #D8D2C4, got (%d,%d,%d)", r>>8, g>>8, b>>8)
	}

	// 2. One visible cell -> center of cell preserves source green; far corner is masked to fog.
	visible := map[string]struct{}{cell: {}}
	maskedOne, err := MaskTilePNG(src, 15, tx, ty, visible)
	if err != nil {
		t.Fatalf("MaskTilePNG one cell: %v", err)
	}
	imgOne, err := png.Decode(bytes.NewReader(maskedOne))
	if err != nil {
		t.Fatalf("decode one-cell masked png: %v", err)
	}
	px, py := LatLonToTilePixel(center.Lat, center.Lon, 15, tx, ty)
	cx, cy := int(math.Round(px)), int(math.Round(py))
	if cx < 0 || cx >= 256 || cy < 0 || cy >= 256 {
		t.Fatalf("cell center outside tile: (%d,%d)", cx, cy)
	}
	r, g, b, _ = imgOne.At(cx, cy).RGBA()
	if uint8(r>>8) != srcColor.R || uint8(g>>8) != srcColor.G || uint8(b>>8) != srcColor.B {
		t.Fatalf("expected source pixel at (%d,%d), got (%d,%d,%d)", cx, cy, r>>8, g>>8, b>>8)
	}
	// Check all 4 corners; at least one far corner must be outside a single ~66m hex in a ~1.2km tile.
	fogCorners := 0
	for _, corner := range [][2]int{{0, 0}, {255, 0}, {0, 255}, {255, 255}} {
		cr, cg, cb, _ := imgOne.At(corner[0], corner[1]).RGBA()
		if uint8(cr>>8) == 0xD8 && uint8(cg>>8) == 0xD2 && uint8(cb>>8) == 0xC4 {
			fogCorners++
		}
	}
	if fogCorners == 0 {
		t.Fatalf("expected tile corners outside visible hex to be masked to fog")
	}
}

func TestFilterPlacesGeoJSON(t *testing.T) {
	latA, lonA := 52.016, 4.383
	latB, lonB := 52.030, 4.440
	cellA, _ := geo.LatLngToCell(latA, lonA)

	raw := []byte(`{"type":"FeatureCollection","features":[` +
		`{"type":"Feature","properties":{"name":"Visible Town"},"geometry":{"type":"Point","coordinates":[4.383,52.016]}},` +
		`{"type":"Feature","properties":{"name":"Hidden Town"},"geometry":{"type":"Point","coordinates":[4.440,52.030]}}` +
		`]}`)

	out, err := FilterPlacesGeoJSON(raw, map[string]struct{}{cellA: {}})
	if err != nil {
		t.Fatalf("FilterPlacesGeoJSON: %v", err)
	}
	var parsed struct {
		Features []struct {
			Properties struct {
				Name string `json:"name"`
			} `json:"properties"`
		} `json:"features"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal filtered places: %v", err)
	}
	if len(parsed.Features) != 1 || parsed.Features[0].Properties.Name != "Visible Town" {
		t.Fatalf("unexpected filtered features: %+v", parsed.Features)
	}
	_ = latB
	_ = lonB
}
