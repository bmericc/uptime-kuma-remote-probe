//go:build integration

package kuma_test

// Integration tests against REAL Uptime Kuma instances.
//
//	KUMA_TEST_URL=http://localhost:3012 go test -tags integration -run Integration -v ./internal/kuma/
//
// KUMA_TEST_DOCKER=<container> additionally enables the restart/reconnect test.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bmericc/uptime-kuma-remote-probe/internal/agent"
	"github.com/bmericc/uptime-kuma-remote-probe/internal/config"
	"github.com/bmericc/uptime-kuma-remote-probe/internal/kuma"
	"github.com/coder/websocket"
)

var runID = fmt.Sprintf("%08x", time.Now().UnixNano()&0xffffffff)

const (
	adminUser = "itest-admin"
	adminPass = "Itest-Passw0rd-1"
)

type hb struct {
	MonitorID int     `json:"monitorID"`
	Status    int     `json:"status"`
	Ping      float64 `json:"ping"`
	Msg       string  `json:"msg"`
}

type admin struct {
	t    *testing.T
	conn *kuma.SIOConn
	mu   sync.Mutex
	beat []hb
}

func (a *admin) beats(id int) []hb {
	a.mu.Lock()
	defer a.mu.Unlock()
	var o []hb
	for _, b := range a.beat {
		if b.MonitorID == id {
			o = append(o, b)
		}
	}
	return o
}

func (a *admin) emit(ev string, args ...any) map[string]any {
	a.t.Helper()
	ctx, c := context.WithTimeout(context.Background(), 20*time.Second)
	defer c()
	ack, err := a.conn.Emit(ctx, ev, true, args...)
	if err != nil {
		a.t.Fatalf("%s: %v", ev, err)
	}
	var m map[string]any
	if len(ack) > 0 {
		_ = json.Unmarshal(ack[0], &m)
	}
	return m
}

func (a *admin) tryEmit(ev string, to time.Duration, args ...any) bool {
	ctx, c := context.WithTimeout(context.Background(), to)
	defer c()
	_, err := a.conn.Emit(ctx, ev, true, args...)
	return err == nil
}

