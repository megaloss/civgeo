package httpapi

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"civ-server/internal/service"
	"github.com/go-chi/chi/v5"
)

func handleServeAuthedTile(tilesDir, seasonTheme, seasonTilesDir string, world *service.WorldService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		if tilesDir == "" || world == nil {
			writeError(w, http.StatusNotFound, "tiles_not_available", "map tiles directory is not configured")
			return
		}
		yParam := chi.URLParam(r, "y")
		if !strings.HasSuffix(yParam, ".png") {
			writeError(w, http.StatusNotFound, "tile_not_found", "only .png tiles are served")
			return
		}
		z, errZ := strconv.Atoi(chi.URLParam(r, "z"))
		x, errX := strconv.Atoi(chi.URLParam(r, "x"))
		y, errY := strconv.Atoi(strings.TrimSuffix(yParam, ".png"))
		if errZ != nil || errX != nil || errY != nil || z < 0 || z > 20 {
			writeError(w, http.StatusBadRequest, "invalid_tile_coords", "invalid tile zoom coordinate")
			return
		}
		maxCoord := 1 << z
		if x < 0 || y < 0 || x >= maxCoord || y >= maxCoord {
			writeError(w, http.StatusBadRequest, "invalid_tile_coords", "tile coordinates out of range")
			return
		}

		visibleCells, err := world.LoadVisibleCellsForPlayer(r.Context(), playerID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}

		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Vary", "Authorization")

		// Short-circuit before touching disk when the tile has zero active visible hexes.
		if len(service.IntersectingVisibleCells(z, x, y, visibleCells)) == 0 {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(service.SolidFogPNG())
			return
		}

		var srcBytes []byte
		relTile := filepath.Join(strconv.Itoa(z), strconv.Itoa(x), strconv.Itoa(y)+".png")
		if seasonTheme != "" && seasonTilesDir != "" {
			srcBytes, err = os.ReadFile(filepath.Join(seasonTilesDir, relTile))
			if err != nil {
				srcBytes, err = os.ReadFile(filepath.Join(seasonTilesDir, "fallback.png"))
			}
		}
		if len(srcBytes) == 0 {
			srcBytes, err = os.ReadFile(filepath.Join(tilesDir, relTile))
		}
		if err != nil {
			fallbackPath := filepath.Join(tilesDir, "fallback.png")
			srcBytes, err = os.ReadFile(fallbackPath)
			if err != nil {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(service.SolidFogPNG())
				return
			}
		}

		masked, err := service.MaskTilePNG(srcBytes, z, x, y, visibleCells)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(masked)
	}
}

func handleServeAuthedPlaces(tilesDir string, world *service.WorldService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		empty := []byte(`{"type":"FeatureCollection","features":[]}`)
		w.Header().Set("Content-Type", "application/geo+json")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Vary", "Authorization")
		if tilesDir == "" || world == nil {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(empty)
			return
		}
		visibleCells, err := world.LoadVisibleCellsForPlayer(r.Context(), playerID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		placesPath := filepath.Join(tilesDir, "places.geojson")
		raw, err := os.ReadFile(placesPath)
		if err != nil {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(empty)
			return
		}
		filtered, err := service.FilterPlacesGeoJSON(raw, visibleCells)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(filtered)
	}
}
