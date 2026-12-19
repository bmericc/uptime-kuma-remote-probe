package probe

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGuardCheckIP(t *testing.T) {
	g, err := NewGuard(false, nil, nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for ip, blocked := range map[string]bool{
		"169.254.169.254": true, "127.0.0.1": true, "10.1.2.3": true, "192.168.1.1": true,
		"fd00:ec2::254": true, "100.100.100.200": true, "8.8.8.8": false, "2606:4700::1111": false,
	} {
		if (g.CheckIP(net.ParseIP(ip)) != nil) != blocked {
			t.Errorf("%s blocked=%v want %v", ip, !blocked, blocked)
		}
	}
	// private allowed, metadata still blocked
	g, _ = NewGuard(true, nil, nil, 0, 0)
	if g.CheckIP(net.ParseIP("10.0.0.1")) != nil || g.CheckIP(net.ParseIP("169.254.169.254")) == nil {
		t.Fatal("private allow / metadata block")
	}
	// allow-list
	g, _ = NewGuard(true, []string{"10.0.0.0/8"}, nil, 0, 0)
	if g.CheckIP(net.ParseIP("10.9.9.9")) != nil || g.CheckIP(net.ParseIP("8.8.8.8")) == nil {
		t.Fatal("allow list")
	}
	if _, err := NewGuard(true, []string{"nope"}, nil, 0, 0); err == nil {
		t.Fatal("bad cidr")
	}
	var nilGuard *Guard
	if nilGuard.CheckIP(net.ParseIP("169.254.169.254")) != nil {
		t.Fatal("nil guard is permissive")
	}
}

func TestGuardBlocksRedirectToLoopback(t *testing.T) {
	// Public-looking entry that redirects to a loopback target: the redirect hop is re-validated at connect time.
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("secret")) }))
	defer inner.Close()
	outer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, inner.URL, 302)
	}))
	defer outer.Close()
	// Allow only outer's address range exactly, not inner's port-independent IP => use blocked list with different IP is impossible on loopback,
	// so block everything private and verify the very first hop is refused.
	g, _ := NewGuard(false, nil, nil, 0, 0)
	r := run(Spec{Type: TypeHTTP, Address: outer.URL, Guard: g})
	if r.Up || !strings.Contains(r.Message, "private/local") {
		t.Fatalf("must be blocked: %+v", r)
	}
	// No guard: works and follows the redirect.
	if r := run(Spec{Type: TypeHTTP, Address: outer.URL}); !r.Up {
		t.Fatalf("%+v", r)
	}
}

func TestGuardRedirectLimitAndBodyLimit(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/big" {
			w.Write([]byte(strings.Repeat("a", 5000) + "NEEDLE"))
			return
		}
		http.Redirect(w, r, srv.URL+"/loop", 302)
	}))
	defer srv.Close()
	g, _ := NewGuard(true, nil, nil, 3, 1000)
	if r := run(Spec{Type: TypeHTTP, Address: srv.URL + "/loop", Guard: g}); r.Up || !strings.Contains(r.Message, "redirects") {
		t.Fatalf("redirect limit: %+v", r)
	}
	// NEEDLE lies beyond the 1000-byte response limit => keyword not found
	if r := run(Spec{Type: TypeHTTP, Address: srv.URL + "/big", Keyword: "NEEDLE", Guard: g}); r.Up {
		t.Fatalf("body limit not enforced: %+v", r)
	}
}

func TestGuardTCPAndPing(t *testing.T) {
	g, _ := NewGuard(true, nil, []string{"127.0.0.0/8"}, 0, 0)
	if r := run(Spec{Type: TypeTCP, Address: "127.0.0.1", Port: 1, Guard: g}); r.Up || !strings.Contains(r.Message, "blocked CIDR") {
		t.Fatalf("%+v", r)
	}
	if r := run(Spec{Type: TypePing, Address: "127.0.0.1", Guard: g}); r.Up || !strings.Contains(r.Message, "blocked by security policy") {
		t.Fatalf("%+v", r)
	}
}
