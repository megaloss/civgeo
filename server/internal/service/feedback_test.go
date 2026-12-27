package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"civ-server/internal/config"
)

func TestConfigFeedbackAllowlist(t *testing.T) {
	cfg := config.Config{
		FeedbackDir:          t.TempDir(),
		FeedbackAllowedUsers: []string{"yurick", "Mikhail", "Tom", "Serge"},
	}
	for _, u := range []string{"yurick", "YURICK", "mikhail", "Mikhail", "tom", "Serge"} {
		if !cfg.IsFeedbackAllowed(u) {
			t.Fatalf("expected %q to be allowed", u)
		}
	}
	for _, u := range []string{"stranger", "", "yurick2"} {
		if cfg.IsFeedbackAllowed(u) {
			t.Fatalf("expected %q to be denied", u)
		}
	}
	cfgNoDir := config.Config{FeedbackAllowedUsers: []string{"yurick"}}
	if cfgNoDir.IsFeedbackAllowed("yurick") {
		t.Fatal("expected feedback denied when FeedbackDir is empty")
	}
}

func TestAppendFeedbackSeparatesBugsAndIdeas(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 27, 11, 15, 0, 0, time.UTC)
	hex := "8a196bb153a7fff"

	bugEntry := formatFeedbackMarkdown(now, "yurick", "Governor", 1500, "verified", "0.24.0", 40, &hex, "Map button overlaps")
	if _, err := appendFeedbackToFile(dir, "bug", bugEntry); err != nil {
		t.Fatalf("append bug: %v", err)
	}
	ideaEntry := formatFeedbackMarkdown(now, "Mikhail", "Pioneer", 250, "verified", "0.24.0", 40, nil, "Add seasonal lanterns")
	if _, err := appendFeedbackToFile(dir, "idea", ideaEntry); err != nil {
		t.Fatalf("append idea: %v", err)
	}

	bugsRaw, err := os.ReadFile(filepath.Join(dir, "bugs.md"))
	if err != nil {
		t.Fatalf("read bugs.md: %v", err)
	}
	if !strings.Contains(string(bugsRaw), "Map button overlaps") || !strings.Contains(string(bugsRaw), hex) {
		t.Fatalf("unexpected bugs.md content: %s", string(bugsRaw))
	}

	ideasRaw, err := os.ReadFile(filepath.Join(dir, "ideas.md"))
	if err != nil {
		t.Fatalf("read ideas.md: %v", err)
	}
	if !strings.Contains(string(ideasRaw), "Add seasonal lanterns") || strings.Contains(string(ideasRaw), "Hex:") {
		t.Fatalf("unexpected ideas.md content: %s", string(ideasRaw))
	}

	if _, err := appendFeedbackToFile(dir, "other", "x"); err == nil {
		t.Fatal("expected error for invalid feedback kind")
	}
}
