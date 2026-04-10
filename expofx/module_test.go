package expofx_test

import (
	"testing"

	expox "github.com/Trashwbin/expo-server-sdk-go"
	"github.com/Trashwbin/expo-server-sdk-go/expofx"
	"github.com/Trashwbin/expo-server-sdk-go/limiter"
)

func TestNewWithDefaults(t *testing.T) {
	client := expofx.New(expofx.Params{
		Config: expofx.Config{},
	})
	if client == nil {
		t.Fatal("expected non-nil client")
	}
}

func TestNewWithAccessToken(t *testing.T) {
	client := expofx.New(expofx.Params{
		Config: expofx.Config{
			AccessToken: "test-token",
		},
	})
	if client == nil {
		t.Fatal("expected non-nil client")
	}
}

func TestNewWithRateLimit(t *testing.T) {
	client := expofx.New(expofx.Params{
		Config: expofx.Config{
			RateLimit: 600,
			Burst:     100,
		},
	})
	if client == nil {
		t.Fatal("expected non-nil client")
	}
}

func TestNewWithInjectedLimiter(t *testing.T) {
	l := limiter.NewLocal(300, 50)
	client := expofx.New(expofx.Params{
		Config:  expofx.Config{RateLimit: 600}, // Should be overridden by injected limiter
		Limiter: l,
	})
	if client == nil {
		t.Fatal("expected non-nil client")
	}
}

func TestNewWithAllOptions(t *testing.T) {
	client := expofx.New(expofx.Params{
		Config: expofx.Config{
			AccessToken:   "tok",
			Host:          "https://custom.host",
			BatchSize:     50,
			MaxConcurrent: 3,
			RateLimit:     100,
			Burst:         20,
		},
	})
	if client == nil {
		t.Fatal("expected non-nil client")
	}
}

func TestNewDefaultBurst(t *testing.T) {
	// RateLimit set but Burst=0 should use DefaultBurst
	client := expofx.New(expofx.Params{
		Config: expofx.Config{
			RateLimit: 600,
		},
	})
	_ = client
	_ = expox.DefaultBurst // just verify constant is accessible
}
