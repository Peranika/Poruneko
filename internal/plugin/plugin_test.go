package plugin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"poruneko/internal/model"
)

// buildTestPlugin builds testdata/testsite into a .wasm (once per test run)
var buildOnce = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "poruneko-plugin")
	if err != nil {
		return "", err
	}
	out := filepath.Join(dir, "testsite.wasm")
	cmd := exec.Command("go", "build", "-buildmode=c-shared", "-o", out, ".")
	cmd.Dir = filepath.Join("testdata", "testsite")
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm")
	if b, err := cmd.CombinedOutput(); err != nil {
		return "", errors.New(string(b))
	}
	return out, nil
})

func loadTestPlugin(t *testing.T) *Plugin {
	t.Helper()
	path, err := buildOnce()
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	p, err := Load(path, "")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPluginCalls(t *testing.T) {
	p := loadTestPlugin(t)
	// the SDK tells the version and the optional methods; what the info says of Favorites reaches the screens
	if p.Info.ABI != ABIVersion || p.Info.ID != "testsite" || !p.Info.Has("webURL") || p.Info.Has("suggest") {
		t.Fatalf("info %+v", p.Info)
	}
	if !p.Info.Favorites.Own || p.Info.Browse == nil || p.Info.Browse.FavoritesLabel["en"] != "Lists" {
		t.Fatalf("favorites %+v %+v", p.Info.Favorites, p.Info.Browse)
	}
	var echo map[string]any
	if err := p.Call(context.Background(), "echo", map[string]any{"a": "日本語", "n": 3}, &echo); err != nil || echo["a"] != "日本語" {
		t.Fatalf("echo %v %v", echo, err)
	}
	// errors keep their code; plain errors become plugin.error
	var pe *Error
	if err := p.Call(context.Background(), "nope", nil, nil); !errors.As(err, &pe) || pe.Code != "plugin.unknownMethod" {
		t.Fatalf("unknown method: %v", err)
	}
	if err := p.Call(context.Background(), "fail", nil, nil); !errors.As(err, &pe) || pe.Code != "plugin.error" {
		t.Fatalf("plain error: %v", err)
	}
}

func TestPluginFetch(t *testing.T) {
	p := loadTestPlugin(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello " + r.Header.Get("X-Test")))
	}))
	defer srv.Close()
	var body string
	if err := p.Call(context.Background(), "fetch", map[string]string{"url": srv.URL}, &body); err != nil || body != "hello 1" {
		t.Fatalf("fetch %q %v", body, err)
	}
	// hosts not in the plugin's info are refused
	other := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	err := p.Call(context.Background(), "fetch", map[string]string{"url": other}, &body)
	if err == nil || !strings.Contains(err.Error(), "not in the plugin's list") {
		t.Fatalf("other host: %v", err)
	}
}

// several calls at once use several instances
func TestPluginConcurrent(t *testing.T) {
	p := loadTestPlugin(t)
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var n float64
			if err := p.Call(context.Background(), "echo", i, &n); err != nil || int(n) != i {
				errs <- errors.New("bad echo")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if p.count > maxInstances {
		t.Fatalf("%d instances", p.count)
	}
}

// instances left unused are closed but the one used last, and the plugin goes on working
func TestIdleInstancesAreClosed(t *testing.T) {
	p := loadTestPlugin(t)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); p.Call(context.Background(), "echo", i, nil) }()
	}
	wg.Wait()
	p.mu.Lock()
	if len(p.idle) < 2 {
		p.mu.Unlock()
		t.Skipf("only %d instances started", len(p.idle))
	}
	last := p.idle[len(p.idle)-1]
	for _, inst := range p.idle {
		inst.used = inst.used.Add(-idleClose)
	}
	p.mu.Unlock()
	p.reap()
	p.mu.Lock()
	idle, count := len(p.idle), p.count
	kept := p.idle[0]
	p.mu.Unlock()
	if idle != 1 || count != 1 || kept != last {
		t.Fatalf("%d idle, %d instances, kept the last used: %v", idle, count, kept == last)
	}
	var n float64
	if err := p.Call(context.Background(), "echo", 7, &n); err != nil || n != 7 {
		t.Fatalf("after closing: %v %v", n, err)
	}
}

// the last instance is closed as well once unused for long, but only if its memory has grown large
func TestLargeLastInstanceIsClosed(t *testing.T) {
	p := loadTestPlugin(t)
	defer p.Close()
	unused := func(d time.Duration) (left int) {
		p.mu.Lock()
		for _, inst := range p.idle {
			inst.used = time.Now().Add(-d)
		}
		p.mu.Unlock()
		p.reap()
		p.mu.Lock()
		defer p.mu.Unlock()
		if len(p.idle) != p.count {
			t.Errorf("%d idle, %d counted", len(p.idle), p.count)
		}
		return len(p.idle)
	}
	if n := unused(2 * lastIdleClose); n != 1 {
		t.Fatalf("a small instance was closed (%d left)", n)
	}
	if err := p.Call(context.Background(), "echo", strings.Repeat("x", largeMemory), nil); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	scheduled := p.reaper != nil
	p.mu.Unlock()
	if !scheduled {
		t.Error("nothing will close the large instance")
	}
	if n := unused(idleClose); n != 1 {
		t.Fatalf("a large instance was closed too early (%d left)", n)
	}
	if n := unused(lastIdleClose); n != 0 {
		t.Fatalf("%d instances left", n)
	}
	var n float64
	if err := p.Call(context.Background(), "echo", 7, &n); err != nil || n != 7 {
		t.Fatalf("after closing: %v %v", n, err)
	}
}

