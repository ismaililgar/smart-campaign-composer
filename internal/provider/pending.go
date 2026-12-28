package provider

import (
	"context"
	"sync"
)

// pending is the keys of the requests that are read and not yet decided. A
// request that waits for its turn or for a connection is unknown to the
// database, so its key has to be known here.
type pending struct {
	mu   sync.Mutex
	keys map[string]*undecided
}

// undecided counts the requests of a key; done is closed when there is none left.
type undecided struct {
	requests int
	done     chan struct{}
}

func newPending() *pending { return &pending{keys: map[string]*undecided{}} }

// add registers a request for key. The returned function says that it is
// decided; it may be called more than once.
func (p *pending) add(key string) (decided func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	u := p.keys[key]
	if u == nil {
		u = &undecided{done: make(chan struct{})}
		p.keys[key] = u
	}
	u.requests++
	return sync.OnceFunc(func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if u.requests--; u.requests == 0 {
			delete(p.keys, key)
			close(u.done)
		}
	})
}

// wait returns once no request for key is undecided, or with the error of ctx.
func (p *pending) wait(ctx context.Context, key string) error {
	for {
		p.mu.Lock()
		u := p.keys[key]
		p.mu.Unlock()
		if u == nil {
			return nil
		}
		select {
		case <-u.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
