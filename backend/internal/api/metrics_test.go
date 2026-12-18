package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/agent"
	"github.com/aadityya4real/sentinel/backend/internal/collector"
	"go.uber.org/zap"
)

func apiPointer[T any](value T) *T { return &value }

type recorderStub struct {
	recorded agent.Metrics
	err      error
}

func (s *recorderStub) Record(_ context.Context, metrics agent.Metrics) error {
	s.recorded = metrics
	return s.err
}

func TestMetricsHandlerAcceptsValidPayload(t *testing.T) {
	recorder := &recorderStub{}
	handler, err := NewMetricsHandler(recorder, zap.NewNop())
	if err != nil {
		t.Fatalf("NewMetricsHandler() error = %v", err)
	}

	response := executeRequest(t, handler, http.MethodPost, validPayload(t), "application/json")
	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusAccepted)
	}
	if recorder.recorded.Hostname != "node-01" {
		t.Fatalf("hostname = %q, want node-01", recorder.recorded.Hostname)
	}
}

func TestMetricsHandlerAcceptsAdditiveGPUPayload(t *testing.T) {
	recorder := &recorderStub{}
	handler, err := NewMetricsHandler(recorder, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	payload := validPayload(t)
	var document map[string]json.RawMessage
	if err := json.Unmarshal(payload, &document); err != nil {
		t.Fatal(err)
	}
	document["gpus"] = json.RawMessage(`[{"index":0,"device_id":"nvidia:GPU-test","name":"Test GPU","vendor":"nvidia","model":"Test GPU"}]`)
	payload, err = json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	response := executeRequest(t, handler, http.MethodPost, payload, "application/json")
	if response.Code != http.StatusAccepted || len(recorder.recorded.GPUs) != 1 || recorder.recorded.GPUs[0].DeviceID != "nvidia:GPU-test" {
		t.Fatalf("status=%d GPUs=%+v, want additive GPU payload accepted", response.Code, recorder.recorded.GPUs)
	}
}

func TestMetricsHandlerAcceptsOlderPayloadWithoutGPUField(t *testing.T) {
	recorder := &recorderStub{}
	handler, err := NewMetricsHandler(recorder, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]json.RawMessage
	if err := json.Unmarshal(validPayload(t), &document); err != nil {
		t.Fatal(err)
	}
	delete(document, "gpus")
	payload, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	response := executeRequest(t, handler, http.MethodPost, payload, "application/json")
	if response.Code != http.StatusAccepted || recorder.recorded.GPUs != nil {
		t.Fatalf("status=%d GPUs=%v, want old agent payload accepted with omitted GPUs", response.Code, recorder.recorded.GPUs)
	}
}

func TestMetricsHandlerAcceptsOptionalSystemReadings(t *testing.T) {
	recorder := &recorderStub{}
	handler, err := NewMetricsHandler(recorder, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte(`{"hostname":"node-partial","os":"linux","uptime_seconds":20,"timestamp":"` + time.Now().UTC().Format(time.RFC3339Nano) + `","disks":[]}`)
	response := executeRequest(t, handler, http.MethodPost, payload, "application/json")
	if response.Code != http.StatusAccepted || recorder.recorded.CPUUsagePercent != nil || recorder.recorded.Memory != nil {
		t.Fatalf("status=%d metrics=%+v, want partial payload decoded without fabricated CPU/memory", response.Code, recorder.recorded)
	}
}

func TestMetricsHandlerAcceptsEmptyGPUArray(t *testing.T) {
	recorder := &recorderStub{}
	handler, err := NewMetricsHandler(recorder, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	payload := validPayload(t)
	var document map[string]json.RawMessage
	if err := json.Unmarshal(payload, &document); err != nil {
		t.Fatal(err)
	}
	document["gpus"] = json.RawMessage(`[]`)
	payload, err = json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	response := executeRequest(t, handler, http.MethodPost, payload, "application/json")
	if response.Code != http.StatusAccepted || recorder.recorded.GPUs == nil || len(recorder.recorded.GPUs) != 0 {
		t.Fatalf("status=%d GPUs=%v, want empty GPU array accepted", response.Code, recorder.recorded.GPUs)
	}
}

func TestMetricsHandlerRejectsUnknownFields(t *testing.T) {
	handler, err := NewMetricsHandler(&recorderStub{}, zap.NewNop())
	if err != nil {
		t.Fatalf("NewMetricsHandler() error = %v", err)
	}

	response := executeRequest(t, handler, http.MethodPost, []byte(`{"unexpected": true}`), "application/json")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestMetricsHandlerReturnsValidationFailure(t *testing.T) {
	handler, err := NewMetricsHandler(&recorderStub{err: &collector.ValidationError{Field: "hostname", Message: "is required"}}, zap.NewNop())
	if err != nil {
		t.Fatalf("NewMetricsHandler() error = %v", err)
	}

	response := executeRequest(t, handler, http.MethodPost, validPayload(t), "application/json")
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnprocessableEntity)
	}
}

func TestMetricsHandlerReturnsStorageUnavailable(t *testing.T) {
	handler, err := NewMetricsHandler(&recorderStub{err: errors.New("Redis unavailable")}, zap.NewNop())
	if err != nil {
		t.Fatalf("NewMetricsHandler() error = %v", err)
	}

	response := executeRequest(t, handler, http.MethodPost, validPayload(t), "application/json")
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
}

func TestMetricsHandlerRejectsOversizedPayload(t *testing.T) {
	handler, err := NewMetricsHandler(&recorderStub{}, zap.NewNop())
	if err != nil {
		t.Fatalf("NewMetricsHandler() error = %v", err)
	}

	response := executeRequest(t, handler, http.MethodPost, bytes.Repeat([]byte("a"), maxMetricsPayloadSize+1), "application/json")
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusRequestEntityTooLarge)
	}
}

func executeRequest(t *testing.T, handler http.Handler, method string, body []byte, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, "/api/v1/metrics", bytes.NewReader(body))
	request.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func validPayload(t *testing.T) []byte {
	t.Helper()
	payload, err := json.Marshal(agent.Metrics{
		CPUUsagePercent: apiPointer(20.0),
		Memory: &agent.MemoryUsage{
			TotalBytes:     1024,
			UsedBytes:      512,
			AvailableBytes: 512,
			UsedPercent:    50,
		},
		Disks: []agent.DiskUsage{{
			Path:        "/",
			Filesystem:  "ext4",
			TotalBytes:  1024,
			UsedBytes:   512,
			UsedPercent: 50,
		}},
		Hostname:      "node-01",
		OS:            "linux",
		UptimeSeconds: 3600,
		Timestamp:     time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return payload
}
