package library

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"poruneko/internal/site"
	"poruneko/internal/store"
)

// The viewer's videos of the site: fetched to temporary files, not into memory (a video can be hundreds of MB), once
// for all the range requests of the player, and played from those files as they come

// A part the player asks for well ahead of what has come (the index at the end of a video whose index is not at its
// start, or a seek ahead) is fetched apart, so it does not wait for all before it
const (
	// videoAhead is how far ahead of what has come a read starts its own fetch (nearer, it waits for the fetch)
	videoAhead = 16 << 20
	// videoSpanSize is how much one fetch ahead gets (a read on past it starts another)
	videoSpanSize = 4 << 20
)

// videoCacheMax is how much the temporary files of videos may take in all (the least recently played go first)
const videoCacheMax = 4 << 30

type videoCache struct {
	dir   string
	once  sync.Once
	mu    sync.Mutex
	files map[string]*videoFile // by "key/index"
}

func newVideoCache(dir string) *videoCache {
	return &videoCache{dir: dir, files: map[string]*videoFile{}}
}

// videoFile is a video being fetched or fetched to a temporary file
type videoFile struct {
	key   string
	index int
	path  string

	mu      sync.Mutex
	ext     string
	have    int64 // how much of it is in the file, from its start
	total   int64 // its size (0 until known)
	done    bool
	err     error // why the last fetch stopped (nil while one runs, or when it is done)
	src     *site.ImageSource
	spans   []*videoSpan  // parts fetched ahead of have
	noSpans bool          // the site does not answer a part apart
	changed chan struct{} // closed (and replaced) whenever any of the above changes
	cancel  context.CancelFunc
	readers int
	used    time.Time
}

// videoSpan is a part of a video fetched apart, from from to to (have: how much of it is in the file)
type videoSpan struct{ from, have, to int64 }

// spanAt is the part fetched ahead that pos is in (v.mu held)
func (v *videoFile) spanAt(pos int64) *videoSpan {
	for _, s := range v.spans {
		if s.from <= pos && pos < s.to {
			return s
		}
	}
	return nil
}

