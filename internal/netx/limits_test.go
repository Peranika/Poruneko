package netx

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// requests to the hosts of a limit start a gap apart (subdomains too), and no more than Active are under way
func TestHostLimitKeepsTheGapAndTheActive(t *testing.T) {
	AddHostLimit(HostLimit{Hosts: []string{"limited.example"}, Gap: 50 * time.Millisecond, Active: 2})
	ctx := context.Background()
	var (
		mu     sync.Mutex
		starts []time.Time
		active atomic.Int32
		most   atomic.Int32
		wg     sync.WaitGroup
	)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release, err := acquire(ctx, "https://a.limited.example/x")
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			starts = append(starts, time.Now())
			mu.Unlock()
			n := active.Add(1)
			for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
			}
			time.Sleep(120 * time.Millisecond)
			active.Add(-1)
			release()
		}()
	}
	wg.Wait()
	if most.Load() > 2 {
		t.Errorf("%d under way at once", most.Load())
	}
	first, last := starts[0], starts[0]
	for _, s := range starts {
		if s.Before(first) {
			first = s
		}
		if s.After(last) {
			last = s
		}
	}
	if last.Sub(first) < 4*45*time.Millisecond {
		t.Errorf("5 starts within %s", last.Sub(first))
	}
	// another host is not held up
	release, _ := acquire(ctx, "https://other.example/x")
	release()
}
