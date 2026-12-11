// Package permission 提供对接 yudao-cloud system 权限 RPC 的校验中间件与本地缓存。
package permission

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/go-kratos/kratos/v3/middleware"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/middleware/loginuser"
)

// Checker 权限校验接口，*rpc/system.Client 直接满足该接口。
type Checker interface {
	HasAnyPermissions(ctx context.Context, userID int64, permissions ...string) (bool, error)
	HasAnyRoles(ctx context.Context, userID int64, roles ...string) (bool, error)
}

type cacheEntry struct {
	allow     bool
	expiresAt time.Time
}

// CachedChecker 为 Checker 加上按 userID + 权限/角色集合的本地 TTL 缓存，避免高频 RPC。
type CachedChecker struct {
	delegate Checker
	ttl      time.Duration
	now      func() time.Time

	mu    sync.RWMutex
	items map[string]cacheEntry
}

// CacheOption 配置 CachedChecker。
type CacheOption func(*CachedChecker)

// WithCacheTTL 设置本地缓存有效期，默认 1 分钟；<=0 表示禁用缓存。
func WithCacheTTL(d time.Duration) CacheOption {
	return func(c *CachedChecker) { c.ttl = d }
}

func withNow(fn func() time.Time) CacheOption {
	return func(c *CachedChecker) { c.now = fn }
}

// NewCachedChecker 包装 Checker，默认缓存 1 分钟（对齐 Java SecurityFrameworkServiceImpl）。
func NewCachedChecker(delegate Checker, opts ...CacheOption) *CachedChecker {
	c := &CachedChecker{
		delegate: delegate,
		ttl:      time.Minute,
		now:      time.Now,
		items:    make(map[string]cacheEntry),
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

func (c *CachedChecker) HasAnyPermissions(ctx context.Context, userID int64, permissions ...string) (bool, error) {
	return c.getOrLoad(ctx, "p", userID, permissions, c.delegate.HasAnyPermissions)
}

func (c *CachedChecker) HasAnyRoles(ctx context.Context, userID int64, roles ...string) (bool, error) {
	return c.getOrLoad(ctx, "r", userID, roles, c.delegate.HasAnyRoles)
}

func (c *CachedChecker) getOrLoad(
	ctx context.Context,
	kind string,
	userID int64,
	keys []string,
	loader func(context.Context, int64, ...string) (bool, error),
) (bool, error) {
	if c.ttl <= 0 {
		return loader(ctx, userID, keys...)
	}
	cacheKey := fmt.Sprintf("%s:%d:%s", kind, userID, strings.Join(keys, "\x00"))
	now := c.now()

	c.mu.RLock()
	e, ok := c.items[cacheKey]
	c.mu.RUnlock()
	if ok && now.Before(e.expiresAt) {
		return e.allow, nil
	}

	allow, err := loader(ctx, userID, keys...)
	if err != nil {
		return false, err
	}

	c.mu.Lock()
	c.items[cacheKey] = cacheEntry{allow: allow, expiresAt: now.Add(c.ttl)}
	c.mu.Unlock()
	return allow, nil
}

// RequirePermissions 要求当前登录用户拥有 permissions 中的任意一个，否则未登录返回 401、无权限返回 403。
func RequirePermissions(checker Checker, permissions ...string) middleware.Middleware {
	return require(func(ctx context.Context, userID int64) (bool, error) {
		return checker.HasAnyPermissions(ctx, userID, permissions...)
	})
}

// RequireRoles 要求当前登录用户拥有 roles 中的任意一个，否则未登录返回 401、无权限返回 403。
func RequireRoles(checker Checker, roles ...string) middleware.Middleware {
	return require(func(ctx context.Context, userID int64) (bool, error) {
		return checker.HasAnyRoles(ctx, userID, roles...)
	})
}

func require(fn func(context.Context, int64) (bool, error)) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			u, ok := loginuser.FromContext(ctx)
			if !ok {
				return nil, contract.NewServiceError(contract.Unauthorized)
			}
			allow, err := fn(ctx, int64(u.ID))
			if err != nil {
				return nil, err
			}
			if !allow {
				return nil, contract.NewServiceError(contract.Forbidden)
			}
			return next(ctx, req)
		}
	}
}
