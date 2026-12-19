// Package kuma talks to an Uptime Kuma server.
//
// Uptime Kuma's management channel is an INTERNAL, undocumented Socket.IO API
// (Engine.IO v4 / Socket.IO v5 over WebSocket). It is not an official or stable
// API and may change between Kuma releases. This file implements the minimal
// subset of the protocol needed by the probe (text packets only).
package kuma

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// EventHandler receives server-emitted events.
type EventHandler func(name string, args []json.RawMessage)

// sioConn is a minimal Socket.IO v5 client connection for the default namespace.
type sioConn struct {
	ws      *websocket.Conn
	wmu     sync.Mutex
	mu      sync.Mutex
	nextID  int
	acks    map[int]chan []json.RawMessage
	onEvent EventHandler
	done    chan struct{}
	err     error
	ready   chan struct{} // closed when namespace connected (40 received)
	readyOK sync.Once
	pingInt time.Duration
	pingTO  time.Duration
}

type eioOpen struct {
	SID          string `json:"sid"`
	PingInterval int    `json:"pingInterval"`
	PingTimeout  int    `json:"pingTimeout"`
}

// wsURL converts a Kuma base URL to the Socket.IO websocket URL.
func wsURL(base string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	default:
		return "", fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/socket.io/"
	q := url.Values{"EIO": {"4"}, "transport": {"websocket"}}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// dialSIO connects and completes the Engine.IO + Socket.IO namespace handshake.
func dialSIO(ctx context.Context, base string, opts *websocket.DialOptions, h EventHandler) (*sioConn, error) {
	wu, err := wsURL(base)
	if err != nil {
		return nil, err
	}
	ws, _, err := websocket.Dial(ctx, wu, opts)
	if err != nil {
		return nil, fmt.Errorf("websocket dial: %w", err)
	}
	ws.SetReadLimit(256 << 20)
	c := &sioConn{ws: ws, acks: map[int]chan []json.RawMessage{}, onEvent: h,
		done: make(chan struct{}), ready: make(chan struct{})}

	// First packet: Engine.IO open ("0{...}").
	_, data, err := ws.Read(ctx)
	if err != nil {
		ws.CloseNow()
		return nil, fmt.Errorf("read open packet: %w", err)
	}
	if len(data) == 0 || data[0] != '0' {
		ws.CloseNow()
		return nil, fmt.Errorf("unexpected first packet %q", truncate(string(data), 80))
	}
	var op eioOpen
	if err := json.Unmarshal(data[1:], &op); err != nil {
		ws.CloseNow()
		return nil, fmt.Errorf("bad open packet: %w", err)
	}
	c.pingInt = time.Duration(op.PingInterval) * time.Millisecond
	c.pingTO = time.Duration(op.PingTimeout) * time.Millisecond

	go c.readLoop()
	if err := c.write(ctx, "40"); err != nil { // connect default namespace
		c.close(err)
		return nil, err
	}
	select {
	case <-c.ready:
	case <-c.done:
		return nil, fmt.Errorf("connection closed during handshake: %w", c.Err())
	case <-ctx.Done():
		c.close(ctx.Err())
		return nil, ctx.Err()
	}
	return c, nil
}

func (c *sioConn) write(ctx context.Context, s string) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	wctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return c.ws.Write(wctx, websocket.MessageText, []byte(s))
}

func (c *sioConn) readLoop() {
	// Server pings every pingInterval; if nothing arrives for
	// pingInterval+pingTimeout the connection is dead.
	deadline := c.pingInt + c.pingTO
	if deadline <= 0 {
		deadline = 90 * time.Second
	}
	for {
		ctx, cancel := context.WithTimeout(context.Background(), deadline+5*time.Second)
		_, data, err := c.ws.Read(ctx)
		cancel()
		if err != nil {
			c.close(err)
			return
		}
		if len(data) == 0 {
			continue
		}
		switch data[0] {
		case '2': // ping -> pong
			if err := c.write(context.Background(), "3"); err != nil {
				c.close(err)
				return
			}
		case '1': // close
			c.close(errors.New("server closed engine.io session"))
			return
		case '4':
			c.handleSIO(string(data[1:]))
		}
	}
}

// handleSIO handles a Socket.IO packet (without the leading engine.io '4').
func (c *sioConn) handleSIO(p string) {
	if p == "" {
		return
	}
	typ := p[0]
	rest := p[1:]
	switch typ {
	case '0': // CONNECT ok
		c.readyOK.Do(func() { close(c.ready) })
	case '4': // CONNECT_ERROR
		c.close(fmt.Errorf("namespace connect error: %s", truncate(rest, 200)))
	case '1': // DISCONNECT
		c.close(errors.New("server disconnected namespace"))
	case '2', '3': // EVENT, ACK
		id := -1
		i := 0
		for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
			i++
		}
		if i > 0 {
			id, _ = strconv.Atoi(rest[:i])
		}
		var arr []json.RawMessage
		if err := json.Unmarshal([]byte(rest[i:]), &arr); err != nil {
			return
		}
		if typ == '3' {
			c.mu.Lock()
			ch := c.acks[id]
			delete(c.acks, id)
			c.mu.Unlock()
			if ch != nil {
				ch <- arr
			}
			return
		}
		if len(arr) == 0 {
			return
		}
		var name string
		if json.Unmarshal(arr[0], &name) != nil {
			return
		}
		if c.onEvent != nil {
			c.onEvent(name, arr[1:])
		}
	}
}

// Emit sends an event and waits for the ack arguments (if wantAck).
func (c *sioConn) Emit(ctx context.Context, event string, wantAck bool, args ...any) ([]json.RawMessage, error) {
	payload := make([]any, 0, len(args)+1)
	payload = append(payload, event)
	payload = append(payload, args...)
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if !wantAck {
		return nil, c.write(ctx, "42"+string(b))
	}
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan []json.RawMessage, 1)
	c.acks[id] = ch
	c.mu.Unlock()
	if err := c.write(ctx, "42"+strconv.Itoa(id)+string(b)); err != nil {
		return nil, err
	}
	select {
	case r := <-ch:
		return r, nil
	case <-c.done:
		return nil, fmt.Errorf("connection closed waiting ack: %w", c.Err())
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.acks, id)
		c.mu.Unlock()
		return nil, ctx.Err()
	}
}

func (c *sioConn) close(err error) {
	c.mu.Lock()
	select {
	case <-c.done:
		c.mu.Unlock()
		return
	default:
	}
	c.err = err
	close(c.done)
	c.mu.Unlock()
	c.ws.CloseNow()
}

// Close closes the connection.
func (c *sioConn) Close() { c.close(errors.New("closed by client")) }

// Done is closed when the connection is lost.
func (c *sioConn) Done() <-chan struct{} { return c.done }

// Err returns the reason the connection ended.
func (c *sioConn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
