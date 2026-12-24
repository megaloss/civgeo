package httpapi

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"civ-server/internal/auth"
	"github.com/go-chi/chi/v5"
)

const (
	publicStaticRatePerSec   = 10.0
	publicStaticBurst        = 30
	publicHealthRatePerSec   = 1.0
	publicHealthBurst        = 8
	publicDownloadRatePerSec = 1.0
	publicDownloadBurst      = 8

	maxTokenBuckets            = 4096
	tokenBucketIdleTimeout     = 10 * time.Minute
	tokenBucketCleanupInterval = time.Minute
)

// tokenBucketLimiter is an in-memory, per-process token bucket. Deployments with
// multiple API replicas must also enforce equivalent limits at their proxy.
type tokenBucketLimiter struct {
	mu          sync.Mutex
	ratePerSec  float64
	burst       float64
	buckets     map[string]*tokenBucket
	overflow    *tokenBucket
	maxBuckets  int
	lastCleanup time.Time
	now         func() time.Time
}

type tokenBucket struct {
	tokens    float64
	updatedAt time.Time
}

func newTokenBucketLimiter(ratePerSec float64, burst int) *tokenBucketLimiter {
	return &tokenBucketLimiter{
		ratePerSec: ratePerSec,
		burst:      float64(burst),
		buckets:    make(map[string]*tokenBucket),
		maxBuckets: maxTokenBuckets,
		now:        time.Now,
	}
}

func (l *tokenBucketLimiter) allow(key string) bool {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	// Cleanup is time-based and runs for denied requests too. Do not tie it to
	// the number of allowed calls: a flood must not disable memory reclamation.
	if l.lastCleanup.IsZero() || now.Sub(l.lastCleanup) >= tokenBucketCleanupInterval {
		l.cleanupLocked(now)
		l.lastCleanup = now
	}

	b := l.buckets[key]
	if b == nil {
		if len(l.buckets) >= l.maxBuckets {
			// Once the per-key map is full, all new identities share one bucket.
			// This fails closed without allowing unbounded memory growth.
			if l.overflow == nil {
				l.overflow = &tokenBucket{tokens: l.burst, updatedAt: now}
			}
			b = l.overflow
		} else {
			b = &tokenBucket{tokens: l.burst, updatedAt: now}
			l.buckets[key] = b
		}
	}
	elapsed := now.Sub(b.updatedAt).Seconds()
	if elapsed > 0 {
		b.tokens = min(l.burst, b.tokens+elapsed*l.ratePerSec)
	}
	b.updatedAt = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (l *tokenBucketLimiter) cleanupLocked(now time.Time) {
	for key, candidate := range l.buckets {
		if now.Sub(candidate.updatedAt) > tokenBucketIdleTimeout {
			delete(l.buckets, key)
		}
	}
	if l.overflow != nil && now.Sub(l.overflow.updatedAt) > tokenBucketIdleTimeout {
		l.overflow = nil
	}
}

func rateLimitIP(l *tokenBucketLimiter, trustedProxies []*net.IPNet) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !l.allow(clientIP(r, trustedProxies)) {
				writeRateLimited(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func rateLimitPlayer(l *tokenBucketLimiter) func(http.Handler) http.Handler {
	return rateLimitPlayerFamily("", l)
}

func rateLimitPlayerFamily(family string, l *tokenBucketLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := auth.ClaimsFromContext(r.Context())
			if !ok || claims.PlayerID == "" {
				writeError(w, http.StatusUnauthorized, "unauthorized", "missing player claims")
				return
			}
			// Chi has matched the route before endpoint middleware runs. Using the
			// pattern keeps IDs out of bucket keys while separating action types.
			route := r.URL.Path // fallback for middleware used outside Chi
			if routeCtx := chi.RouteContext(r.Context()); routeCtx != nil && routeCtx.RoutePattern() != "" {
				route = routeCtx.RoutePattern()
			}
			if !l.allow(family + "\x00" + route + "\x00" + claims.PlayerID) {
				writeRateLimited(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func writeRateLimited(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "1")
	writeError(w, http.StatusTooManyRequests, "rate_limited", "too many requests; slow down and try again")
}

// clientIP uses forwarding headers only when the immediate peer is a trusted proxy.
// Walking from the nearest hop outwards prevents a client prepending a spoofed address.
func clientIP(r *http.Request, trustedProxies []*net.IPNet) string {
	remote := hostOnly(r.RemoteAddr)
	remoteIP := net.ParseIP(remote)
	if remoteIP == nil || !ipTrusted(remoteIP, trustedProxies) {
		return remote
	}

	forwarded := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(forwarded) - 1; i >= 0; i-- {
		candidate := strings.TrimSpace(forwarded[i])
		ip := net.ParseIP(candidate)
		if ip == nil {
			continue
		}
		if !ipTrusted(ip, trustedProxies) {
			return candidate
		}
	}
	// If every hop is trusted, there is no verified client address in the
	// chain. Use the immediate peer rather than a spoofable leftmost value.
	// Do not fall back to X-Real-IP: unlike a validated forwarding chain, a
	// trusted proxy may pass a client-supplied value through unchanged.
	return remote
}

func hostOnly(address string) string {
	host, _, err := net.SplitHostPort(address)
	if err == nil {
		return host
	}
	return strings.Trim(address, "[]")
}

func ipTrusted(ip net.IP, trustedProxies []*net.IPNet) bool {
	for _, network := range trustedProxies {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}
