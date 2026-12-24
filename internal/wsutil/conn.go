package wsutil

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"agentrelay/internal/protocol"
)

const (
	WriteWait  = 15 * time.Second
	PongWait   = 60 * time.Second
	PingPeriod = 20 * time.Second
)

// Conn wraps a Gorilla WebSocket with a write mutex and JSON helpers.
type Conn struct {
	raw    *websocket.Conn
	mu     sync.Mutex
	closed bool
}

// Wrap wraps an existing websocket connection.
func Wrap(raw *websocket.Conn, readLimit int64) *Conn {
	raw.SetReadLimit(readLimit)
	_ = raw.SetReadDeadline(time.Now().Add(PongWait))
	raw.SetPongHandler(func(string) error {
		return raw.SetReadDeadline(time.Now().Add(PongWait))
	})
	return &Conn{raw: raw}
}

// WriteJSON writes a JSON message safely under the connection mutex.
func (c *Conn) WriteJSON(v any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.raw.SetWriteDeadline(time.Now().Add(WriteWait))
	return c.raw.WriteJSON(v)
}

// WriteRaw writes raw bytes as a text message safely under the connection mutex.
func (c *Conn) WriteRaw(data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.raw.SetWriteDeadline(time.Now().Add(WriteWait))
	return c.raw.WriteMessage(websocket.TextMessage, data)
}

// WriteBinary writes raw bytes as a WebSocket binary frame safely under the connection mutex.
func (c *Conn) WriteBinary(data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.raw.SetWriteDeadline(time.Now().Add(WriteWait))
	return c.raw.WriteMessage(websocket.BinaryMessage, data)
}

// WriteEnvelope writes a protocol.Envelope as a binary frame when Binary is attached, or JSON text otherwise.
func (c *Conn) WriteEnvelope(env protocol.Envelope) error {
	if len(env.Binary) > 0 {
		frame, err := protocol.EncodeBinaryEnvelope(env)
		if err != nil {
			return err
		}
		return c.WriteBinary(frame)
	}
	return c.WriteJSON(env)
}

// WritePing sends a ping control frame.
func (c *Conn) WritePing() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.raw.WriteControl(websocket.PingMessage, nil, time.Now().Add(WriteWait))
}

// ReadMessage reads the next raw WebSocket message and returns its message type and payload.
func (c *Conn) ReadMessage() (int, []byte, error) {
	return c.raw.ReadMessage()
}

// ReadEnvelope reads either a JSON text envelope or a binary-framed envelope into env.
func (c *Conn) ReadEnvelope(env *protocol.Envelope) error {
	msgType, data, err := c.raw.ReadMessage()
	if err != nil {
		return err
	}
	if msgType == websocket.BinaryMessage {
		return protocol.DecodeBinaryEnvelope(data, env)
	}
	env.Binary = nil
	return json.Unmarshal(data, env)
}

// ReadJSON reads the next JSON message into v.
func (c *Conn) ReadJSON(v any) error {
	_, data, err := c.raw.ReadMessage()
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// Close closes the underlying WebSocket connection.
func (c *Conn) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	c.mu.Unlock()
	return c.raw.Close()
}

// RemoteAddr returns the peer network address string.
func (c *Conn) RemoteAddr() string {
	return c.raw.RemoteAddr().String()
}

// StartPinger sends periodic ping frames until done is closed.
func (c *Conn) StartPinger(done <-chan struct{}) {
	ticker := time.NewTicker(PingPeriod)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := c.WritePing(); err != nil {
					_ = c.Close()
					return
				}
			case <-done:
				return
			}
		}
	}()
}
