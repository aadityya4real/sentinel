package api

import (
	"encoding/json"
	"net/http"

	browserauth "github.com/aadityya4real/sentinel/backend/internal/auth"
	"github.com/aadityya4real/sentinel/backend/internal/middleware"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

// Handlers bundles all HTTP handlers required by the Sentinel API router.
type Handlers struct {
	Health      *HealthHandler
	Metrics     *MetricsHandler
	Events      *EventsHandler
	Dashboard   *DashboardHandler
	Replay      *ReplayHandler
	TimeMachine *TimeMachineHandler
	AI          *AIHandler
	Websocket   *WebsocketHandler
	Auth        *AuthHandler
}

// RouterSecurity controls access to protected operations and browser origins.
type RouterSecurity struct {
	APIToken       string
	AllowedOrigins []string
	Sessions       *browserauth.Manager
}

// NewRouter creates the Sentinel HTTP router with standardized /api/v1 routes.
func NewRouter(handlers Handlers, logger *zap.Logger, security RouterSecurity) http.Handler {
	r := chi.NewRouter()
	for _, mw := range middleware.Chain(logger, security.AllowedOrigins) {
		r.Use(mw)
	}

	r.Get("/", landingHandler(apiVersion))

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", handlers.Health.ServeHTTP)
		r.Route("/auth", func(r chi.Router) {
			r.With(security.Sessions.RequireOrigin).Post("/login", handlers.Auth.Login)
			r.With(security.Sessions.RequireSession).Get("/session", handlers.Auth.Session)
			r.With(security.Sessions.RequireSession).Get("/csrf", handlers.Auth.CSRF)
			r.With(security.Sessions.RequireSession, security.Sessions.RequireOrigin, security.Sessions.RequireCSRF).Post("/logout", handlers.Auth.Logout)
		})

		r.Group(func(agentRoutes chi.Router) {
			agentRoutes.Use(middleware.RequireBearerToken(security.APIToken))
			agentRoutes.Post("/metrics", handlers.Metrics.ServeHTTP)
			agentRoutes.Post("/events", handlers.Events.ServeHTTP)
		})

		r.Group(func(browserRoutes chi.Router) {
			browserRoutes.Use(security.Sessions.RequireSession)
			browserRoutes.Get("/events", handlers.Events.List)
			browserRoutes.Get("/dashboard/overview", handlers.Dashboard.Overview)
			browserRoutes.Get("/dashboard/hosts", handlers.Dashboard.Hosts)
			browserRoutes.Get("/dashboard/hosts/{hostname}/metrics", handlers.Dashboard.History)
			browserRoutes.Get("/replay/hosts/{hostname}", handlers.Replay.Replay)
			browserRoutes.Get("/time-machine/hosts/{hostname}", handlers.TimeMachine.Snapshot)
		})

		r.Group(func(aiRoutes chi.Router) {
			aiRoutes.Use(security.Sessions.RequireSession)
			aiRoutes.Use(security.Sessions.RequireOrigin)
			aiRoutes.Use(security.Sessions.RequireCSRF)
			aiRoutes.Post("/ai/incidents/analyze", handlers.AI.AnalyzeIncident)
		})
	})

	r.With(security.Sessions.RequireSession).Get("/ws/v1/metrics", handlers.Websocket.Metrics)

	return r
}

func writeJSON(writer http.ResponseWriter, status int, body any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(body)
}

func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": message,
		},
	})
}
