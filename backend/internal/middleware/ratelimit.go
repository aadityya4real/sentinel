package middleware

import (
	"encoding/json"
	"net"
	"net/http"
	"sync"
	"time"
)

// tokenBucket holds the rate-limiting state for a single IP address.
type tokenBucket struct {
	mu       sync.Mutex
	tokens   float64
	capacity float64
	rate     float64 // tokens added per second
	last     time.Time
}

// allow returns true when the bucket has at least one token to spend,
// consuming it atomically. It also returns the current token count after
// the refill so callers can populate Retry-After headers.
func (b *tokenBucket) allow() (ok bool, remaining float64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	elapsed := now.Sub(b.last).Seconds()
	b.last = now
	b.tokens = min(b.capacity, b.tokens+elapsed*b.rate)
	if b.tokens < 1 {
		return false, 0
	}
	b.tokens--
	return true, b.tokens
}

// IPRateLimiter maintains per-IP token-bucket state and periodically evicts
// idle buckets to keep memory bounded.
type IPRateLimiter struct {
	mu       sync.Mutex
	buckets  map[string]*tokenBucket
	capacity float64
	rate     float64 // tokens per second
	idle     time.Duration
}

// NewIPRateLimiter returns a limiter that allows capacity requests in a burst
// and then rate new ones per second per IP. Idle buckets older than idle are
// removed on each eviction sweep.
func NewIPRateLimiter(capacity int, ratePerSecond float64, idle time.Duration) *IPRateLimiter {
	l := &IPRateLimiter{
		buckets:  make(map[string]*tokenBucket),
		capacity: float64(capacity),
		rate:     ratePerSecond,
		idle:     idle,
	}
	go l.evict()
	return l
}

// Allow checks whether the remote address in the request should be allowed
// through, refilling its token bucket according to elapsed time.
func (l *IPRateLimiter) Allow(r *http.Request) (ok bool, remaining float64) {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	l.mu.Lock()
	b, exists := l.buckets[ip]
	if !exists {
		b = &tokenBucket{
			tokens:   l.capacity,
			capacity: l.capacity,
			rate:     l.rate,
			last:     time.Now(),
		}
		l.buckets[ip] = b
	}
	l.mu.Unlock()
	return b.allow()
}

// evict periodically removes token buckets that have been idle longer than
// the configured threshold, preventing unbounded memory growth.
func (l *IPRateLimiter) evict() {
	ticker := time.NewTicker(l.idle / 2)
	defer ticker.Stop()
	for range ticker.C {
		cutoff := time.Now().Add(-l.idle)
		l.mu.Lock()
		for ip, b := range l.buckets {
			b.mu.Lock()
			if b.last.Before(cutoff) {
				delete(l.buckets, ip)
			}
			b.mu.Unlock()
		}
		l.mu.Unlock()
	}
}

// AgentRateLimit wraps a handler with per-IP rate limiting suited to agent
// metric ingestion: 60 requests per minute with a burst of 10.
func AgentRateLimit(limiter *IPRateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			ok, _ := limiter.Allow(request)
			if !ok {
				writer.Header().Set("Content-Type", "application/json; charset=utf-8")
				writer.Header().Set("Retry-After", "60")
				writer.WriteHeader(http.StatusTooManyRequests)
				_ = json.NewEncoder(writer).Encode(map[string]any{
					"error": map[string]string{
						"code":    "rate_limited",
						"message": "too many requests; retry after 60 seconds",
					},
				})
				return
			}
			next.ServeHTTP(writer, request)
		})
	}
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
