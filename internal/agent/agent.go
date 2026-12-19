// Package agent wires config, Kuma session, scheduler and Push reporting together.
package agent

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/bmericc/uptime-kuma-remote-probe/internal/cache"
	"github.com/bmericc/uptime-kuma-remote-probe/internal/config"
	"github.com/bmericc/uptime-kuma-remote-probe/internal/kuma"
	"github.com/bmericc/uptime-kuma-remote-probe/internal/probe"
	"github.com/bmericc/uptime-kuma-remote-probe/internal/report"
	"github.com/bmericc/uptime-kuma-remote-probe/internal/scheduler"
)

// Agent is the probe runtime.
type Agent struct {
	Cfg *config.Config
	Log *slog.Logger

	guard *probe.Guard
}

// Run blocks until ctx is cancelled. The Kuma session is re-established with
// exponential backoff + jitter; while Kuma is unreachable the last valid
// monitor configuration keeps being checked (results are pushed live and never
// replayed later).
func (a *Agent) Run(ctx context.Context) error {
	cfg := a.Cfg
	cl := &kuma.Client{URL: cfg.Kuma.URL, Username: cfg.Kuma.Username, Password: cfg.Password(),
		InsecureSkipVerify: cfg.Kuma.InsecureSkipVerify, RefreshInterval: cfg.Probe.SyncInterval, Log: a.Log}
	pusher := &kuma.Pusher{Base: cfg.Kuma.URL, Client: &http.Client{
		Timeout:   20 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: cfg.Kuma.InsecureSkipVerify, MinVersion: tls.VersionTLS12}}, // #nosec G402 -- explicit opt-in
	}}
	sch := scheduler.New(ctx, cfg.Probe.MaxConcurrentChecks)
	defer sch.Stop()

	guard, err := probe.NewGuard(cfg.PrivateAllowed(), cfg.Security.AllowedCIDRs, cfg.Security.BlockedCIDRs, cfg.Security.MaxRedirects, cfg.Security.MaxResponseBytes)
	if err != nil {
		return err
	}
	a.guard = guard

	if cfg.CacheEnabled() {
		var cached []*kuma.Monitor
		if at, err := cache.Load(cfg.Cache.Path, cfg.Probe.Name, cfg.Cache.MaxAge, time.Now(), &cached); err == nil {
			cl.Preload(cached, at)
			a.Log.Info("loaded cached monitor configuration", "monitors", len(cached), "saved_at", at.Format(time.RFC3339))
		} else if !os.IsNotExist(err) {
			a.Log.Warn("ignoring cache", "err", err)
		}
	}
	var lastSaved string

	changed := make(chan struct{}, 1)
	notify := func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	}
	reconcile := func() {
		if off := cl.OfflineFor(time.Now()); off > cfg.Cache.MaxAge {
			// Config too old to trust: stop checking so Kuma's push timeout marks monitors down.
			if n := sch.Count(); n > 0 {
				a.Log.Warn("Kuma unreachable longer than cache.max_age; stopping all checks", "offline", off.Round(time.Second))
			}
			sch.Apply(nil)
			return
		}
		snap := cl.Snapshot()
		jobs := a.buildJobs(snap, pusher)
		if cfg.CacheEnabled() && cl.Synced() {
			if b, err := json.Marshal(snap); err == nil && string(b) != lastSaved {
				if err := cache.Save(cfg.Cache.Path, cfg.Probe.Name, snap, time.Now()); err != nil {
					a.Log.Warn("cannot write cache", "err", err)
				} else {
					lastSaved = string(b)
				}
			}
		}
		st, sp := sch.Apply(jobs)
		if st+sp > 0 {
			a.Log.Info("monitors reconciled", "running", sch.Count(), "started", st, "stopped", sp)
		}
	}

	go func() {
		t := time.NewTicker(cfg.Probe.SyncInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-changed:
				time.Sleep(200 * time.Millisecond) // debounce bursts
				reconcile()
			case <-t.C:
				reconcile()
			}
		}
	}()

	bo := kuma.Backoff{Base: time.Second, Max: 5 * time.Minute}
	for ctx.Err() == nil {
		start := time.Now()
		loggedIn := false
		err := cl.Session(ctx, notify, func() { loggedIn = true; bo.Reset(); a.Log.Info("connected to Kuma") })
		if ctx.Err() != nil {
			break
		}
		delay := bo.Next()
		switch {
		case errors.Is(err, kuma.ErrTwoFactor), errors.Is(err, kuma.ErrLoginFailed):
			a.Log.Error("Kuma login refused; fix credentials (2FA accounts are unsupported)", "err", err)
			if delay < 30*time.Second {
				delay = 30 * time.Second // do not hammer Kuma's login rate limit
			}
		default:
			a.Log.Warn("Kuma session ended; continuing with last known monitors", "err", err, "loggedIn", loggedIn, "up_for", time.Since(start).Round(time.Second), "retry_in", delay.Round(time.Millisecond))
		}
		select {
		case <-ctx.Done():
		case <-time.After(delay):
		}
	}
	return nil
}

// buildJobs converts the Kuma monitor list into scheduler jobs for this probe.
func (a *Agent) buildJobs(ms []*kuma.Monitor, p *kuma.Pusher) []scheduler.Job {
	var jobs []scheduler.Job
	for _, m := range ms {
		if !m.Runnable() {
			continue
		}
		assigned, ambiguous := kuma.Assigned(m.Tags, a.Cfg.Probe.Name)
		if !assigned {
			continue
		}
		if ambiguous {
			a.Log.Warn("monitor names several probes in its Probe tags; skipped (use one monitor per POP)", "monitor", m.Name, "id", m.ID)
			continue
		}
		if m.Maintenance {
			continue
		}
		iv := time.Duration(m.Interval) * time.Second
		if iv < 10*time.Second {
			iv = 60 * time.Second
		}
		spec, perr := kuma.ParseSpec(m.Tags, a.Cfg.Probe.Timeout)
		spec.Guard = a.guard
		token, name := m.PushToken, m.Name
		sig := fmt.Sprintf("%s|%d|%+v|%v", token, m.Interval, spec, perr) // Guard pointer is stable per run
		jobs = append(jobs, scheduler.Job{Key: m.ID, Sig: sig, Interval: iv, Run: func(ctx context.Context) {
			var rep report.Push
			if perr != nil {
				rep = report.Push{Up: false, Message: "probe config error: " + perr.Error(), PingMs: -1}
			} else {
				rep = report.FromResult(probe.Run(ctx, spec))
			}
			if ctx.Err() != nil {
				return
			}
			a.Log.Debug("check done", "monitor", name, "up", rep.Up, "msg", rep.Message)
			if err := p.Push(ctx, token, rep.Up, rep.Message, rep.PingMs); err != nil {
				a.Log.Warn("push failed (result dropped)", "monitor", name, "err", err)
			}
		}})
	}
	return jobs
}
