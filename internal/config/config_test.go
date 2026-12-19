package config

import (
	"strings"
	"testing"
	"time"
)

const good = `
kuma:
  url: https://uptime.example.com
  username: remote-probe
  password_env: KUMA_PASSWORD
probe:
  name: ankara-pop01
  sync_interval: 60s
  max_concurrent_checks: 20
  timeout: 10s
`

func TestParseGood(t *testing.T) {
	t.Setenv("KUMA_PASSWORD", "x")
	c, err := Parse([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(true); err != nil {
		t.Fatal(err)
	}
	if c.Probe.SyncInterval != 60*time.Second || c.Probe.Name != "ankara-pop01" || c.Password() != "x" {
		t.Fatalf("bad parse: %+v", c)
	}
}

func TestDefaults(t *testing.T) {
	c, err := Parse([]byte("kuma:\n  url: http://k\n  username: u\nprobe:\n  name: p\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Probe.MaxConcurrentChecks != 20 || c.Probe.Timeout != 10*time.Second || c.Kuma.PasswordEnv != "KUMA_PASSWORD" {
		t.Fatalf("defaults: %+v", c)
	}
}

func TestUnknownKeyRejected(t *testing.T) {
	if _, err := Parse([]byte("kuma:\n  urll: x\n")); err == nil {
		t.Fatal("expected error")
	}
}

func TestValidateErrors(t *testing.T) {
	t.Setenv("KUMA_PASSWORD", "")
	c, _ := Parse([]byte("kuma:\n  url: ftp://x\nprobe:\n  sync_interval: 1s\n"))
	err := c.Validate(true)
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"http(s)", "username", "KUMA_PASSWORD", "probe.name", "sync_interval"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
}

func TestPasswordNotRequiredForCheck(t *testing.T) {
	t.Setenv("KUMA_PASSWORD", "")
	c, _ := Parse([]byte(good))
	if err := c.Validate(false); err != nil {
		t.Fatal(err)
	}
}
