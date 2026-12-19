package kuma

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bmericc/uptime-kuma-remote-probe/internal/probe"
)

func tg(kv ...string) []Tag {
	var t []Tag
	for i := 0; i < len(kv); i += 2 {
		t = append(t, Tag{Name: kv[i], Value: kv[i+1]})
	}
	return t
}

func TestAssigned(t *testing.T) {
	if a, amb := Assigned(tg("Probe", "ankara"), "ankara"); !a || amb {
		t.Fatal("simple")
	}
	if a, _ := Assigned(tg("Probe", "izmir"), "ankara"); a {
		t.Fatal("other probe")
	}
	if a, _ := Assigned(tg("Type", "Ping"), "ankara"); a {
		t.Fatal("no probe tag")
	}
	if a, amb := Assigned(tg("Probe", "ankara", "Probe", "izmir"), "ankara"); !a || !amb {
		t.Fatal("two POPs on one monitor must be ambiguous")
	}
	if a, amb := Assigned(tg("probe", "ankara", "PROBE", "ankara"), "ankara"); !a || amb {
		t.Fatal("same value twice is not ambiguous")
	}
}

func TestParseSpecReferenceContract(t *testing.T) {
	s, err := ParseSpec(tg("Probe", "House", "Type", "Http", "Address", "https://x.test", "Method", "GET", "Keyword", "ok", "IgnoreSSL", "True"), 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if s.Type != probe.TypeHTTP || s.Address != "https://x.test" || s.Method != "GET" || s.Keyword != "ok" || !s.InsecureTLS {
		t.Fatalf("%+v", s)
	}
	s, err = ParseSpec(tg("Type", "Certificate", "Address", "https://x.test:8443/p", "CertificateExpiration", "14"), time.Second)
	if err != nil || s.Type != probe.TypeTLS || s.Address != "x.test" || s.Port != 8443 || s.MinDays != 14 || s.InsecureTLS {
		t.Fatalf("%+v %v", s, err)
	}
	s, err = ParseSpec(tg("Type", "Tcp", "Address", "10.0.0.1", "Port", "22"), time.Second)
	if err != nil || s.Port != 22 || s.Type != probe.TypeTCP {
		t.Fatalf("%+v %v", s, err)
	}
	s, err = ParseSpec(tg("Type", "Dns", "Address", "a.test", "Resolver", "1.1.1.1", "RecordType", "MX", "Timeout", "3"), time.Second)
	if err != nil || s.Resolver != "1.1.1.1" || s.RecordType != "MX" || s.Timeout != 3*time.Second {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestParseSpecErrors(t *testing.T) {
	for _, tags := range [][]Tag{
		tg("Address", "x"),
		tg("Type", "Database", "Address", "x"),
		tg("Type", "Ping"),
		tg("Type", "Tcp", "Address", "h", "Port", "99999"),
		tg("Type", "Http", "Address", "h", "IgnoreSSL", "maybe"),
		tg("Type", "Ping", "Address", "h", "IPVersion", "5"),
		tg("Type", "Ping", "Address", "h", "Count", "0"),
	} {
		if _, err := ParseSpec(tags, time.Second); err == nil {
			t.Errorf("expected error for %+v", tags)
		}
	}
}

func TestTLSVerifyDefaultOn(t *testing.T) {
	s, _ := ParseSpec(tg("Type", "Http", "Address", "https://x"), time.Second)
	if s.InsecureTLS {
		t.Fatal("TLS verification must default on")
	}
}

func TestPushURLEncoding(t *testing.T) {
	u := PushURL("https://k.test/", "tok/en", true, "a b&c=d?é", 12.5)
	if !strings.HasPrefix(u, "https://k.test/api/push/tok%2Fen?") {
		t.Fatal(u)
	}
	pu, err := url.Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	q := pu.Query()
	if q.Get("status") != "up" || q.Get("msg") != "a b&c=d?é" || q.Get("ping") != "12.50" {
		t.Fatalf("%v", q)
	}
	if strings.Contains(PushURL("https://k", "t", false, "x", -1), "ping=") {
		t.Fatal("negative ping must be omitted")
	}
	if !strings.Contains(PushURL("https://k", "t", false, "x", 0), "status=down") {
		t.Fatal("down")
	}
}

func TestRedact(t *testing.T) {
	err := redact(errString("Get https://k/api/push/SECRETTOKEN?x=1: refused"), "SECRETTOKEN")
	if strings.Contains(err.Error(), "SECRETTOKEN") {
		t.Fatal(err)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestParseLoginAck(t *testing.T) {
	cases := map[string]error{
		`{"ok":true,"token":"x"}`:        nil,
		`{"tokenRequired":true}`:         ErrTwoFactor,
		`{"ok":false,"msg":"bad creds"}`: ErrLoginFailed,
	}
	for in, want := range cases {
		err := parseLoginAck([]json.RawMessage{json.RawMessage(in)})
		if want == nil && err != nil || want != nil && !errors.Is(err, want) {
			t.Errorf("%s: got %v want %v", in, err, want)
		}
	}
}