func dialAdmin(t *testing.T, base string) *admin {
	a := &admin{t: t}
	connect := func() *kuma.SIOConn {
		ctx, c := context.WithTimeout(context.Background(), 20*time.Second)
		defer c()
		conn, err := kuma.DialSIO(ctx, base, &websocket.DialOptions{}, func(n string, args []json.RawMessage) {
			if n == "heartbeat" && len(args) > 0 {
				var b hb
				if json.Unmarshal(args[0], &b) == nil {
					a.mu.Lock()
					a.beat = append(a.beat, b)
					a.mu.Unlock()
				}
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(conn.Close)
		return conn
	}
	// Kuma 2 can ignore socket events for a while after boot: retry on fresh connections until it answers.
	var needSetup bool
	answered := false
	for i := 0; i < 24 && !answered; i++ {
		if a.conn != nil {
			a.conn.Close()
		}
		a.conn = connect()
		ctx2, c2 := context.WithTimeout(context.Background(), 5*time.Second)
		ack, err := a.conn.Emit(ctx2, "needSetup", true)
		c2()
		if err == nil && len(ack) > 0 {
			answered, needSetup = true, string(ack[0]) == "true"
		}
	}
	if !answered {
		t.Fatal("Kuma never answered needSetup")
	}
	if needSetup {
		if r := a.emit("setup", adminUser, adminPass); r["ok"] != true {
			t.Fatalf("setup: %v", r)
		}
	}
	// A freshly set-up Kuma needs a moment before logins succeed; Kuma rate-limits logins, so go slowly.
	var r map[string]any
	time.Sleep(5 * time.Second)
	for i := 0; i < 20; i++ {
		if r = a.emit("login", map[string]string{"username": adminUser, "password": adminPass, "token": ""}); r["ok"] == true {
			return a
		}
		t.Logf("login attempt %d: %v", i+1, r)
		time.Sleep(6 * time.Second)
	}
	t.Fatalf("login: %v", r)
	return a
}

func (a *admin) tag(name string) int {
	r := a.emit("addTag", map[string]any{"name": name, "color": "#059669"})
	if r["ok"] != true {
		a.t.Fatalf("addTag %s: %v", name, r)
	}
	return int(r["tag"].(map[string]any)["id"].(float64))
}

func (a *admin) addPush(name, token string, interval int) int {
	mon := map[string]any{
		"type": "push", "name": name, "pushToken": token, "interval": interval, "retryInterval": interval,
		"resendInterval": 0, "maxretries": 0, "notificationIDList": map[string]any{}, "ignoreTls": false,
		"upsideDown": false, "expiryNotification": false, "maxredirects": 10, "accepted_statuscodes": []string{"200-299"},
		"dns_resolve_type": "A", "dns_resolve_server": "1.1.1.1", "conditions": []any{}, "kafkaProducerBrokers": []any{},
		"kafkaProducerSaslOptions": map[string]any{"mechanism": "None"}, "rabbitmqNodes": []any{},
	}
	r := a.emit("add", mon)
	if r["ok"] != true && strings.Contains(fmt.Sprint(r["msg"]), "no column") { // Kuma 1.x schema
		for _, k := range []string{"conditions", "kafkaProducerBrokers", "kafkaProducerSaslOptions", "rabbitmqNodes"} {
			delete(mon, k)
		}
		r = a.emit("add", mon)
	}
	if r["ok"] != true {
		a.t.Fatalf("add monitor: %v", r)
	}
	return int(r["monitorID"].(float64))
}

func (a *admin) tagMonitor(tagID, monID int, value string) {
	if r := a.emit("addMonitorTag", tagID, monID, value); r["ok"] != true {
		a.t.Fatalf("addMonitorTag: %v", r)
	}
}

var lastBeats any

func eventually(t *testing.T, d time.Duration, what string, f func() bool) {
	t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if f() {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for: %s (beats seen: %+v)", what, lastBeats)
}

func startAgent(t *testing.T, base, probeName string) context.CancelFunc {
	t.Setenv("KUMA_TEST_PW", adminPass)
	cfg, err := config.Parse([]byte(fmt.Sprintf("kuma:\n  url: %s\n  username: %s\n  password_env: KUMA_TEST_PW\nprobe:\n  name: %s\n  sync_interval: 5s\n  timeout: 5s\n", base, adminUser, probeName)))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &agent.Agent{Cfg: cfg, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	done := make(chan struct{})
	go func() { _ = a.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return cancel
}

func TestIntegration(t *testing.T) {
	base := os.Getenv("KUMA_TEST_URL")
	if base == "" {
		t.Skip("KUMA_TEST_URL not set")
	}
	// local target
	var hits sync.Map
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Store(r.URL.Path, true)
		w.Write([]byte("integration-ok"))
	}))
	defer target.Close()

	adm := dialAdmin(t, base)
	tagProbe, tagType, tagAddr, tagKw := adm.tag("Probe"), adm.tag("Type"), adm.tag("Address"), adm.tag("Keyword")
	_ = tagKw
	mk := func(name, token, pop, typ, addr string) int {
		id := adm.addPush(name, token, 20)
		adm.tagMonitor(tagProbe, id, pop)
		adm.tagMonitor(tagType, id, typ)
		adm.tagMonitor(tagAddr, id, addr)
		return id
	}

	// Two POPs, one monitor each (the recommended layout).
	idA := mk("it-popA-http", "itokenA-"+runID+"-1", "popA", "Http", target.URL+"/a")
	idB := mk("it-popB-http", "itokenB-"+runID+"-2", "popB", "Http", target.URL+"/b")
	idDown := mk("it-popA-down", "itokenD-"+runID+"-3", "popA", "Tcp", "127.0.0.1") // missing Port => down with explanatory message
	startAgent(t, base, "popA")
	startAgent(t, base, "popB")

	eventually(t, 60*time.Second, "popA http monitor UP", func() bool {
		for _, b := range adm.beats(idA) {
			if b.Status == 1 {
				return true
			}
		}
		return false
	})
	eventually(t, 60*time.Second, "popB http monitor UP", func() bool {
		for _, b := range adm.beats(idB) {
			if b.Status == 1 {
				return true
			}
		}
		return false
	})
	// Kuma ping unit: the heartbeat ping must equal our ms value (a local http check takes ~1-50 ms, never microseconds/seconds).
	for _, b := range adm.beats(idA) {
		if b.Status == 1 && (b.Ping <= 0 || b.Ping > 2000) {
			t.Fatalf("unexpected ping unit/value: %+v", b)
		}
		t.Logf("popA beat: %+v", b)
		break
	}
	eventually(t, 60*time.Second, "config-error monitor DOWN with message", func() bool {
		lastBeats = adm.beats(idDown)
		for _, b := range adm.beats(idDown) {
			if b.Status == 0 && strings.Contains(b.Msg, "tcp check needs") {
				return true
			}
		}
		return false
	})
	if _, ok := hits.Load("/a"); !ok {
		t.Fatal("/a never probed")
	}
	// Isolation: popB must never have produced a beat for popA's monitor in a way we can see; assert
	// each monitor is only probed at its own path (both paths probed exactly by owner => both hit).
	if _, ok := hits.Load("/b"); !ok {
		t.Fatal("/b never probed")
	}

	// Add a monitor at runtime -> picked up without restart.
	idNew := mk("it-popA-new", "itokenN-"+runID+"-4", "popA", "Http", target.URL+"/new")
	eventually(t, 60*time.Second, "runtime-added monitor UP", func() bool {
		for _, b := range adm.beats(idNew) {
			if b.Status == 1 {
				return true
			}
		}
		return false
	})

	// Pause -> probing stops.
	adm.emit("pauseMonitor", idNew)
	time.Sleep(3 * time.Second)
	hits.Delete("/new")
	time.Sleep(30 * time.Second)
	if _, ok := hits.Load("/new"); ok {
		t.Fatal("paused monitor still probed")
	}
	// Resume -> probing resumes.
	adm.emit("resumeMonitor", idNew)
	eventually(t, 60*time.Second, "resumed monitor probed", func() bool { _, ok := hits.Load("/new"); return ok })
	// Delete -> probing stops.
	// signature differs: 1.x (id, cb) vs 2.x (id, deleteChildren, cb)
	if !adm.tryEmit("deleteMonitor", 5*time.Second, idNew) {
		adm.emit("deleteMonitor", idNew, false)
	}
	time.Sleep(3 * time.Second)
	hits.Delete("/new")
	time.Sleep(30 * time.Second)
	if _, ok := hits.Load("/new"); ok {
		t.Fatal("deleted monitor still probed")
	}
}

// TestIntegrationReconnect restarts the Kuma container; the agent must reconnect and keep checking.
func TestIntegrationReconnect(t *testing.T) {
	base, ctr := os.Getenv("KUMA_TEST_URL"), os.Getenv("KUMA_TEST_DOCKER")
	if base == "" || ctr == "" {
		t.Skip("KUMA_TEST_URL/KUMA_TEST_DOCKER not set")
	}
	var mu sync.Mutex
	count := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		count++
		mu.Unlock()
	}))
	defer target.Close()
	adm := dialAdmin(t, base)
	tp, tt, ta := adm.tag("Probe"), adm.tag("Type"), adm.tag("Address")
	id := adm.addPush("it-reconnect", "itokenR-"+runID+"-5", 20)
	adm.tagMonitor(tp, id, "popR")
	adm.tagMonitor(tt, id, "Http")
	adm.tagMonitor(ta, id, target.URL)
	startAgent(t, base, "popR")
	eventually(t, 60*time.Second, "first probe", func() bool { mu.Lock(); defer mu.Unlock(); return count > 0 })
	mu.Lock()
	before := count
	mu.Unlock()
	if out, err := exec.Command("docker", "restart", ctr).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	// Checks continue (last valid config) even while Kuma is down/restarting, and after reconnect.
	eventually(t, 120*time.Second, "probes continue after Kuma restart", func() bool { mu.Lock(); defer mu.Unlock(); return count >= before+3 })
}

