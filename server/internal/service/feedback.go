package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	MaxFeedbackMessageLen = 2000
	MinFeedbackMessageLen = 3
)

var feedbackFileMu sync.Mutex

// FeedbackRequest is submitted by allowlisted testers to report a bug or suggest an idea.
type FeedbackRequest struct {
	Kind       string `json:"kind"` // "bug" or "idea"
	Message    string `json:"message"`
	AppVersion string `json:"app_version,omitempty"`
	AppBuild   int    `json:"app_build,omitempty"`
	GpsStatus  string `json:"gps_status,omitempty"`
	IncludeHex bool   `json:"include_hex,omitempty"`
}

// FeedbackResponse confirms that the feedback entry was appended to the corresponding file.
type FeedbackResponse struct {
	Saved   bool   `json:"saved"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

func sanitizeSingleLine(s string, maxLen int) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)
	if len(s) > maxLen {
		s = s[:maxLen]
	}
	return s
}

func formatFeedbackMarkdown(
	now time.Time,
	username string,
	eraName string,
	eraScore int,
	gpsStatus string,
	appVersion string,
	appBuild int,
	hexOpt *string,
	message string,
) string {
	ver := sanitizeSingleLine(appVersion, 32)
	if ver == "" {
		ver = "unknown"
	}
	gps := sanitizeSingleLine(gpsStatus, 32)
	if gps == "" {
		gps = "unknown"
	}
	user := sanitizeSingleLine(username, 64)
	ts := now.UTC().Format("2006-01-02 15:04 UTC")
	meta := fmt.Sprintf("- **Era:** %s (%d) • **GPS:** `%s`", eraName, eraScore, gps)
	if hexOpt != nil && *hexOpt != "" {
		meta += fmt.Sprintf(" • **Hex:** `%s`", sanitizeSingleLine(*hexOpt, 32))
	}
	return fmt.Sprintf("## [%s] %s (v%s / build %d)\n%s\n\n%s\n\n---\n\n",
		ts, user, ver, appBuild, meta, strings.TrimSpace(message))
}

func appendFeedbackToFile(feedbackDir, kind, entry string) (string, error) {
	if strings.TrimSpace(feedbackDir) == "" {
		return "", newAppError(http.StatusServiceUnavailable, "feedback_disabled", "feedback storage is not configured")
	}
	var filename string
	switch kind {
	case "bug":
		filename = "bugs.md"
	case "idea":
		filename = "ideas.md"
	default:
		return "", newAppError(http.StatusBadRequest, "invalid_kind", "kind must be 'bug' or 'idea'")
	}

	feedbackFileMu.Lock()
	defer feedbackFileMu.Unlock()

	if err := os.MkdirAll(feedbackDir, 0o755); err != nil {
		return "", fmt.Errorf("create feedback dir: %w", err)
	}
	target := filepath.Join(feedbackDir, filename)
	f, err := os.OpenFile(target, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return "", fmt.Errorf("open feedback file %s: %w", filename, err)
	}
	defer f.Close()
	if _, err := f.WriteString(entry); err != nil {
		return "", fmt.Errorf("write feedback file %s: %w", filename, err)
	}
	return target, nil
}

// SubmitFeedback validates tester allowlist membership and appends a bug report or idea to Markdown.
func (s *WorldService) SubmitFeedback(ctx context.Context, playerID string, req FeedbackRequest) (FeedbackResponse, error) {
	if strings.TrimSpace(s.cfg.FeedbackDir) == "" {
		return FeedbackResponse{}, newAppError(http.StatusServiceUnavailable, "feedback_disabled", "feedback reporting is not configured on this server")
	}

	var username string
	var eraScore int
	var lastH3 *string
	if err := s.pool.QueryRow(ctx, `
		SELECT username, era_score, last_h3
		FROM players
		WHERE id = $1
	`, playerID).Scan(&username, &eraScore, &lastH3); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return FeedbackResponse{}, newAppError(http.StatusNotFound, "player_not_found", "player does not exist")
		}
		return FeedbackResponse{}, fmt.Errorf("load player for feedback: %w", err)
	}

	if !s.cfg.IsFeedbackAllowed(username) {
		return FeedbackResponse{}, newAppError(http.StatusForbidden, "feedback_not_allowed", "feedback reporting is restricted to authorized testers")
	}

	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind != "bug" && kind != "idea" {
		return FeedbackResponse{}, newAppError(http.StatusBadRequest, "invalid_kind", "kind must be 'bug' or 'idea'")
	}
	msg := strings.TrimSpace(req.Message)
	msgLen := utf8.RuneCountInString(msg)
	if msgLen < MinFeedbackMessageLen {
		return FeedbackResponse{}, newAppError(http.StatusBadRequest, "message_too_short", "please write at least a few characters")
	}
	if msgLen > MaxFeedbackMessageLen {
		return FeedbackResponse{}, newAppError(http.StatusBadRequest, "message_too_long", fmt.Sprintf("feedback must be %d characters or fewer", MaxFeedbackMessageLen))
	}

	var hexOpt *string
	if req.IncludeHex && lastH3 != nil && *lastH3 != "" {
		hexOpt = lastH3
	}
	eraName := BuildEraProgress(eraScore).Name
	entry := formatFeedbackMarkdown(time.Now().UTC(), username, eraName, eraScore, req.GpsStatus, req.AppVersion, req.AppBuild, hexOpt, msg)
	if _, err := appendFeedbackToFile(s.cfg.FeedbackDir, kind, entry); err != nil {
		return FeedbackResponse{}, err
	}

	replyMsg := "Bug report saved — thanks for testing!"
	if kind == "idea" {
		replyMsg = "Idea saved — thanks for the suggestion!"
	}
	return FeedbackResponse{
		Saved:   true,
		Kind:    kind,
		Message: replyMsg,
	}, nil
}
