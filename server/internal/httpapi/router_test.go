package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"civ-server/internal/auth"
	"github.com/go-chi/chi/v5"
)

func TestRawMapRoutesAreRemoved(t *testing.T) {
	router := NewRouter(Dependencies{})
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		for _, path := range []string{
			"/tiles/15/16784/10786.png",
			"/tiles/1/0/0.png",
			"/tiles/places.geojson",
			"/tiles/../places.geojson",
		} {
			req := httptest.NewRequest(method, path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("%s %s status=%d want 404 body=%s", method, path, rec.Code, rec.Body.String())
			}
		}
	}
}

type fixedSessionValidator struct {
	err error
}

func (f fixedSessionValidator) ValidateSession(_ context.Context, _ *auth.Claims) error {
	return f.err
}

func TestAuthedTileRoutesRequireValidSession(t *testing.T) {
	const secret = "test_jwt_secret_minimum_32_characters"
	router := NewRouter(Dependencies{
		JWTSecret:        secret,
		SessionValidator: fixedSessionValidator{err: auth.ErrInvalidSession},
	})
	token, err := auth.GenerateToken(secret, "00000000-0000-0000-0000-000000000001", "yurick", "f-1", 0)
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	for _, path := range []string{
		"/api/v1/tiles/15/16784/10786.png",
		"/api/v1/tiles/places.geojson",
	} {
		// Unauthenticated -> 401
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 without token for %s, got %d", path, rec.Code)
		}
		// Revoked epoch -> 401
		req = httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for revoked token on %s, got %d", path, rec.Code)
		}
	}
}

func TestProtectedAccountRoutesRequireAuth(t *testing.T) {
	router := NewRouter(Dependencies{
		JWTSecret: "test_jwt_secret_minimum_32_characters",
	})

	for _, path := range []string{
		"/api/v1/account/password",
		"/api/v1/account/reset",
		"/api/v1/structures/00000000-0000-0000-0000-000000000001/harvest",
		"/api/v1/structures/00000000-0000-0000-0000-000000000001/deposit",
		"/api/v1/home/upgrade",
		"/api/v1/home/relics/slot",
	} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 without token for %s, got %d", path, rec.Code)
		}
	}
}

