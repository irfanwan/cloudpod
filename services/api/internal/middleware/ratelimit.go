package middleware

import (
	"net"
	"net/http"
	"sync"
	"time"

	"clouddeck/api/internal/httpx"
)

type rateBucket struct {
	count   int
	resetAt time.Time
}

// RateLimitByIP enforces a simple fixed-window request limit per client IP.
// Suitable for protecting login/register endpoints in a single-instance local POC.
func RateLimitByIP(maxRequests int, window time.Duration) func(http.Handler) http.Handler {
	var (
		mu      sync.Mutex
		buckets = make(map[string]*rateBucket)
	)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := extractClientIP(r.RemoteAddr)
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
