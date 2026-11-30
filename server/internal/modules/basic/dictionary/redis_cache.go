package dictionary

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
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

func versionKey(tenantID int64) string {
	return "dict:version:" + strconv.FormatInt(tenantID, 10)
}

func cacheKey(tenantID int64, code, version string) string {
	return "dict:items:" + strconv.FormatInt(tenantID, 10) + ":" + version + ":" + code
}

func (c *RedisCache) Version(ctx context.Context, tenantID int64) (string, error) {
	key := versionKey(tenantID)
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

func (c *RedisCache) Get(ctx context.Context, tenantID int64, code, version string) ([]Item, bool) {
	cached, err := c.client.Get(ctx, cacheKey(tenantID, code, version)).Bytes()
	if err != nil {
		return nil, false
	}
	var items []Item
	if json.Unmarshal(cached, &items) != nil {
		return nil, false
	}
	return items, true
}

func (c *RedisCache) Set(ctx context.Context, tenantID int64, code, version string, items []Item, ttl time.Duration) {
	if payload, err := json.Marshal(items); err == nil {
		_ = c.client.Set(ctx, cacheKey(tenantID, code, version), payload, ttl).Err()
	}
}

func (c *RedisCache) Invalidate(ctx context.Context, tenantID int64) error {
	if err := c.client.Set(ctx, versionKey(tenantID), uuid.NewString(), cacheTTL).Err(); err != nil {
		if c.metrics != nil {
			c.metrics.DictInvalidationFailed()
		}
		return fmt.Errorf("advance dictionary cache version: %w", err)
	}
	return nil
}
