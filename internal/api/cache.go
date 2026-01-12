package api

import "sync"

type C struct {
	Title  string
	Artist string
}

type Cache struct {
	Map map[int64]C
	mu  sync.Mutex
}

func (c *Cache) Get(key int64) (C, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	res, ok := c.Map[key]
	return res, ok
}

func (c *Cache) Add(key int64, val C) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.Map[key] = val
}

func (c *Cache) Delete(key int64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.Map, key)
}
