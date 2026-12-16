package timer

import (
	"context"
	"sync"
	"time"
)

// A timer that supports resetting without impacting consumers of the timer.
// mu guards the context: Reset can swap it while a running countdown
// goroutine and Done() callers read it.
type Timer struct {
	seconds int64
	mu      sync.Mutex
	context context.Context
	cancel  context.CancelFunc
	reset   chan struct{}
}

func NewTimer(duration time.Duration) *Timer {
	t := &Timer{}
	t.seconds = int64(duration.Seconds())
	t.context, t.cancel = context.WithCancel(context.Background())
	t.reset = make(chan struct{}, 1)
	return t
}

func (t *Timer) Done() <-chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.context.Done()
}

func (t *Timer) Start() {
	// capture the context here: if Reset swaps it later, this goroutine
	// keeps counting on the one it started with and exits when that one
	// is done
	t.mu.Lock()
	ctx := t.context
	t.mu.Unlock()
	remaining := t.seconds
	go func() {
		for {
			select {
			case <-t.reset:
				remaining = t.seconds
			case <-ctx.Done():
				return
			default:
				time.Sleep(1 * time.Second)
				remaining--
				if remaining <= 0 {
					t.Stop()
					return
				}
			}
		}
	}()
}

func (t *Timer) Reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.context.Err() == nil {
		// reset the still running timer
		select {
		case t.reset <- struct{}{}:
		default:
		}
	} else {
		// reset the context if the context completed
		t.context, t.cancel = context.WithCancel(context.Background())
	}
}

func (t *Timer) Stop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.cancel()
}
