package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/alerts"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

const (
	defaultAlertsLimit = 100
	maxAlertsLimit     = 500
)

// AlertsHandler handles listing and resolving alerts.
type AlertsHandler struct {
	store  alerts.Store
	logger *zap.Logger
}

// NewAlertsHandler creates an HTTP handler for alert operations.
func NewAlertsHandler(store alerts.Store, logger *zap.Logger) (*AlertsHandler, error) {
	if store == nil {
		return nil, errors.New("alert store is required")
	}
	if logger == nil {
		return nil, errors.New("logger is required")
	}
	return &AlertsHandler{store: store, logger: logger}, nil
}

// List returns alerts matching the requested query filters.
func (h *AlertsHandler) List(writer http.ResponseWriter, request *http.Request) {
	var filter alerts.Filter

	if hostname := strings.TrimSpace(request.URL.Query().Get("hostname")); hostname != "" {
		filter.Hostname = hostname
	}

	if kindStr := strings.TrimSpace(request.URL.Query().Get("kind")); kindStr != "" {
		k, err := alerts.ParseKind(kindStr)
		if err != nil {
			writeError(writer, http.StatusBadRequest, "invalid_kind", err.Error())
			return
		}
		filter.Kind = k
	}

	if sevStr := strings.TrimSpace(request.URL.Query().Get("severity")); sevStr != "" {
		s, err := alerts.ParseSeverity(sevStr)
		if err != nil {
			writeError(writer, http.StatusBadRequest, "invalid_severity", err.Error())
			return
		}
		filter.Severity = s
	}

	if unresolvedStr := strings.TrimSpace(request.URL.Query().Get("unresolved")); unresolvedStr != "" {
		unresolved, err := strconv.ParseBool(unresolvedStr)
		if err != nil {
			writeError(writer, http.StatusBadRequest, "invalid_unresolved", "unresolved must be a boolean")
			return
		}
		filter.Unresolved = unresolved
	}

	if fromStr := strings.TrimSpace(request.URL.Query().Get("from")); fromStr != "" {
		from, err := time.Parse(time.RFC3339, fromStr)
		if err != nil {
			writeError(writer, http.StatusBadRequest, "invalid_from", "from must be an RFC3339 timestamp")
			return
		}
		filter.From = from.UTC()
	}

	if toStr := strings.TrimSpace(request.URL.Query().Get("to")); toStr != "" {
		to, err := time.Parse(time.RFC3339, toStr)
		if err != nil {
			writeError(writer, http.StatusBadRequest, "invalid_to", "to must be an RFC3339 timestamp")
			return
		}
		filter.To = to.UTC()
	}

	if !filter.From.IsZero() && !filter.To.IsZero() && filter.From.After(filter.To) {
		writeError(writer, http.StatusBadRequest, "invalid_time_range", "from must be before or equal to to")
		return
	}

	limit, err := parseLimit(request.URL.Query().Get("limit"), defaultAlertsLimit, maxAlertsLimit)
	if err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_limit", err.Error())
		return
	}
	filter.Limit = limit

	items, err := h.store.ListAlerts(request.Context(), filter)
	if err != nil {
		h.logger.Error("list alerts", zap.Error(err))
		writeError(writer, http.StatusInternalServerError, "alerts_unavailable", "failed to list alerts")
		return
	}

	if items == nil {
		items = make([]alerts.Alert, 0)
	}

	writeJSON(writer, http.StatusOK, items)
}

// Resolve marks an alert as resolved.
func (h *AlertsHandler) Resolve(writer http.ResponseWriter, request *http.Request) {
	idStr := chi.URLParam(request, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeError(writer, http.StatusBadRequest, "invalid_alert_id", "alert ID must be a positive integer")
		return
	}

	if err := h.store.ResolveAlert(request.Context(), id, time.Now().UTC()); err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeError(writer, http.StatusNotFound, "alert_not_found", err.Error())
			return
		}
		h.logger.Error("resolve alert", zap.Error(err), zap.Int64("id", id))
		writeError(writer, http.StatusInternalServerError, "resolve_failed", "failed to resolve alert")
		return
	}

	writeJSON(writer, http.StatusOK, map[string]any{
		"status": "resolved",
		"id":     id,
	})
}
