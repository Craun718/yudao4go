// Package cache 提供与 yudao-cloud TenantRedisCacheManager 一致的多租户缓存 Key 构造规则。
// 不绑定具体 Redis 客户端，业务层可配合任意 Redis SDK 使用。
package cache

import (
	"context"
	"strconv"
	"strings"

	"github.com/Craun718/yudao4go/tenant"
)

// KeyBuilder 按多租户规则生成缓存 Key。
type KeyBuilder struct {
	ignorePrefixes map[string]struct{}
	sep            string
}

// Option 配置 KeyBuilder。
type Option func(*KeyBuilder)

// WithIgnorePrefixes 设置忽略多租户的缓存前缀/名称（例如全局字典 "dict_data"）。
func WithIgnorePrefixes(prefixes ...string) Option {
	return func(b *KeyBuilder) {
		for _, p := range prefixes {
			if p != "" {
				b.ignorePrefixes[p] = struct{}{}
			}
		}
	}
}

// WithSeparator 自定义分隔符，默认 ":"。
func WithSeparator(sep string) Option {
	return func(b *KeyBuilder) {
		if sep != "" {
			b.sep = sep
		}
	}
}

// NewKeyBuilder 创建租户感知的 KeyBuilder。
func NewKeyBuilder(opts ...Option) *KeyBuilder {
	b := &KeyBuilder{
		ignorePrefixes: make(map[string]struct{}),
		sep:            ":",
	}
	for _, o := range opts {
		o(b)
	}
	return b
}

// Key 生成带租户隔离的缓存 Key：
//   - 默认格式："<prefix>:<parts...>:<tenantId>"（若无 parts 则 "<prefix>:<tenantId>"）；
//   - 当 ctx 标记 tenant.IsIgnore、未设置租户、或 prefix 命中 IgnorePrefixes 时，不拼接租户后缀。
func (b *KeyBuilder) Key(ctx context.Context, prefix string, parts ...string) string {
	segs := make([]string, 0, 2+len(parts))
	if prefix != "" {
		segs = append(segs, prefix)
	}
	for _, p := range parts {
		if p != "" {
			segs = append(segs, p)
		}
	}
	if !b.shouldIgnore(ctx, prefix) {
		if tid, ok := tenant.TenantID(ctx); ok {
			segs = append(segs, strconv.FormatInt(tid, 10))
		}
	}
	return strings.Join(segs, b.sep)
}

func (b *KeyBuilder) shouldIgnore(ctx context.Context, prefix string) bool {
	if tenant.IsIgnore(ctx) {
		return true
	}
	_, ok := b.ignorePrefixes[prefix]
	return ok
}
