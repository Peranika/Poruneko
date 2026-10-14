package netx

import (
	"context"
	"io"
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
	next time.Time // when the next request may start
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

// acquire waits until a request to url may start under its host's limit; release ends it (once)
func acquire(ctx context.Context, raw string) (release func(), err error) {
	l := limiterFor(raw)
	if l == nil {
		return func() {}, nil
	}
	if l.slots != nil {
		select {
		case l.slots <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	var once sync.Once
	release = func() {
		once.Do(func() {
			if l.slots != nil {
				<-l.slots
			}
		})
	}
	if l.gap > 0 {
		l.mu.Lock()
		at := l.next
		if now := time.Now(); at.Before(now) {
			at = now
		}
		l.next = at.Add(l.gap)
		l.mu.Unlock()
		if wait := time.Until(at); wait > 0 {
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
	return release, nil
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
