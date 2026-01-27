package api

import "sync"

type Info struct {
	Title  string
	Artist string
}

type Cache struct {
	data map[int64]Info
	mu   sync.Mutex
}

func (c *Cache) Get(key int64) (Info, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	res, ok := c.data[key]
	return res, ok
}

func (c *Cache) Add(key int64, val Info) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.data[key] = val
}

func (c *Cache) Delete(key int64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.data, key)
}
