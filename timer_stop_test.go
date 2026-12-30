package freecache

import (
	"sync"
	"testing"
)

func TestCachedTimerStopIsIdempotent(t *testing.T) {
	timer := NewCachedTimer()
	if timer.Now() == 0 {
		t.Fatal("Now returned 0")
	}
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			timer.Stop()
		}()
	}
	wg.Wait()
	timer.Stop()
	if timer.Now() == 0 {
		t.Fatal("Now returned 0 after Stop")
	}
}
