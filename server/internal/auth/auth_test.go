package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPasswordAndTokenRoundtrip(t *testing.T) {
	hash, err := HashPassword("secret123")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !CheckPassword(hash, "secret123") {
		t.Fatal("CheckPassword should succeed for matching password")
	}
	if CheckPassword(hash, "wrong") {
		t.Fatal("CheckPassword should fail for mismatched password")
	}

	const secret = "test_jwt_secret_minimum_32_characters"
	token, err := GenerateToken(secret, "p-123", "alice", "f-1", 0)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	claims, err := ParseToken(secret, token)
	if err != nil {
		t.Fatalf("ParseToken failed: %v", err)
	}
	if claims.PlayerID != "p-123" || claims.Username != "alice" || claims.FactionID != "f-1" || claims.AuthEpoch != 0 {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	if _, err := ParseToken("different_secret_minimum_32_characters", token); err == nil {
		t.Fatal("ParseToken should fail with wrong secret")
	}

	newHash, err := HashPassword("new_secret_456")
	if err != nil {
		t.Fatalf("HashPassword rotated failed: %v", err)
	}
	if CheckPassword(newHash, "secret123") || !CheckPassword(newHash, "new_secret_456") {
		t.Fatal("rotated password hash verification mismatch")
	}
}

type fakeSessionValidator struct{ epoch int64 }

func (f fakeSessionValidator) ValidateSession(_ context.Context, claims *Claims) error {
	if claims.AuthEpoch != f.epoch {
		return ErrInvalidSession
	}
	return nil
}

func TestSessionMiddlewareRejectsRevokedEpoch(t *testing.T) {
	const secret = "test-secret-with-at-least-32-characters"
	oldToken, err := GenerateToken(secret, "p-123", "alice", "f-1", 1)
	if err != nil {
		t.Fatal(err)
	}
	newToken, err := GenerateToken(secret, "p-123", "alice", "f-1", 2)
	if err != nil {
		t.Fatal(err)
	}
	var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler = SessionMiddleware(fakeSessionValidator{epoch: 2}, func(w http.ResponseWriter, status int, code, msg string) {
		w.WriteHeader(status)
	})(handler)
	handler = Middleware(secret, func(w http.ResponseWriter, status int, code, msg string) {
		w.WriteHeader(status)
	})(handler)
	for _, tc := range []struct {
		token string
		want  int
	}{{oldToken, http.StatusUnauthorized}, {newToken, http.StatusNoContent}} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/state", nil)
		req.Header.Set("Authorization", "Bearer "+tc.token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("epoch token status=%d want=%d", rec.Code, tc.want)
		}
	}
	if !errors.Is(fakeSessionValidator{epoch: 2}.ValidateSession(context.Background(), &Claims{AuthEpoch: 1}), ErrInvalidSession) {
		t.Fatal("revoked epoch was not identified")
	}
}
