package removal

import (
	"context"
	"sync"
)

// Runs tracks the removal runs in flight, so that quitting can stop each one
// after the item it is on and wait until it has ended. The zero value is
// ready to use, and safe for concurrent use.
type Runs struct {
	mu      sync.Mutex
	cancels map[uint64]context.CancelFunc
	last    uint64
	// idle is nil until Stop, then closed once no run is in flight.
	idle chan struct{}
}

// Begin registers a run. It must stop before its next item once the returned
// context is done: when parent is, or at Stop. A run begun after Stop gets a
// context already done. The caller calls done when the run has ended, its
// history written.
func (r *Runs) Begin(parent context.Context) (ctx context.Context, done func()) {
	ctx, cancel := context.WithCancel(parent)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.idle != nil {
		cancel()
		return ctx, func() {}
	}
	if r.cancels == nil {
		r.cancels = make(map[uint64]context.CancelFunc)
	}
	r.last++
	id := r.last
	r.cancels[id] = cancel
	return ctx, func() {
		cancel()
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.cancels, id)
		if r.idle != nil && len(r.cancels) == 0 {
			close(r.idle)
		}
	}
}

// Stop ends every run after the item it is on, for good: no run removes
// anything afterwards. The returned channel is closed once none is in flight.
func (r *Runs) Stop() (idle <-chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.idle == nil {
		r.idle = make(chan struct{})
		if len(r.cancels) == 0 {
			close(r.idle)
		}
		for _, cancel := range r.cancels {
			cancel()
		}
	}
	return r.idle
}
