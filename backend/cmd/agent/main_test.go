package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/agent"
	"github.com/aadityya4real/sentinel/backend/internal/collector"
)

func testPointer[T any](value T) *T { return &value }

func TestMetricsEndpoint(t *testing.T) {
	endpoint, err := metricsEndpoint("")
	if err != nil {
		t.Fatalf("metricsEndpoint() error = %v", err)
	}
	if endpoint != "http://localhost:8080/api/v1/metrics" {
		t.Fatalf("endpoint = %q", endpoint)
	}

	endpoint, err = metricsEndpoint("https://sentinel.example/prefix/")
	if err != nil {
		t.Fatalf("metricsEndpoint() error = %v", err)
	}
	if endpoint != "https://sentinel.example/prefix/api/v1/metrics" {
		t.Fatalf("endpoint = %q", endpoint)
	}
	if _, err := metricsEndpoint("localhost:8080"); err == nil {
		t.Fatal("metricsEndpoint() accepted a URL without an HTTP scheme")
	}
	if _, err := metricsEndpoint("http://sentinel.example"); err == nil {
		t.Fatal("metricsEndpoint() accepted remote HTTP, which would expose the bearer token")
	}
	if endpoint, err := metricsEndpoint("http://127.0.0.1:8080"); err != nil || endpoint != "http://127.0.0.1:8080/api/v1/metrics" {
		t.Fatalf("metricsEndpoint() local HTTP = %q, %v", endpoint, err)
	}
}

func TestPostMetricsSendsValidatedJSON(t *testing.T) {
	metrics := validAgentMetrics()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/metrics" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
			t.Errorf("Content-Type = %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-agent-token-32-characters-long" {
			t.Errorf("Authorization header = %q, want configured bearer token", got)
		}
		var received agent.Metrics
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if err := collector.Validate(received); err != nil {
			t.Errorf("API validation rejected agent payload: %v", err)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	if err := postMetrics(context.Background(), server.Client(), server.URL+"/api/v1/metrics", "test-agent-token-32-characters-long", metrics); err != nil {
		t.Fatalf("postMetrics() error = %v", err)
	}
}

func TestPostMetricsDoesNotFollowRedirectWithBearerToken(t *testing.T) {
	var redirected atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		redirected.Store(true)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer source.Close()

	err := postMetrics(context.Background(), newAPIClient(), source.URL, "test-agent-token-32-characters-long", validAgentMetrics())
	var responseErr *apiResponseError
	if !errors.As(err, &responseErr) || responseErr.statusCode != http.StatusTemporaryRedirect {
		t.Fatalf("postMetrics() error = %v, want redirect response", err)
	}
	if redirected.Load() {
		t.Fatal("agent followed a redirect with its bearer token")
	}
}

func TestPostMetricsRedactsBearerTokenFromErrorBody(t *testing.T) {
	const token = "test-agent-token-32-characters-long"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, r.Header.Get("Authorization"), http.StatusInternalServerError)
	}))
	defer server.Close()
	err := postMetrics(context.Background(), newAPIClient(), server.URL, token, validAgentMetrics())
	if err == nil {
		t.Fatal("postMetrics() error = nil, want server error")
	}
	if strings.Contains(err.Error(), token) {
		t.Fatal("agent error diagnostic exposed the bearer token")
	}
}

func TestCollectAndSendRetriesServerErrors(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts++
		if attempts == 1 {
			http.Error(w, "temporary", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	if err := collectAndSend(context.Background(), fixedCollector{metrics: validAgentMetrics()}, server.Client(), server.URL, "test-agent-token-32-characters-long"); err != nil {
		t.Fatalf("collectAndSend() error = %v", err)
	}
	if attempts != 2 {
		t.Fatalf("request attempts = %d, want 2", attempts)
	}
}

func TestCollectAndSendPostsValidMetricsAlongsideOptionalCollectorFailure(t *testing.T) {
	metrics := validAgentMetrics()
	metrics.CPUUsagePercent = nil
	metrics.Disks = nil
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var received agent.Metrics
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Errorf("decode partial metrics: %v", err)
		}
		if received.CPUUsagePercent != nil || received.Memory == nil || len(received.Disks) != 0 {
			t.Errorf("received metrics = %+v; want CPU absent, memory preserved and no disks", received)
		}
		if err := collector.Validate(received); err != nil {
			t.Errorf("backend validation rejected partial metrics: %v", err)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	collectionErr := &agent.CollectionError{Failures: []agent.CollectorFailure{{Component: "CPU test", Err: errors.New("sample unavailable")}}}
	if err := collectAndSend(context.Background(), fixedCollector{metrics: metrics, err: collectionErr}, server.Client(), server.URL, "test-agent-token-32-characters-long"); err != nil {
		t.Fatalf("collectAndSend() error = %v; valid memory snapshot should still be sent", err)
	}
}

func TestCollectAndSendDoesNotRetryClientErrors(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts++
		http.Error(w, "invalid metrics", http.StatusUnprocessableEntity)
	}))
	defer server.Close()

	err := collectAndSend(context.Background(), fixedCollector{metrics: validAgentMetrics()}, server.Client(), server.URL, "test-agent-token-32-characters-long")
	if err == nil {
		t.Fatal("collectAndSend() error = nil, want API error")
	}
	if attempts != 1 {
		t.Fatalf("request attempts = %d, want 1", attempts)
	}
}

func TestCollectAndSendStopsRetryBackoffOnShutdown(t *testing.T) {
	responseSent := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "temporary", http.StatusServiceUnavailable)
		close(responseSent)
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		result <- collectAndSend(ctx, fixedCollector{metrics: validAgentMetrics()}, server.Client(), server.URL, "test-agent-token-32-characters-long")
	}()
	select {
	case <-responseSent:
		cancel()
	case <-time.After(time.Second):
		cancel()
		t.Fatal("agent did not make its initial request")
	}
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("collectAndSend() error=%v, want cancellation", err)
		}
	case <-time.After(time.Second):
		t.Fatal("agent retry did not stop after shutdown")
	}
}

type fixedCollector struct {
	metrics agent.Metrics
	err     error
}

func (c fixedCollector) Collect(context.Context) (agent.Metrics, error) { return c.metrics, c.err }

func validAgentMetrics() agent.Metrics {
	return agent.Metrics{
		CPUUsagePercent: testPointer(20.0),
		Memory: &agent.MemoryUsage{
			TotalBytes: 1024, UsedBytes: 512, AvailableBytes: 512, UsedPercent: 50,
		},
		Disks: []agent.DiskUsage{{
			Path: "/", Filesystem: "testfs", TotalBytes: 1000, UsedBytes: 500, UsedPercent: 50,
		}},
		Hostname: "test-host", OS: "test-os", UptimeSeconds: 42, Timestamp: time.Now().UTC(),
	}
}
