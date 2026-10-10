package library

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"poruneko/internal/netx"
	"poruneko/internal/site"
)

const (
	// videoStall is how long a video's download waits for data before it lets the connection go (and goes on from
	// where it stopped)
	videoStall = time.Minute
	// videoTries is how many tries in a row may get nothing of a video before its download fails
	videoTries = 4
)

// SaveVideoPage downloads a video page of a work into the work dir. A video can be hundreds of MB, so it is written
// as it comes and not held in memory, and after a broken transfer it goes on from where it stopped (what has come is
// kept in a .part file, also over a pause or a restart). progress is told how much of it is there (total 0 when its
// size is not known)
func (l *Library) SaveVideoPage(ctx context.Context, p site.Provider, id, key string, index int, progress func(got, total int64)) error {
	g := l.gateOf(string(p.ID()))
	if !g.acquire(ctx, Background, l.st.Settings().DownloadConcurrency, id) {
		return ctx.Err()
	}
	defer g.release(Background)
	retry := false
	for fails := 0; ; {
		src, err := p.Image(ctx, id, index, retry)
		got := false
		if err == nil && src.Entry != "" {
			// a file inside an archive of the site: taken out of it as other pages are
			var body []byte
			if body, err = pageArchives.entry(ctx, src); err == nil {
				return l.SavePage(key, index, src.Ext, body)
			}
		} else if err == nil {
			path := filepath.Join(l.WorkDir(key), pageBase(index)+"."+strings.ToLower(src.Ext))
			if got, err = resumeURL(ctx, src.URL, src.Headers, path, progress); err == nil {
				return nil
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if got {
			fails = 0
		} else if fails++; fails >= videoTries {
			return err
		}
		// a refusal may be an expired URL: the site is asked afresh
		he, ok := err.(*netx.HTTPError)
		retry = ok && he.Status < 500 && he.Status != http.StatusTooManyRequests
		select {
		case <-time.After(time.Duration(5*fails) * time.Second):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// resumeURL writes what is at url to path, going on from what an earlier try left in path+".part" (a server that
// does not take ranges sends it all again). got reports whether this try got any of it
func resumeURL(ctx context.Context, url string, headers map[string]string, path string, progress func(got, total int64)) (got bool, err error) {
	part := path + ".part"
	var have int64
	if fi, err := os.Stat(part); err == nil {
		have = fi.Size()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := netx.NewRequest(ctx, url)
	if err != nil {
		return false, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	// a server that does not answer is given up too
	answer := time.AfterFunc(videoStall, cancel)
	res, err := netx.Client().Do(req)
	answer.Stop()
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	total := int64(0)
	switch res.StatusCode {
	case http.StatusPartialContent:
		start, size, ok := contentRange(res.Header.Get("Content-Range"))
		if !ok || start != have {
			// not the part asked for: started again from nothing
			os.Remove(part)
			return false, fmt.Errorf("unexpected range %q for %d: %s", res.Header.Get("Content-Range"), have, url)
		}
		total = size
	case http.StatusOK:
		have = 0
		total = max(0, res.ContentLength)
	case http.StatusRequestedRangeNotSatisfiable:
		// the part is as long as the file (the last try stopped before it was named) or it is not this file
		if _, size, ok := contentRange(res.Header.Get("Content-Range")); ok && size == have {
			return false, os.Rename(part, path)
		}
		os.Remove(part)
		return false, &netx.HTTPError{Status: res.StatusCode, URL: url}
	default:
		return false, &netx.HTTPError{Status: res.StatusCode, URL: url}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if have == 0 {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return false, err
	}
	progress(have, total)
	// as long as it takes while data comes; let go when nothing comes for a while
	body, stop := netx.StallReader(res.Body, videoStall, cancel)
	n, err := io.Copy(f, &countingReader{r: body, onRead: func(n int64) { progress(have+n, total) }})
	stop()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && total > 0 && have+n != total {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		return n > 0, err
	}
	return true, os.Rename(part, path)
}

// contentRange reads a Content-Range header ("bytes 100-199/1000", or "bytes */1000" for a range not satisfied):
// where the part starts and the size of the whole (0 when not known)
func contentRange(h string) (start, size int64, ok bool) {
	r, found := strings.CutPrefix(h, "bytes ")
	if !found {
		return 0, 0, false
	}
	span, whole, found := strings.Cut(r, "/")
	if !found {
		return 0, 0, false
	}
	if whole != "*" {
		size, _ = strconv.ParseInt(whole, 10, 64)
	}
	if span == "*" {
		return 0, size, true
	}
	from, _, found := strings.Cut(span, "-")
	start, err := strconv.ParseInt(from, 10, 64)
	return start, size, found && err == nil
}

// countingReader tells how much has been read in all
type countingReader struct {
	r      io.Reader
	n      int64
	onRead func(n int64)
}

func (c *countingReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	if n > 0 {
		c.n += int64(n)
		c.onRead(c.n)
	}
	return n, err
}
