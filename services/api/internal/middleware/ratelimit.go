package middleware

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"clouddeck/api/internal/httpx"
)

// RateLimitStore is satisfied by Redis cache store for distributed rate limiting.
type RateLimitStore interface {
	AllowRateLimit(ctx context.Context, key string, maxRequests int, window time.Duration) (bool, error)
}

type rateBucket struct {
	count   int
	resetAt time.Time
}

// RateLimitByIP enforces a fixed-window request limit per client IP using in-memory buckets.
func RateLimitByIP(maxRequests int, window time.Duration) func(http.Handler) http.Handler {
	return RateLimitByIPWithStore(nil, "default", maxRequests, window)
}

// RateLimitByIPWithStore uses Redis when available for distributed rate limiting,
// and gracefully falls back to in-memory fixed-window buckets if Redis is unavailable.
func RateLimitByIPWithStore(store RateLimitStore, scope string, maxRequests int, window time.Duration) func(http.Handler) http.Handler {
	var (
		mu      sync.Mutex
		buckets = make(map[string]*rateBucket)
	)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := extractClientIP(r.RemoteAddr)

			if store != nil {
				redisKey := fmt.Sprintf("rl:%s:%s", scope, ip)
				allowed, err := store.AllowRateLimit(r.Context(), redisKey, maxRequests, window)
				if err == nil {
					if !allowed {
						httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests. Please try again later.")
						return
					}
					next.ServeHTTP(w, r)
					return
				}
			}

			now := time.Now()
			mu.Lock()
			b, exists := buckets[ip]
			if !exists || now.After(b.resetAt) {
				b = &rateBucket{count: 0, resetAt: now.Add(window)}
				buckets[ip] = b
			}
			b.count++
			exceeded := b.count > maxRequests
			mu.Unlock()

			if exceeded {
				httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests. Please try again later.")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func extractClientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}
