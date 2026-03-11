package cache

import "github.com/kkonst40/musicc/internal/model"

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

func (c *TwoLevelCache) Get(key int64) (*model.Info, error) {
	val, err := c.l1.Get(key)
	if err != nil {
		return nil, err
	}

	if val != nil {
		return val, nil
	}

	val, err = c.l2.Get(key)
	if err != nil {
		return nil, err
	}

	if val == nil {
		return nil, nil
	}

	_ = c.l1.Set(key, val)

	return val, nil
}

func (c *TwoLevelCache) Set(key int64, value *model.Info) error {
	if err := c.l1.Set(key, value); err != nil {
		return err
	}

	if err := c.l2.Set(key, value); err != nil {
		return err
	}

	return nil
}

func (c *TwoLevelCache) Delete(key int64) error {

	if err := c.l1.Delete(key); err != nil {
		return err
	}

	if err := c.l2.Delete(key); err != nil {
		return err
	}

	return nil
}
