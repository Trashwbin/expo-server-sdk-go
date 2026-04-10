package limiter_test

import (
	"context"
	"testing"
	"time"

	"github.com/Trashwbin/expo-server-sdk-go/limiter"
)

func TestNoopWait(t *testing.T) {
	l := limiter.Noop{}
	if err := l.Wait(context.Background(), 10000); err != nil {
		t.Fatal(err)
	}
}

func TestNoopZero(t *testing.T) {
	l := limiter.Noop{}
	if err := l.Wait(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
}

func TestLocalBasic(t *testing.T) {
	l := limiter.NewLocal(1000, 100)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	if err := l.Wait(ctx, 50); err != nil {
		t.Fatal(err)
	}
}

func TestLocalZero(t *testing.T) {
	l := limiter.NewLocal(100, 10)
	if err := l.Wait(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	if err := l.Wait(context.Background(), -5); err != nil {
		t.Fatal(err)
	}
}

func TestLocalExceedsBurst(t *testing.T) {
	// burst=10 but requesting 25 should still work (split into chunks)
	l := limiter.NewLocal(10000, 10)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	if err := l.Wait(ctx, 25); err != nil {
		t.Fatalf("Wait(25) with burst=10: %v", err)
	}
}

func TestLocalContextCancelled(t *testing.T) {
	// Very slow rate, should timeout
	l := limiter.NewLocal(1, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	// Drain the initial token
	l.Wait(ctx, 1)

	// Next call should block and eventually fail
	err := l.Wait(ctx, 1)
	if err == nil {
		t.Error("expected context deadline error")
	}
}

func TestLocalSetRate(t *testing.T) {
	l := limiter.NewLocal(1, 1)
	l.SetRate(10000)
	l.SetBurst(100)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	if err := l.Wait(ctx, 50); err != nil {
		t.Fatal(err)
	}
}

func TestLimiterInterface(t *testing.T) {
	// Verify both types satisfy the interface
	var _ limiter.Limiter = limiter.Noop{}
	var _ limiter.Limiter = &limiter.Local{}
}
