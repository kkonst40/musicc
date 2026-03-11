package redis

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/kkonst40/musicc/internal/model"
	"github.com/redis/go-redis/v9"
)

type RedisCache struct {
	client *redis.Client
}

func New(client *redis.Client) *RedisCache {
	return &RedisCache{client: client}
}

func (c *RedisCache) Get(key int64) (*model.Info, error) {
	ctx := context.Background()

	val, err := c.client.Get(ctx, strconv.FormatInt(key, 10)).Result()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var info model.Info
	err = json.Unmarshal([]byte(val), &info)
	if err != nil {
		return nil, err
	}

	return &info, nil
}

func (c *RedisCache) Set(key int64, value *model.Info) error {
	ctx := context.Background()

	bytes, err := json.Marshal(value)
	if err != nil {
		return err
	}

	return c.client.Set(ctx, strconv.FormatInt(key, 10), bytes, 0).Err()
}

func (c *RedisCache) Delete(key int64) error {
	ctx := context.Background()
	return c.client.Del(ctx, strconv.FormatInt(key, 10)).Err()
}
