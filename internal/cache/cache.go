package cache

import (
	"log/slog"

	"github.com/kkonst40/musicc/internal/model"
)

type Cache interface {
	Get(key int64) (*model.Info, error)
	Set(key int64, value *model.Info) error
	Delete(key int64) error
}

type TwoLevelCache struct {
	l1 Cache
	l2 Cache
}

func NewTwoLevelCache(l1 Cache, l2 Cache) *TwoLevelCache {
	return &TwoLevelCache{
		l1: l1,
		l2: l2,
	}
}

// L1 is the primary cache; L2 (Redis) is best-effort: its failures are logged
// and do not break the operation.
func (c *TwoLevelCache) Get(key int64) (*model.Info, error) {
	val, err := c.l1.Get(key)
	if err != nil {
		slog.Warn("L1 cache get failed", "key", key, "error", err)
	} else if val != nil {
		return val, nil
	}

	val, err = c.l2.Get(key)
	if err != nil {
		slog.Warn("L2 cache get failed", "key", key, "error", err)
		return nil, nil
	}
	if val == nil {
		return nil, nil
	}

	if err := c.l1.Set(key, val); err != nil {
		slog.Warn("L1 cache set failed", "key", key, "error", err)
	}

	return val, nil
}

func (c *TwoLevelCache) Set(key int64, value *model.Info) error {
	var l1Err error
	if err := c.l1.Set(key, value); err != nil {
		slog.Warn("L1 cache set failed", "key", key, "error", err)
		l1Err = err
	}
	if err := c.l2.Set(key, value); err != nil {
		slog.Warn("L2 cache set failed", "key", key, "error", err)
	}
	return l1Err
}

func (c *TwoLevelCache) Delete(key int64) error {
	var l1Err error
	if err := c.l1.Delete(key); err != nil {
		slog.Warn("L1 cache delete failed", "key", key, "error", err)
		l1Err = err
	}
	if err := c.l2.Delete(key); err != nil {
		slog.Warn("L2 cache delete failed", "key", key, "error", err)
	}
	return l1Err
}
