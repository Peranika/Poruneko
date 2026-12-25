package imgserver

import (
	"container/list"
	"sync"
	"time"
)

// byteLRU is an LRU cache limited by total size (holds prefetched page images). Once nothing has been read from it or
// put into it for idle, all of it is let go
type byteLRU struct {
	mu    sync.Mutex
	max   int
	size  int
	ll    *list.List
	items map[string]*list.Element

	idle    time.Duration
	used    time.Time   // the last Get or Put
	release *time.Timer // empties the cache when it is idle (nil when it is empty)
}

type lruEntry struct {
	key  string
	body []byte
	ext  string
}

func newByteLRU(maxBytes int, idle time.Duration) *byteLRU {
	return &byteLRU{max: maxBytes, idle: idle, ll: list.New(), items: map[string]*list.Element{}}
}

func (c *byteLRU) Get(key string) ([]byte, string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.used = time.Now()
	if e, ok := c.items[key]; ok {
		c.ll.MoveToFront(e)
		en := e.Value.(*lruEntry)
		return en.body, en.ext, true
	}
	return nil, "", false
}

func (c *byteLRU) Put(key string, body []byte, ext string) {
	if len(body) > c.max/4 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.used = time.Now()
	if c.release == nil {
		c.release = time.AfterFunc(c.idle, c.releaseIdle)
	}
	if e, ok := c.items[key]; ok {
		c.size -= len(e.Value.(*lruEntry).body)
		c.ll.Remove(e)
		delete(c.items, key)
	}
	c.items[key] = c.ll.PushFront(&lruEntry{key, body, ext})
	c.size += len(body)
	for c.size > c.max {
		last := c.ll.Back()
		en := last.Value.(*lruEntry)
		c.size -= len(en.body)
		c.ll.Remove(last)
		delete(c.items, en.key)
	}
}

// releaseIdle empties the cache if it has been idle, or comes again when it would be
func (c *byteLRU) releaseIdle() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if left := c.idle - time.Since(c.used); left > 0 {
		c.release = time.AfterFunc(left, c.releaseIdle)
		return
	}
	c.release = nil
	c.size = 0
	c.ll.Init()
	clear(c.items)
}
