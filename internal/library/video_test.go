package library

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// videoServer serves body with ranges (http.ServeContent), or without them when noRanges
func videoServer(t *testing.T, body []byte, noRanges bool) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if noRanges {
			r.Header.Del("Range")
		}
		http.ServeContent(w, r, "v.mp4", time.Time{}, bytes.NewReader(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestResumeURLGoesOnFromThePart(t *testing.T) {
	body := bytes.Repeat([]byte("0123456789"), 1000)
	path := filepath.Join(t.TempDir(), "0001.mp4")
	if err := os.WriteFile(path+".part", body[:3000], 0o644); err != nil {
		t.Fatal(err)
	}
	var first, last [2]int64
	calls := 0
	got, err := resumeURL(context.Background(), videoServer(t, body, false).URL, nil, path, func(g, total int64) {
		if calls == 0 {
			first = [2]int64{g, total}
		}
		calls++
		last = [2]int64{g, total}
	})
	if err != nil || !got {
		t.Fatalf("got %v, err %v", got, err)
	}
	if first != [2]int64{3000, 10000} || last != [2]int64{10000, 10000} {
		t.Errorf("progress from %v to %v", first, last)
	}
	if b, _ := os.ReadFile(path); !bytes.Equal(b, body) {
		t.Errorf("file is %d bytes, not the body", len(b))
	}
	if _, err := os.Stat(path + ".part"); !os.IsNotExist(err) {
		t.Errorf("the part is still there: %v", err)
	}
}

func TestResumeURLStartsAgainWithoutRanges(t *testing.T) {
	body := bytes.Repeat([]byte("abcdefghij"), 500)
	path := filepath.Join(t.TempDir(), "0001.mp4")
	os.WriteFile(path+".part", []byte("stale data"), 0o644)
	if _, err := resumeURL(context.Background(), videoServer(t, body, true).URL, nil, path, func(int64, int64) {}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); !bytes.Equal(b, body) {
		t.Errorf("file is %d bytes, not the body", len(b))
	}
}

func TestResumeURLFinishesAWholePart(t *testing.T) {
	body := []byte("the whole video")
	path := filepath.Join(t.TempDir(), "0001.mp4")
	os.WriteFile(path+".part", body, 0o644)
	if _, err := resumeURL(context.Background(), videoServer(t, body, false).URL, nil, path, func(int64, int64) {}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); !bytes.Equal(b, body) {
		t.Errorf("file is %q", b)
	}
}

func TestContentRange(t *testing.T) {
	for _, c := range []struct {
		h           string
		start, size int64
		ok          bool
	}{
		{"bytes 100-199/1000", 100, 1000, true},
		{"bytes 0-0/409408844", 0, 409408844, true},
		{"bytes */1000", 0, 1000, true},
		{"bytes 5-9/*", 5, 0, true},
		{"", 0, 0, false},
	} {
		start, size, ok := contentRange(c.h)
		if start != c.start || size != c.size || ok != c.ok {
			t.Errorf("%q: %d %d %v", c.h, start, size, ok)
		}
	}
}
