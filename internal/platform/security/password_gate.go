package security

import (
	"context"
	"errors"
	"time"
)

var ErrPasswordBusy = errors.New("password hashing capacity exhausted")

type passwordGate struct {
	running, waiting chan struct{}
	timeout          time.Duration
}

func newPasswordGate(active, queued int, timeout time.Duration) *passwordGate {
	return &passwordGate{make(chan struct{}, active), make(chan struct{}, queued), timeout}
}
func (g *passwordGate) acquire(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	release := func() { <-g.running }
	select {
	case g.running <- struct{}{}:
		if err := ctx.Err(); err != nil {
			release()
			return nil, err
		}
		return release, nil
	default:
	}
	select {
	case g.waiting <- struct{}{}:
		defer func() { <-g.waiting }()
	default:
		return nil, ErrPasswordBusy
	}
	timer := time.NewTimer(g.timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, ErrPasswordBusy
	case g.running <- struct{}{}:
		if err := ctx.Err(); err != nil {
			release()
			return nil, err
		}
		return release, nil
	}
}
