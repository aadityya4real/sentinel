// Package auth provides the single-administrator browser session mechanism.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	DevelopmentCookieName = "sentinel_session"
	ProductionCookieName  = "__Host-sentinel_session"
	csrfHeaderName        = "X-CSRF-Token"
	maxTrackedLoginIPs    = 10_000
	maxActiveSessions     = 100
)

type session struct {
	expiresAt time.Time
	csrfToken string
	csrfHash  [sha256.Size]byte
	revoked   chan struct{}
}

type sessionContext struct {
	expiresAt time.Time
	revoked   <-chan struct{}
}

type loginAttempt struct {
	windowStart time.Time
	blockedTill time.Time
	strikes     int
}

type contextKey struct{}

// Manager stores hashes of opaque session IDs and CSRF tokens, plus the CSRF
// token needed to re-issue it to the same authenticated session. Its in-memory
// state intentionally supports a single backend instance; restart revokes all sessions.
type Manager struct {
	mu             sync.Mutex
	sessions       map[[sha256.Size]byte]session
	passwordHash   [sha256.Size]byte
	cookieName     string
	secureCookie   bool
	sessionTTL     time.Duration
	allowedOrigins map[string]struct{}
	trustedProxies []netip.Prefix
	loginAttempts  map[string]loginAttempt
	globalStart    time.Time
	globalFailures int
	globalBlocked  time.Time
	now            func() time.Time
}

// NewManager constructs a browser session manager. Password and session TTL
// must already have passed configuration validation.
func NewManager(password string, secureCookie bool, sessionTTL time.Duration, origins []string, trustedProxies []netip.Prefix) *Manager {
	name := DevelopmentCookieName
	if secureCookie {
		name = ProductionCookieName
	}
	originSet := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		originSet[origin] = struct{}{}
	}
	return &Manager{
		sessions:       make(map[[sha256.Size]byte]session),
		passwordHash:   sha256.Sum256([]byte(password)),
		cookieName:     name,
		secureCookie:   secureCookie,
		sessionTTL:     sessionTTL,
		allowedOrigins: originSet,
		trustedProxies: trustedProxies,
		loginAttempts:  make(map[string]loginAttempt),
		now:            time.Now,
	}
}

// CheckLogin verifies the administrator secret with a constant-time hash comparison
// and enforces bounded per-IP exponential backoff plus a global failure ceiling.
func (m *Manager) CheckLogin(request *http.Request, password string) (bool, time.Duration) {
	now := m.now()
	ip := m.clientIP(request)
	providedHash := sha256.Sum256([]byte(password))
	valid := subtle.ConstantTimeCompare(m.passwordHash[:], providedHash[:]) == 1

	m.mu.Lock()
	defer m.mu.Unlock()
	if now.Before(m.globalBlocked) {
		return false, m.globalBlocked.Sub(now)
	}
	attempt := m.loginAttempts[ip]
	if now.Before(attempt.blockedTill) {
		return false, attempt.blockedTill.Sub(now)
	}
	if !attempt.windowStart.IsZero() && now.Sub(attempt.windowStart) > 15*time.Minute {
		attempt = loginAttempt{strikes: attempt.strikes}
	}
	if len(m.loginAttempts) >= maxTrackedLoginIPs {
		for trackedIP, tracked := range m.loginAttempts {
			if now.Sub(tracked.windowStart) > 15*time.Minute && !now.Before(tracked.blockedTill) {
				delete(m.loginAttempts, trackedIP)
			}
		}
	}
	if valid {
		delete(m.loginAttempts, ip)
		return true, 0
	}
	if attempt.windowStart.IsZero() {
		attempt.windowStart = now
	}
	attempt.strikes++
	if attempt.strikes >= 5 {
		exponent := attempt.strikes - 5
		if exponent > 4 {
			exponent = 4
		}
		backoff := time.Minute * time.Duration(1<<exponent)
		if backoff > 15*time.Minute {
			backoff = 15 * time.Minute
		}
		attempt.blockedTill = now.Add(backoff)
	}
	if len(m.loginAttempts) < maxTrackedLoginIPs || m.loginAttempts[ip].windowStart.IsZero() {
		m.loginAttempts[ip] = attempt
	}
	if m.globalStart.IsZero() || now.Sub(m.globalStart) > time.Minute {
		m.globalStart, m.globalFailures = now, 0
	}
	m.globalFailures++
	if m.globalFailures > 100 {
		m.globalBlocked = now.Add(time.Minute)
	}
	return false, 0
}

