package netx

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Limits a site asks of the requests to its hosts (such as "1 request a second, 5 downloads at once"), kept by every
// request the app makes: a plugin's own, and the pages, videos and attachments the app fetches from where a plugin
// says. The hosts of one limit share it (subdomains too)

// HostLimit is the least time between the starts of requests to the hosts and how many may be under way at once
// (0: no limit of that kind)
type HostLimit struct {
	Hosts  []string
	Gap    time.Duration
	Active int
}

type limiter struct {
	hosts []string
	gap   time.Duration
	slots chan struct{} // nil: no limit on requests under way

	mu   sync.Mutex
	last time.Time // when the last request started
	high int       // requests waiting that are not for later (requests for later let them go first)
}

var (
	limitsMu sync.RWMutex
	limiters []*limiter
)

// AddHostLimit makes the requests to some hosts keep a limit
func AddHostLimit(l HostLimit) {
	if len(l.Hosts) == 0 || (l.Gap <= 0 && l.Active <= 0) {
		return
	}
	lm := &limiter{gap: l.Gap}
	for _, h := range l.Hosts {
		lm.hosts = append(lm.hosts, strings.ToLower(h))
	}
	if l.Active > 0 {
		lm.slots = make(chan struct{}, l.Active)
	}
	limitsMu.Lock()
	limiters = append(limiters, lm)
	limitsMu.Unlock()
}

func limiterFor(raw string) *limiter {
	u, err := url.Parse(raw)
	if err != nil {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	limitsMu.RLock()
	defer limitsMu.RUnlock()
	for _, l := range limiters {
		for _, h := range l.hosts {
			if host == h || strings.HasSuffix(host, "."+h) {
				return l
			}
		}
	}
	return nil
}

// slowWait is how long a wait for a limit is before it is logged
const slowWait = 5 * time.Second

func hostOf(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return u.Host
	}
	return raw
}

// laterKey marks a context of requests that may wait for the others (prefetches): a func telling whether they still
// may (a fetch shared by several callers is for later only while all of them are)
type laterKey struct{}

// Later is ctx for requests that let the others to the same limited hosts go first (pages read ahead)
func Later(ctx context.Context) context.Context { return LaterWhile(ctx, func() bool { return true }) }

// LaterWhile is ctx for requests that are for later while still says so (asked again as they wait)
func LaterWhile(ctx context.Context, still func() bool) context.Context {
	return context.WithValue(ctx, laterKey{}, still)
}

// IsLater reports whether requests with ctx are for later now
func IsLater(ctx context.Context) bool {
	still, _ := ctx.Value(laterKey{}).(func() bool)
	return still != nil && still()
}

// acquire waits until a request to url may start under its host's limit; release ends it (once). Nothing is booked
// ahead: a request given up while waiting leaves no wait behind it. A request for later starts only while no other
// waits, and leaves one place among those under way to the others (so what is read ahead, however slow, never keeps
// out what is shown); it may become one not for later as it waits
func acquire(ctx context.Context, raw string) (release func(), err error) {
	l := limiterFor(raw)
	if l == nil {
		return func() {}, nil
	}
	held := false // a place among those under way
	var once sync.Once
	release = func() {
		once.Do(func() {
			if held {
				<-l.slots
			}
		})
	}
	// a long wait is logged (when it ends or is given up), to tell a slow server from a limit kept
	start := time.Now()
	later := IsLater(ctx)
	defer func() {
		if d := time.Since(start); d >= slowWait {
			log.Printf("[net] waited %s for the limit on %s (later: %v, given up: %v)", d.Round(time.Second/10), hostOf(raw), later, err != nil)
		}
	}()
	counted := false // among the requests waiting that are not for later
	defer func() {
		if counted {
			l.mu.Lock()
			l.high--
			l.mu.Unlock()
		}
	}()
	for {
		later = IsLater(ctx)
		l.mu.Lock()
		if !later && !counted {
			l.high++
			counted = true
		} else if later && counted {
			l.high--
			counted = false
		}
		var wait time.Duration
		if l.gap > 0 {
			wait = time.Until(l.last.Add(l.gap))
		}
		ready := wait <= 0 && (!later || l.high == 0)
		if ready && l.slots != nil {
			if later && cap(l.slots) > 1 && len(l.slots) >= cap(l.slots)-1 {
				ready = false // the last place is left to the others
			} else {
				select {
				case l.slots <- struct{}{}:
					held = true
				default:
					ready = false // all places taken: look again
				}
			}
		}
		if ready {
			if l.gap > 0 {
				l.last = time.Now()
			}
			l.mu.Unlock()
			return release, nil
		}
		l.mu.Unlock()
		// another request may take the turn first: look again soon
		wait = min(max(wait, 20*time.Millisecond), 200*time.Millisecond)
		t := time.NewTimer(wait)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			release()
			return nil, ctx.Err()
		}
	}
}

// Do sends a request whose body the caller reads as it comes (a stream), keeping its host's limit until the body is
// closed
func Do(req *http.Request) (*http.Response, error) {
	release, err := acquire(req.Context(), req.URL.String())
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		release()
		return nil, err
	}
	res.Body = &releasingBody{ReadCloser: res.Body, release: release}
	return res, nil
}

type releasingBody struct {
	io.ReadCloser
	release func()
}

func (b *releasingBody) Close() error {
	err := b.ReadCloser.Close()
	b.release()
	return err
}
