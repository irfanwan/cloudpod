package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// Store abstracts JSON caching and distributed rate limiting so services stay decoupled.
type Store interface {
	Ping(ctx context.Context) error
	GetJSON(ctx context.Context, key string, dst any) bool
	SetJSON(ctx context.Context, key string, val any, ttl time.Duration)
	AllowRateLimit(ctx context.Context, key string, maxRequests int, window time.Duration) (bool, error)
	Close() error
}

// RedisClient wraps go-redis/v9 with short timeouts and graceful error handling.
type RedisClient struct {
	rdb *redis.Client
}

func NewRedisClient(ctx context.Context, addr string) (*RedisClient, error) {
	cleanAddr := strings.TrimSpace(addr)
	if cleanAddr == "" {
		return nil, fmt.Errorf("redis addr is empty")
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:         cleanAddr,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  1 * time.Second,
		WriteTimeout: 1 * time.Second,
	})

	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("ping redis %s: %w", cleanAddr, err)
	}

	return &RedisClient{rdb: rdb}, nil
}

func (c *RedisClient) Ping(ctx context.Context) error {
	if c == nil || c.rdb == nil {
		return fmt.Errorf("redis not initialized")
	}
	return c.rdb.Ping(ctx).Err()
}

func (c *RedisClient) GetJSON(ctx context.Context, key string, dst any) bool {
	if c == nil || c.rdb == nil {
		return false
	}
	raw, err := c.rdb.Get(ctx, key).Bytes()
	if err != nil {
		return false
	}
	return json.Unmarshal(raw, dst) == nil
}

func (c *RedisClient) SetJSON(ctx context.Context, key string, val any, ttl time.Duration) {
	if c == nil || c.rdb == nil {
		return
	}
	raw, err := json.Marshal(val)
	if err != nil {
		return
	}
	_ = c.rdb.Set(ctx, key, raw, ttl).Err()
}

// AllowRateLimit increments a fixed-window counter in Redis and sets TTL on first hit.
func (c *RedisClient) AllowRateLimit(ctx context.Context, key string, maxRequests int, window time.Duration) (bool, error) {
	if c == nil || c.rdb == nil {
		return true, fmt.Errorf("redis not initialized")
	}
	count, err := c.rdb.Incr(ctx, key).Result()
	if err != nil {
		return true, err
	}
	if count == 1 {
		_ = c.rdb.Expire(ctx, key, window).Err()
	}
	return count <= int64(maxRequests), nil
}

func (c *RedisClient) Close() error {
	if c == nil || c.rdb == nil {
		return nil
	}
	return c.rdb.Close()
}
