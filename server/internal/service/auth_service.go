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

// AuthService handles registration, login, and account security.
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
	return s.RegisterWithKin(ctx, username, password, "")
}

// RegisterWithKin creates a new player with an optional starting Kin selection.
func (s *AuthService) RegisterWithKin(ctx context.Context, username, password, kin string) (AuthResult, error) {
	username = strings.TrimSpace(username)
	if !usernamePattern.MatchString(username) {
		return AuthResult{}, newAppError(http.StatusBadRequest, "invalid_username", "username must be 3-32 characters (letters, digits, _, -)")
	}
	if len(password) < 6 {
		return AuthResult{}, newAppError(http.StatusBadRequest, "invalid_password", "password must be at least 6 characters")
	}
	var kinPtr *string
	normKin := strings.TrimSpace(strings.ToLower(kin))
	if normKin != "" {
		if !IsValidKin(normKin) {
			return AuthResult{}, newAppError(http.StatusBadRequest, "invalid_kin", "kin must be one of: elf, dwarf, halfling, riverkin, arcankin, orc")
		}
		kinPtr = &normKin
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
	var authEpoch int64
	err = tx.QueryRow(ctx, `
		INSERT INTO players (username, password_hash, faction_id, kin)
		VALUES ($1, $2, $3, $4)
		RETURNING id::text, auth_epoch
	`, username, hash, factionID, kinPtr).Scan(&playerID, &authEpoch)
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
	token, err := auth.GenerateToken(s.jwtSecret, profile.ID, profile.Username, profile.FactionID, authEpoch)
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
	var authEpoch int64
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, password_hash, auth_epoch
		FROM players
		WHERE username = $1
	`, username).Scan(&playerID, &passwordHash, &authEpoch)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthResult{}, newAppError(http.StatusUnauthorized, "invalid_credentials", "invalid username or password")
		}
		return AuthResult{}, fmt.Errorf("query player: %w", err)
	}
	if !auth.CheckPassword(passwordHash, password) {
		return AuthResult{}, newAppError(http.StatusUnauthorized, "invalid_credentials", "invalid username or password")
	}

	// Era catch-up is a write-path operation. Bootstrap remains read-only.
	if err := syncEraRewards(ctx, s.pool, playerID); err != nil {
		return AuthResult{}, err
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return AuthResult{}, err
	}
	token, err := auth.GenerateToken(s.jwtSecret, profile.ID, profile.Username, profile.FactionID, authEpoch)
	if err != nil {
		return AuthResult{}, fmt.Errorf("generate token: %w", err)
	}
	return AuthResult{Token: token, Player: profile}, nil
}

// RecoverLocation verifies the account password and clears only location trust.
// Gameplay progress, discoveries, inventory, structures, and Era claims are kept.
func (s *AuthService) RecoverLocation(ctx context.Context, playerID, currentPassword string) error {
	if currentPassword == "" {
		return newAppError(http.StatusBadRequest, "missing_credentials", "current password is required")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin location recovery tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var passwordHash string
	if err := tx.QueryRow(ctx, `SELECT password_hash FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&passwordHash); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return newAppError(http.StatusNotFound, "player_not_found", "player does not exist")
		}
		return fmt.Errorf("lock player for location recovery: %w", err)
	}
	if !auth.CheckPassword(passwordHash, currentPassword) {
		return newAppError(http.StatusUnauthorized, "invalid_credentials", "current password is incorrect")
	}
	if _, err := tx.Exec(ctx, `
		UPDATE players
		SET last_h3 = NULL, last_lat = NULL, last_lon = NULL,
		    verified_location_at = NULL,
		    last_reported_h3 = NULL, last_reported_lat = NULL,
		    last_reported_lon = NULL, last_reported_at = NULL,
		    location_revalidation_required = FALSE
		WHERE id = $1
	`, playerID); err != nil {
		return fmt.Errorf("clear location trust: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit location recovery: %w", err)
	}
	return nil
}

// ChangePassword verifies the current password, atomically revokes every older
// token by incrementing auth_epoch, and returns a replacement token for this session.
func (s *AuthService) ChangePassword(ctx context.Context, playerID, currentPassword, newPassword string) (AuthResult, error) {
	if currentPassword == "" || newPassword == "" {
		return AuthResult{}, newAppError(http.StatusBadRequest, "missing_credentials", "current and new passwords are required")
	}
	if len(newPassword) < 6 {
		return AuthResult{}, newAppError(http.StatusBadRequest, "invalid_password", "new password must be at least 6 characters")
	}
	newHash, err := auth.HashPassword(newPassword)
	if err != nil {
		return AuthResult{}, fmt.Errorf("hash new password: %w", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AuthResult{}, fmt.Errorf("begin password change tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var passwordHash string
	if err := tx.QueryRow(ctx, `SELECT password_hash FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&passwordHash); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthResult{}, newAppError(http.StatusNotFound, "player_not_found", "player does not exist")
		}
		return AuthResult{}, fmt.Errorf("lock player for password change: %w", err)
	}
	if !auth.CheckPassword(passwordHash, currentPassword) {
		return AuthResult{}, newAppError(http.StatusUnauthorized, "invalid_credentials", "current password is incorrect")
	}
	var authEpoch int64
	if err := tx.QueryRow(ctx, `
		UPDATE players
		SET password_hash = $1, auth_epoch = auth_epoch + 1
		WHERE id = $2
		RETURNING auth_epoch
	`, newHash, playerID).Scan(&authEpoch); err != nil {
		return AuthResult{}, fmt.Errorf("update password and auth epoch: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AuthResult{}, fmt.Errorf("commit password change: %w", err)
	}

	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return AuthResult{}, err
	}
	token, err := auth.GenerateToken(s.jwtSecret, profile.ID, profile.Username, profile.FactionID, authEpoch)
	if err != nil {
		return AuthResult{}, fmt.Errorf("generate replacement token: %w", err)
	}
	return AuthResult{Token: token, Player: profile}, nil
}
