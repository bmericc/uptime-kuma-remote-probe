package kuma

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Monitor is the subset of Kuma's monitor object the probe needs.
type Monitor struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	PushToken   string `json:"pushToken"`
	Interval    int    `json:"interval"`
	Tags        []Tag  `json:"tags"`
	Maintenance bool   `json:"maintenance"`

	RawActive     json.RawMessage `json:"active"`
	ForceInactive json.RawMessage `json:"forceInactive"`
}

func truthy(r json.RawMessage) bool {
	switch string(r) {
	case "true", "1":
		return true
	}
	return false
}

// Runnable reports whether the monitor should be checked now: an active push monitor.
func (m *Monitor) Runnable() bool {
	return m.Type == "push" && truthy(m.RawActive) && !truthy(m.ForceInactive) && m.PushToken != ""
}

// Errors.
var (
	ErrTwoFactor   = errors.New("account requires 2FA (tokenRequired); use a dedicated Kuma user without 2FA")
	ErrLoginFailed = errors.New("login failed")
)

// Client keeps a persistent authenticated Socket.IO session and mirrors Kuma's monitor list.
type Client struct {
	URL                string
	Username, Password string
	InsecureSkipVerify bool
	// RefreshInterval: how often the full monitor list is re-requested. Kuma 1.x does not push
	// tag changes, so this is what picks up edits there.
	RefreshInterval time.Duration
	Log             *slog.Logger

	mu       sync.RWMutex
	monitors map[int]*Monitor
	synced   bool

	connected bool
	lastSeen  time.Time // last time we were connected (or the cache timestamp)
}

// Preload seeds the monitor list from a cache written at time at.
func (c *Client) Preload(ms []*Monitor, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.monitors = make(map[int]*Monitor, len(ms))
	for _, m := range ms {
		c.monitors[m.ID] = m
	}
	c.lastSeen = at
}

// OfflineFor returns how long Kuma has been unreachable (0 while connected).
func (c *Client) OfflineFor(now time.Time) time.Duration {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.connected || c.lastSeen.IsZero() {
		return 0
	}
	return now.Sub(c.lastSeen)
}

func (c *Client) setConnected(v bool) {
	c.mu.Lock()
	c.connected = v
	c.lastSeen = time.Now()
	c.mu.Unlock()
}

// Snapshot returns a copy of the current monitor list.
func (c *Client) Snapshot() []*Monitor {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]*Monitor, 0, len(c.monitors))
	for _, m := range c.monitors {
		cp := *m
		out = append(out, &cp)
	}
	return out
}

// Synced reports whether a full monitor list has been received on the current session.
func (c *Client) Synced() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.synced
}

func (c *Client) setList(raw json.RawMessage) {
	var dict map[string]*Monitor
	if err := json.Unmarshal(raw, &dict); err != nil {
		c.Log.Warn("cannot decode monitorList", "err", err)
		return
	}
	m := make(map[int]*Monitor, len(dict))
	for _, v := range dict {
		if v != nil {
			m[v.ID] = v
		}
	}
	c.mu.Lock()
	c.monitors = m
	c.synced = true
	c.mu.Unlock()
}

func (c *Client) upsert(raw json.RawMessage) {
	var m Monitor
	if err := json.Unmarshal(raw, &m); err != nil || m.ID == 0 {
		return
	}
	c.mu.Lock()
	if c.monitors == nil {
		c.monitors = map[int]*Monitor{}
	}
	c.monitors[m.ID] = &m
	c.mu.Unlock()
}

func (c *Client) remove(raw json.RawMessage) {
	var id int
	if json.Unmarshal(raw, &id) != nil {
		return
	}
	c.mu.Lock()
	delete(c.monitors, id)
	c.mu.Unlock()
}

func (c *Client) onEvent(name string, args []json.RawMessage, changed func()) {
	if len(args) == 0 {
		return
	}
	switch name {
	case "monitorList":
		c.setList(args[0])
	case "updateMonitorIntoList":
		// payload: dict of id -> monitor
		var dict map[string]json.RawMessage
		if json.Unmarshal(args[0], &dict) == nil {
			for _, v := range dict {
				c.upsert(v)
			}
		}
	case "deleteMonitorFromList":
		c.remove(args[0])
	default:
		return
	}
	changed()
}

// Session runs one connection: connect, log in, mirror monitors until the
// connection drops or ctx ends. changed is invoked after every list change.
// Returns the reason the session ended. ready is closed once logged in.
func (c *Client) Session(ctx context.Context, changed func(), loggedIn func()) error {
	opts := &websocket.DialOptions{
		HTTPClient: &http.Client{Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: c.InsecureSkipVerify, MinVersion: tls.VersionTLS12}, // #nosec G402 -- explicit opt-in
		}},
		HTTPHeader: http.Header{"User-Agent": {"uptime-kuma-remote-probe-go"}},
	}
	dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	conn, err := dialSIO(dctx, c.URL, opts, func(n string, a []json.RawMessage) { c.onEvent(n, a, changed) })
	cancel()
	if err != nil {
		return err
	}
	defer conn.Close()
	c.mu.Lock()
	c.synced = false
	c.mu.Unlock()

	lctx, lcancel := context.WithTimeout(ctx, 30*time.Second)
	ack, err := conn.Emit(lctx, "login", true, map[string]string{"username": c.Username, "password": c.Password, "token": ""})
	lcancel()
	if err != nil {
		return fmt.Errorf("login: %w", err)
	}
	if err := parseLoginAck(ack); err != nil {
		return err
	}
	c.setConnected(true)
	defer c.setConnected(false)
	if loggedIn != nil {
		loggedIn()
	}
	// Kuma pushes monitorList right after login; also re-request it periodically (see RefreshInterval).
	refresh := c.RefreshInterval
	if refresh <= 0 {
		refresh = time.Minute
	}
	go func() {
		t := time.NewTicker(refresh)
		defer t.Stop()
		first := time.After(500 * time.Millisecond)
		for {
			select {
			case <-conn.Done():
				return
			case <-ctx.Done():
				return
			case <-first:
			case <-t.C:
			}
			rctx, rc := context.WithTimeout(ctx, 15*time.Second)
			_, _ = conn.Emit(rctx, "getMonitorList", true)
			rc()
		}
	}()
	select {
	case <-conn.Done():
		return fmt.Errorf("connection lost: %w", conn.Err())
	case <-ctx.Done():
		return ctx.Err()
	}
}

func parseLoginAck(ack []json.RawMessage) error {
	if len(ack) == 0 {
		return fmt.Errorf("%w: empty ack", ErrLoginFailed)
	}
	var r struct {
		OK            bool   `json:"ok"`
		Msg           string `json:"msg"`
		TokenRequired bool   `json:"tokenRequired"`
	}
	if err := json.Unmarshal(ack[0], &r); err != nil {
		return fmt.Errorf("%w: bad ack: %v", ErrLoginFailed, err)
	}
	if r.TokenRequired {
		return ErrTwoFactor
	}
	if !r.OK {
		return fmt.Errorf("%w: %s", ErrLoginFailed, r.Msg)
	}
	return nil
}
