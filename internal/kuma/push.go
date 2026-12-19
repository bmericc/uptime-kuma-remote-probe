package kuma

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// PushURL builds a Kuma Push API URL. All parameters are URL-encoded.
// ping is in milliseconds (Kuma's heartbeat "ping" unit). A negative ping omits the parameter.
func PushURL(base, token string, up bool, msg string, pingMs float64) string {
	status := "down"
	if up {
		status = "up"
	}
	q := url.Values{}
	q.Set("status", status)
	q.Set("msg", msg)
	if pingMs >= 0 {
		q.Set("ping", strconv.FormatFloat(pingMs, 'f', 2, 64))
	}
	return strings.TrimRight(base, "/") + "/api/push/" + url.PathEscape(token) + "?" + q.Encode()
}

// Pusher sends results to Kuma's Push API.
type Pusher struct {
	Base   string
	Client *http.Client
}

// Push sends one result right now. Results are never queued or replayed: a
// failed push is dropped so stale results are never reported as current and
// Kuma's own push timeout can mark the monitor down.
func (p *Pusher) Push(ctx context.Context, token string, up bool, msg string, pingMs float64) error {
	if len(msg) > 250 {
		msg = msg[:250]
	}
	u := PushURL(p.Base, token, up, msg, pingMs)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return redact(err, token)
	}
	req.Header.Set("User-Agent", "uptime-kuma-remote-probe-go")
	ctx2, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resp, err := p.Client.Do(req.WithContext(ctx2))
	if err != nil {
		return redact(err, token)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("push returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// redact strips the push token from error messages so it is never logged.
func redact(err error, token string) error {
	if err == nil {
		return nil
	}
	s := err.Error()
	s = strings.ReplaceAll(s, token, "***")
	s = strings.ReplaceAll(s, url.PathEscape(token), "***")
	return fmt.Errorf("%s", s)
}
