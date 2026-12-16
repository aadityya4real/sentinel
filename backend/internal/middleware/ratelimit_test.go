package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestIPRateLimiterAllowsBurstThenThrottles(t *testing.T) {
	limiter := NewIPRateLimiter(5, 1, 10*time.Minute)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/metrics", nil)
	req.RemoteAddr = "10.0.0.1:4000"

	// First 5 requests (burst) must be allowed.
	for i := range 5 {
		ok, _ := limiter.Allow(req)
		if !ok {
			t.Fatalf("request %d: expected allowed, got throttled", i+1)
		}
	}

	// 6th request must be denied because burst is exhausted and < 1s elapsed.
	ok, _ := limiter.Allow(req)
	if ok {
		t.Fatal("expected 6th request to be throttled, got allowed")
	}
}

func TestIPRateLimiterTracksIPsIndependently(t *testing.T) {
	limiter := NewIPRateLimiter(1, 1, 10*time.Minute)

	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/metrics", nil)
	req1.RemoteAddr = "10.0.0.1:1234"

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/metrics", nil)
	req2.RemoteAddr = "10.0.0.2:5678"

	// Exhaust the first IP.
	ok1, _ := limiter.Allow(req1)
	if !ok1 {
		t.Fatal("first IP first request: want allowed")
	}
	ok1Again, _ := limiter.Allow(req1)
	if ok1Again {
		t.Fatal("first IP second request: want throttled")
	}

	// Second IP should still have its own fresh bucket.
	ok2, _ := limiter.Allow(req2)
	if !ok2 {
		t.Fatal("second IP first request: want allowed")
	}
}

func TestAgentRateLimitMiddlewareReturns429WhenThrottled(t *testing.T) {
	// Burst of 1, very slow refill — second call must be rejected.
	limiter := NewIPRateLimiter(1, 0.001, 10*time.Minute)
	handler := AgentRateLimit(limiter)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/metrics", nil)
	req.RemoteAddr = "10.0.0.5:9999"

	// First request passes through.
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("first request: status=%d, want %d", rr.Code, http.StatusAccepted)
	}

	// Second request is rate-limited.
	rr2 := httptest.NewRecorder()
	handler.ServeHTTP(rr2, req)
	if rr2.Code != http.StatusTooManyRequests {
		t.Fatalf("second request: status=%d, want %d", rr2.Code, http.StatusTooManyRequests)
	}
	if rr2.Header().Get("Retry-After") == "" {
		t.Fatal("rate-limited response missing Retry-After header")
	}
}