// the same code loaded twice shares its compiled form in the runtime: closing one leaves the other working, also when
// it needs new instances
func TestCloseDuplicate(t *testing.T) {
	kept, dup := loadTestPlugin(t), loadTestPlugin(t)
	dup.Close()
	dup.Close() // closing again does nothing
	if err := dup.Call(context.Background(), "echo", 1, nil); err == nil {
		t.Error("a closed plugin answered")
	}
	ownerOf.Range(func(name, owner any) bool {
		if owner == dup {
			t.Errorf("%v is still running", name)
		}
		return true
	})
	kept.mu.Lock()
	idle := kept.idle
	kept.idle, kept.count = nil, 0
	kept.mu.Unlock()
	for _, inst := range idle {
		inst.close()
	}
	var n float64
	if err := kept.Call(context.Background(), "echo", 7, &n); err != nil || n != 7 {
		t.Fatalf("a new instance of the one kept: %v %v", n, err)
	}
	kept.Close()
	again := loadTestPlugin(t)
	defer again.Close()
	if err := again.Call(context.Background(), "echo", 8, &n); err != nil || n != 8 {
		t.Fatalf("loaded again after all were closed: %v %v", n, err)
	}
}

// closing while calls run: each ends or fails cleanly, and no instance is left
func TestCloseDuringCalls(t *testing.T) {
	p := loadTestPlugin(t)
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func() { defer wg.Done(); p.Call(context.Background(), "echo", i, nil) }()
	}
	p.Close()
	wg.Wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.idle) != 0 || p.count != 0 {
		t.Errorf("%d idle, %d counted", len(p.idle), p.count)
	}
}

// a site plugin as a site: keys are filled in, optional methods follow its features
func TestSiteAdapter(t *testing.T) {
	p := loadTestPlugin(t)
	s := Provider(p)
	if s.ID() != "testsite" || s.Name() != "Test Site" {
		t.Fatalf("%s %s", s.ID(), s.Name())
	}
	r, err := s.List(context.Background(), model.ListQuery{Page: 1})
	if err != nil || len(r.Items) != 1 || r.Items[0].Key != "testsite:42" || r.Items[0].Site != "testsite" {
		t.Fatalf("list %+v %v", r, err)
	}
	// what the plugin left out is filled in (the screens expect arrays)
	if r.Failed == nil || r.Items[0].Artists == nil || r.Items[0].Tags == nil {
		t.Fatalf("lists left null: %+v", r)
	}
	if u := s.(*Site).WebURL("42"); u != "https://127.0.0.1/w/42" {
		t.Fatalf("webURL %q", u)
	}
	// no tagNamesJa or suggest: nothing, without calling
	if n := s.(*Site).TagNamesJa(); len(n) != 0 {
		t.Fatalf("tag names %v", n)
	}
	if sg, err := s.Suggest(context.Background(), "a"); err != nil || len(sg) != 0 {
		t.Fatalf("suggest %v %v", sg, err)
	}
	// pages, thumbnails and attachments are one call (source), told when to answer afresh, in the UI language
	if src, err := s.Image(context.Background(), "42", 3, true); err != nil || src.URL != "https://127.0.0.1/page/42?lang=ja&retry" {
		t.Fatalf("image %+v %v", src, err)
	}
	if src, err := s.(*Site).Attachment(context.Background(), "42", 0, false); err != nil || src.URL != "https://127.0.0.1/attachment/42?lang=ja" {
		t.Fatalf("attachment %+v %v", src, err)
	}
	if d, err := s.Gallery(context.Background(), "42"); err != nil || d.Key != "testsite:42" || len(d.Pages) != 1 {
		t.Fatalf("work %+v %v", d, err)
	}
}

// a batch fetch keeps the order, runs in parallel, and refuses hosts outside the list per request
func TestPluginFetchMany(t *testing.T) {
	p := loadTestPlugin(t)
	var running, peak atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := running.Add(1)
		for {
			old := peak.Load()
			if n <= old || peak.CompareAndSwap(old, n) {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
		running.Add(-1)
		_, _ = w.Write([]byte(r.URL.Path))
	}))
	defer srv.Close()
	other := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	urls := []string{srv.URL + "/a", srv.URL + "/b", other + "/c", srv.URL + "/d"}
	var out []string
	if err := p.Call(context.Background(), "fetchMany", map[string]any{"urls": urls}, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Join(out, ",") != "/a,/b,error,/d" {
		t.Fatalf("got %v", out)
	}
	if peak.Load() < 2 {
		t.Fatalf("not in parallel (peak %d)", peak.Load())
	}
}

// values kept with store_set are seen by every instance of the plugin
func TestPluginStore(t *testing.T) {
	p := loadTestPlugin(t)
	ctx := context.Background()
	if err := p.Call(ctx, "storeSet", map[string]string{"key": "k", "value": "日本語"}, nil); err != nil {
		t.Fatal(err)
	}
	if v, ok := p.kept().Get("k"); !ok || string(v) != "日本語" {
		t.Fatalf("kept %q %v", v, ok)
	}
	// another instance reads it too (calls at the same time run in separate instances)
	var wg sync.WaitGroup
	var bad atomic.Int32
	for range maxInstances {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var r struct {
				Value string
				OK    bool
			}
			if err := p.Call(ctx, "storeGet", map[string]string{"key": "k"}, &r); err != nil || !r.OK || r.Value != "日本語" {
				bad.Add(1)
			}
		}()
	}
	wg.Wait()
	var r struct{ OK bool }
	_ = p.Call(ctx, "storeGet", map[string]string{"key": "missing"}, &r)
	if bad.Load() > 0 || r.OK {
		t.Errorf("bad reads %d, missing found %v", bad.Load(), r.OK)
	}
}
