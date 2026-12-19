package report

import (
	"testing"
	"time"

	"github.com/bmericc/uptime-kuma-remote-probe/internal/probe"
)

func TestFromResult(t *testing.T) {
	p := FromResult(probe.Result{Up: true, Latency: 1500 * time.Microsecond})
	if !p.Up || p.PingMs != 1.5 || p.Message != "OK" {
		t.Fatalf("%+v", p)
	}
	p = FromResult(probe.Result{Message: "boom"})
	if p.Up || p.PingMs != -1 || p.Message != "boom" {
		t.Fatalf("%+v", p)
	}
	if FromResult(probe.Result{}).Message == "" {
		t.Fatal("empty message")
	}
}
