package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/alerts"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

type alertStoreStub struct {
	createdAlert alerts.Alert
	createErr    error
	listedAlerts []alerts.Alert
	listErr      error
	resolveErr   error
	resolvedID   int64
	resolvedAt   time.Time
}

func (s *alertStoreStub) CreateAlert(_ context.Context, _ alerts.NewAlert) (alerts.Alert, error) {
	return s.createdAlert, s.createErr
}

func (s *alertStoreStub) ListAlerts(_ context.Context, _ alerts.Filter) ([]alerts.Alert, error) {
	return s.listedAlerts, s.listErr
}

func (s *alertStoreStub) ResolveAlert(_ context.Context, id int64, resolvedAt time.Time) error {
	s.resolvedID = id
	s.resolvedAt = resolvedAt
	return s.resolveErr
}

func TestNewAlertsHandler_Validation(t *testing.T) {
	stub := &alertStoreStub{}
	logger := zap.NewNop()

	if _, err := NewAlertsHandler(nil, logger); err == nil {
		t.Error("expected error with nil store, got nil")
	}
	if _, err := NewAlertsHandler(stub, nil); err == nil {
		t.Error("expected error with nil logger, got nil")
	}
	handler, err := NewAlertsHandler(stub, logger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if handler == nil {
		t.Fatal("expected handler, got nil")
	}
}

func TestAlertsHandler_List(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		storeErr   error
		wantStatus int
	}{
		{
			name:       "List with no params returns 200",
			query:      "",
			wantStatus: http.StatusOK,
		},
		{
			name:       "List with valid kind returns 200",
			query:      "?kind=cpu",
			wantStatus: http.StatusOK,
		},
		{
			name:       "List with bad kind returns 400",
			query:      "?kind=invalid_kind",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "List with valid severity returns 200",
			query:      "?severity=warning",
			wantStatus: http.StatusOK,
		},
		{
			name:       "List with bad severity returns 400",
			query:      "?severity=super_critical",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "List with valid unresolved returns 200",
			query:      "?unresolved=true",
			wantStatus: http.StatusOK,
		},
		{
			name:       "List with bad unresolved returns 400",
			query:      "?unresolved=maybe",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "List with valid limit returns 200",
			query:      "?limit=50",
			wantStatus: http.StatusOK,
		},
		{
			name:       "List with bad limit returns 400",
			query:      "?limit=999",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "List with negative limit returns 400",
			query:      "?limit=-1",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "List with non-integer limit returns 400",
			query:      "?limit=abc",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "List with valid timestamps returns 200",
			query:      "?from=2026-10-01T00:00:00Z&to=2026-10-02T00:00:00Z",
			wantStatus: http.StatusOK,
		},
		{
			name:       "List with invalid from timestamp returns 400",
			query:      "?from=not-a-date",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "List with invalid to timestamp returns 400",
			query:      "?to=not-a-date",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "List with from after to returns 400",
			query:      "?from=2026-10-05T00:00:00Z&to=2026-10-01T00:00:00Z",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "List with store error returns 500",
			query:      "",
			storeErr:   errors.New("db query failed"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &alertStoreStub{
				listedAlerts: []alerts.Alert{
					{
						ID:          1,
						Hostname:    "host-1",
						Kind:        alerts.KindCPU,
						Severity:    alerts.SeverityCritical,
						Message:     "CPU critical",
						MetricValue: 95.0,
						Threshold:   90.0,
						TriggeredAt: time.Now().UTC(),
					},
				},
				listErr: tt.storeErr,
			}
			handler, err := NewAlertsHandler(store, zap.NewNop())
			if err != nil {
				t.Fatalf("NewAlertsHandler() error = %v", err)
			}

			req := httptest.NewRequest(http.MethodGet, "/api/v1/alerts"+tt.query, nil)
			rec := httptest.NewRecorder()

			handler.List(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("List status = %d, want %d; body = %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestAlertsHandler_Resolve(t *testing.T) {
	tests := []struct {
		name       string
		targetURL  string
		storeErr   error
		wantStatus int
	}{
		{
			name:       "Resolve with valid id returns 200",
			targetURL:  "/api/v1/alerts/42/resolve",
			wantStatus: http.StatusOK,
		},
		{
			name:       "Resolve with non-numeric id returns 400",
			targetURL:  "/api/v1/alerts/abc/resolve",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "Resolve with negative id returns 400",
			targetURL:  "/api/v1/alerts/-5/resolve",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "Resolve with zero id returns 400",
			targetURL:  "/api/v1/alerts/0/resolve",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "Resolve with not found alert returns 404",
			targetURL:  "/api/v1/alerts/999/resolve",
			storeErr:   errors.New("alert 999 not found or already resolved"),
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "Resolve with internal store error returns 500",
			targetURL:  "/api/v1/alerts/42/resolve",
			storeErr:   errors.New("connection failed"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &alertStoreStub{
				resolveErr: tt.storeErr,
			}
			handler, err := NewAlertsHandler(store, zap.NewNop())
			if err != nil {
				t.Fatalf("NewAlertsHandler() error = %v", err)
			}

			router := chi.NewRouter()
			router.Post("/api/v1/alerts/{id}/resolve", handler.Resolve)

			req := httptest.NewRequest(http.MethodPost, tt.targetURL, nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("Resolve status = %d, want %d; body = %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
		})
	}
}
