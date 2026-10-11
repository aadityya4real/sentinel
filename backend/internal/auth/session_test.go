package auth

import (
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func testManager(secure bool) *Manager {
	manager := NewManager(strings.Repeat("a", 32), secure, time.Hour, []string{"https://sentinel.example"}, nil)
	manager.now = func() time.Time { return time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC) }
	return manager
}

func TestSessionCookieAndCSRF(t *testing.T) {
	manager := testManager(true)
	response := httptest.NewRecorder()
	csrf, expires, err := manager.CreateSession(response)
	if err != nil {
		t.Fatal(err)
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookie count=%d", len(cookies))
	}
	cookie := cookies[0]
	if cookie.Name != ProductionCookieName || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Domain != "" || !cookie.Expires.Equal(expires) {
		t.Fatalf("insecure production session cookie: %#v", cookie)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/ai/incidents/analyze", nil)
	request.AddCookie(cookie)
	request.Header.Set(csrfHeaderName, csrf)
	if !manager.ValidateCSRF(request) {
		t.Fatal("valid session-bound CSRF token was rejected")
	}
	request.Header.Set(csrfHeaderName, "wrong-token")
	if manager.ValidateCSRF(request) {
		t.Fatal("invalid CSRF token was accepted")
	}

	hash := sha256.Sum256([]byte(cookie.Value))
	if _, exists := manager.sessions[hash]; !exists {
		t.Fatal("hashed session ID was not stored")
	}
	if _, exists := manager.sessions[sha256.Sum256([]byte(cookie.Value))]; !exists {
		t.Fatal("session lookup failed")
	}
}

func TestDevelopmentCookieIsLocalOnly(t *testing.T) {
	manager := testManager(false)
	response := httptest.NewRecorder()
	if _, _, err := manager.CreateSession(response); err != nil {
		t.Fatal(err)
	}
	cookie := response.Result().Cookies()[0]
	if cookie.Name != DevelopmentCookieName || !cookie.HttpOnly || cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Domain != "" {
		t.Fatalf("unexpected development cookie attributes: %#v", cookie)
	}
}

func TestSessionExpirationAndRevocation(t *testing.T) {
	manager := testManager(false)
	response := httptest.NewRecorder()
	_, expires, err := manager.CreateSession(response)
	if err != nil {
		t.Fatal(err)
	}
	cookie := response.Result().Cookies()[0]
	request := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
	request.AddCookie(cookie)
	if _, _, ok := manager.CurrentSession(request); !ok {
		t.Fatal("new session was not accepted")
	}
	manager.now = func() time.Time { return expires }
	if _, _, ok := manager.CurrentSession(request); ok {
		t.Fatal("expired session was accepted")
	}

	manager.now = func() time.Time { return expires.Add(-time.Minute) }
	secondResponse := httptest.NewRecorder()
	if _, _, err := manager.CreateSession(secondResponse); err != nil {
		t.Fatal(err)
	}
	secondCookie := secondResponse.Result().Cookies()[0]
	secondRequest := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	secondRequest.AddCookie(secondCookie)
	manager.RevokeSession(httptest.NewRecorder(), secondRequest)
	if _, _, ok := manager.CurrentSession(secondRequest); ok {
		t.Fatal("revoked session was accepted")
	}
}

func TestLoginRateLimitAndTrustedProxyClientIP(t *testing.T) {
	manager := testManager(false)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	request.RemoteAddr = "192.0.2.10:41234"
	for i := 0; i < 5; i++ {
		if ok, _ := manager.CheckLogin(request, "wrong"); ok {
			t.Fatal("wrong password accepted")
		}
	}
	if ok, wait := manager.CheckLogin(request, "wrong"); ok || wait <= 0 {
		t.Fatalf("expected per-IP rate limit, got ok=%v wait=%s", ok, wait)
	}

	manager.trustedProxies = []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	proxied := httptest.NewRequest(http.MethodPost, "/login", nil)
	proxied.RemoteAddr = "10.0.0.2:443"
	proxied.Header.Set("X-Forwarded-For", "198.51.100.25, 10.0.0.1")
	if got := manager.clientIP(proxied); got != "198.51.100.25" {
		t.Fatalf("trusted proxy client IP=%q", got)
	}
	untrusted := httptest.NewRequest(http.MethodPost, "/login", nil)
	untrusted.RemoteAddr = "192.0.2.1:443"
	untrusted.Header.Set("X-Forwarded-For", "203.0.113.99")
	if got := manager.clientIP(untrusted); got != "192.0.2.1" {
		t.Fatalf("untrusted forwarded IP accepted: %q", got)
	}
}

func TestGlobalLoginRateLimit(t *testing.T) {
	manager := testManager(false)
	for i := 0; i < 101; i++ {
		request := httptest.NewRequest(http.MethodPost, "/login", nil)
		request.RemoteAddr = netip.AddrFrom4([4]byte{198, 51, byte(i / 250), byte(i%250 + 1)}).String() + ":443"
		if ok, _ := manager.CheckLogin(request, "wrong"); ok {
			t.Fatal("wrong password accepted")
		}
	}
	request := httptest.NewRequest(http.MethodPost, "/login", nil)
	request.RemoteAddr = "203.0.113.10:443"
	if ok, wait := manager.CheckLogin(request, "wrong"); ok || wait <= 0 {
		t.Fatalf("expected global login rate limit, got ok=%v wait=%s", ok, wait)
	}
}

func TestRequireOrigin(t *testing.T) {
	manager := testManager(false)
	handler := manager.RequireOrigin(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for _, test := range []struct {
		origin string
		want   int
	}{{"https://sentinel.example", http.StatusNoContent}, {"https://evil.example", http.StatusForbidden}, {"", http.StatusForbidden}} {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		if test.origin != "" {
			request.Header.Set("Origin", test.origin)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != test.want {
			t.Errorf("origin %q status=%d, want %d", test.origin, response.Code, test.want)
		}
	}
}
