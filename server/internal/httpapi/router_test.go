package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTileAndPlacesHandlers(t *testing.T) {
	dir := t.TempDir()
	tileDir := filepath.Join(dir, "15", "16784")
	if err := os.MkdirAll(tileDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Minimal 1x1 PNG header bytes (just verifying exact file bytes & headers)
	tileBytes := []byte("\x89PNG\r\n\x1a\ntile")
	fallbackBytes := []byte("\x89PNG\r\n\x1a\nfallback")
	placesBytes := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"name":"Delft","class":"city"}}]}`)

	if err := os.WriteFile(filepath.Join(tileDir, "10786.png"), tileBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fallback.png"), fallbackBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "places.geojson"), placesBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	router := NewRouter(Dependencies{TilesDir: dir})

	// 1. Existing tile returns 200 and tile bytes
	req := httptest.NewRequest(http.MethodGet, "/tiles/15/16784/10786.png?v=minish1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for existing tile, got %d", rec.Code)
	}
	if rec.Body.String() != string(tileBytes) {
		t.Fatalf("unexpected tile body %q", rec.Body.String())
	}

	// 2. Missing tile inside valid coordinate range serves fallback.png
	req = httptest.NewRequest(http.MethodGet, "/tiles/15/100/100.png", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != string(fallbackBytes) {
		t.Fatalf("expected fallback 200, got %d body=%q", rec.Code, rec.Body.String())
	}

	// 3. Invalid / traversal coordinates rejected with 400 or 404
	for _, bad := range []string{"/tiles/abc/1/2.png", "/tiles/2/99/99.png", "/tiles/15/../10786.png"} {
		req = httptest.NewRequest(http.MethodGet, bad, nil)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound {
			t.Fatalf("expected 400/404 for %s, got %d", bad, rec.Code)
		}
	}

	// 4. places.geojson returns 200 with GeoJSON content-type
	req = httptest.NewRequest(http.MethodGet, "/tiles/places.geojson", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for places.geojson, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/geo+json" {
		t.Fatalf("expected application/geo+json, got %q", ct)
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
