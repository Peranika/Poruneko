package netx

import (
	"strconv"
	"testing"
	"time"
)

func (c *Cache[V]) state() (n, size int, sweeping bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) != c.ll.Len() {
		panic("the map and the list differ")
	}
	return len(c.m), c.size, c.sweeper != nil
}

// expired entries go without anyone asking for them, and the cache works again after that
func TestCacheSweepsExpired(t *testing.T) {
	c := NewSizedCache(100*time.Millisecond, 100, 1<<20, func(b []byte) int { return len(b) })
	for round := range 2 {
		for i := range 10 {
			c.Set(strconv.Itoa(i), make([]byte, 10))
		}
		if n, size, _ := c.state(); n != 10 || size != 100 {
			t.Fatalf("round %d: %d entries, %d bytes", round, n, size)
		}
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			n, size, sweeping := c.state()
			if n == 0 && size == 0 && !sweeping {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("round %d: %d entries, %d bytes left", round, n, size)
			}
		}
	}
}

// the oldest entries go when there are too many or they are too large; setting one again makes it the newest
func TestCacheLimits(t *testing.T) {
	has := func(c *Cache[[]byte], want string) {
		t.Helper()
		got := ""
		for _, k := range []string{"a", "b", "c", "d"} {
			if _, ok := c.Get(k); ok {
				got += k
			}
		}
		if got != want {
			t.Errorf("kept %q, want %q", got, want)
		}
	}
	c := NewCache[[]byte](time.Hour, 3)
	for _, k := range []string{"a", "b", "c", "a", "d"} {
		c.Set(k, nil)
	}
	has(c, "acd")

	s := NewSizedCache(time.Hour, 100, 100, func(b []byte) int { return len(b) })
	s.Set("a", make([]byte, 40))
	s.Set("b", make([]byte, 40))
	s.Set("c", make([]byte, 40))
	has(s, "bc")
	s.Set("b", make([]byte, 10)) // its old size no longer counts
	s.Set("a", make([]byte, 50))
	has(s, "abc")
	s.Delete("c")
	if _, size, _ := s.state(); size != 60 {
		t.Errorf("size %d", size)
	}
	s.Set("d", make([]byte, 500)) // over the limit alone: kept, being the newest
	has(s, "d")
}
