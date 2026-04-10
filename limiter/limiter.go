// Package limiter provides rate limiting for the Expo Push API.
package limiter

import (
	"context"
	"sync"

	"golang.org/x/time/rate"
)

// Limiter controls request throughput to the Expo Push API.
type Limiter interface {
	Wait(ctx context.Context, n int) error
}

// Noop performs no rate limiting. This is the default.
type Noop struct{}

func (Noop) Wait(context.Context, int) error { return nil }

// Local is a process-local token bucket rate limiter.
// Suitable for single-instance deployments. For multi-pod deployments,
// use limiter/redis.
type Local struct {
	mu      sync.Mutex
	limiter *rate.Limiter
}

// NewLocal creates a local rate limiter.
// ratePerSec is the sustained rate; burst is the maximum burst size.
func NewLocal(ratePerSec, burst int) *Local {
	return &Local{
		limiter: rate.NewLimiter(rate.Limit(ratePerSec), burst),
	}
}

func (l *Local) Wait(ctx context.Context, n int) error {
	if n <= 0 {
		return nil
	}
	burst := l.limiter.Burst()
	remaining := n
	for remaining > 0 {
		take := min(remaining, burst)
		if err := l.limiter.WaitN(ctx, take); err != nil {
			return err
		}
		remaining -= take
	}
	return nil
}

// SetRate updates the sustained rate (messages per second).
func (l *Local) SetRate(ratePerSec int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.limiter.SetLimit(rate.Limit(ratePerSec))
}

// SetBurst updates the burst size.
func (l *Local) SetBurst(burst int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.limiter.SetBurst(burst)
}
