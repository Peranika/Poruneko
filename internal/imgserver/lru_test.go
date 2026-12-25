package imgserver

import (
	"testing"
	"time"
)

func TestByteLRU(t *testing.T) {
	c := newByteLRU(100, time.Hour)
	c.Put("a", make([]byte, 20), "webp")
	c.Put("b", make([]byte, 20), "webp")
	c.Put("c", make([]byte, 20), "webp")
	c.Get("a") // mark a as recently used
	c.Put("d", make([]byte, 20), "webp")
	c.Put("e", make([]byte, 20), "webp") // total 100 fits
	c.Put("f", make([]byte, 20), "webp") // exceeds it, so the oldest, b, is evicted
	if _, _, ok := c.Get("b"); ok {
		t.Error("b should be evicted")
	}
	for _, k := range []string{"a", "c", "d", "e", "f"} {
		if _, _, ok := c.Get(k); !ok {
			t.Errorf("%s should remain", k)
		}
	}
	c.Put("big", make([]byte, 60), "webp") // entries over 1/4 of the limit are not stored
	if _, _, ok := c.Get("big"); ok {
		t.Error("oversized entry should not be cached")
	}
}

// the pages are kept while the cache is used, let go once it is not, and it works again after that
func TestByteLRUReleasesWhenIdle(t *testing.T) {
	const idle = 300 * time.Millisecond
	c := newByteLRU(100, idle)
	c.Put("a", make([]byte, 20), "webp")
	c.Put("b", make([]byte, 20), "webp")
	for range 6 { // longer than idle in all
		time.Sleep(idle / 4)
		if _, _, ok := c.Get("a"); !ok {
			t.Fatal("released while in use")
		}
	}
	empty := func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return len(c.items) == 0 && c.ll.Len() == 0 && c.size == 0 && c.release == nil
	}
	for end := time.Now().Add(10 * time.Second); !empty(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("not released")
		}
	}
	c.Put("c", make([]byte, 20), "webp")
	if _, _, ok := c.Get("c"); !ok {
		t.Error("not kept after a release")
	}
}
