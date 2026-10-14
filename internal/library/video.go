package library

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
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
// size is not known). One the viewer has played all of is taken from its file
func (l *Library) SaveVideoPage(ctx context.Context, p site.Provider, id, key string, index int, progress func(got, total int64)) error {
	if path, ext, ok := l.videos.complete(key, index); ok {
		return l.SavePageFile(key, index, ext, path)
	}
	g := l.gateOf(string(p.ID()))
	if !g.acquire(ctx, Background, l.st.Settings().DownloadConcurrency, id) {
		return ctx.Err()
	}
	defer g.release(Background)
	return retryVideo(ctx, p, id, index, func(src *site.ImageSource) (bool, error) {
		if src.Entry != "" {
			// a file inside an archive of the site: taken out of it as other pages are
			body, err := pageArchives.entry(ctx, src)
			if err != nil {
				return false, err
			}
			return true, l.SavePage(key, index, src.Ext, body)
		}
		path := filepath.Join(l.WorkDir(key), pageBase(index)+"."+strings.ToLower(src.Ext))
		return resumeURL(ctx, src.URL, src.Headers, path, progress)
	})
}

// retryVideo asks the site where a video page is and fetches it with try, again after a failure: a try that got
// some of it goes on at once, and videoTries in a row that got nothing give up
func retryVideo(ctx context.Context, p site.Provider, id string, index int, try func(src *site.ImageSource) (got bool, err error)) error {
	retry := false
	for fails := 0; ; {
		src, err := p.Image(ctx, id, index, retry)
		got := false
		if err == nil {
			if got, err = try(src); err == nil {
				return nil
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// a transfer that broke or stalled goes on from where it stopped: logged, to tell a slow server from a refusal
		log.Printf("[video] %s/%d: %v (got some: %v), trying again", id, index, err, got)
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

// errNotThePart is a server's answer to a range that is not the part asked for: what was kept is not of this file
var errNotThePart = errors.New("the server sent another part than the one asked for")

// rangeBody is the body of a range request: what follows Start of a file of Total bytes (0 when not known)
type rangeBody struct {
	io.Reader
	Start, Total int64
	close        func()
}

func (b *rangeBody) Close() { b.close() }

// rangeGet asks for what is at url from byte from on (up to byte to, or to its end when to < 0). A server that does not take ranges sends it all (Start 0); a
// from at the end of the file gives an empty body; errNotThePart when what is kept up to from cannot be this file.
// The body is let go when nothing comes for videoStall
func rangeGet(ctx context.Context, url string, headers map[string]string, from, to int64) (*rangeBody, error) {
	ctx, cancel := context.WithCancel(ctx)
	req, err := netx.NewRequest(ctx, url)
	if err != nil {
		cancel()
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if to >= 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, to))
	} else if from > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
	}
	// a server that does not answer is given up too
	answer := time.AfterFunc(videoStall, cancel)
	res, err := netx.Do(req)
	answer.Stop()
	if err != nil {
		cancel()
		return nil, err
	}
	fail := func(err error) (*rangeBody, error) {
		res.Body.Close()
		cancel()
		return nil, err
	}
	var start, total int64
	switch res.StatusCode {
	case http.StatusPartialContent:
		s, size, ok := contentRange(res.Header.Get("Content-Range"))
		if !ok || s != from {
			return fail(errNotThePart)
		}
		start, total = s, size
	case http.StatusOK:
		total = max(0, res.ContentLength)
	case http.StatusRequestedRangeNotSatisfiable:
		// all of it was kept already (the last try stopped just before it was done), or it is not this file
		if _, size, ok := contentRange(res.Header.Get("Content-Range")); ok && size == from {
			res.Body.Close()
			cancel()
			return &rangeBody{Reader: strings.NewReader(""), Start: from, Total: from, close: func() {}}, nil
		}
		return fail(errNotThePart)
	default:
		return fail(&netx.HTTPError{Status: res.StatusCode, URL: url, Header: res.Header})
	}
	body, stop := netx.StallReader(res.Body, videoStall, cancel)
	return &rangeBody{Reader: body, Start: start, Total: total, close: func() { stop(); res.Body.Close(); cancel() }}, nil
}

// resumeURL writes what is at url to path, going on from what an earlier try left in path+".part" (a server that
// does not take ranges sends it all again). got reports whether this try got any of it
func resumeURL(ctx context.Context, url string, headers map[string]string, path string, progress func(got, total int64)) (got bool, err error) {
	part := path + ".part"
	var have int64
	if fi, err := os.Stat(part); err == nil {
		have = fi.Size()
	}
	rb, err := rangeGet(ctx, url, headers, have, -1)
	if err == errNotThePart {
		// started again from nothing next time
		os.Remove(part)
	}
	if err != nil {
		return false, err
	}
	defer rb.Close()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	have = rb.Start
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if have == 0 {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return false, err
	}
	progress(have, rb.Total)
	// as long as it takes while data comes
	n, err := io.Copy(f, &countingReader{r: rb, onRead: func(n int64) { progress(have+n, rb.Total) }})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && rb.Total > 0 && have+n != rb.Total {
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
