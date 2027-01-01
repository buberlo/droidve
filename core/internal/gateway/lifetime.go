package gateway

import (
	"sync/atomic"
	"time"
)

type lifetime struct {
	read         func() (time.Duration, error)
	start, limit time.Duration
	deadline     time.Time
	expired      atomic.Bool
}

func newLifetime(duration time.Duration, read func() (time.Duration, error)) (*lifetime, error) {
	now, err := read()
	if err != nil {
		return nil, err
	}
	return &lifetime{read: read, start: now, limit: duration, deadline: time.Now().Add(duration)}, nil
}

func (l *lifetime) remaining() time.Duration {
	if l.expired.Load() {
		return 0
	}
	now, err := l.read()
	left := min(l.limit-(now-l.start), time.Until(l.deadline))
	if err != nil || now < l.start || left <= 0 {
		l.expired.Store(true)
		return 0
	}
	return left
}

func (g *Gateway) Remaining() time.Duration { return g.life.remaining() }

// The local UML bridge shares the packet transport but has no remote peer.
func (g *Gateway) denied() bool {
	if g.life == nil || g.Remaining() > 0 {
		return false
	}
	g.cancel()
	return true
}
