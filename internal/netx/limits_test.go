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

// a request given up while waiting leaves no wait behind it, and a request for later lets the others go first
func TestHostLimitBooksNothingAheadAndPutsLaterBehind(t *testing.T) {
	AddHostLimit(HostLimit{Hosts: []string{"turns.example"}, Gap: 100 * time.Millisecond})
	ctx := context.Background()
	release, _ := acquire(ctx, "https://turns.example/a")
	release()
	// ten given up while waiting
	for i := 0; i < 10; i++ {
		c, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
		if _, err := acquire(c, "https://turns.example/x"); err == nil {
			t.Fatal("started within the gap")
		}
		cancel()
	}
	start := time.Now()
	release, _ = acquire(ctx, "https://turns.example/b")
	release()
	if waited := time.Since(start); waited > 300*time.Millisecond {
		t.Errorf("waited %s after the given up ones", waited)
	}
	// a request for later waits while one that is not waits too
	order := make(chan string, 2)
	go func() {
		r, _ := acquire(Later(ctx), "https://turns.example/later")
		order <- "later"
		r()
	}()
	time.Sleep(20 * time.Millisecond)
	go func() {
		r, _ := acquire(ctx, "https://turns.example/now")
		order <- "now"
		r()
	}()
	if first := <-order; first != "now" {
		t.Errorf("%s went first", first)
	}
	<-order
}

// requests for later do not take the places the others need: with every place but one held, a request that is not
// for later still gets the last one while requests for later wait
func TestHostLimitLaterLeavesPlaces(t *testing.T) {
	// a long gap: the request for later is still waiting for its turn when the other comes
	AddHostLimit(HostLimit{Hosts: []string{"places.example"}, Active: 2, Gap: 200 * time.Millisecond})
	ctx := context.Background()
	held, _ := acquire(ctx, "https://places.example/held")
	defer held()
	waiting, cancel := context.WithCancel(Later(ctx))
	defer cancel()
	go func() { _, _ = acquire(waiting, "https://places.example/later") }()
	time.Sleep(30 * time.Millisecond)
	c, stop := context.WithTimeout(ctx, 500*time.Millisecond)
	defer stop()
	r, err := acquire(c, "https://places.example/now")
	if err != nil {
		t.Fatalf("the last place went to a request for later: %v", err)
	}
	r()
}

// requests for later never take the last place among those under way: one shown starts while they all run
func TestHostLimitLaterLeavesOnePlaceAndMayBecomeShown(t *testing.T) {
	AddHostLimit(HostLimit{Hosts: []string{"shown.example"}, Active: 3})
	later := Later(context.Background())
	var releases []func()
	for i := 0; i < 2; i++ {
		r, err := acquire(later, "https://shown.example/a")
		if err != nil {
			t.Fatal(err)
		}
		releases = append(releases, r)
	}
	// a third for later waits: the last place is left
	ctx, cancel := context.WithTimeout(later, 150*time.Millisecond)
	defer cancel()
	if _, err := acquire(ctx, "https://shown.example/a"); err == nil {
		t.Fatal("a request for later took the last place")
	}
	// one that turns shown as it waits takes it
	var shown atomic.Bool
	ctx2, cancel2 := context.WithTimeout(LaterWhile(context.Background(), func() bool { return !shown.Load() }), time.Second)
	defer cancel2()
	time.AfterFunc(100*time.Millisecond, func() { shown.Store(true) })
	r, err := acquire(ctx2, "https://shown.example/a")
	if err != nil {
		t.Fatal("a request become shown did not start:", err)
	}
	r()
	for _, r := range releases {
		r()
	}
}
