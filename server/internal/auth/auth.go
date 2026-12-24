package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type contextKey string

const claimsContextKey contextKey = "auth_claims"

// ErrInvalidSession means the token's player or auth epoch is no longer valid.
var ErrInvalidSession = errors.New("invalid or revoked session")

// Claims stores authenticated player identity in JWTs and request contexts.
type Claims struct {
	PlayerID  string `json:"player_id"`
	Username  string `json:"username"`
	FactionID string `json:"faction_id"`
	AuthEpoch int64  `json:"auth_epoch"`
	jwt.RegisteredClaims
}

// HashPassword hashes a plaintext password with bcrypt.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// CheckPassword verifies a plaintext password against a stored bcrypt hash.
func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// GenerateToken signs a 7-day HS256 JWT bound to a server-side auth epoch.
func GenerateToken(secret, playerID, username, factionID string, authEpoch int64) (string, error) {
	now := time.Now().UTC()
	claims := Claims{
		PlayerID:  playerID,
		Username:  username,
		FactionID: factionID,
		AuthEpoch: authEpoch,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   playerID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(7 * 24 * time.Hour)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

// ParseToken validates and parses an HS256 JWT.
func ParseToken(secret, tokenStr string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid || claims.PlayerID == "" {
		return nil, errors.New("invalid token claims")
	}
	return claims, nil
}

// Middleware authenticates Bearer JWT signatures and populates Claims in context.
// Production routes must also use SessionMiddleware after their rate limiter.
func Middleware(secret string, onError func(w http.ResponseWriter, status int, code, msg string)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			if !strings.HasPrefix(header, "Bearer ") {
				onError(w, http.StatusUnauthorized, "unauthorized", "missing bearer token")
				return
			}
			raw := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
			claims, err := ParseToken(secret, raw)
			if err != nil {
				onError(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
				return
			}
			ctx := context.WithValue(r.Context(), claimsContextKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// SessionValidator checks server-side session state for parsed claims.
type SessionValidator interface {
	ValidateSession(ctx context.Context, claims *Claims) error
}

// PostgresSessionValidator validates the per-player auth epoch in PostgreSQL.
type PostgresSessionValidator struct {
	pool *pgxpool.Pool
}

func NewPostgresSessionValidator(pool *pgxpool.Pool) *PostgresSessionValidator {
	return &PostgresSessionValidator{pool: pool}
}

func (v *PostgresSessionValidator) ValidateSession(ctx context.Context, claims *Claims) error {
	if v == nil || v.pool == nil {
		return fmt.Errorf("session validator is not configured")
	}
	var epoch int64
	err := v.pool.QueryRow(ctx, `SELECT auth_epoch FROM players WHERE id = $1`, claims.PlayerID).Scan(&epoch)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidSession
	}
	if err != nil {
		return fmt.Errorf("query auth epoch: %w", err)
	}
	if epoch != claims.AuthEpoch {
		return ErrInvalidSession
	}
	return nil
}

// SessionMiddleware rejects revoked tokens. Place it after rateLimitPlayer so
// flood requests are rejected before this database lookup.
func SessionMiddleware(validator SessionValidator, onError func(w http.ResponseWriter, status int, code, msg string)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if validator == nil {
				onError(w, http.StatusServiceUnavailable, "auth_unavailable", "session validation is not configured")
				return
			}
			claims, ok := ClaimsFromContext(r.Context())
			if !ok {
				onError(w, http.StatusUnauthorized, "unauthorized", "missing player claims")
				return
			}
			if err := validator.ValidateSession(r.Context(), claims); err != nil {
				if errors.Is(err, ErrInvalidSession) {
					onError(w, http.StatusUnauthorized, "unauthorized", "session is no longer valid")
				} else {
					onError(w, http.StatusServiceUnavailable, "auth_unavailable", "session validation is temporarily unavailable")
				}
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ClaimsFromContext retrieves authenticated player claims from request context.
func ClaimsFromContext(ctx context.Context) (*Claims, bool) {
	claims, ok := ctx.Value(claimsContextKey).(*Claims)
	return claims, ok
}
