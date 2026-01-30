package api

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

type Info struct {
	Title  string `json:"title"`
	Artist string `json:"artist"`
}

type Cache interface {
	Get(key int64) (Info, bool)
	Set(key int64, val Info) error
	Delete(key int64)
}

type MemoryCache struct {
	data map[int64]Info
	mu   sync.Mutex
}

func NewMemoryCache() *MemoryCache {
	return &MemoryCache{
		data: make(map[int64]Info),
	}
}

func (c *MemoryCache) Get(key int64) (Info, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	res, ok := c.data[key]
	return res, ok
}

func (c *MemoryCache) Set(key int64, val Info) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.data[key] = val
	return nil
}

func (c *MemoryCache) Delete(key int64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.data, key)
}

type RedisCache struct {
	client   *redis.Client
	memCache *MemoryCache
}

func NewRedisCache(options *redis.Options) *RedisCache {
	return &RedisCache{
		client:   redis.NewClient(options),
		memCache: NewMemoryCache(),
	}
}

func (c *RedisCache) Get(key int64) (Info, bool) {
	ctx := context.Background()
	val, err := c.client.Get(ctx, fmt.Sprint(key)).Result()
	if err != nil {
		return Info{}, false
	}

	var info Info
	err = json.Unmarshal([]byte(val), &info)
	if err != nil {
		return Info{}, false
	}

	return info, true
}

func (c *RedisCache) Set(key int64, val Info) error {
	data, err := json.Marshal(val)
	if err != nil {
		return err
	}

	ctx := context.Background()
	err = c.client.Set(ctx, fmt.Sprint(key), data, 1*time.Hour).Err()
	if err != nil {
		return err
	}

	return nil
}

func (c *RedisCache) Delete(key int64) {
	ctx := context.Background()
	c.client.Del(ctx, fmt.Sprint(key))
}

var _ Cache = (*MemoryCache)(nil)
