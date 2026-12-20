package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"civ-server/internal/auth"
	"civ-server/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{3,32}$`)

// AuthService handles registration and login.
type AuthService struct {
	pool      *pgxpool.Pool
	jwtSecret string
}

// NewAuthService creates an AuthService.
func NewAuthService(pool *pgxpool.Pool, jwtSecret string) *AuthService {
	return &AuthService{pool: pool, jwtSecret: jwtSecret}
}

// AuthResult contains the signed JWT and player profile.
type AuthResult struct {
	Token  string               `json:"token"`
	Player domain.PlayerProfile `json:"player"`
}

// Register creates a new player in the default co-op faction and returns a JWT.
func (s *AuthService) Register(ctx context.Context, username, password string) (AuthResult, error) {
	username = strings.TrimSpace(username)
	if !usernamePattern.MatchString(username) {
		return AuthResult{}, newAppError(http.StatusBadRequest, "invalid_username", "username must be 3-32 characters (letters, digits, _, -)")
	}
	if len(password) < 6 {
		return AuthResult{}, newAppError(http.StatusBadRequest, "invalid_password", "password must be at least 6 characters")
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return AuthResult{}, fmt.Errorf("hash password: %w", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AuthResult{}, fmt.Errorf("begin register tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var factionID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM factions WHERE slug = 'settlers'`).Scan(&factionID)
	if err != nil {
		return AuthResult{}, fmt.Errorf("lookup default faction: %w", err)
	}

	var playerID string
	err = tx.QueryRow(ctx, `
		INSERT INTO players (username, password_hash, faction_id)
		VALUES ($1, $2, $3)
		RETURNING id::text
	`, username, hash, factionID).Scan(&playerID)
	if err != nil {
		if isUniqueViolation(err) {
			return AuthResult{}, newAppError(http.StatusConflict, "username_taken", "username is already registered")
		}
		return AuthResult{}, fmt.Errorf("insert player: %w", err)
	}

	if err := recordCoinLedger(ctx, tx, playerID, 100, "seed", nil); err != nil {
		return AuthResult{}, fmt.Errorf("seed coin ledger: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AuthResult{}, fmt.Errorf("commit register tx: %w", err)
	}

	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return AuthResult{}, err
	}

	token, err := auth.GenerateToken(s.jwtSecret, profile.ID, profile.Username, profile.FactionID)
	if err != nil {
		return AuthResult{}, fmt.Errorf("generate token: %w", err)
	}

	return AuthResult{Token: token, Player: profile}, nil
}

// Login authenticates an existing player and returns a JWT.
func (s *AuthService) Login(ctx context.Context, username, password string) (AuthResult, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return AuthResult{}, newAppError(http.StatusBadRequest, "missing_credentials", "username and password are required")
	}

	var playerID, passwordHash string
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, password_hash
		FROM players
		WHERE username = $1
	`, username).Scan(&playerID, &passwordHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthResult{}, newAppError(http.StatusUnauthorized, "invalid_credentials", "invalid username or password")
		}
		return AuthResult{}, fmt.Errorf("query player: %w", err)
	}

	if !auth.CheckPassword(passwordHash, password) {
		return AuthResult{}, newAppError(http.StatusUnauthorized, "invalid_credentials", "invalid username or password")
	}

	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return AuthResult{}, err
	}

	token, err := auth.GenerateToken(s.jwtSecret, profile.ID, profile.Username, profile.FactionID)
	if err != nil {
		return AuthResult{}, fmt.Errorf("generate token: %w", err)
	}

	return AuthResult{Token: token, Player: profile}, nil
}

// ChangePassword verifies the player's current password and updates password_hash.
func (s *AuthService) ChangePassword(ctx context.Context, playerID, currentPassword, newPassword string) error {
	if currentPassword == "" || newPassword == "" {
		return newAppError(http.StatusBadRequest, "missing_credentials", "current and new passwords are required")
	}
	if len(newPassword) < 6 {
		return newAppError(http.StatusBadRequest, "invalid_password", "new password must be at least 6 characters")
	}

	var passwordHash string
	err := s.pool.QueryRow(ctx, `SELECT password_hash FROM players WHERE id = $1`, playerID).Scan(&passwordHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return newAppError(http.StatusNotFound, "player_not_found", "player does not exist")
		}
		return fmt.Errorf("query password hash: %w", err)
	}

	if !auth.CheckPassword(passwordHash, currentPassword) {
		return newAppError(http.StatusUnauthorized, "invalid_credentials", "current password is incorrect")
	}

	newHash, err := auth.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}

	if _, err := s.pool.Exec(ctx, `UPDATE players SET password_hash = $1 WHERE id = $2`, newHash, playerID); err != nil {
		return fmt.Errorf("update password hash: %w", err)
	}
	return nil
}
