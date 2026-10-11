package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/ai"
	browserauth "github.com/aadityya4real/sentinel/backend/internal/auth"
	"github.com/aadityya4real/sentinel/backend/internal/dashboard"
	sentinelws "github.com/aadityya4real/sentinel/backend/internal/websocket"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

const testOrigin = "http://localhost:3000"

type acceptedAnalyzer struct{}

type acceptedDashboard struct{}

func (acceptedDashboard) GetOverview(context.Context) (dashboard.Overview, error) {
	return dashboard.Overview{}, nil
}
func (acceptedDashboard) GetHosts(context.Context, int) (dashboard.HostsPage, error) {
	return dashboard.HostsPage{}, nil
}
func (acceptedDashboard) GetHistory(context.Context, string, time.Time, time.Time, int) (dashboard.History, error) {
	return dashboard.History{}, nil
}

func (acceptedAnalyzer) Analyze(_ context.Context, request ai.Request) (ai.Analysis, error) {
	return ai.Analysis{Hostname: request.Hostname, From: request.From, To: request.To, AnalyzedEventCount: 1, Summary: "Mocked analysis", Severity: "low", Confidence: 0.8}, nil
}

func TestBrowserLoginSessionCSRFAndAIFlow(t *testing.T) {
	const password = "sentinel-test-admin-password-32-characters"
	sessions := browserauth.NewManager(password, false, time.Hour, []string{testOrigin}, nil)
	authHandler, err := NewAuthHandler(sessions)
	if err != nil {
		t.Fatal(err)
	}
	aiHandler, err := NewAIHandler(acceptedAnalyzer{}, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	dashboardHandler, err := NewDashboardHandler(acceptedDashboard{}, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	hub := sentinelws.NewHub(zap.NewNop())
	defer hub.Close()
	websocketHandler, err := NewWebsocketHandler(hub, zap.NewNop(), []string{testOrigin})
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(Handlers{Auth: authHandler, AI: aiHandler, Dashboard: dashboardHandler, Websocket: websocketHandler}, zap.NewNop(), RouterSecurity{APIToken: strings.Repeat("t", 32), AllowedOrigins: []string{testOrigin}, Sessions: sessions})

	analysisBody := `{"hostname":"node-1","from":"2026-10-11T11:45:00Z","to":"2026-10-11T12:00:00Z","event_limit":10}`
	unauthenticated := httptest.NewRequest(http.MethodPost, "/api/v1/ai/incidents/analyze", strings.NewReader(analysisBody))
	unauthenticated.Header.Set("Content-Type", "application/json")
	unauthenticated.Header.Set("Origin", testOrigin)
	unauthResponse := httptest.NewRecorder()
	router.ServeHTTP(unauthResponse, unauthenticated)
	if unauthResponse.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated AI status=%d", unauthResponse.Code)
	}
	serverTokenRequest := httptest.NewRequest(http.MethodPost, "/api/v1/ai/incidents/analyze", strings.NewReader(analysisBody))
	serverTokenRequest.Header.Set("Authorization", "Bearer "+strings.Repeat("t", 32))
	serverTokenRequest.Header.Set("Content-Type", "application/json")
	serverTokenRequest.Header.Set("Origin", testOrigin)
	serverTokenResponse := httptest.NewRecorder()
	router.ServeHTTP(serverTokenResponse, serverTokenRequest)
	if serverTokenResponse.Code != http.StatusUnauthorized {
		t.Fatalf("agent bearer token unexpectedly authorized browser AI: %d", serverTokenResponse.Code)
	}

	badLogin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"password":"wrong"}`))
	badLogin.Header.Set("Content-Type", "application/json")
	badLogin.Header.Set("Origin", testOrigin)
	badResponse := httptest.NewRecorder()
	router.ServeHTTP(badResponse, badLogin)
	if badResponse.Code != http.StatusUnauthorized || !strings.Contains(badResponse.Body.String(), "administrator credentials are invalid") {
		t.Fatalf("bad login status=%d body=%s", badResponse.Code, badResponse.Body.String())
	}

	loginRequest := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"password":"`+password+`"}`))
	loginRequest.RemoteAddr = "192.0.2.44:4444"
	loginRequest.Header.Set("Content-Type", "application/json")
	loginRequest.Header.Set("Origin", testOrigin)
	loginResponse := httptest.NewRecorder()
	router.ServeHTTP(loginResponse, loginRequest)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", loginResponse.Code, loginResponse.Body.String())
	}
	var loginResult struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &loginResult); err != nil || loginResult.CSRFToken == "" {
		t.Fatalf("login response missing CSRF token: %s (%v)", loginResponse.Body.String(), err)
	}
	cookies := loginResponse.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("login cookie count=%d", len(cookies))
	}

	csrfDenied := httptest.NewRequest(http.MethodPost, "/api/v1/ai/incidents/analyze", strings.NewReader(analysisBody))
	csrfDenied.AddCookie(cookies[0])
	csrfDenied.Header.Set("Content-Type", "application/json")
	csrfDenied.Header.Set("Origin", testOrigin)
	csrfDeniedResponse := httptest.NewRecorder()
	router.ServeHTTP(csrfDeniedResponse, csrfDenied)
	if csrfDeniedResponse.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status=%d", csrfDeniedResponse.Code)
	}
	originDenied := httptest.NewRequest(http.MethodPost, "/api/v1/ai/incidents/analyze", strings.NewReader(analysisBody))
	originDenied.AddCookie(cookies[0])
	originDenied.Header.Set("Content-Type", "application/json")
	originDenied.Header.Set("Origin", "https://evil.example")
	originDenied.Header.Set("X-CSRF-Token", loginResult.CSRFToken)
	originDeniedResponse := httptest.NewRecorder()
	router.ServeHTTP(originDeniedResponse, originDenied)
	if originDeniedResponse.Code != http.StatusForbidden {
		t.Fatalf("untrusted AI origin status=%d", originDeniedResponse.Code)
	}

	aiRequest := httptest.NewRequest(http.MethodPost, "/api/v1/ai/incidents/analyze", strings.NewReader(analysisBody))
	aiRequest.AddCookie(cookies[0])
	aiRequest.Header.Set("Content-Type", "application/json")
	aiRequest.Header.Set("Origin", testOrigin)
	aiRequest.Header.Set("X-CSRF-Token", loginResult.CSRFToken)
	aiResponse := httptest.NewRecorder()
	router.ServeHTTP(aiResponse, aiRequest)
	if aiResponse.Code != http.StatusOK {
		t.Fatalf("authenticated AI status=%d body=%s", aiResponse.Code, aiResponse.Body.String())
	}

	dataServer := httptest.NewServer(router)
	defer dataServer.Close()
	dashboardRequest, err := http.NewRequest(http.MethodGet, dataServer.URL+"/api/v1/dashboard/overview", nil)
	if err != nil {
		t.Fatal(err)
	}
	dashboardRequest.AddCookie(cookies[0])
	dashboardResponse, err := dataServer.Client().Do(dashboardRequest)
	if err != nil {
		t.Fatal(err)
	}
	dashboardResponse.Body.Close()
	if dashboardResponse.StatusCode != http.StatusOK {
		t.Fatalf("authenticated dashboard status=%d", dashboardResponse.StatusCode)
	}

	wsHeader := http.Header{"Origin": []string{testOrigin}, "Cookie": []string{cookies[0].Name + "=" + cookies[0].Value}}
	wsURL := "ws" + strings.TrimPrefix(dataServer.URL, "http") + "/ws/v1/metrics"
	wsConn, wsResponse, err := websocket.DefaultDialer.Dial(wsURL, wsHeader)
	if err != nil {
		status := 0
		if wsResponse != nil {
			status = wsResponse.StatusCode
		}
		t.Fatalf("authenticated websocket handshake failed (status %d): %v", status, err)
	}
	defer wsConn.Close()

	logout := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	logout.AddCookie(cookies[0])
	logout.Header.Set("Origin", testOrigin)
	logout.Header.Set("X-CSRF-Token", loginResult.CSRFToken)
	logoutResponse := httptest.NewRecorder()
	router.ServeHTTP(logoutResponse, logout)
	if logoutResponse.Code != http.StatusOK {
		t.Fatalf("logout status=%d body=%s", logoutResponse.Code, logoutResponse.Body.String())
	}
	_ = wsConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := wsConn.ReadMessage(); err == nil {
		t.Fatal("logout left an authenticated WebSocket connected")
	}
	status := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
	status.AddCookie(cookies[0])
	statusResponse := httptest.NewRecorder()
	router.ServeHTTP(statusResponse, status)
	if statusResponse.Code != http.StatusUnauthorized {
		t.Fatalf("revoked session status=%d", statusResponse.Code)
	}
}

func TestBrowserLoginRequiresAllowedOrigin(t *testing.T) {
	sessions := browserauth.NewManager(strings.Repeat("p", 32), false, time.Hour, []string{testOrigin}, nil)
	authHandler, _ := NewAuthHandler(sessions)
	router := NewRouter(Handlers{Auth: authHandler}, zap.NewNop(), RouterSecurity{Sessions: sessions, AllowedOrigins: []string{testOrigin}})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"password":"`+strings.Repeat("p", 32)+`"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing Origin login status=%d", response.Code)
	}
}
