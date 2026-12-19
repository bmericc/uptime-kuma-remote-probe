package probe

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func run(s Spec) Result {
	s.Timeout = 5 * time.Second
	return Run(context.Background(), s)
}

func TestParseStatusSpec(t *testing.T) {
	m, err := parseStatusSpec("200-299, 301")
	if err != nil {
		t.Fatal(err)
	}
	for c, want := range map[int]bool{200: true, 299: true, 301: true, 302: false, 500: false} {
		if m(c) != want {
			t.Errorf("%d: got %v", c, !want)
		}
	}
	if _, err := parseStatusSpec("abc"); err == nil {
		t.Error("expected error")
	}
	if m, _ := parseStatusSpec(""); !m(204) {
		t.Error("default must accept 2xx")
	}
}

func TestHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Write([]byte("hello world"))
		case "/teapot":
			w.WriteHeader(418)
		case "/post":
			if r.Method != http.MethodPost {
				w.WriteHeader(405)
			}
		}
	}))
	defer srv.Close()
	if r := run(Spec{Type: TypeHTTP, Address: srv.URL + "/ok"}); !r.Up {
		t.Fatalf("%+v", r)
	}
	if r := run(Spec{Type: TypeHTTP, Address: srv.URL + "/ok", Keyword: "world"}); !r.Up {
		t.Fatalf("keyword: %+v", r)
	}
	if r := run(Spec{Type: TypeHTTP, Address: srv.URL + "/ok", Keyword: "nope"}); r.Up {
		t.Fatalf("keyword missing must be down: %+v", r)
	}
	if r := run(Spec{Type: TypeHTTP, Address: srv.URL + "/teapot"}); r.Up {
		t.Fatalf("418 must be down: %+v", r)
	}
	if r := run(Spec{Type: TypeHTTP, Address: srv.URL + "/teapot", ExpectedStatus: "418"}); !r.Up {
		t.Fatalf("418 expected: %+v", r)
	}
	if r := run(Spec{Type: TypeHTTP, Address: srv.URL + "/post", Method: "post"}); !r.Up {
		t.Fatalf("POST: %+v", r)
	}
	if r := run(Spec{Type: TypeHTTP, Address: "ftp://x"}); r.Up {
		t.Fatal("bad scheme")
	}
}

func TestHTTPTLSVerifyDefault(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	if r := run(Spec{Type: TypeHTTP, Address: srv.URL}); r.Up {
		t.Fatalf("self-signed must FAIL by default: %+v", r)
	}
	if r := run(Spec{Type: TypeHTTP, Address: srv.URL, InsecureTLS: true}); !r.Up {
		t.Fatalf("insecure opt-in: %+v", r)
	}
}

func TestTCP(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	port := l.Addr().(*net.TCPAddr).Port
	if r := run(Spec{Type: TypeTCP, Address: "127.0.0.1", Port: port}); !r.Up {
		t.Fatalf("%+v", r)
	}
	l.Close()
	if r := run(Spec{Type: TypeTCP, Address: "127.0.0.1", Port: port}); r.Up {
		t.Fatal("closed port must be down")
	}
	if r := run(Spec{Type: TypeTCP, Address: "127.0.0.1"}); r.Up {
		t.Fatal("missing port")
	}
}

func TestTLSExpiry(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	host, ps, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "https://"))
	port, _ := strconv.Atoi(ps)
	// self signed => verification fails by default
	if r := run(Spec{Type: TypeTLS, Address: host, Port: port}); r.Up {
		t.Fatalf("self-signed must fail verification: %+v", r)
	}
	r := run(Spec{Type: TypeTLS, Address: host, Port: port, InsecureTLS: true, MinDays: 1})
	if !r.Up || !strings.Contains(r.Message, "valid for") {
		t.Fatalf("%+v", r)
	}
	// httptest cert is valid ~1 year; demand 100000 days => down
	r = run(Spec{Type: TypeTLS, Address: host, Port: port, InsecureTLS: true, MinDays: 100000})
	if r.Up || !strings.Contains(r.Message, "expires in") {
		t.Fatalf("%+v", r)
	}
}

// fakeDNS answers A queries for any name with 192.0.2.1 and TXT with "v=test".
func fakeDNS(t *testing.T) string {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 512)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			var m dnsmessage.Message
			if m.Unpack(buf[:n]) != nil || len(m.Questions) == 0 {
				continue
			}
			q := m.Questions[0]
			resp := dnsmessage.Message{Header: dnsmessage.Header{ID: m.ID, Response: true, Authoritative: true, RecursionAvailable: true}, Questions: m.Questions}
			h := dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: 60}
			switch q.Type {
			case dnsmessage.TypeA:
				h.Type = dnsmessage.TypeA
				resp.Answers = append(resp.Answers, dnsmessage.Resource{Header: h, Body: &dnsmessage.AResource{A: [4]byte{192, 0, 2, 1}}})
			case dnsmessage.TypeTXT:
				h.Type = dnsmessage.TypeTXT
				resp.Answers = append(resp.Answers, dnsmessage.Resource{Header: h, Body: &dnsmessage.TXTResource{TXT: []string{"v=test"}}})
			}
			out, _ := resp.Pack()
			pc.WriteTo(out, addr)
		}
	}()
	return pc.LocalAddr().String()
}

func TestDNS(t *testing.T) {
	srv := fakeDNS(t)
	if r := run(Spec{Type: TypeDNS, Address: "example.test", Resolver: srv, RecordType: "A", Expect: "192.0.2.1"}); !r.Up {
		t.Fatalf("%+v", r)
	}
	if r := run(Spec{Type: TypeDNS, Address: "example.test", Resolver: srv, RecordType: "A", Expect: "203.0.113.9"}); r.Up {
		t.Fatalf("mismatch must be down: %+v", r)
	}
	if r := run(Spec{Type: TypeDNS, Address: "example.test", Resolver: srv, RecordType: "TXT", Expect: "v=test"}); !r.Up {
		t.Fatalf("%+v", r)
	}
	if r := run(Spec{Type: TypeDNS, Address: "example.test", Resolver: srv, RecordType: "BOGUS"}); r.Up {
		t.Fatal("bogus type")
	}
}

func TestPingLoopback(t *testing.T) {
	r := run(Spec{Type: TypePing, Address: "127.0.0.1", Count: 2})
	if !r.Up {
		if strings.Contains(r.Message, "cannot open ICMP socket") {
			t.Skip("no ICMP permission: " + r.Message)
		}
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.Message, "packet loss 0%") {
		t.Fatalf("loss reporting: %q", r.Message)
	}
	if r.Latency <= 0 || r.Latency > time.Second {
		t.Fatalf("latency %v", r.Latency)
	}
}

func TestUnknownType(t *testing.T) {
	if r := run(Spec{Type: "nope"}); r.Up {
		t.Fatal("unknown type must be down")
	}
}
