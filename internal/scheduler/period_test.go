package scheduler

import (
	"testing"
	"time"
)

func TestPeriod(t *testing.T) {
	cases := map[time.Duration]time.Duration{
		60 * time.Second:  54 * time.Second,
		600 * time.Second: 590 * time.Second,
		10 * time.Second:  9 * time.Second,
		time.Second:       time.Second,
	}
	for in, want := range cases {
		if got := Period(in); got != want {
			t.Errorf("Period(%v)=%v want %v", in, got, want)
		}
	}
	if Period(60*time.Second) >= 60*time.Second {
		t.Fatal("period must be shorter than the Kuma interval")
	}
}
