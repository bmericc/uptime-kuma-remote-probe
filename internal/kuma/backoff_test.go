package kuma

import (
	"testing"
	"time"
)

func TestBackoff(t *testing.T) {
	b := Backoff{Base: time.Second, Max: 30 * time.Second}
	prevMax := time.Duration(0)
	for i := 0; i < 12; i++ {
		d := b.Next()
		nominal := time.Second << i
		if nominal > 30*time.Second {
			nominal = 30 * time.Second
		}
		if d < nominal/2 || d > nominal {
			t.Fatalf("attempt %d: %v outside [%v,%v]", i, d, nominal/2, nominal)
		}
		if nominal > prevMax {
			prevMax = nominal
		}
	}
	if prevMax != 30*time.Second {
		t.Fatal("must cap at Max")
	}
	b.Reset()
	if d := b.Next(); d > time.Second {
		t.Fatalf("after reset: %v", d)
	}
}

func TestBackoffJitterVaries(t *testing.T) {
	seen := map[time.Duration]bool{}
	for i := 0; i < 50; i++ {
		b := Backoff{Base: 10 * time.Second, Max: time.Minute}
		seen[b.Next()] = true
	}
	if len(seen) < 5 {
		t.Fatal("no jitter")
	}
}
