package websocket

import (
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10 // must be < pongWait
	sendBufferSize = 64
	maxMessageSize = 512 * 1024 // 512 KB
)

// Client represents a single connected WebSocket subscriber.
type Client struct {
	hub               *Hub
	conn              *websocket.Conn
	send              chan []byte
	log               *zap.Logger
	sessionTimer      *time.Timer
	sessionRevocation <-chan struct{}
	done              chan struct{}
}

// SessionLifetime couples an upgraded socket to the authenticated session that opened it.
type SessionLifetime struct {
	ExpiresAt time.Time
	Revoked   <-chan struct{}
}

// newClient wires a connection to the hub and returns an unregistered client.
func newClient(hub *Hub, conn *websocket.Conn, logger *zap.Logger, lifetime ...SessionLifetime) *Client {
	client := &Client{
		hub:  hub,
		conn: conn,
		send: make(chan []byte, sendBufferSize),
		log:  logger,
		done: make(chan struct{}),
	}
	if len(lifetime) > 0 {
		client.sessionRevocation = lifetime[0].Revoked
		if !lifetime[0].ExpiresAt.IsZero() {
			if delay := time.Until(lifetime[0].ExpiresAt); delay > 0 {
				client.sessionTimer = time.AfterFunc(delay, func() { _ = conn.Close() })
			} else {
				_ = conn.Close()
			}
		}
	}
	return client
}

func (c *Client) watchSession() {
	if c.sessionRevocation == nil {
		return
	}
	go func() {
		select {
		case <-c.sessionRevocation:
			_ = c.conn.Close()
		case <-c.done:
		}
	}()
}

// readPump drains incoming messages (clients do not send meaningful payloads)
// and enforces the pong deadline so dead connections are reaped.
func (c *Client) readPump() {
	defer func() {
		close(c.done)
		if c.sessionTimer != nil {
			c.sessionTimer.Stop()
		}
		c.hub.Unregister(c)
		_ = c.conn.Close()
	}()
	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			if websocket.IsUnexpectedCloseError(err,
				websocket.CloseNormalClosure, websocket.CloseGoingAway, websocket.CloseNoStatusReceived) {
				c.log.Debug("websocket read error", zap.Error(err))
			}
			return
		}
	}
}

// writePump flushes queued broadcast messages to the client and sends periodic
// pings to keep the connection alive. It exits when the send channel is closed
// (either by the hub on shutdown or by a slow-client drop).
func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}

		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
