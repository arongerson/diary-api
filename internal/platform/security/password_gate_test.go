package security

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPasswordGateTimeout(t *testing.T) {
	g := newPasswordGate(1, 1, 10*time.Millisecond)
	release, err := g.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err = g.acquire(context.Background()); !errors.Is(err, ErrPasswordBusy) {
		t.Fatalf("expected busy: %v", err)
	}
}
func TestPasswordGateCancellation(t *testing.T) {
	g := newPasswordGate(1, 1, time.Second)
	release, err := g.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = g.acquire(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation: %v", err)
	}
}
func TestPasswordGateFull(t *testing.T) {
	g := newPasswordGate(1, 0, time.Second)
	release, err := g.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = g.acquire(context.Background()); !errors.Is(err, ErrPasswordBusy) {
		t.Fatalf("expected busy: %v", err)
	}
	release()
	release, err = g.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release()
}
