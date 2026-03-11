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
	data map[int64]cacheItem
	mu   sync.RWMutex
}

func New(ttl time.Duration) *MemoryCache {
	c := &MemoryCache{
		data: make(map[int64]cacheItem),
	}

	go c.startCleaner(ttl)
	return c
}

func (c *MemoryCache) startCleaner(ttl time.Duration) {
	ticker := time.NewTicker(1 * time.Minute)

	for range ticker.C {
		c.mu.Lock()
		for k, v := range c.data {
			if time.Since(v.createdAt) > ttl {
				delete(c.data, k)
			}
		}
		c.mu.Unlock()
	}
}

func (c *MemoryCache) Get(key int64) (*model.Info, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	val, ok := c.data[key]
	if !ok {
		return nil, nil
	}

	return val.value, nil
}

func (c *MemoryCache) Set(key int64, value *model.Info) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.data[key] = cacheItem{value: value, createdAt: time.Now()}
	return nil
}

func (c *MemoryCache) Delete(key int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.data, key)
	return nil
}