// CreateSession generates a fresh opaque session and CSRF token. It stores only
// the session-ID digest; the CSRF digest is stored alongside its session-bound
// token so the token can be retrieved after a page reload.
func (m *Manager) CreateSession(writer http.ResponseWriter) (csrf string, expiresAt time.Time, err error) {
	sessionID, err := randomToken(32)
	if err != nil {
		return "", time.Time{}, err
	}
	csrf, err = randomToken(32)
	if err != nil {
		return "", time.Time{}, err
	}
	expiresAt = m.now().Add(m.sessionTTL)
	m.mu.Lock()
	for hash, existing := range m.sessions {
		if !m.now().Before(existing.expiresAt) {
			delete(m.sessions, hash)
		}
	}
	if len(m.sessions) >= maxActiveSessions {
		m.mu.Unlock()
		return "", time.Time{}, errors.New("session capacity reached")
	}
	m.sessions[sha256.Sum256([]byte(sessionID))] = session{expiresAt: expiresAt, csrfToken: csrf, csrfHash: sha256.Sum256([]byte(csrf)), revoked: make(chan struct{})}
	m.mu.Unlock()
	http.SetCookie(writer, &http.Cookie{
		Name: m.cookieName, Value: sessionID, Path: "/", Expires: expiresAt,
		MaxAge: int(m.sessionTTL.Seconds()), HttpOnly: true, Secure: m.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	return csrf, expiresAt, nil
}

// CurrentSession validates the cookie and returns its expiry and CSRF token hash.
func (m *Manager) CurrentSession(request *http.Request) ([sha256.Size]byte, session, bool) {
	var empty [sha256.Size]byte
	cookie, err := request.Cookie(m.cookieName)
	if err != nil || cookie.Value == "" {
		return empty, session{}, false
	}
	hash := sha256.Sum256([]byte(cookie.Value))
	m.mu.Lock()
	defer m.mu.Unlock()
	value, ok := m.sessions[hash]
	if !ok || !m.now().Before(value.expiresAt) {
		delete(m.sessions, hash)
		return empty, session{}, false
	}
	return hash, value, true
}

// CSRFToken returns the session-bound CSRF token only when the supplied value matches.
func (m *Manager) CSRFToken(request *http.Request) (string, bool) {
	_, value, ok := m.CurrentSession(request)
	if !ok {
		return "", false
	}
	return value.csrfToken, true
}

// ValidateCSRF checks the session-bound header token in constant time.
func (m *Manager) ValidateCSRF(request *http.Request) bool {
	_, value, ok := m.CurrentSession(request)
	if !ok {
		return false
	}
	provided := sha256.Sum256([]byte(request.Header.Get(csrfHeaderName)))
	return subtle.ConstantTimeCompare(value.csrfHash[:], provided[:]) == 1 && request.Header.Get(csrfHeaderName) != ""
}

// RevokeSession deletes the current session and expires its cookie.
func (m *Manager) RevokeSession(writer http.ResponseWriter, request *http.Request) {
	cookie, err := request.Cookie(m.cookieName)
	if err == nil && cookie.Value != "" {
		m.mu.Lock()
		hash := sha256.Sum256([]byte(cookie.Value))
		if current, ok := m.sessions[hash]; ok {
			delete(m.sessions, hash)
			close(current.revoked)
		}
		m.mu.Unlock()
	}
	http.SetCookie(writer, &http.Cookie{Name: m.cookieName, Value: "", Path: "/", MaxAge: -1, Expires: time.Unix(1, 0), HttpOnly: true, Secure: m.secureCookie, SameSite: http.SameSiteLaxMode})
}

// RequireSession rejects requests without a valid session and stores its expiry in context.
func (m *Manager) RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, value, ok := m.CurrentSession(request)
		if !ok {
			writeAuthError(writer, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		ctx := context.WithValue(request.Context(), contextKey{}, sessionContext{expiresAt: value.expiresAt, revoked: value.revoked})
		next.ServeHTTP(writer, request.WithContext(ctx))
	})
}

// SessionLifecycle returns the absolute expiry and revocation signal for an
// authenticated request, allowing long-lived connections to follow session state.
func SessionLifecycle(ctx context.Context) (time.Time, <-chan struct{}, bool) {
	state, ok := ctx.Value(contextKey{}).(sessionContext)
	return state.expiresAt, state.revoked, ok
}

// RequireCSRF rejects state-changing cookie-authenticated requests without a valid token.
func (m *Manager) RequireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !m.ValidateCSRF(request) {
			writeAuthError(writer, http.StatusForbidden, "csrf_rejected", "request verification failed")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

// RequireOrigin rejects missing or non-allowlisted Origin headers for browser mutations.
func (m *Manager) RequireOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if origin := request.Header.Get("Origin"); origin == "" {
			writeAuthError(writer, http.StatusForbidden, "origin_rejected", "browser origin is required")
			return
		} else if _, allowed := m.allowedOrigins[origin]; !allowed {
			writeAuthError(writer, http.StatusForbidden, "origin_rejected", "browser origin is not allowed")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func (m *Manager) clientIP(request *http.Request) string {
	remote, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		remote = request.RemoteAddr
	}
	peer, err := netip.ParseAddr(strings.Trim(remote, "[]"))
	if err != nil {
		return "unknown"
	}
	peer = peer.Unmap()
	trusted := false
	for _, prefix := range m.trustedProxies {
		if prefix.Contains(peer) {
			trusted = true
			break
		}
	}
	if !trusted {
		return peer.String()
	}
	parts := strings.Split(request.Header.Get("X-Forwarded-For"), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		forwarded, parseErr := netip.ParseAddr(strings.TrimSpace(parts[i]))
		if parseErr != nil {
			return peer.String()
		}
		forwarded = forwarded.Unmap()
		isTrusted := false
		for _, prefix := range m.trustedProxies {
			if prefix.Contains(forwarded) {
				isTrusted = true
				break
			}
		}
		if !isTrusted {
			return forwarded.String()
		}
	}
	return peer.String()
}

func randomToken(size int) (string, error) {
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

func writeAuthError(writer http.ResponseWriter, status int, code, message string) {
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_, _ = writer.Write([]byte(`{"error":{"code":"` + code + `","message":"` + message + `"}}`))
}
