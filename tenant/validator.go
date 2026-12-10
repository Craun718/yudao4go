package tenant

import (
	"context"
	"sync"
	"time"
)

// Validator 校验租户是否合法，并可获取全部租户编号（用于定时任务等遍历场景）。
type Validator interface {
	ValidTenant(ctx context.Context, id int64) error
	TenantIDList(ctx context.Context) ([]int64, error)
}

// SystemAPI 对应 *rpc/system.Client 的子集。
type SystemAPI interface {
	ValidTenant(ctx context.Context, id int64) error
	GetTenantIDList(ctx context.Context) ([]int64, error)
}

type validEntry struct {
	err       error
	expiresAt time.Time
}

type listEntry struct {
	ids       []int64
	expiresAt time.Time
}

// CachedValidator 基于 SystemAPI 实现租户校验，带本地 TTL 缓存（默认 1 分钟，对齐 Java TenantFrameworkServiceImpl）。
type CachedValidator struct {
	api SystemAPI
	ttl time.Duration
	now func() time.Time

	mu     sync.RWMutex
	valids map[int64]validEntry
	list   *listEntry
}

// ValidatorOption 配置 CachedValidator。
type ValidatorOption func(*CachedValidator)

// WithCacheTTL 设置本地缓存 TTL，默认 1 分钟；<=0 表示禁用缓存。
func WithCacheTTL(d time.Duration) ValidatorOption {
	return func(v *CachedValidator) { v.ttl = d }
}

func withNow(fn func() time.Time) ValidatorOption {
	return func(v *CachedValidator) { v.now = fn }
}

// NewCachedValidator 创建带本地缓存的租户校验器。
func NewCachedValidator(api SystemAPI, opts ...ValidatorOption) *CachedValidator {
	v := &CachedValidator{
		api:    api,
		ttl:    time.Minute,
		now:    time.Now,
		valids: make(map[int64]validEntry),
	}
	for _, o := range opts {
		o(v)
	}
	return v
}

// ValidTenant 校验租户合法性；未命中缓存时调用远程 SystemAPI。
func (v *CachedValidator) ValidTenant(ctx context.Context, id int64) error {
	if v.ttl <= 0 {
		return v.api.ValidTenant(ctx, id)
	}
	now := v.now()
	v.mu.RLock()
	e, ok := v.valids[id]
	v.mu.RUnlock()
	if ok && now.Before(e.expiresAt) {
		return e.err
	}

	err := v.api.ValidTenant(ctx, id)
	v.mu.Lock()
	v.valids[id] = validEntry{err: err, expiresAt: now.Add(v.ttl)}
	v.mu.Unlock()
	return err
}

// TenantIDList 返回所有租户编号列表。
func (v *CachedValidator) TenantIDList(ctx context.Context) ([]int64, error) {
	if v.ttl <= 0 {
		return v.api.GetTenantIDList(ctx)
	}
	now := v.now()
	v.mu.RLock()
	l := v.list
	v.mu.RUnlock()
	if l != nil && now.Before(l.expiresAt) {
		out := make([]int64, len(l.ids))
		copy(out, l.ids)
		return out, nil
	}

	ids, err := v.api.GetTenantIDList(ctx)
	if err != nil {
		return nil, err
	}
	stored := make([]int64, len(ids))
	copy(stored, ids)
	v.mu.Lock()
	v.list = &listEntry{ids: stored, expiresAt: now.Add(v.ttl)}
	v.mu.Unlock()
	return ids, nil
}
