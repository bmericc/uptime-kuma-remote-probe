// Package config loads and validates the local probe configuration.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Config is the local agent configuration. The list of targets is NOT here:
// it comes from the central Uptime Kuma server.
type Config struct {
	Kuma  Kuma  `yaml:"kuma"`
	Probe Probe `yaml:"probe"`
	Log   Log   `yaml:"log"`

	Cache    Cache    `yaml:"cache"`
	Security Security `yaml:"security"`
}

// Cache persists the last valid monitor list (contains push tokens; file mode 0600).
type Cache struct {
	Enabled *bool         `yaml:"enabled"` // default true
	Path    string        `yaml:"path"`
	MaxAge  time.Duration `yaml:"max_age"` // checks stop when the config is older than this and Kuma is unreachable
}

// Security restricts which targets checks may contact (SSRF protection).
type Security struct {
	// AllowPrivateNetworks defaults to true: a POP normally monitors its own LAN.
	// Cloud metadata and link-local ranges stay blocked via blocked_cidrs defaults.
	AllowPrivateNetworks *bool    `yaml:"allow_private_networks"`
	AllowedCIDRs         []string `yaml:"allowed_cidrs"`
	BlockedCIDRs         []string `yaml:"blocked_cidrs"`
	MaxRedirects         int      `yaml:"max_redirects"`
	MaxResponseBytes     int64    `yaml:"max_response_bytes"`
}

// CacheEnabled reports whether the cache is on.
func (c *Config) CacheEnabled() bool { return c.Cache.Enabled == nil || *c.Cache.Enabled }

// PrivateAllowed reports security.allow_private_networks (default true).
func (c *Config) PrivateAllowed() bool {
	return c.Security.AllowPrivateNetworks == nil || *c.Security.AllowPrivateNetworks
}

// Kuma describes how to reach the Uptime Kuma server.
type Kuma struct {
	URL         string `yaml:"url"`
	Username    string `yaml:"username"`
	PasswordEnv string `yaml:"password_env"`
	// InsecureSkipVerify disables TLS verification towards Kuma. Default false.
	InsecureSkipVerify bool `yaml:"insecure_skip_verify"`
}

// Probe holds probe identity and runtime limits.
type Probe struct {
	Name                string        `yaml:"name"`
	SyncInterval        time.Duration `yaml:"sync_interval"`
	MaxConcurrentChecks int           `yaml:"max_concurrent_checks"`
	Timeout             time.Duration `yaml:"timeout"`
}

// Log configures logging.
type Log struct {
	Level  string `yaml:"level"`  // debug|info|warn|error
	Format string `yaml:"format"` // text|json
}

// Password returns the Kuma password read from the configured environment variable.
func (c *Config) Password() string { return os.Getenv(c.Kuma.PasswordEnv) }

// Defaults applies default values.
func (c *Config) Defaults() {
	if c.Kuma.PasswordEnv == "" {
		c.Kuma.PasswordEnv = "KUMA_PASSWORD"
	}
	if c.Probe.SyncInterval == 0 {
		c.Probe.SyncInterval = 60 * time.Second
	}
	if c.Probe.MaxConcurrentChecks == 0 {
		c.Probe.MaxConcurrentChecks = 20
	}
	if c.Probe.Timeout == 0 {
		c.Probe.Timeout = 10 * time.Second
	}
	if c.Cache.Path == "" {
		c.Cache.Path = "/var/lib/uptime-kuma-remote-probe/state.json"
	}
	if c.Cache.MaxAge == 0 {
		c.Cache.MaxAge = 24 * time.Hour
	}
	if c.Security.MaxRedirects == 0 {
		c.Security.MaxRedirects = 5
	}
	if c.Security.MaxResponseBytes == 0 {
		c.Security.MaxResponseBytes = 1 << 20
	}
	if c.Log.Level == "" {
		c.Log.Level = "info"
	}
	if c.Log.Format == "" {
		c.Log.Format = "text"
	}
}

// Validate checks the configuration for errors. It does not require the
// password to be present when requirePassword is false.
func (c *Config) Validate(requirePassword bool) error {
	var errs []error
	u, err := url.Parse(c.Kuma.URL)
	switch {
	case c.Kuma.URL == "":
		errs = append(errs, errors.New("kuma.url is required"))
	case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "":
		errs = append(errs, fmt.Errorf("kuma.url %q must be an http(s) URL", c.Kuma.URL))
	}
	if c.Kuma.Username == "" {
		errs = append(errs, errors.New("kuma.username is required"))
	}
	if requirePassword && c.Password() == "" {
		errs = append(errs, fmt.Errorf("environment variable %s (kuma.password_env) is empty", c.Kuma.PasswordEnv))
	}
	if strings.TrimSpace(c.Probe.Name) == "" {
		errs = append(errs, errors.New("probe.name is required"))
	}
	if c.Probe.SyncInterval < 5*time.Second {
		errs = append(errs, errors.New("probe.sync_interval must be >= 5s"))
	}
	if c.Probe.MaxConcurrentChecks < 1 || c.Probe.MaxConcurrentChecks > 1000 {
		errs = append(errs, errors.New("probe.max_concurrent_checks must be 1..1000"))
	}
	if c.Probe.Timeout < time.Second {
		errs = append(errs, errors.New("probe.timeout must be >= 1s"))
	}
	if c.Cache.MaxAge < time.Minute {
		errs = append(errs, errors.New("cache.max_age must be >= 1m"))
	}
	for _, list := range [][]string{c.Security.AllowedCIDRs, c.Security.BlockedCIDRs} {
		for _, cidr := range list {
			if _, err := netip.ParsePrefix(cidr); err != nil {
				errs = append(errs, fmt.Errorf("security CIDR %q: %v", cidr, err))
			}
		}
	}
	switch c.Log.Level {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Errorf("log.level %q invalid", c.Log.Level))
	}
	switch c.Log.Format {
	case "text", "json":
	default:
		errs = append(errs, fmt.Errorf("log.format %q invalid", c.Log.Format))
	}
	return errors.Join(errs...)
}

// Parse decodes YAML (strict: unknown keys are errors) and applies defaults.
func Parse(data []byte) (*Config, error) {
	var c Config
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	c.Defaults()
	return &c, nil
}

// Load reads and parses a config file.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}
