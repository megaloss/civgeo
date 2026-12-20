package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"civ-server/internal/auth"
	"civ-server/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Dependencies holds the services wired into the HTTP router.
type Dependencies struct {
	Pool             *pgxpool.Pool
	JWTSecret        string
	APKFilePath      string
	TilesDir         string
	Logger           *slog.Logger
	AuthService      *service.AuthService
	WorldService     *service.WorldService
	FindingService   *service.FindingService
	StructureService *service.StructureService
	MarketService    *service.MarketService
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

// NewRouter builds the chi router with health, APK download, auth, and protected game routes.
func NewRouter(deps Dependencies) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)

	r.Get("/", handleLandingPage(deps.APKFilePath))
	r.Head("/", handleLandingPage(deps.APKFilePath))
	r.Get("/assets/{file}", handleWebAsset())
	r.Head("/assets/{file}", handleWebAsset())
	r.Get("/download/civgeo.apk", handleDownloadAPK(deps.APKFilePath))
	r.Head("/download/civgeo.apk", handleDownloadAPK(deps.APKFilePath))
	r.Get("/tiles/places.geojson", handleServePlaces(deps.TilesDir))
	r.Head("/tiles/places.geojson", handleServePlaces(deps.TilesDir))
	r.Get("/tiles/{z}/{x}/{y}", handleServeTile(deps.TilesDir))
	r.Head("/tiles/{z}/{x}/{y}", handleServeTile(deps.TilesDir))

	r.Group(func(r chi.Router) {
		r.Use(middleware.Timeout(15 * time.Second))

		r.Get("/healthz", func(w http.ResponseWriter, req *http.Request) {
			ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
			defer cancel()
			if err := deps.Pool.Ping(ctx); err != nil {
				writeError(w, http.StatusServiceUnavailable, "db_unavailable", "database ping failed")
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		})

		r.Route("/api/v1", func(r chi.Router) {
			r.Get("/app/version", handleAppVersion(deps.APKFilePath))
			r.Post("/auth/register", handleRegister(deps.AuthService, deps.Logger))
			r.Post("/auth/login", handleLogin(deps.AuthService, deps.Logger))

			r.Group(func(r chi.Router) {
				r.Use(auth.Middleware(deps.JWTSecret, writeError))
				r.Get("/state", handleBootstrap(deps.WorldService, deps.Logger))
				r.Get("/world/bootstrap", handleBootstrap(deps.WorldService, deps.Logger))
				r.Post("/location", handleUpdateLocation(deps.WorldService, deps.Logger))
				r.Post("/hexes/{h3}/harvest", handleHarvestHex(deps.WorldService, deps.Logger))
				r.Post("/findings/{id}/claim", handleClaimFinding(deps.FindingService, deps.Logger))
				r.Post("/structures", handleCreateStructure(deps.StructureService, deps.Logger))
				r.Post("/structures/{id}/contribute", handleContributeStructure(deps.StructureService, deps.Logger))
				r.Post("/structures/{id}/harvest", handleHarvestFarm(deps.StructureService, deps.Logger))
				r.Post("/structures/{id}/deposit", handleDepositFood(deps.StructureService, deps.Logger))
				r.Post("/structures/{id}/cancel-blueprint", handleCancelBlueprint(deps.StructureService, deps.Logger))
				r.Post("/structures/{id}/demolish", handleDemolishStructure(deps.StructureService, deps.Logger))
				r.Post("/structures/{id}/for-sale", handlePutStructureForSale(deps.StructureService, deps.Logger))
				r.Post("/structures/{id}/cancel-sale", handleCancelStructureSale(deps.StructureService, deps.Logger))
				r.Post("/structures/{id}/buy-structure", handleBuyStructure(deps.StructureService, deps.Logger))
				r.Post("/structures/{id}/relocate", handleRelocateStructure(deps.StructureService, deps.Logger))
				r.Get("/markets/{structure_id}", handleGetMarket(deps.MarketService, deps.Logger))
				r.Post("/markets/{structure_id}/listings", handleCreateMarketListing(deps.MarketService, deps.Logger))
				r.Post("/markets/{structure_id}/listings/{listing_id}/buy", handleBuyMarketListing(deps.MarketService, deps.Logger))
				r.Post("/markets/{structure_id}/listings/{listing_id}/cancel", handleCancelMarketListing(deps.MarketService, deps.Logger))
				r.Post("/markets/{structure_id}/collect-tax", handleCollectMarketTax(deps.MarketService, deps.Logger))
				r.Post("/markets/{structure_id}/npc/sell", handleNPCSell(deps.MarketService, deps.Logger))
				r.Post("/markets/{structure_id}/npc/buy", handleNPCBuy(deps.MarketService, deps.Logger))
				r.Post("/home/place", handlePlaceHome(deps.StructureService, deps.Logger))
				r.Post("/home/upgrade", handleUpgradeHome(deps.StructureService, deps.Logger))
				r.Post("/home/relics/slot", handleSlotRelic(deps.StructureService, deps.Logger))
				r.Post("/account/password", handleChangePassword(deps.AuthService, deps.Logger))
				r.Post("/account/reset", handleResetProgress(deps.WorldService, deps.Logger))
			})
		})
	})

	return r
}

