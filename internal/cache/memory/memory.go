package memory

import (
	"sync"
	"time"

	"github.com/kkonst40/musicc/internal/model"
)

type cacheItem struct {
	value     *model.Info
	createdAt time.Time
}

type MemoryCache struct {
	data      map[int64]cacheItem
	mu        sync.RWMutex
	ttl       time.Duration
	done      chan struct{}
	closeOnce sync.Once
}

func New(ttl time.Duration) *MemoryCache {
	if ttl <= 0 {
		ttl = 2 * time.Minute
	}
	c := &MemoryCache{
		data: make(map[int64]cacheItem),
		ttl:  ttl,
		done: make(chan struct{}),
	}

	go c.startCleaner(ttl)
	return c
}

func (c *MemoryCache) startCleaner(ttl time.Duration) {
	interval := ttl
	if interval > time.Minute {
		interval = time.Minute
	}
	if interval < time.Second {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-c.done:
			return
		case <-ticker.C:
			c.mu.Lock()
			for k, v := range c.data {
				if time.Since(v.createdAt) > ttl {
					delete(c.data, k)
				}
			}
			c.mu.Unlock()
		}
	}
}

// Close stops the background cleaner goroutine.
func (c *MemoryCache) Close() {
	c.closeOnce.Do(func() {
		close(c.done)
	})
}

func (c *MemoryCache) Get(key int64) (*model.Info, error) {
	c.mu.RLock()
	val, ok := c.data[key]
	c.mu.RUnlock()

	if !ok || time.Since(val.createdAt) > c.ttl || val.value == nil {
		return nil, nil
	}

	copied := *val.value
	return &copied, nil
}

func (c *MemoryCache) Set(key int64, value *model.Info) error {
	if value == nil {
		return nil
	}
	copied := *value

	c.mu.Lock()
	defer c.mu.Unlock()

	c.data[key] = cacheItem{value: &copied, createdAt: time.Now()}
	return nil
}

func (c *MemoryCache) Delete(key int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.data, key)
	return nil
}
