package kuma

import (
	"math/rand/v2"
	"time"
)

// Backoff is exponential backoff with jitter ("equal jitter": delay in [d/2, d]).
type Backoff struct {
	Base, Max time.Duration
	attempt   int
}

// Next returns the next delay and increments the attempt counter.
func (b *Backoff) Next() time.Duration {
	base, max := b.Base, b.Max
	if base <= 0 {
		base = time.Second
	}
	if max < base {
		max = 5 * time.Minute
	}
	d := base
	for i := 0; i < b.attempt && d < max; i++ {
		d *= 2
	}
	if d > max {
		d = max
	}
	b.attempt++
	half := d / 2
	return half + time.Duration(rand.Int64N(int64(half)+1))
}

// Reset restarts the sequence (call after a successful session).
func (b *Backoff) Reset() { b.attempt = 0 }
