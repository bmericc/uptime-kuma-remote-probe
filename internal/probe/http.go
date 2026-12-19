package probe

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxBody = 1 << 20

func checkHTTP(ctx context.Context, s Spec) Result {
	u, err := url.Parse(s.Address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Result{Message: fmt.Sprintf("invalid URL %q", s.Address)}
	}
	match, err := parseStatusSpec(s.ExpectedStatus)
	if err != nil {
		return Result{Message: err.Error()}
	}
	method := strings.ToUpper(strings.TrimSpace(s.Method))
	if method == "" {
		method = http.MethodGet
	}
	d := dialer(s)
	tr := &http.Transport{
		DialContext: func(ctx context.Context, n, addr string) (net.Conn, error) {
			return d.DialContext(ctx, network("tcp", s.IPVersion), addr)
		},
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: s.InsecureTLS, MinVersion: tls.VersionTLS12}, // #nosec G402 -- opt-in per monitor
		TLSHandshakeTimeout: s.Timeout,
		DisableKeepAlives:   true,
		Proxy:               nil, // never route via env proxies: the SSRF guard must see the real target
	}
	defer tr.CloseIdleConnections()
	maxRedir := s.Guard.maxRedirects()
	cl := &http.Client{Transport: tr, Timeout: s.Timeout, CheckRedirect: func(_ *http.Request, via []*http.Request) error {
		if len(via) > maxRedir {
			return fmt.Errorf("stopped after %d redirects", maxRedir)
		}
		return nil
	}}
	limit := s.Guard.maxBody()
	req, err := http.NewRequestWithContext(ctx, method, s.Address, nil)
	if err != nil {
		return Result{Message: err.Error()}
	}
	req.Header.Set("User-Agent", "uptime-kuma-remote-probe-go")
	start := time.Now()
	resp, err := cl.Do(req)
	if err != nil {
		return Result{Message: "request failed: " + err.Error()}
	}
	defer resp.Body.Close()
	var body []byte
	if s.Keyword != "" && method != http.MethodHead {
		body, _ = io.ReadAll(io.LimitReader(resp.Body, limit))
	} else {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, limit))
	}
	lat := time.Since(start)
	if !match(resp.StatusCode) {
		return Result{Message: fmt.Sprintf("unexpected status %d", resp.StatusCode), Latency: lat}
	}
	if s.Keyword != "" && !strings.Contains(string(body), s.Keyword) {
		return Result{Message: fmt.Sprintf("status %d but keyword not found", resp.StatusCode), Latency: lat}
	}
	return Result{Up: true, Message: fmt.Sprintf("%d %s", resp.StatusCode, http.StatusText(resp.StatusCode)), Latency: lat}
}
