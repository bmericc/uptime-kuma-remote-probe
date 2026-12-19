// Package cache persists the last valid monitor configuration so checks can
// resume after a restart while Kuma is unreachable. The file contains Push
// tokens (secrets): it is written atomically with mode 0600.
package cache

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const schema = 1

// File is the on-disk format.
type File struct {
	Schema   int             `json:"schema"`
	Probe    string          `json:"probe"`
	SavedAt  time.Time       `json:"saved_at"`
	Monitors json.RawMessage `json:"monitors"`
}

// Save writes atomically (temp file + fsync + rename) with 0600 permissions.
func Save(path, probe string, monitors any, now time.Time) error {
	raw, err := json.Marshal(monitors)
	if err != nil {
		return err
	}
	data, err := json.Marshal(File{Schema: schema, Probe: probe, SavedAt: now.UTC(), Monitors: raw})
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name) // no-op after successful rename
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Load reads the cache. It returns an error for missing, corrupt, foreign
// (different probe name), wrong-schema, or too-old (maxAge) files.
func Load(path, probe string, maxAge time.Duration, now time.Time, out any) (time.Time, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return time.Time{}, err
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return time.Time{}, fmt.Errorf("corrupt cache: %w", err)
	}
	if f.Schema != schema {
		return time.Time{}, fmt.Errorf("cache schema %d unsupported", f.Schema)
	}
	if f.Probe != probe {
		return time.Time{}, fmt.Errorf("cache belongs to probe %q", f.Probe)
	}
	if maxAge > 0 && now.Sub(f.SavedAt) > maxAge {
		return time.Time{}, fmt.Errorf("cache is %s old (max_age %s)", now.Sub(f.SavedAt).Round(time.Second), maxAge)
	}
	if err := json.Unmarshal(f.Monitors, out); err != nil {
		return time.Time{}, fmt.Errorf("corrupt cache monitors: %w", err)
	}
	return f.SavedAt, nil
}
