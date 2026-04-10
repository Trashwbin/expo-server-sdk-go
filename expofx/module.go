// Package expofx provides Uber Fx integration for expox.
package expofx

import (
	expox "github.com/Trashwbin/expo-server-sdk-go"
	"github.com/Trashwbin/expo-server-sdk-go/limiter"

	"go.uber.org/fx"
)

// Config holds the configuration for creating an expox.Client.
type Config struct {
	// AccessToken is the Expo access token for push security.
	AccessToken string

	// Host overrides the default Expo API host. Empty uses the default.
	Host string

	// BatchSize overrides the default message batch size. Zero uses the default.
	BatchSize int

	// MaxConcurrent overrides the default concurrent connection limit. Zero uses the default.
	MaxConcurrent int

	// RateLimit is the sustained messages per second. Zero disables rate limiting (Noop).
	RateLimit int

	// Burst is the max burst size for the local limiter. Only used when RateLimit > 0.
	Burst int
}

// Params are the Fx-injected dependencies for building an expox.Client.
type Params struct {
	fx.In

	Config  Config
	Limiter expox.Limiter `optional:"true"` // Takes precedence over Config rate limit settings.
}

// Module provides an *expox.Client to the Fx container.
// Requires a Config to be provided. Optionally accepts a Limiter;
// if none is provided, one is derived from Config (Local if RateLimit > 0, Noop otherwise).
var Module = fx.Module(
	"expox",
	fx.Provide(New),
)

// New constructs an *expox.Client from Fx-injected Params.
func New(p Params) *expox.Client {
	var opts []expox.Option

	if p.Config.AccessToken != "" {
		opts = append(opts, expox.WithAccessToken(p.Config.AccessToken))
	}
	if p.Config.Host != "" {
		opts = append(opts, expox.WithHost(p.Config.Host))
	}
	if p.Config.BatchSize > 0 {
		opts = append(opts, expox.WithBatchSize(p.Config.BatchSize))
	}
	if p.Config.MaxConcurrent > 0 {
		opts = append(opts, expox.WithMaxConcurrent(p.Config.MaxConcurrent))
	}

	// Limiter priority: injected Limiter > Config rate limit > Noop (default).
	if p.Limiter != nil {
		opts = append(opts, expox.WithLimiter(p.Limiter))
	} else if p.Config.RateLimit > 0 {
		burst := p.Config.Burst
		if burst <= 0 {
			burst = expox.DefaultBurst
		}
		opts = append(opts, expox.WithLimiter(limiter.NewLocal(p.Config.RateLimit, burst)))
	}

	return expox.NewClient(opts...)
}
