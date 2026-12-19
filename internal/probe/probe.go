// Package probe implements the network checks (HTTP, TCP, ICMP, DNS, TLS).
// No check ever executes shell commands or remote code.
package probe

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// Check types.
const (
	TypeHTTP = "http"
	TypeTCP  = "tcp"
	TypePing = "ping"
	TypeDNS  = "dns"
	TypeTLS  = "tls"
)

// Spec fully describes one check.
type Spec struct {
	Type    string
	Address string // URL for http, host for others
	Port    int
	Timeout time.Duration

	// HTTP
	Method         string
	ExpectedStatus string // e.g. "200-299,301"; default "200-299"
	Keyword        string
	InsecureTLS    bool // skip certificate verification (default false)

	// General
	IPVersion int // 0 = any, 4, 6

	// Guard restricts reachable addresses (nil = unrestricted).
	Guard *Guard `json:"-"`

	// Ping
	Count   int
	MaxLoss int // percent of packet loss tolerated (0-100); default 100 => up if any reply

	// DNS
	Resolver   string // host or host:port; empty = system resolver
	RecordType string // A, AAAA, CNAME, MX, NS, TXT
	Expect     string // optional: must appear in one of the answers

	// TLS
	MinDays int // minimum days of certificate validity left
}

// Result is the outcome of a check.
type Result struct {
	Up      bool
	Message string
	// Latency is the measured duration. It is reported to Kuma in milliseconds.
	Latency time.Duration
}

// Run executes the check described by s. It always returns a Result; failures
// are reported as Up=false with a message.
func Run(ctx context.Context, s Spec) Result {
	if s.Timeout <= 0 {
		s.Timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	switch s.Type {
	case TypeHTTP:
		return checkHTTP(ctx, s)
	case TypeTCP:
		return checkTCP(ctx, s)
	case TypePing:
		return checkPing(ctx, s)
	case TypeDNS:
		return checkDNS(ctx, s)
	case TypeTLS:
		return checkTLS(ctx, s)
	}
	return Result{Message: fmt.Sprintf("unknown check type %q", s.Type)}
}

func network(base string, ipv int) string {
	switch ipv {
	case 4:
		return base + "4"
	case 6:
		return base + "6"
	}
	return base
}

func dialer(s Spec) *net.Dialer {
	return &net.Dialer{Timeout: s.Timeout, Control: s.Guard.control}
}

// parseStatusSpec parses "200-299,301" into a matcher.
func parseStatusSpec(spec string) (func(int) bool, error) {
	if strings.TrimSpace(spec) == "" {
		spec = "200-299"
	}
	type rng struct{ lo, hi int }
	var rs []rng
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if lo, hi, ok := strings.Cut(part, "-"); ok {
			l, e1 := strconv.Atoi(strings.TrimSpace(lo))
			h, e2 := strconv.Atoi(strings.TrimSpace(hi))
			if e1 != nil || e2 != nil || l > h {
				return nil, fmt.Errorf("bad status range %q", part)
			}
			rs = append(rs, rng{l, h})
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil, fmt.Errorf("bad status code %q", part)
		}
		rs = append(rs, rng{n, n})
	}
	if len(rs) == 0 {
		return nil, fmt.Errorf("empty status spec")
	}
	return func(c int) bool {
		for _, r := range rs {
			if c >= r.lo && c <= r.hi {
				return true
			}
		}
		return false
	}, nil
}
