package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewOpenAICompatibleClientRequiresHTTPSForRemoteBearerEndpoints(t *testing.T) {
	if _, err := NewOpenAICompatibleClient("http://provider.example/v1", "secret", "model", true); err == nil {
		t.Fatal("accepted remote HTTP endpoint with a bearer key")
	}
	if _, err := NewOpenAICompatibleClient("http://localhost:8081/v1", "secret", "model", true); err != nil {
		t.Fatalf("local development HTTP endpoint rejected: %v", err)
	}
	if _, err := NewOpenAICompatibleClient("http://127.0.0.1:8081/v1", "secret", "model", false); err == nil {
		t.Fatal("accepted HTTP endpoint when local HTTP is disabled")
	}
	if _, err := NewOpenAICompatibleClient("https://provider.example/v1", "secret", "model", false); err != nil {
		t.Fatalf("HTTPS endpoint rejected: %v", err)
	}
}

func TestOpenAIClientBoundsRequestsAndDoesNotFollowRedirects(t *testing.T) {
	var redirected atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		redirected.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer source.Close()

	client, err := NewOpenAICompatibleClient(source.URL, "test-ai-key", "test-model", true)
	if err != nil {
		t.Fatal(err)
	}
	if client.client.Timeout != aiRequestTimeout || aiRequestTimeout >= 15*time.Second {
		t.Fatalf("AI request timeout = %s, must be bounded below the 15s HTTP handler deadline", client.client.Timeout)
	}
	if _, err := client.Complete(context.Background(), "system", "user"); err == nil {
		t.Fatal("redirect response was accepted")
	}
	if redirected.Load() {
		t.Fatal("AI client followed a redirect with its provider credential")
	}
}
