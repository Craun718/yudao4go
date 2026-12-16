// Package loginuser 提供从 Kratos 入站请求头解析 yudao 网关注入的 login-user 的中间件与上下文辅助函数。
package loginuser

import (
	"context"
	"time"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"

	"github.com/Craun718/yudao4go/contract"
)

type ctxKey struct{}

// WithUser 把登录用户写入 context。
func WithUser(ctx context.Context, user *contract.LoginUser) context.Context {
	if user == nil {
		return ctx
	}
	return context.WithValue(ctx, ctxKey{}, user)
}

// FromContext 从 context 读取登录用户。
func FromContext(ctx context.Context) (*contract.LoginUser, bool) {
	if ctx == nil {
		return nil, false
	}
	u, ok := ctx.Value(ctxKey{}).(*contract.LoginUser)
	return u, ok && u != nil
}

// UserID 返回当前登录用户 ID；未登录返回 0。
func UserID(ctx context.Context) int64 {
	if u, ok := FromContext(ctx); ok {
		return int64(u.ID)
	}
	return 0
}

// UserType 返回当前登录用户类型；未登录返回 0。
func UserType(ctx context.Context) int {
	if u, ok := FromContext(ctx); ok {
		return u.UserType
	}
	return 0
}

// Option 配置 Server 中间件。
type Option func(*options)

type options struct {
	checkExpiry bool
	now         func() time.Time
}

// WithCheckExpiry 控制是否校验 LoginUser.ExpiresTime（默认 true：已过期则视为未登录）。
func WithCheckExpiry(check bool) Option {
	return func(o *options) { o.checkExpiry = check }
}

func withNow(fn func() time.Time) Option {
	return func(o *options) { o.now = fn }
}

// Server 解析请求头中的 login-user（URL 编码的 JSON）并写入 context。
// 请求头为空时直接放行（对齐 yudao-cloud：是否强制登录由 RequireLogin 中间件或业务决定）；
// 请求头存在但格式非法时返回 401。
func Server(opts ...Option) middleware.Middleware {
	o := options{checkExpiry: true, now: time.Now}
	for _, opt := range opts {
		opt(&o)
	}
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			tr, ok := transport.FromServerContext(ctx)
			if !ok {
				return next(ctx, req)
			}
			raw := tr.RequestHeader().Get(contract.HeaderLoginUser)
			if raw == "" {
				return next(ctx, req)
			}
			user, err := contract.DecodeLoginUserHeader(raw)
			if err != nil {
				return nil, contract.NewServiceError(contract.Unauthorized)
			}
			if user != nil {
				if o.checkExpiry && user.ExpiresTime != nil && o.now().After(user.ExpiresTime.Time) {
					return next(ctx, req)
				}
				ctx = WithUser(ctx, user)
			}
			return next(ctx, req)
		}
	}
}

// RequireLogin 要求当前请求必须已登录，否则返回 401（contract.Unauthorized）。
// 通常配合 Kratos selector.Server(...).Match(...) 跳过登录/公开接口。
func RequireLogin() middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			if _, ok := FromContext(ctx); !ok {
				return nil, contract.NewServiceError(contract.Unauthorized)
			}
			return next(ctx, req)
		}
	}
}

// RequireUserType 要求当前请求已登录且用户类型匹配。
// 在 Server 之后使用。未登录返回 401，类型不匹配返回 403。
func RequireUserType(userType int) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			user, ok := FromContext(ctx)
			if !ok {
				return nil, contract.NewServiceError(contract.Unauthorized)
			}
			if user.UserType != userType {
				return nil, contract.NewServiceError(contract.Forbidden)
			}
			return next(ctx, req)
		}
	}
}