func TestAppVersionHandler(t *testing.T) {
	// 1. Missing APK returns 404 apk_not_available
	missingRouter := NewRouter(Dependencies{APKFilePath: filepath.Join(t.TempDir(), "app-debug.apk")})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/app/version", nil)
	rec := httptest.NewRecorder()
	missingRouter.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when APK missing, got %d", rec.Code)
	}

	// 2. Present APK + output-metadata.json returns 200 with Cache-Control: no-store
	dir := t.TempDir()
	apkPath := filepath.Join(dir, "app-debug.apk")
	if err := os.WriteFile(apkPath, []byte("apk-bytes-12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	metaJSON := `{"version":3,"elements":[{"type":"SINGLE","versionCode":2,"versionName":"0.2.0","outputFile":"app-debug.apk"}]}`
	if err := os.WriteFile(filepath.Join(dir, "output-metadata.json"), []byte(metaJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	router := NewRouter(Dependencies{APKFilePath: apkPath})
	req = httptest.NewRequest(http.MethodGet, "/api/v1/app/version", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /api/v1/app/version, got %d (%s)", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", cc)
	}

	var parsed appVersionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal appVersionResponse: %v", err)
	}
	if parsed.VersionCode != 2 || parsed.VersionName != "0.2.0" || parsed.DownloadURL != "/download/civgeo.apk" || parsed.APKSizeBytes != 15 || parsed.UpdatedAt == "" {
		t.Fatalf("unexpected appVersionResponse: %+v", parsed)
	}
}

func TestLandingPageAndAssets(t *testing.T) {
	// 1. With APK + output-metadata.json present, renders live version and APK link
	dir := t.TempDir()
	apkPath := filepath.Join(dir, "app-debug.apk")
	if err := os.WriteFile(apkPath, make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	metaJSON := `{"version":3,"elements":[{"type":"SINGLE","versionCode":5,"versionName":"0.3.2","outputFile":"app-debug.apk"}]}`
	if err := os.WriteFile(filepath.Join(dir, "output-metadata.json"), []byte(metaJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	router := NewRouter(Dependencies{APKFilePath: apkPath})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("expected text/html content-type, got %q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{"CivGeo", "/download/civgeo.apk", "v0.3.2", "Build 5", "Release Notes", "v0.4.0", "Home Hut Upgrades"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected landing page HTML to contain %q", want)
		}
	}

	// 2. Without APK configured, landing page still renders gracefully
	noAPKRouter := NewRouter(Dependencies{})
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	rec = httptest.NewRecorder()
	noAPKRouter.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "CivGeo") {
		t.Fatalf("expected graceful 200 landing page without APK, got %d", rec.Code)
	}

	// 3. Embedded sprite asset serves PNG bytes
	req = httptest.NewRequest(http.MethodGet, "/assets/ic_launcher.png", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /assets/ic_launcher.png, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("expected image/png, got %q", ct)
	}
	if !strings.HasPrefix(rec.Body.String(), "\x89PNG\r\n\x1a\n") {
		t.Fatalf("expected valid PNG magic header for /assets/ic_launcher.png")
	}

	// 4. Missing asset returns 404
	req = httptest.NewRequest(http.MethodGet, "/assets/does_not_exist.png", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing asset, got %d", rec.Code)
	}
}

type countingSessionValidator struct{ calls int }

func (v *countingSessionValidator) ValidateSession(context.Context, *auth.Claims) error {
	v.calls++
	return auth.ErrInvalidSession
}

func TestProtectedGetLimitRunsBeforeSessionLookup(t *testing.T) {
	const secret = "test_jwt_secret_minimum_32_characters"
	token, err := auth.GenerateToken(secret, "player-1", "tester", "faction-1", 0)
	if err != nil {
		t.Fatal(err)
	}
	validator := &countingSessionValidator{}
	readLimit := rateLimitPlayer(newTokenBucketLimiter(0.0001, 1))
	sessionLimit := auth.SessionMiddleware(validator, writeError)
	r := chi.NewRouter()
	r.Use(auth.Middleware(secret, writeError))
	r.With(readLimit, sessionLimit).Get("/api/v1/world/bootstrap", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	for i, want := range []int{http.StatusUnauthorized, http.StatusTooManyRequests} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/world/bootstrap", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("request %d status=%d want=%d", i+1, rec.Code, want)
		}
	}
	if validator.calls != 1 {
		t.Fatalf("session validator calls=%d want 1; limited flood reached database", validator.calls)
	}
}

func TestEveryProtectedRouteRejectsRevokedToken(t *testing.T) {
	const secret = "test_jwt_secret_minimum_32_characters"
	token, err := auth.GenerateToken(secret, "player-1", "tester", "faction-1", 1)
	if err != nil {
		t.Fatal(err)
	}
	validator := &countingSessionValidator{}
	router := NewRouter(Dependencies{JWTSecret: secret, SessionValidator: validator})
	id := "00000000-0000-0000-0000-000000000001"
	routes := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/state"},
		{http.MethodGet, "/api/v1/world/bootstrap"},
		{http.MethodPost, "/api/v1/location"},
		{http.MethodPost, "/api/v1/hexes/h3/harvest"},
		{http.MethodPost, "/api/v1/findings/" + id + "/claim"},
		{http.MethodPost, "/api/v1/structures"},
		{http.MethodPost, "/api/v1/structures/" + id + "/contribute"},
		{http.MethodPost, "/api/v1/structures/" + id + "/harvest"},
		{http.MethodPost, "/api/v1/structures/" + id + "/deposit"},
		{http.MethodPost, "/api/v1/structures/" + id + "/cancel-blueprint"},
		{http.MethodPost, "/api/v1/structures/" + id + "/demolish"},
		{http.MethodPost, "/api/v1/structures/" + id + "/for-sale"},
		{http.MethodPost, "/api/v1/structures/" + id + "/cancel-sale"},
		{http.MethodPost, "/api/v1/structures/" + id + "/buy-structure"},
		{http.MethodPost, "/api/v1/structures/" + id + "/relocate"},
		{http.MethodGet, "/api/v1/markets/" + id},
		{http.MethodPost, "/api/v1/markets/" + id + "/listings"},
		{http.MethodPost, "/api/v1/markets/" + id + "/listings/1/buy"},
		{http.MethodPost, "/api/v1/markets/" + id + "/listings/1/cancel"},
		{http.MethodPost, "/api/v1/markets/" + id + "/collect-tax"},
		{http.MethodPost, "/api/v1/markets/" + id + "/npc/sell"},
		{http.MethodPost, "/api/v1/markets/" + id + "/npc/buy"},
		{http.MethodPost, "/api/v1/home/place"},
		{http.MethodPost, "/api/v1/home/upgrade"},
		{http.MethodPost, "/api/v1/home/relics/slot"},
		{http.MethodPost, "/api/v1/account/password"},
		{http.MethodPost, "/api/v1/account/location-recovery"},
		{http.MethodPost, "/api/v1/account/reset"},
	}
	for _, route := range routes {
		req := httptest.NewRequest(route.method, route.path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s status=%d want 401 body=%s", route.method, route.path, rec.Code, rec.Body.String())
		}
	}
	if validator.calls != len(routes) {
		t.Fatalf("session validator calls=%d want %d", validator.calls, len(routes))
	}
}

