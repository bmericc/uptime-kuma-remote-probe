// Package report maps probe results to Kuma Push API values.
package report

import (
	"time"

	"github.com/bmericc/uptime-kuma-remote-probe/internal/probe"
)

// Push is what is sent to Kuma's push endpoint.
type Push struct {
	Up      bool
	Message string
	// PingMs is the measured latency in milliseconds, -1 when unmeasured.
	PingMs float64
}

// FromResult maps a check result: status up/down, message, latency in ms
// (Kuma's push "ping" parameter is milliseconds). Packet loss for ICMP is part
// of the message text because Kuma's push API has no loss field.
func FromResult(r probe.Result) Push {
	p := Push{Up: r.Up, Message: r.Message, PingMs: -1}
	if r.Latency > 0 {
		p.PingMs = float64(r.Latency) / float64(time.Millisecond)
	}
	if p.Message == "" {
		if r.Up {
			p.Message = "OK"
		} else {
			p.Message = "check failed"
		}
	}
	return p
}
