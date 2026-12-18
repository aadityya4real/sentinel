// Package websocket provides a thread-safe broadcast hub for live metric streaming.
package websocket

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"

	"github.com/aadityya4real/sentinel/backend/internal/agent"
	"go.uber.org/zap"
)

const broadcastBufferSize = 256

// Hub fans out published metrics to every connected client. It owns its run
// goroutine and client pumps, and Close waits for all of them to stop.
type Hub struct {
	broadcast chan []byte
	stop      chan struct{}
	done      chan struct{}

	mu          sync.RWMutex
	clients     map[*Client]struct{}
	clientCount atomic.Int64
	clientsWG   sync.WaitGroup
	closeOnce   sync.Once

	log    *zap.Logger
	closed atomic.Bool
}

// NewHub creates a broadcast hub and starts its fan-out goroutine.
func NewHub(logger *zap.Logger) *Hub {
	hub := &Hub{
		broadcast: make(chan []byte, broadcastBufferSize),
		stop:      make(chan struct{}),
		done:      make(chan struct{}),
		clients:   make(map[*Client]struct{}),
		log:       logger,
	}
	go hub.run()
	return hub
}

func (h *Hub) run() {
	defer close(h.done)
	for {
		select {
		case <-h.stop:
			return
		default:
		}

		select {
		case <-h.stop:
			return
		case message := <-h.broadcast:
			h.mu.RLock()
			for client := range h.clients {
				select {
				case client.send <- message:
				default:
					// Drop updates for a slow client instead of blocking all clients.
				}
			}
			h.mu.RUnlock()
		}
	}
}

// Register adds a connection and starts its read and write pumps. It returns
// false once shutdown has begun.
func (h *Hub) Register(client *Client) bool {
	h.mu.Lock()
	if h.closed.Load() {
		h.mu.Unlock()
		return false
	}
	if _, exists := h.clients[client]; exists {
		h.mu.Unlock()
		return true
	}
	h.clients[client] = struct{}{}
	h.clientCount.Store(int64(len(h.clients)))
	h.clientsWG.Add(2)
	h.mu.Unlock()

	client.watchSession()
	h.log.Debug("websocket client registered", zap.Int64("clients", h.clientCount.Load()))
	go func() {
		defer h.clientsWG.Done()
		client.writePump()
	}()
	go func() {
		defer h.clientsWG.Done()
		client.readPump()
	}()
	return true
}

// Unregister removes a connection and closes its outbound queue once.
func (h *Hub) Unregister(client *Client) {
	h.mu.Lock()
	if _, exists := h.clients[client]; exists {
		delete(h.clients, client)
		close(client.send)
		h.clientCount.Store(int64(len(h.clients)))
		h.log.Debug("websocket client unregistered", zap.Int64("clients", h.clientCount.Load()))
	}
	h.mu.Unlock()
}

// Publish serializes and broadcasts a metric snapshot without waiting for
// consumers. Messages may be dropped when the shared queue is full.
func (h *Hub) Publish(ctx context.Context, metrics agent.Metrics) error {
	if h.closed.Load() {
		return nil
	}
	payload, err := marshalMetricsUpdate(metrics)
	if err != nil {
		return err
	}
	select {
	case h.broadcast <- payload:
	case <-h.stop:
	case <-ctx.Done():
	default:
		h.log.Debug("broadcast buffer full, dropping metric", zap.String("hostname", metrics.Hostname))
	}
	return nil
}

func marshalMetricsUpdate(metrics agent.Metrics) ([]byte, error) {
	payload, err := json.Marshal(struct {
		Type    string        `json:"type"`
		Payload agent.Metrics `json:"payload"`
	}{Type: "metrics", Payload: metrics})
	if err != nil {
		return nil, err
	}
	return payload, nil
}

// ClientCount returns the current number of connected clients.
func (h *Hub) ClientCount() int { return int(h.clientCount.Load()) }

// Close stops the fan-out goroutine and every client pump. It is safe to call
// more than once.
func (h *Hub) Close() {
	h.closeOnce.Do(func() {
		h.closed.Store(true)
		close(h.stop)
		h.mu.Lock()
		for client := range h.clients {
			close(client.send)
			_ = client.conn.Close()
			delete(h.clients, client)
		}
		h.clientCount.Store(0)
		h.mu.Unlock()
	})
	<-h.done
	h.clientsWG.Wait()
}
