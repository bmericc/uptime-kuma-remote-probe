// Command uptime-kuma-remote-probe is a lightweight remote probe for Uptime Kuma.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/bmericc/uptime-kuma-remote-probe/internal/agent"
	"github.com/bmericc/uptime-kuma-remote-probe/internal/config"
)

// Set at build time with -ldflags "-X main.version=v0.1.0 ...".
var (
	version = "dev"
	commit  = "none"
)

func main() { os.Exit(run()) }

func run() int {
	cfgPath := flag.String("config", "/etc/uptime-kuma-remote-probe/config.yaml", "path to config file")
	showVer := flag.Bool("version", false, "print version and exit")
	check := flag.Bool("check-config", false, "validate configuration and exit")
	flag.Parse()

	if *showVer {
		fmt.Printf("uptime-kuma-remote-probe %s\n", version)
		return 0
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		return 2
	}
	if err := cfg.Validate(true); err != nil {
		fmt.Fprintf(os.Stderr, "config invalid:\n%v\n", err)
		return 2
	}
	if *check {
		fmt.Println("config OK")
		return 0
	}

	var lvl slog.Level
	_ = lvl.UnmarshalText([]byte(cfg.Log.Level))
	ho := &slog.HandlerOptions{Level: lvl}
	var h slog.Handler = slog.NewTextHandler(os.Stderr, ho)
	if cfg.Log.Format == "json" {
		h = slog.NewJSONHandler(os.Stderr, ho)
	}
	log := slog.New(h)
	log.Info("starting uptime-kuma-remote-probe", "version", version, "commit", commit, "probe", cfg.Probe.Name)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	a := &agent.Agent{Cfg: cfg, Log: log}
	if err := a.Run(ctx); err != nil {
		log.Error("fatal", "err", err)
		return 1
	}
	log.Info("shutdown complete")
	return 0
}
