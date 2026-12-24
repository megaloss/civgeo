package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"civ-server/internal/auth"
	"github.com/go-chi/chi/v5"
)

func TestTokenBucketLimiterRefillAndBurst(t *testing.T) {
	limiter := newTokenBucketLimiter(1, 2)
	now := time.Unix(100, 0)
	limiter.now = func() time.Time { return now }
	if !limiter.allow("player") || !limiter.allow("player") {
		t.Fatal("initial burst was not available")
	}
	if limiter.allow("player") {
		t.Fatal("third immediate request should be limited")
	}
	if !limiter.allow("other") {
		t.Fatal("buckets must be independent")
	}
	now = now.Add(1500 * time.Millisecond)
	if !limiter.allow("player") {
		t.Fatal("token did not refill")
	}
	if limiter.allow("player") {
		t.Fatal("partial token must not allow another request")
	}
}

func TestClientIPSpoofingAndTrustedProxy(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.RemoteAddr = "203.0.113.10:1234"
	req.Header.Set("X-Forwarded-For", "198.51.100.8")
	if got := clientIP(req, nil); got != "203.0.113.10" {
		t.Fatalf("untrusted forwarding header changed IP to %q", got)
	}

	proxies := parseTrustedProxies("203.0.113.0/24")
	if got := clientIP(req, proxies); got != "198.51.100.8" {
		t.Fatalf("trusted proxy IP = %q", got)
	}
	req.Header.Set("X-Forwarded-For", "198.51.100.8, 203.0.113.10")
	if got := clientIP(req, proxies); got != "198.51.100.8" {
		t.Fatalf("trusted proxy chain IP = %q", got)
	}
}

func TestPlayerRateLimitReturns429(t *testing.T) {
	const secret = "test-secret-with-at-least-32-characters"
	token, err := auth.GenerateToken(secret, "player-1", "tester", "faction-1", 0)
	if err != nil {
		t.Fatal(err)
	}
	var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler = rateLimitPlayer(newTokenBucketLimiter(0.0001, 1))(handler)
	handler = auth.Middleware(secret, writeError)(handler)

	request := func() *http.Request {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/location", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		return req
	}
	first := httptest.NewRecorder()
	handler.ServeHTTP(first, request())
	if first.Code != http.StatusNoContent {
		t.Fatalf("first status = %d", first.Code)
	}
	second := httptest.NewRecorder()
	handler.ServeHTTP(second, request())
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, body=%s", second.Code, second.Body.String())
	}
	if second.Header().Get("Retry-After") == "" {
		t.Fatal("429 response missing Retry-After")
	}
}

func TestClientIPRejectsInvalidForwardedBucketKeys(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.RemoteAddr = "203.0.113.10:1234"
	proxies := parseTrustedProxies("203.0.113.0/24")
	req.Header.Set("X-Real-IP", "198.51.100.99")
	for _, header := range []string{"not-an-ip", "also-bad, 203.0.113.10"} {
		req.Header.Set("X-Forwarded-For", header)
		if got := clientIP(req, proxies); got != "203.0.113.10" {
			t.Fatalf("invalid forwarding header %q produced bucket key %q", header, got)
		}
	}
	req.Header.Del("X-Forwarded-For")
	if got := clientIP(req, proxies); got != "203.0.113.10" {
		t.Fatalf("unvalidated X-Real-IP produced bucket key %q", got)
	}
}

func TestPlayerRateLimitUsesStableRouteFamily(t *testing.T) {
	const secret = "test-secret-with-at-least-32-characters"
	token, err := auth.GenerateToken(secret, "player-1", "tester", "faction-1", 0)
	if err != nil {
		t.Fatal(err)
	}
	endpoint := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	r := chi.NewRouter()
	r.With(auth.Middleware(secret, writeError), rateLimitPlayer(newTokenBucketLimiter(0.0001, 2))).
		Post("/api/v1/structures/{id}/contribute", endpoint.ServeHTTP)
	for i, path := range []string{"/api/v1/structures/a/contribute", "/api/v1/structures/b/contribute", "/api/v1/structures/c/contribute"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		want := http.StatusNoContent
		if i == 2 {
			want = http.StatusTooManyRequests
		}
		if rec.Code != want {
			t.Fatalf("request %d (%s): status=%d want=%d", i+1, path, rec.Code, want)
		}
	}
}

func TestClientIPAllTrustedChainCannotRotateBuckets(t *testing.T) {
	proxies := parseTrustedProxies("203.0.113.0/24,198.51.100.0/24,192.0.2.0/24")
	limiter := newTokenBucketLimiter(0.0001, 2)
	handler := rateLimitIP(limiter, proxies)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for i, spoofed := range []string{"192.0.2.1", "192.0.2.2", "192.0.2.3"} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		req.RemoteAddr = "203.0.113.10:1234"
		req.Header.Set("X-Forwarded-For", spoofed+", 198.51.100.20, 203.0.113.10")
		if got := clientIP(req, proxies); got != "203.0.113.10" {
			t.Fatalf("all-trusted chain used unverified client IP %q", got)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		want := http.StatusNoContent
		if i == 2 {
			want = http.StatusTooManyRequests
		}
		if rec.Code != want {
			t.Fatalf("spoofed request %d status=%d want=%d", i+1, rec.Code, want)
		}
	}
}

func TestPlayerRateLimitThrottlesGetAndUsesDistinctSessionFamily(t *testing.T) {
	const secret = "test-secret-with-at-least-32-characters"
	token, err := auth.GenerateToken(secret, "player-1", "tester", "faction-1", 3)
	if err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	endpoint := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	r.Use(auth.Middleware(secret, writeError))
	r.Use(rateLimitPlayerFamily("session", newTokenBucketLimiter(100, 100)))
	r.With(rateLimitPlayer(newTokenBucketLimiter(0.0001, 2))).Get("/api/v1/world/bootstrap", endpoint.ServeHTTP)
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/world/bootstrap", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		want := http.StatusNoContent
		if i == 2 {
			want = http.StatusTooManyRequests
		}
		if rec.Code != want {
			t.Fatalf("GET %d status=%d want=%d body=%s", i+1, rec.Code, want, rec.Body.String())
		}
	}
}
