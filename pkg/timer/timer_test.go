package timer

import (
	"testing"
	"time"
)

func TestTimerFires(t *testing.T) {
	tt := NewTimer(1 * time.Second)
	tt.Start()
	select {
	case <-tt.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("timer did not fire")
	}
}

func TestTimerResetWhileRunning(t *testing.T) {
	tt := NewTimer(2 * time.Second)
	tt.Start()
	time.Sleep(500 * time.Millisecond)
	tt.Reset()
	// the reset must keep the timer alive for another full duration, past
	// the moment the original countdown would have hit zero
	select {
	case <-tt.Done():
		t.Fatal("timer fired despite a reset")
	case <-time.After(1500 * time.Millisecond):
	}
	select {
	case <-tt.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("timer never fired after reset")
	}
}

func TestTimerRestartAfterFire(t *testing.T) {
	tt := NewTimer(1 * time.Second)
	tt.Start()
	<-tt.Done()
	// Reset after a fire swaps in a fresh context; Start must count on it
	tt.Reset()
	tt.Start()
	select {
	case <-tt.Done():
	case <-time.After(4 * time.Second):
		t.Fatal("timer did not fire after restart")
	}
}