// fetchSpan fetches a part of a video apart; one that fails is let go (a read then asks again, or waits for the
// fetch from the start when the site does not answer a part)
func (v *videoFile) fetchSpan(ctx context.Context, s *videoSpan) {
	v.mu.Lock()
	src := v.src
	v.mu.Unlock()
	err := func() error {
		rb, err := rangeGet(ctx, src.URL, src.Headers, s.from, s.to-1)
		if err != nil {
			return err
		}
		defer rb.Close()
		if rb.Start != s.from {
			v.mu.Lock()
			v.noSpans = true
			v.mu.Unlock()
			return errNotThePart
		}
		f, err := os.OpenFile(v.path, os.O_RDWR|os.O_CREATE, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		buf := make([]byte, 64<<10)
		pos := s.from
		for pos < s.to {
			n, rerr := rb.Read(buf[:min(int64(len(buf)), s.to-pos)])
			if n > 0 {
				if _, err := f.WriteAt(buf[:n], pos); err != nil {
					return err
				}
				pos += int64(n)
				v.mu.Lock()
				s.have = pos
				v.notify()
				v.mu.Unlock()
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				return rerr
			}
		}
		if pos < s.to {
			return io.ErrUnexpectedEOF
		}
		return nil
	}()
	if err == nil {
		return
	}
	if ctx.Err() == nil {
		log.Printf("[video] %s/%d: part from %d: %v", v.key, v.index, s.from, err)
	}
	v.mu.Lock()
	v.spans = slices.DeleteFunc(v.spans, func(x *videoSpan) bool { return x == s })
	v.notify()
	v.mu.Unlock()
}

// notify tells those waiting on v that it changed (v.mu held)
func (v *videoFile) notify() {
	close(v.changed)
	v.changed = make(chan struct{})
}

// get is the video file of a page, made when there is none; it counts as read until release
func (c *videoCache) get(key string, index int) *videoFile {
	c.once.Do(func() {
		// what an earlier run left is not known to be whole
		os.RemoveAll(c.dir)
		os.MkdirAll(c.dir, 0o755)
	})
	c.mu.Lock()
	defer c.mu.Unlock()
	id := key + "/" + strconv.Itoa(index)
	v := c.files[id]
	if v == nil {
		c.trim()
		sum := sha1.Sum([]byte(key))
		v = &videoFile{key: key, index: index, path: filepath.Join(c.dir, hex.EncodeToString(sum[:8])+"-"+strconv.Itoa(index)), changed: make(chan struct{})}
		c.files[id] = v
	}
	v.mu.Lock()
	v.readers++
	v.used = time.Now()
	v.mu.Unlock()
	return v
}

func (c *videoCache) release(v *videoFile) {
	v.mu.Lock()
	v.readers--
	v.used = time.Now()
	v.mu.Unlock()
}

// trim deletes the least recently played files not in use while they take more than videoCacheMax (c.mu held)
func (c *videoCache) trim() {
	for {
		var sum int64
		var oldest *videoFile
		var oldestID string
		for id, v := range c.files {
			v.mu.Lock()
			sum += v.have
			idle := v.readers == 0 && v.cancel == nil
			if idle && (oldest == nil || v.used.Before(oldest.used)) {
				oldest, oldestID = v, id
			}
			v.mu.Unlock()
		}
		if sum <= videoCacheMax || oldest == nil {
			return
		}
		if err := os.Remove(oldest.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return
		}
		delete(c.files, oldestID)
	}
}

// stop stops the fetches of a work's videos (what has come is kept and gone on from when it is played again)
func (c *videoCache) stop(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, v := range c.files {
		if v.key != key {
			continue
		}
		v.mu.Lock()
		if v.cancel != nil {
			v.cancel()
		}
		v.mu.Unlock()
	}
}

// complete is the file of a page's video when all of it is there
func (c *videoCache) complete(key string, index int) (path, ext string, ok bool) {
	c.mu.Lock()
	v := c.files[key+"/"+strconv.Itoa(index)]
	c.mu.Unlock()
	if v == nil {
		return "", "", false
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.path, v.ext, v.done
}

// StopVideos stops fetching the videos the viewer was playing of a work (its page closed)
func (l *Library) StopVideos(key string) { l.videos.stop(key) }

// OpenVideo opens a video page of the site for the viewer, read from its temporary file as it comes (a fetch is
// started when none runs and it is not all there). save is called with the file once all of it is there, to keep
// it with the work (nil: not kept)
func (l *Library) OpenVideo(ctx context.Context, p site.Provider, id, key string, index int, save func(path, ext string)) (*VideoReader, error) {
	v := l.videos.get(key, index)
	v.mu.Lock()
	if !v.done && v.cancel == nil {
		fctx, cancel := context.WithCancel(context.Background())
		v.cancel, v.err = cancel, nil
		go l.fetchVideo(fctx, p, id, v, save)
	}
	v.mu.Unlock()
	// its size is needed to answer a range: known when the site answers (or, from a server that does not tell,
	// once all of it is there)
	for {
		v.mu.Lock()
		known, err, running, ch := v.total > 0 || v.done, v.err, v.cancel != nil, v.changed
		v.mu.Unlock()
		if known {
			break
		}
		if err != nil && !running {
			l.videos.release(v)
			return nil, err
		}
		select {
		case <-ch:
		case <-ctx.Done():
			l.videos.release(v)
			return nil, ctx.Err()
		}
	}
	f, err := os.Open(v.path)
	if err != nil {
		l.videos.release(v)
		return nil, err
	}
	v.mu.Lock()
	ext := v.ext
	v.mu.Unlock()
	return &VideoReader{Ext: ext, v: v, f: f, ctx: ctx, release: func() { l.videos.release(v) }}, nil
}

// fetchVideo fetches a video to its file, going on from what is there
func (l *Library) fetchVideo(ctx context.Context, p site.Provider, id string, v *videoFile, save func(path, ext string)) {
	err := func() error {
		g := l.gateOf(string(p.ID()))
		if !g.acquire(ctx, Foreground, l.st.Settings().DownloadConcurrency, id) {
			return ctx.Err()
		}
		defer g.release(Foreground)
		return retryVideo(ctx, p, id, v.index, func(src *site.ImageSource) (bool, error) { return v.fetchFrom(ctx, src) })
	}()
	v.mu.Lock()
	v.cancel()
	v.cancel, v.err = nil, err
	v.done = err == nil
	v.notify()
	path, ext := v.path, v.ext
	v.mu.Unlock()
	if err == nil && save != nil {
		save(path, ext)
	}
}

// fetchFrom fetches what is not in the file yet. got reports whether this try got any of it
func (v *videoFile) fetchFrom(ctx context.Context, src *site.ImageSource) (got bool, err error) {
	f, err := os.OpenFile(v.path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return false, err
	}
	defer f.Close()
	v.mu.Lock()
	v.ext = strings.ToLower(src.Ext)
	v.src = src
	from := v.have
	v.mu.Unlock()
	if src.Entry != "" {
		// a file inside an archive of the site: taken out of it whole
		body, err := pageArchives.entry(ctx, src)
		if err == nil {
			_, err = f.WriteAt(body, 0)
		}
		if err != nil {
			return false, err
		}
		v.mu.Lock()
		v.have, v.total = int64(len(body)), int64(len(body))
		v.notify()
		v.mu.Unlock()
		return true, nil
	}
	rb, err := rangeGet(ctx, src.URL, src.Headers, from, -1)
	if err != nil {
		if err == errNotThePart {
			// what is there is not of this file: fetched again from its start
			v.mu.Lock()
			v.have, v.total, v.spans = 0, 0, nil
			v.mu.Unlock()
		}
		return false, err
	}
	defer rb.Close()
	v.mu.Lock()
	// a server that does not take ranges sends it all again (the same bytes are written over those there)
	v.have, v.total = min(v.have, rb.Start), rb.Total
	pos := rb.Start
	v.notify()
	v.mu.Unlock()
	buf := make([]byte, 256<<10)
	for {
		n, rerr := rb.Read(buf)
		if n > 0 {
			if _, err := f.WriteAt(buf[:n], pos); err != nil {
				return got, err
			}
			pos += int64(n)
			got = true
			v.mu.Lock()
			v.have = max(v.have, pos)
			v.notify()
			v.mu.Unlock()
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return got, rerr
		}
	}
	if rb.Total > 0 && pos != rb.Total {
		return got, io.ErrUnexpectedEOF
	}
	v.mu.Lock()
	v.total = pos
	v.mu.Unlock()
	return got, nil
}

// VideoReader reads a video from its temporary file, waiting for the parts that have not come yet
type VideoReader struct {
	Ext     string
	v       *videoFile
	f       *os.File
	ctx     context.Context
	pos     int64
	release func()
}

func (r *VideoReader) Read(b []byte) (int, error) {
	for {
		v := r.v
		v.mu.Lock()
		have, total, done, err, running, ch := v.have, v.total, v.done, v.err, v.cancel != nil, v.changed
		if !done && r.pos >= have {
			// well ahead of what has come: read from a part fetched apart
			if s := v.spanAt(r.pos); s != nil {
				have = s.have
			} else if r.pos >= have+videoAhead && r.pos < total && v.src != nil && v.src.Entry == "" && !v.noSpans {
				s := &videoSpan{from: r.pos, have: r.pos, to: min(r.pos+videoSpanSize, total)}
				v.spans = append(v.spans, s)
				go v.fetchSpan(r.ctx, s)
			}
		}
		v.mu.Unlock()
		if r.pos < have {
			n, err := r.f.ReadAt(b[:min(int64(len(b)), have-r.pos)], r.pos)
			r.pos += int64(n)
			if err == io.EOF && n > 0 {
				err = nil
			}
			return n, err
		}
		if done || (total > 0 && r.pos >= total) {
			return 0, io.EOF
		}
		if err != nil && !running {
			return 0, err
		}
		select {
		case <-ch:
		case <-r.ctx.Done():
			return 0, r.ctx.Err()
		}
	}
}

func (r *VideoReader) Seek(offset int64, whence int) (int64, error) {
	r.v.mu.Lock()
	size := r.v.total
	r.v.mu.Unlock()
	switch whence {
	case io.SeekCurrent:
		offset += r.pos
	case io.SeekEnd:
		offset += size
	}
	if offset < 0 {
		return 0, errors.New("seek before the start")
	}
	r.pos = offset
	return offset, nil
}

func (r *VideoReader) Close() error {
	err := r.f.Close()
	r.release()
	return err
}

// SavePageFile keeps a page of a work from a file (copied as it is read; nothing when the cbz is built already)
func (l *Library) SavePageFile(key string, index int, ext, src string) error {
	if l.ArchivePath(key) != "" || l.HasPage(key, index) {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	path := filepath.Join(l.WorkDir(key), pageBase(index)+"."+ext)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// not .part: a download may be going on from that one
	tmp := path + ".copy"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// videoCacheDir is where the viewer's videos are fetched to
func videoCacheDir() string { return filepath.Join(store.DataDir(), "videocache") }