// TestIntegrationSeed creates a Ping and an Http monitor for the probe named in KUMA_SEED_PROBE and waits
// until both report UP. Used by packaging/test/systemd-test.sh, where the REAL packaged binary runs under
// systemd (hardened unit, CAP_NET_RAW only) and is observed from the Kuma side.
func TestIntegrationSeed(t *testing.T) {
	base, pop := os.Getenv("KUMA_TEST_URL"), os.Getenv("KUMA_SEED_PROBE")
	if base == "" || pop == "" {
		t.Skip("KUMA_TEST_URL/KUMA_SEED_PROBE not set")
	}
	httpTarget := os.Getenv("KUMA_SEED_HTTP")
	adm := dialAdmin(t, base)
	tp, tt, ta := adm.tag("Probe"), adm.tag("Type"), adm.tag("Address")
	tc := adm.tag("Count")
	mk := func(name, typ, addr string) int {
		id := adm.addPush(name, "seed-"+name+"-"+runID, 20)
		adm.tagMonitor(tp, id, pop)
		adm.tagMonitor(tt, id, typ)
		adm.tagMonitor(ta, id, addr)
		if typ == "Ping" {
			adm.tagMonitor(tc, id, "2")
		}
		return id
	}
	idPing := mk("seed-ping", "Ping", "127.0.0.1")
	idHTTP := mk("seed-http", "Http", httpTarget)
	up := func(id int) func() bool {
		return func() bool {
			for _, b := range adm.beats(id) {
				if b.Status == 1 {
					t.Logf("monitor %d UP: %+v", id, b)
					return true
				}
			}
			return false
		}
	}
	eventually(t, 150*time.Second, "ping monitor UP (needs CAP_NET_RAW or ping_group_range)", up(idPing))
	eventually(t, 150*time.Second, "http monitor UP", up(idHTTP))
}
