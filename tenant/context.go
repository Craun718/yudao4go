// Package tenant 提供 yudao-cloud 多租户上下文传播、临时切换/忽略与租户合法性校验。
package tenant

import (
	"context"
	"errors"
	"strconv"

	"github.com/go-kratos/kratos/v3/transport"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/rpc"
)

// ErrMissingTenantID 当上下文中既没有租户编号也没有开启忽略标记时返回。
var ErrMissingTenantID = errors.New("tenant: tenant id is missing in context")

type (
	tenantIDKey      struct{}
	visitTenantIDKey struct{}
	ignoreKey        struct{}
)

// WithTenantID 把租户编号写入 context。
func WithTenantID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, tenantIDKey{}, id)
}

// TenantID 从 context 读取租户编号。
func TenantID(ctx context.Context) (int64, bool) {
	if ctx == nil {
		return 0, false
	}
	id, ok := ctx.Value(tenantIDKey{}).(int64)
	return id, ok && id > 0
}

// RequiredTenantID 获取必须存在的租户编号；缺失时返回 ErrMissingTenantID。
func RequiredTenantID(ctx context.Context) (int64, error) {
	if id, ok := TenantID(ctx); ok {
		return id, nil
	}
	return 0, ErrMissingTenantID
}

// WithVisitTenantID 记录管理员切换访问的租户编号。
func WithVisitTenantID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, visitTenantIDKey{}, id)
}

// VisitTenantID 读取管理员切换访问的租户编号。
func VisitTenantID(ctx context.Context) (int64, bool) {
	if ctx == nil {
		return 0, false
	}
	id, ok := ctx.Value(visitTenantIDKey{}).(int64)
	return id, ok && id > 0
}

// WithIgnore 设置是否在当前上下文中忽略多租户隔离。
func WithIgnore(ctx context.Context, ignore bool) context.Context {
	return context.WithValue(ctx, ignoreKey{}, ignore)
}

// IsIgnore 判断当前上下文是否忽略多租户隔离。
func IsIgnore(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(ignoreKey{}).(bool)
	return v
}

// RunIgnore 在忽略多租户的上下文中执行 fn（对应 Java TenantUtils.executeIgnore）。
func RunIgnore(ctx context.Context, fn func(context.Context) error) error {
	return fn(WithIgnore(ctx, true))
}

// RunAs 以指定租户编号执行 fn，并确保不处于忽略状态（对应 Java TenantUtils.execute）。
func RunAs(ctx context.Context, tenantID int64, fn func(context.Context) error) error {
	c := WithIgnore(WithTenantID(ctx, tenantID), false)
	return fn(c)
}

// HeaderInjector 返回可传给 rpc.WithHeaderInjector 的注入器，把上下文中的 tenant-id 与 visit-tenant-id 写入出站请求。
func HeaderInjector() rpc.HeaderInjector {
	return func(ctx context.Context, h transport.Header) {
		if id, ok := TenantID(ctx); ok {
			h.Set(contract.HeaderTenantID, strconv.FormatInt(id, 10))
		}
		if vid, ok := VisitTenantID(ctx); ok {
			h.Set(contract.HeaderVisitTenantID, strconv.FormatInt(vid, 10))
		}
	}
}
