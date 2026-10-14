package library

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"poruneko/internal/model"
	"poruneko/internal/site"
)

// videoProvider is a fake site whose page is a video at url
type videoProvider struct {
	slowProvider
	url string
}

func (v *videoProvider) ID() model.SiteID { return "vid" }
func (v *videoProvider) Image(context.Context, string, int, bool) (*site.ImageSource, error) {
	return &site.ImageSource{URL: v.url, Ext: "mp4"}, nil
}

// gatedServer serves body with ranges; the first answer stops after half of it until open is closed (or, with
// cut, ends there as a broken transfer). hits counts the requests
func gatedServer(t *testing.T, body []byte, open chan struct{}, cut bool, hits *atomic.Int32) *httptest.Server {
	first := atomic.Bool{}
	first.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if !first.Swap(false) {
			http.ServeContent(w, r, "v.mp4", time.Time{}, bytes.NewReader(body))
			return
		}
		half := len(body) / 2
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.Header().Set("Accept-Ranges", "bytes")
		w.Write(body[:half])
		w.(http.Flusher).Flush()
		if cut {
			// a broken connection: the client sees less than the length it was told
			panic(http.ErrAbortHandler)
		}
		<-open
		w.Write(body[half:])
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestOpenVideoPlaysAsItComes(t *testing.T) {
	lib, _, _ := setup(t)
	body := bytes.Repeat([]byte("0123456789abcdef"), 64<<10) // 1 MB
	open := make(chan struct{})
	var hits atomic.Int32
	p := &videoProvider{url: gatedServer(t, body, open, false, &hits).URL}
	ctx := context.Background()

	r, err := lib.OpenVideo(ctx, p, "1", "vid:1", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if size, _ := r.Seek(0, io.SeekEnd); size != int64(len(body)) {
		t.Fatalf("size %d", size)
	}
	// the start is there before all of it has come
	r.Seek(0, io.SeekStart)
	head := make([]byte, 1000)
	if _, err := io.ReadFull(r, head); err != nil || !bytes.Equal(head, body[:1000]) {
		t.Fatalf("start: %v", err)
	}
	// a part not there yet is waited for
	got := make(chan []byte)
	go func() {
		r.Seek(int64(len(body)-500), io.SeekStart)
		b, _ := io.ReadAll(r)
		got <- b
	}()
	select {
	case <-got:
		t.Fatal("the end was read before it came")
	case <-time.After(100 * time.Millisecond):
	}
	close(open)
	if b := <-got; !bytes.Equal(b, body[len(body)-500:]) {
		t.Fatalf("end: %d bytes", len(b))
	}
	r.Close()

	// played again: from the file, not fetched again
	r, err = lib.OpenVideo(ctx, p, "1", "vid:1", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	all, _ := io.ReadAll(r)
	r.Close()
	if !bytes.Equal(all, body) || hits.Load() != 1 {
		t.Fatalf("%d bytes, %d requests", len(all), hits.Load())
	}
	if path, _, ok := lib.videos.complete("vid:1", 0); !ok {
		t.Fatal("not complete")
	} else if fi, _ := os.Stat(path); fi.Size() != int64(len(body)) {
		t.Fatalf("file %d bytes", fi.Size())
	}
}

// The end of a large video (where its index is when it is not at the start) is fetched apart, not after all before it
func TestOpenVideoFetchesFarPartsApart(t *testing.T) {
	lib, _, _ := setup(t)
	body := make([]byte, 3*videoAhead)
	for i := range body {
		body[i] = byte(i * 7 / 5)
	}
	open := make(chan struct{})
	defer close(open)
	var hits atomic.Int32
	p := &videoProvider{url: gatedServer(t, body, open, false, &hits).URL}
	r, err := lib.OpenVideo(context.Background(), p, "1", "vid:1", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	got := make(chan []byte)
	go func() {
		r.Seek(int64(len(body)-videoSpanSize-500), io.SeekStart)
		b, _ := io.ReadAll(r)
		got <- b
	}()
	select {
	case b := <-got:
		if !bytes.Equal(b, body[len(body)-videoSpanSize-500:]) {
			t.Fatalf("end: %d bytes", len(b))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the end waited for all before it")
	}
}

func TestOpenVideoGoesOnAfterABrokenTransfer(t *testing.T) {
	lib, _, _ := setup(t)
	body := bytes.Repeat([]byte("abcdefgh"), 32<<10)
	var hits atomic.Int32
	p := &videoProvider{url: gatedServer(t, body, nil, true, &hits).URL}
	saved := make(chan string, 1)
	r, err := lib.OpenVideo(context.Background(), p, "1", "vid:1", 0, func(path, ext string) { saved <- ext })
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	all, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(all, body) {
		t.Fatalf("%d bytes, %v", len(all), err)
	}
	if ext := <-saved; ext != "mp4" || hits.Load() != 2 {
		t.Fatalf("saved %q after %d requests", ext, hits.Load())
	}
}
