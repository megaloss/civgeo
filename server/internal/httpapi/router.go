package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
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
	SessionValidator auth.SessionValidator
	APKFilePath      string
	TilesDir         string
	SeasonTheme      string
	SeasonTilesDir   string
	Logger           *slog.Logger
	healthCheck      func(context.Context) error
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
	r.Use(middleware.Recoverer)

	// Public flood guards run before health pings, metadata reads, or file serves.
	trustedProxies := parseTrustedProxies(os.Getenv("TRUSTED_PROXY_CIDRS"))
	staticIPLimit := rateLimitIP(newTokenBucketLimiter(publicStaticRatePerSec, publicStaticBurst), trustedProxies)
	downloadIPLimit := rateLimitIP(newTokenBucketLimiter(publicDownloadRatePerSec, publicDownloadBurst), trustedProxies)

	r.With(staticIPLimit).Get("/", handleLandingPage(deps.APKFilePath, deps.SeasonTheme))
	r.With(staticIPLimit).Head("/", handleLandingPage(deps.APKFilePath, deps.SeasonTheme))
	r.With(staticIPLimit).Get("/assets/{file}", handleWebAsset())
	r.With(staticIPLimit).Head("/assets/{file}", handleWebAsset())
	r.With(downloadIPLimit).Get("/download/civgeo.apk", handleDownloadAPK(deps.APKFilePath))
	r.With(downloadIPLimit).Head("/download/civgeo.apk", handleDownloadAPK(deps.APKFilePath))

	r.Group(func(r chi.Router) {
		r.Use(middleware.Timeout(15 * time.Second))

		healthCheck := deps.healthCheck
		if healthCheck == nil {
			healthCheck = func(ctx context.Context) error {
				if deps.Pool == nil {
					return errors.New("database not configured")
				}
				return deps.Pool.Ping(ctx)
			}
		}
		healthIPLimit := rateLimitIP(newTokenBucketLimiter(publicHealthRatePerSec, publicHealthBurst), trustedProxies)
		r.With(healthIPLimit).Get("/healthz", func(w http.ResponseWriter, req *http.Request) {
			ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
			defer cancel()
			if err := healthCheck(ctx); err != nil {
				writeError(w, http.StatusServiceUnavailable, "db_unavailable", "database ping failed")
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		})

		r.Route("/api/v1", func(r chi.Router) {
			r.With(downloadIPLimit).Get("/app/version", handleAppVersion(deps.APKFilePath))
			r.With(staticIPLimit).Get("/hall-of-fame", handleHallOfFame(deps.WorldService, deps.Logger))

			// Forwarded IPs are honored only for explicitly configured reverse proxies.
			authIPLimit := rateLimitIP(newTokenBucketLimiter(1.0/5.0, 10), trustedProxies)
			r.Group(func(r chi.Router) {
				r.Use(authIPLimit)
				r.Post("/auth/register", handleRegister(deps.AuthService, deps.Logger))
				r.Post("/auth/login", handleLogin(deps.AuthService, deps.Logger))
			})

			r.Group(func(r chi.Router) {
				r.Use(auth.Middleware(deps.JWTSecret, writeError))
				gameLimit := rateLimitPlayer(newTokenBucketLimiter(2, 40))
				locationLimit := rateLimitPlayer(newTokenBucketLimiter(1, 20))
				tradeLimit := rateLimitPlayer(newTokenBucketLimiter(1, 20))
				readLimit := rateLimitPlayer(newTokenBucketLimiter(1, 20))
				// Coarse flood guard first. Each route below applies its own limiter
				// before sessionLimit, so revoked/flooded tokens do not cause DB lookups.
				r.Use(rateLimitPlayerFamily("session", newTokenBucketLimiter(8, 80)))
				sessionLimit := auth.SessionMiddleware(deps.SessionValidator, writeError)
				r.With(readLimit, sessionLimit).Get("/state", handleBootstrap(deps.WorldService, deps.Logger))
				r.With(readLimit, sessionLimit).Get("/world/bootstrap", handleBootstrap(deps.WorldService, deps.Logger))
				r.With(locationLimit, sessionLimit).Post("/location", handleUpdateLocation(deps.WorldService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/hexes/{h3}/harvest", handleHarvestHex(deps.WorldService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/findings/{id}/claim", handleClaimFinding(deps.FindingService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures", handleCreateStructure(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/contribute", handleContributeStructure(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/harvest", handleHarvestFarm(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/collect", handleCollectStructure(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/upgrade", handleUpgradeStructure(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/upgrade/start", handleStartStructureUpgrade(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/upgrade/contribute", handleContributeStructureUpgrade(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/upgrade/cancel", handleCancelStructureUpgrade(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/deposit", handleDepositFood(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/warehouse/deposit", handleDepositWarehouse(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/warehouse/withdraw", handleWithdrawWarehouse(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/power/refuel", handleRefuelPowerPlant(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/cancel-blueprint", handleCancelBlueprint(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/demolish", handleDemolishStructure(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/for-sale", handlePutStructureForSale(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/cancel-sale", handleCancelStructureSale(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/buy-structure", handleBuyStructure(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/structures/{id}/relocate", handleRelocateStructure(deps.StructureService, deps.Logger))
				r.With(readLimit, sessionLimit).Get("/markets/browse", handleBrowseMarkets(deps.MarketService, deps.Logger))
				r.With(readLimit, sessionLimit).Get("/markets/{structure_id}", handleGetMarket(deps.MarketService, deps.Logger))
				r.With(tradeLimit, sessionLimit).Post("/markets/{structure_id}/listings", handleCreateMarketListing(deps.MarketService, deps.Logger))
				r.With(tradeLimit, sessionLimit).Post("/markets/{structure_id}/listings/{listing_id}/buy", handleBuyMarketListing(deps.MarketService, deps.Logger))
				r.With(tradeLimit, sessionLimit).Post("/markets/{structure_id}/listings/{listing_id}/cancel", handleCancelMarketListing(deps.MarketService, deps.Logger))
				r.With(tradeLimit, sessionLimit).Post("/markets/{structure_id}/collect-tax", handleCollectMarketTax(deps.MarketService, deps.Logger))
				r.With(tradeLimit, sessionLimit).Post("/markets/{structure_id}/npc/sell", handleNPCSell(deps.MarketService, deps.Logger))
				r.With(tradeLimit, sessionLimit).Post("/markets/{structure_id}/npc/buy", handleNPCBuy(deps.MarketService, deps.Logger))
				r.With(tradeLimit, sessionLimit).Post("/markets/{structure_id}/boosts/buy", handleBuyMarketBoost(deps.MarketService, deps.Logger))
				r.With(tradeLimit, sessionLimit).Post("/markets/{structure_id}/specials/claim", handleClaimMarketSpecial(deps.MarketService, deps.Logger))
				r.With(tradeLimit, sessionLimit).Post("/markets/{structure_id}/orders", handleCreateBuyOrder(deps.MarketService, deps.Logger))
				r.With(tradeLimit, sessionLimit).Post("/markets/{structure_id}/orders/{order_id}/fulfill", handleFulfillBuyOrder(deps.MarketService, deps.Logger))
				r.With(tradeLimit, sessionLimit).Post("/markets/{structure_id}/orders/{order_id}/cancel", handleCancelBuyOrder(deps.MarketService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/home/place", handlePlaceHome(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/home/upgrade", handleUpgradeHome(deps.StructureService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/home/relics/slot", handleSlotRelic(deps.StructureService, deps.Logger))
				r.With(readLimit, sessionLimit).Get("/social/hub", handleSocialHub(deps.WorldService, deps.Logger))
				r.With(readLimit, sessionLimit).Get("/tech", handleGetTechTree(deps.WorldService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/tech/{id}/research", handleResearchTech(deps.WorldService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/tech/cancel", handleCancelTechResearch(deps.WorldService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/tech/synthesize-relic", handleSynthesizeRelic(deps.WorldService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/faction/festival", handleStartHarvestFestival(deps.WorldService, deps.Logger))
				r.With(readLimit, sessionLimit).Get("/wonders", handleListWonders(deps.WorldService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/wonders/{slug}/contribute", handleContributeWonder(deps.WorldService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/wandering/{id}/claim", handleClaimWanderingSpawn(deps.WorldService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/contracts/{id}/claim", handleClaimDailyContract(deps.WorldService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/faction/project/contribute", handleContributeWeeklyProject(deps.WorldService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/trails/start", handleStartTrail(deps.WorldService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/trails/cancel", handleCancelTrail(deps.WorldService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/storms/{id}/resolve", handleResolveStorm(deps.WorldService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/account/kin", handleChooseKin(deps.AuthService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/account/autopilot", handleSetAutopilot(deps.WorldService, deps.Logger))
				feedbackLimit := rateLimitPlayer(newTokenBucketLimiter(1.0/60.0, 5))
				r.With(feedbackLimit, sessionLimit).Post("/feedback", handleSubmitFeedback(deps.WorldService, deps.Logger))
				r.With(gameLimit, sessionLimit).Post("/account/password", handleChangePassword(deps.AuthService, deps.Logger))
				r.With(rateLimitPlayer(newTokenBucketLimiter(1.0/60.0, 2)), sessionLimit).Post("/account/location-recovery", handleRecoverLocation(deps.AuthService, deps.Logger))

				r.Group(func(r chi.Router) {
					r.Use(rateLimitPlayer(newTokenBucketLimiter(1.0/60.0, 3)))
					r.Use(sessionLimit)
					r.Post("/account/reset", handleResetProgress(deps.WorldService, deps.Logger))
				})
			})

			// Authenticated, server-side fog-masked raster tiles & active-only place labels.
			r.Group(func(r chi.Router) {
				r.Use(auth.Middleware(deps.JWTSecret, writeError))
				r.Use(rateLimitPlayerFamily("tiles", newTokenBucketLimiter(25, 120)))
				r.Use(auth.SessionMiddleware(deps.SessionValidator, writeError))
				r.Get("/tiles/places.geojson", handleServeAuthedPlaces(deps.TilesDir, deps.WorldService, deps.Logger))
				r.Get("/tiles/{z}/{x}/{y}", handleServeAuthedTile(deps.TilesDir, deps.SeasonTheme, deps.SeasonTilesDir, deps.WorldService, deps.Logger))
			})
		})
	})

	return r
}

func parseTrustedProxies(raw string) []*net.IPNet {
	var networks []*net.IPNet
	for _, value := range strings.Split(raw, ",") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		_, network, err := net.ParseCIDR(value)
		if err == nil {
			networks = append(networks, network)
			continue
		}
		ip := net.ParseIP(value)
		if ip == nil {
			continue
		}
		bits := 128
		if ip.To4() != nil {
			bits = 32
		}
		networks = append(networks, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
	}
	return networks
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

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	// Accept exactly one JSON value; a second value or trailing garbage is invalid.
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values")
		}
		return err
	}
	return nil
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