func TestPublicHealthFloodReturns429BeforeDatabasePing(t *testing.T) {
	calls := 0
	router := NewRouter(Dependencies{
		healthCheck: func(context.Context) error {
			calls++
			return nil
		},
	})
	for i := 0; i < publicHealthBurst+1; i++ {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.RemoteAddr = "198.51.100.44:1234"
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		want := http.StatusOK
		if i == publicHealthBurst {
			want = http.StatusTooManyRequests
		}
		if rec.Code != want {
			t.Fatalf("health request %d status=%d want=%d body=%s", i+1, rec.Code, want, rec.Body.String())
		}
	}
	if calls != publicHealthBurst {
		t.Fatalf("database pings=%d want %d; limited flood reached health check", calls, publicHealthBurst)
	}
}

func TestPublicFileAndMetadataRoutesAreThrottled(t *testing.T) {
	for _, tc := range []struct {
		name    string
		path    string
		burst   int
		firstOK int
	}{
		{name: "landing", path: "/", burst: publicStaticBurst, firstOK: http.StatusOK},
		{name: "asset", path: "/assets/ic_launcher.png", burst: publicStaticBurst, firstOK: http.StatusOK},
		{name: "version", path: "/api/v1/app/version", burst: publicDownloadBurst, firstOK: http.StatusNotFound},
		{name: "apk", path: "/download/civgeo.apk", burst: publicDownloadBurst, firstOK: http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := NewRouter(Dependencies{})
			for i := 0; i < tc.burst+1; i++ {
				req := httptest.NewRequest(http.MethodGet, tc.path, nil)
				req.RemoteAddr = "198.51.100.45:1234"
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				want := tc.firstOK
				if i == tc.burst {
					want = http.StatusTooManyRequests
				}
				if rec.Code != want {
					t.Fatalf("request %d status=%d want=%d body=%s", i+1, rec.Code, want, rec.Body.String())
				}
			}
		})
	}
}

func TestPublicRateLimitSeparatesClientsUsingTrustedProxy(t *testing.T) {
	t.Setenv("TRUSTED_PROXY_CIDRS", "203.0.113.0/24")
	calls := 0
	router := NewRouter(Dependencies{healthCheck: func(context.Context) error {
		calls++
		return nil
	}})
	for i := 0; i < publicHealthBurst+1; i++ {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.RemoteAddr = "203.0.113.10:1234"
		req.Header.Set("X-Forwarded-For", "198.51.100.60")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if i < publicHealthBurst && rec.Code != http.StatusOK {
			t.Fatalf("first client request %d status=%d", i+1, rec.Code)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.RemoteAddr = "203.0.113.10:1234"
	req.Header.Set("X-Forwarded-For", "198.51.100.61")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("independent client shared limited bucket: status=%d", rec.Code)
	}
	if calls != publicHealthBurst+1 {
		t.Fatalf("health calls=%d want %d", calls, publicHealthBurst+1)
	}
}
