// Package redis 提供 Redis 单机连接和租户感知的 JSON 缓存。
package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/Craun718/yudao4go/cache"
)

// ErrMiss 表示缓存键不存在或已过期。
const ErrMiss = goredis.Nil

// Client 封装单机 Redis 客户端及租户 Key 构造规则。
type Client struct {
	*goredis.Client
	keys *cache.KeyBuilder
}

// Open 创建客户端并检查连接。调用方负责 Close。
func Open(ctx context.Context, opts goredis.Options, keyOptions ...cache.Option) (*Client, error) {
	client := goredis.NewClient(&opts)
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("redis: ping: %w", err)
	}
	return &Client{Client: client, keys: cache.NewKeyBuilder(keyOptions...)}, nil
}

// SetJSON 按租户 Key 保存 JSON。TTL 为零时长期保存。
func (c *Client) SetJSON(ctx context.Context, prefix string, value any, ttl time.Duration, parts ...string) error {
	if ttl < 0 {
		return fmt.Errorf("redis: JSON cache TTL must be non-negative, got %s", ttl)
	}
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("redis: encode JSON: %w", err)
	}
	return c.Set(ctx, c.keys.Key(ctx, prefix, parts...), data, ttl).Err()
}

// GetJSON 按租户 Key 读取 JSON 到 dst，未命中时返回 ErrMiss。
func (c *Client) GetJSON(ctx context.Context, prefix string, dst any, parts ...string) error {
	data, err := c.Get(ctx, c.keys.Key(ctx, prefix, parts...)).Bytes()
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("redis: decode JSON: %w", err)
	}
	return nil
}
