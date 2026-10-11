package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"

	sentinelws "github.com/aadityya4real/sentinel/backend/internal/websocket"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

func TestServeHTTPShutdownClosesWebSocketClientsAndHub(t *testing.T) {
	hub := sentinelws.NewHub(zap.NewNop())
	logger := zap.NewNop()
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		sentinelws.UpgradeHTTP(hub, logger, nil, writer, request)
	})
	server := &http.Server{Handler: handler}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	serverDone := make(chan error, 1)
	go func() {
		serverDone <- serveHTTP(ctx, server, listener, logger, hub.Close)
	}()

	first := dialWebSocket(t, listener.Addr().String())
	waitForClients(t, hub, 1)
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	waitForClients(t, hub, 0)

	second := dialWebSocket(t, listener.Addr().String())
	third := dialWebSocket(t, listener.Addr().String())
	waitForClients(t, hub, 2)

	started := time.Now()
	cancel()
	select {
	case err := <-serverDone:
		if err != nil {
			t.Fatalf("serveHTTP() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("HTTP and WebSocket shutdown did not complete promptly")
	}
	if time.Since(started) >= 2*time.Second {
		t.Fatal("shutdown exceeded its deadline")
	}
	if got := hub.ClientCount(); got != 0 {
		t.Fatalf("hub client count after shutdown = %d, want 0", got)
	}
	assertWebSocketClosed(t, second)
	assertWebSocketClosed(t, third)
	hub.Close() // Close is idempotent.
}

func TestServeHTTPForcesConnectionsClosedAfterShutdownDeadline(t *testing.T) {
	entered := make(chan struct{})
	handler := http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		close(entered)
		<-request.Context().Done()
	})
	server := &http.Server{Handler: handler}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cleanupCalled := make(chan struct{})
	serverDone := make(chan error, 1)
	go func() {
		serverDone <- serveHTTPWithTimeout(ctx, server, listener, zap.NewNop(), func() { close(cleanupCalled) }, 20*time.Millisecond)
	}()

	requestDone := make(chan struct{})
	go func() {
		defer close(requestDone)
		response, _ := http.Get("http://" + listener.Addr().String())
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("request handler did not start")
	}
	cancel()

	select {
	case err := <-serverDone:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("serveHTTPWithTimeout() error = %v, want shutdown timeout", err)
		}
	case <-time.After(time.Second):
		t.Fatal("forced shutdown did not return")
	}
	select {
	case <-cleanupCalled:
	case <-time.After(time.Second):
		t.Fatal("cleanup was not called")
	}
	select {
	case <-requestDone:
	case <-time.After(time.Second):
		t.Fatal("forced connection close did not release the request handler")
	}
}

func dialWebSocket(t *testing.T, address string) *websocket.Conn {
	t.Helper()
	connection, response, err := websocket.DefaultDialer.Dial("ws://"+address, nil)
	if err != nil {
		if response != nil {
			t.Fatalf("dial WebSocket: %v (status %d)", err, response.StatusCode)
		}
		t.Fatal(err)
	}
	return connection
}

func waitForClients(t *testing.T, hub *sentinelws.Hub, want int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if hub.ClientCount() == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("hub clients = %d, want %d", hub.ClientCount(), want)
}

func assertWebSocketClosed(t *testing.T, connection *websocket.Conn) {
	t.Helper()
	defer connection.Close()
	_ = connection.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err := connection.ReadMessage(); err == nil {
		t.Fatal("WebSocket remained open after server shutdown")
	}
}
