package relay

import (
	"context"
	"sync/atomic"
	"time"
)

// Session reconnects only to the operator's configured relay, and only until
// the controller revokes the grant. An HTTP request context is used for the
// initial dial, never as the lifetime of an authorized peer.
type Session struct {
	current atomic.Pointer[Link]
	cancel  context.CancelFunc
	done    chan struct{}
}

func Start(request context.Context, endpoint, token, ca string, port uint16) (*Session, error) {
	link, err := Connect(request, endpoint, token, ca, port)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Session{cancel: cancel, done: make(chan struct{})}
	s.current.Store(link)
	go func() {
		defer close(s.done)
		defer func() { s.current.Swap(nil).Close() }()
		delay := time.Second
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
			if s.Active() {
				delay = time.Second
				continue
			}
			next, err := Connect(ctx, endpoint, token, ca, port)
			if err != nil {
				delay = min(delay*2, 30*time.Second)
				continue
			}
			s.current.Swap(next).Close()
			delay = time.Second
		}
	}()
	return s, nil
}
func (s *Session) Active() bool { return s != nil && s.current.Load().Active() }
func (s *Session) Close() {
	if s == nil {
		return
	}
	s.cancel()
	<-s.done
}
