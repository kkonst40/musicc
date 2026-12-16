package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/kkonst40/musicc/internal/model"
	"github.com/redis/go-redis/v9"
)

const (
	keyPrefix  = "musicc:user:"
	opTimeout  = 3 * time.Second
	defaultTTL = 24 * time.Hour
)

type RedisCache struct {
	client *redis.Client
	ttl    time.Duration
}

func New(client *redis.Client, ttl time.Duration) *RedisCache {
	if ttl <= 0 {
		ttl = defaultTTL
	}
	return &RedisCache{client: client, ttl: ttl}
}

func cacheKey(key int64) string {
	return keyPrefix + strconv.FormatInt(key, 10)
}

func opContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), opTimeout)
}

func (c *RedisCache) Get(key int64) (*model.Info, error) {
	ctx, cancel := opContext()
	defer cancel()

	val, err := c.client.Get(ctx, cacheKey(key)).Result()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var info model.Info
	if err := json.Unmarshal([]byte(val), &info); err != nil {
		return nil, fmt.Errorf("failed to unmarshal cached value: %w", err)
	}

	return &info, nil
}

func (c *RedisCache) Set(key int64, value *model.Info) error {
	ctx, cancel := opContext()
	defer cancel()

	data, err := json.Marshal(value)
	if err != nil {
		return err
	}

	return c.client.Set(ctx, cacheKey(key), data, c.ttl).Err()
}

func (c *RedisCache) Delete(key int64) error {
	ctx, cancel := opContext()
	defer cancel()

	return c.client.Del(ctx, cacheKey(key)).Err()
}
