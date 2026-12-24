package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"civ-server/internal/auth"
	"civ-server/internal/config"
	"civ-server/internal/eventbus"
)

func TestLocationPostgresRepeatedLongGapJumpsNeverGainTrust(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-long-jumps", 100)
	const lat = 52.1185
	const lon = 4.5225
	startCell := insertEraLocationHex(t, ctx, pool, "security-long-jumps-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	verifiedAt := time.Now().UTC().Add(-119 * time.Second).Truncate(time.Microsecond)
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
		       last_reported_lon = $4, last_reported_at = $5,
		       last_h3 = $2, last_lat = $3, last_lon = $4,
		       verified_location_at = $5, last_location_at = $5
		WHERE id = $1
	`, playerID, startCell, lat, lon, verifiedAt); err != nil {
		t.Fatal(err)
	}
	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 0, MaxAccuracyM: 100, MaxSpeedMPS: 1000}, eventbus.NewInMemoryBus(nil))

	// Repeat the exact old bypass. A distant stale report sets revalidation and
	// cannot move either anchor, so subsequent jumps cannot launder one another.
	for attempt := 0; attempt < 3; attempt++ {
		jumpLat := lat + 0.0045*float64(attempt+1) // about 500m, 1km, 1.5km
		insertEraLocationHex(t, ctx, pool, "security-long-jumps-test", jumpLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
		response, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: jumpLat, Lon: lon, AccuracyM: 10})
		if err != nil {
			t.Fatal(err)
		}
		if response.MovementAccepted || response.DistanceGainedM != 0 || len(response.NewlyDiscoveredH3) != 0 || len(response.Hexes) != 0 || response.Player.EraScore != 100 {
			t.Fatalf("long jump %d gained rewards: %+v", attempt+1, response)
		}
	}
	var discoveries, claims int
	var verifiedH3 *string
	var walked float64
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM hex_discoveries WHERE player_id = $1),
		(SELECT count(*) FROM player_era_rewards WHERE player_id = $1),
		last_h3, walked_meters FROM players WHERE id = $1
	`, playerID).Scan(&discoveries, &claims, &verifiedH3, &walked); err != nil {
		t.Fatal(err)
	}
	if discoveries != 0 || claims != 0 || walked != 0 || verifiedH3 == nil || *verifiedH3 != startCell {
		t.Fatalf("repeated jumps persisted: discoveries=%d claims=%d walked=%v h3=%v", discoveries, claims, walked, verifiedH3)
	}
}

func TestLocationPostgresCadenceDisplacementRejectsBuffedSpeedJump(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-buffed-jump", 0)
	const lat = 52.1285
	const lon = 4.5325
	startCell := insertEraLocationHex(t, ctx, pool, "security-buffed-jump-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
		       last_reported_lon = $4, last_reported_at = now() - interval '30 seconds',
		       last_h3 = $2, last_lat = $3, last_lon = $4,
		       verified_location_at = now(), last_location_at = now()
		WHERE id = $1
	`, playerID, startCell, lat, lon); err != nil {
		t.Fatal(err)
	}
	jumpLat := lat + 0.0045 // 500m in 30 seconds, even with a huge configured cap
	insertEraLocationHex(t, ctx, pool, "security-buffed-jump-test", jumpLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 0, MaxAccuracyM: 100, MaxSpeedMPS: 1000}, eventbus.NewInMemoryBus(nil))
	_, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: jumpLat, Lon: lon, AccuracyM: 10})
	requireSecurityErrorCode(t, err, "impossible_movement")
	var discoveries int
	var verifiedH3 *string
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM hex_discoveries WHERE player_id = $1), last_h3 FROM players WHERE id = $1`, playerID).Scan(&discoveries, &verifiedH3); err != nil {
		t.Fatal(err)
	}
	if discoveries != 0 || verifiedH3 == nil || *verifiedH3 != startCell {
		t.Fatalf("buffed jump changed trust: discoveries=%d h3=%v", discoveries, verifiedH3)
	}
}

func TestBootstrapPostgresDoesNotGrantPendingEraRewards(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-read-bootstrap", 300)
	world := NewWorldService(pool, config.Config{InteractionRadius: 1}, eventbus.NewInMemoryBus(nil))
	before, claimsBefore := readEraIntegrationState(t, ctx, pool, playerID)
	if _, err := world.Bootstrap(ctx, playerID); err != nil {
		t.Fatal(err)
	}
	after, claimsAfter := readEraIntegrationState(t, ctx, pool, playerID)
	if before != after || claimsBefore != 0 || claimsAfter != 0 {
		t.Fatalf("read-only bootstrap granted rewards: %+v/%d -> %+v/%d", before, claimsBefore, after, claimsAfter)
	}
}

func TestPasswordChangePostgresRevokesOldTokenAndIssuesReplacement(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	const password = "old-password-123"
	const newPassword = "new-password-456"
	const secret = "session-test-secret-with-32-characters"
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-auth-epoch", 0)
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE players SET password_hash = $1, auth_epoch = 4 WHERE id = $2`, hash, playerID); err != nil {
		t.Fatal(err)
	}
	profile, err := loadPlayerProfile(ctx, pool, playerID)
	if err != nil {
		t.Fatal(err)
	}
	oldToken, err := auth.GenerateToken(secret, profile.ID, profile.Username, profile.FactionID, 4)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewAuthService(pool, secret)
	replacement, err := svc.ChangePassword(ctx, playerID, password, newPassword)
	if err != nil {
		t.Fatal(err)
	}
	validator := auth.NewPostgresSessionValidator(pool)
	oldClaims, err := auth.ParseToken(secret, oldToken)
	if err != nil {
		t.Fatal(err)
	}
	if err := validator.ValidateSession(ctx, oldClaims); !errors.Is(err, auth.ErrInvalidSession) {
		t.Fatalf("old token remained valid: %v", err)
	}
	newClaims, err := auth.ParseToken(secret, replacement.Token)
	if err != nil {
		t.Fatal(err)
	}
	if newClaims.AuthEpoch != 5 {
		t.Fatalf("replacement epoch=%d want 5", newClaims.AuthEpoch)
	}
	if err := validator.ValidateSession(ctx, newClaims); err != nil {
		t.Fatalf("replacement token rejected: %v", err)
	}

	// Exercise actual middleware status codes, not only the service helper.
	var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler = auth.SessionMiddleware(validator, func(w http.ResponseWriter, status int, code, msg string) {
		w.WriteHeader(status)
	})(handler)
	handler = auth.Middleware(secret, func(w http.ResponseWriter, status int, code, msg string) {
		w.WriteHeader(status)
	})(handler)
	for _, tc := range []struct {
		token string
		want  int
	}{{oldToken, http.StatusUnauthorized}, {replacement.Token, http.StatusNoContent}} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/state", nil)
		req.Header.Set("Authorization", "Bearer "+tc.token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("token status=%d want=%d", rec.Code, tc.want)
		}
	}
	login, err := svc.Login(ctx, profile.Username, newPassword)
	if err != nil || login.Token == "" {
		t.Fatalf("new password login failed: %+v %v", login, err)
	}
}