func handleDownloadAPK(apkPath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if apkPath == "" {
			writeError(w, http.StatusNotFound, "apk_not_available", "APK download is not configured")
			return
		}
		info, err := os.Stat(apkPath)
		if err != nil || info.IsDir() {
			writeError(w, http.StatusNotFound, "apk_not_available", "APK file not found on server")
			return
		}
		w.Header().Set("Content-Type", "application/vnd.android.package-archive")
		w.Header().Set("Content-Disposition", `attachment; filename="civgeo.apk"`)
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, apkPath)
	}
}

type androidOutputMetadata struct {
	Elements []struct {
		VersionCode int    `json:"versionCode"`
		VersionName string `json:"versionName"`
	} `json:"elements"`
}

type appVersionResponse struct {
	VersionCode  int    `json:"version_code"`
	VersionName  string `json:"version_name"`
	DownloadURL  string `json:"download_url"`
	APKSizeBytes int64  `json:"apk_size_bytes"`
	UpdatedAt    string `json:"updated_at"`
}

func handleAppVersion(apkPath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ver, err := readAppVersion(apkPath)
		if err != nil {
			msg := "APK download is not configured"
			switch err {
			case errAPKNotFound:
				msg = "APK file not found on server"
			case errMetadataMissing:
				msg = "APK version metadata not found on server"
			case errMetadataInvalid:
				msg = "APK version metadata is invalid"
			}
			writeError(w, http.StatusNotFound, "apk_not_available", msg)
			return
		}

		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, ver)
	}
}

func handleServeTile(tilesDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if tilesDir == "" {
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

		tilePath := filepath.Join(tilesDir, strconv.Itoa(z), strconv.Itoa(x), strconv.Itoa(y)+".png")
		if info, err := os.Stat(tilePath); err == nil && !info.IsDir() {
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "public, max-age=86400")
			http.ServeFile(w, r, tilePath)
			return
		}

		fallbackPath := filepath.Join(tilesDir, "fallback.png")
		if info, err := os.Stat(fallbackPath); err == nil && !info.IsDir() {
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "public, max-age=86400")
			http.ServeFile(w, r, fallbackPath)
			return
		}
		writeError(w, http.StatusNotFound, "tile_not_found", "requested tile not found")
	}
}

func handleServePlaces(tilesDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if tilesDir != "" {
			placesPath := filepath.Join(tilesDir, "places.geojson")
			if info, err := os.Stat(placesPath); err == nil && !info.IsDir() {
				w.Header().Set("Content-Type", "application/geo+json")
				w.Header().Set("Cache-Control", "public, max-age=3600")
				http.ServeFile(w, r, placesPath)
				return
			}
		}
		w.Header().Set("Content-Type", "application/geo+json")
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"type":"FeatureCollection","features":[]}`))
	}
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorEnvelope{
		Error: errorBody{Code: code, Message: message},
	})
}

func writeServiceError(w http.ResponseWriter, logger *slog.Logger, err error) {
	var appErr *service.AppError
	if errors.As(err, &appErr) {
		writeError(w, appErr.Status, appErr.Code, appErr.Message)
		return
	}
	if logger != nil {
		logger.Error("internal handler error", "err", err)
	}
	writeError(w, http.StatusInternalServerError, "internal_error", "an unexpected error occurred")
}

func mustPlayerID(w http.ResponseWriter, r *http.Request) (string, bool) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok || claims.PlayerID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing player claims")
		return "", false
	}
	return claims.PlayerID, true
}
