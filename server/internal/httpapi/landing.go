package httpapi

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

//go:embed web/index.html web/releases.json web/assets/*.png
var webFS embed.FS

var landingTmpl = template.Must(template.ParseFS(webFS, "web/index.html"))
var embeddedReleases = mustLoadReleases()

type releaseNote struct {
	Version    string   `json:"version"`
	Build      int      `json:"build"`
	Date       string   `json:"date"`
	Title      string   `json:"title"`
	Highlights []string `json:"highlights"`
}

func mustLoadReleases() []releaseNote {
	raw, err := webFS.ReadFile("web/releases.json")
	if err != nil {
		panic(fmt.Errorf("read embedded releases.json: %w", err))
	}
	var notes []releaseNote
	if err := json.Unmarshal(raw, &notes); err != nil {
		panic(fmt.Errorf("parse embedded releases.json: %w", err))
	}
	return notes
}

type landingPageData struct {
	HasAPK        bool
	VersionCode   int
	VersionName   string
	APKSizeHuman  string
	UpdatedDate   string
	SeasonTheme   string
	IsChristmas   bool
	LatestRelease *releaseNote
	OlderReleases []releaseNote
}

var (
	errAPKNotConfigured = errors.New("apk_not_configured")
	errAPKNotFound      = errors.New("apk_not_found")
	errMetadataMissing  = errors.New("apk_metadata_missing")
	errMetadataInvalid  = errors.New("apk_metadata_invalid")
)

func readAppVersion(apkPath string) (appVersionResponse, error) {
	if apkPath == "" {
		return appVersionResponse{}, errAPKNotConfigured
	}
	apkInfo, err := os.Stat(apkPath)
	if err != nil || apkInfo.IsDir() {
		return appVersionResponse{}, errAPKNotFound
	}

	metaPath := filepath.Join(filepath.Dir(apkPath), "output-metadata.json")
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return appVersionResponse{}, errMetadataMissing
	}
	var meta androidOutputMetadata
	if err := json.Unmarshal(raw, &meta); err != nil || len(meta.Elements) == 0 || meta.Elements[0].VersionCode <= 0 {
		return appVersionResponse{}, errMetadataInvalid
	}

	return appVersionResponse{
		VersionCode:  meta.Elements[0].VersionCode,
		VersionName:  meta.Elements[0].VersionName,
		DownloadURL:  "/download/civgeo.apk",
		APKSizeBytes: apkInfo.Size(),
		UpdatedAt:    apkInfo.ModTime().UTC().Format(time.RFC3339),
	}, nil
}

func formatBytes(b int64) string {
	const (
		kb = 1024.0
		mb = kb * 1024.0
	)
	switch {
	case b >= int64(mb):
		return fmt.Sprintf("%.1f MB", float64(b)/mb)
	case b >= int64(kb):
		return fmt.Sprintf("%.0f KB", float64(b)/kb)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func handleLandingPage(apkPath, seasonTheme string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var data landingPageData
		if ver, err := readAppVersion(apkPath); err == nil {
			updatedDate := ver.UpdatedAt
			if ts, parseErr := time.Parse(time.RFC3339, ver.UpdatedAt); parseErr == nil {
				updatedDate = ts.UTC().Format("2006-01-02 15:04 UTC")
			}
			data = landingPageData{
				HasAPK:       true,
				VersionCode:  ver.VersionCode,
				VersionName:  ver.VersionName,
				APKSizeHuman: formatBytes(ver.APKSizeBytes),
				UpdatedDate:  updatedDate,
			}
		}
		data.SeasonTheme = seasonTheme
		data.IsChristmas = seasonTheme == "christmas"

		if len(embeddedReleases) > 0 {
			latest := embeddedReleases[0]
			data.LatestRelease = &latest
			if len(embeddedReleases) > 1 {
				data.OlderReleases = embeddedReleases[1:]
			}
		}

		var buf bytes.Buffer
		if err := landingTmpl.Execute(&buf, data); err != nil {
			http.Error(w, "failed to render landing page", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = buf.WriteTo(w)
		}
	}
}

func handleWebAsset() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		file := chi.URLParam(r, "file")
		if file == "" || strings.Contains(file, "/") || strings.Contains(file, "\\") || strings.Contains(file, "..") || !strings.HasSuffix(file, ".png") {
			http.NotFound(w, r)
			return
		}
		payload, err := webFS.ReadFile("web/assets/" + file)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(payload)
		}
	}
}
