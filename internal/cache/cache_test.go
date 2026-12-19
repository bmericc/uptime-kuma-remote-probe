package cache

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

type m struct {
	ID    int    `json:"id"`
	Token string `json:"t"`
}

func TestRoundTripPerms(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	now := time.Now()
	if err := Save(p, "pop1", []m{{1, "tok"}}, now); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(p)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("perm %v", st.Mode().Perm())
	}
	var out []m
	at, err := Load(p, "pop1", time.Hour, now.Add(time.Minute), &out)
	if err != nil || len(out) != 1 || out[0].Token != "tok" || at.IsZero() {
		t.Fatalf("%v %v", out, err)
	}
	// no leftover temp files
	ents, _ := os.ReadDir(filepath.Dir(p))
	if len(ents) != 1 {
		t.Fatalf("leftover files: %v", ents)
	}
}

func TestRejects(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "s.json")
	now := time.Now()
	_ = Save(p, "pop1", []m{{1, "x"}}, now)
	var out []m
	if _, err := Load(p, "other", time.Hour, now, &out); err == nil {
		t.Error("foreign probe accepted")
	}
	if _, err := Load(p, "pop1", time.Hour, now.Add(2*time.Hour), &out); err == nil {
		t.Error("stale cache accepted")
	}
	os.WriteFile(p, []byte("{not json"), 0o600)
	if _, err := Load(p, "pop1", time.Hour, now, &out); err == nil {
		t.Error("corrupt cache accepted")
	}
	if _, err := Load(filepath.Join(d, "missing"), "pop1", time.Hour, now, &out); err == nil {
		t.Error("missing accepted")
	}
}
