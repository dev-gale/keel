package dictionary

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type InvalidationMetrics interface {
	DictInvalidationFailed()
}

// RedisCache stores dictionary projections in Redis with a short TTL.
type RedisCache struct {
	client  *redis.Client
	metrics InvalidationMetrics
}

func NewRedisCache(client *redis.Client, metrics InvalidationMetrics) *RedisCache {
	return &RedisCache{client: client, metrics: metrics}
}

func versionKey() string {
	return "dict:version"
}

func cacheKey(code, version string) string {
	return "dict:items:" + version + ":" + code
}

func (c *RedisCache) Version(ctx context.Context) (string, error) {
	key := versionKey()
	version, err := c.client.Get(ctx, key).Result()
	if err != redis.Nil {
		return version, err
	}
	// A fresh token keeps older projections unreachable even after eviction or expiry.
	version = uuid.NewString()
	created, err := c.client.SetNX(ctx, key, version, cacheTTL).Result()
	if err != nil || created {
		return version, err
	}
	return c.client.Get(ctx, key).Result()
}

func (c *RedisCache) Get(ctx context.Context, code, version string) ([]Item, bool) {
	cached, err := c.client.Get(ctx, cacheKey(code, version)).Bytes()
	if err != nil {
		return nil, false
	}
	var items []Item
	if json.Unmarshal(cached, &items) != nil {
		return nil, false
	}
	return items, true
}

func (c *RedisCache) Set(ctx context.Context, code, version string, items []Item, ttl time.Duration) {
	if payload, err := json.Marshal(items); err == nil {
		_ = c.client.Set(ctx, cacheKey(code, version), payload, ttl).Err()
	}
}

func (c *RedisCache) Invalidate(ctx context.Context) error {
	if err := c.client.Set(ctx, versionKey(), uuid.NewString(), cacheTTL).Err(); err != nil {
		if c.metrics != nil {
			c.metrics.DictInvalidationFailed()
		}
		return fmt.Errorf("advance dictionary cache version: %w", err)
	}
	return nil
}
