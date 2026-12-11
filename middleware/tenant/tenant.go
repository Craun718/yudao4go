// Package tenant 提供对接 yudao-cloud 多租户规范的 Kratos 服务端中间件，
// 对齐 Java 侧 TenantContextWebFilter、TenantSecurityWebFilter 与 TenantVisitContextInterceptor。
package tenant

import (
	"context"
	"path"
	"strconv"
	"strings"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	khttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/middleware/loginuser"
	"github.com/Craun718/yudao4go/middleware/permission"
	"github.com/Craun718/yudao4go/tenant"
)

const visitTenantPermission = "system:tenant:visit"

// Option 配置多租户中间件。
type Option func(*options)

type options struct {
	enabled         bool
	validator       tenant.Validator
	permChecker     permission.Checker
	ignoreURLs      []string
	ignoreVisitURLs []string
}

// WithEnabled 控制是否启用多租户中间件（默认 true；false 时直接放行并标记 Ignore）。
func WithEnabled(enabled bool) Option {
	return func(o *options) { o.enabled = enabled }
}

// WithValidator 注入租户合法性校验器（通常为 *tenant.CachedValidator）。
func WithValidator(v tenant.Validator) Option {
	return func(o *options) { o.validator = v }
}

// WithVisitPermissionChecker 注入校验 "system:tenant:visit" 权限的检查器。
// 未设置时，携带跨租户 visit-tenant-id 的请求将被拒绝（403）。
func WithVisitPermissionChecker(c permission.Checker) Option {
	return func(o *options) { o.permChecker = c }
}

// WithIgnoreURLs 设置无需传递 tenant-id 的路径模式（支持 path.Match 通配符或前缀 /*）。
func WithIgnoreURLs(patterns ...string) Option {
	return func(o *options) { o.ignoreURLs = append(o.ignoreURLs, patterns...) }
}

// WithIgnoreVisitURLs 设置忽略 visit-tenant-id 切换的路径模式。
func WithIgnoreVisitURLs(patterns ...string) Option {
	return func(o *options) { o.ignoreVisitURLs = append(o.ignoreVisitURLs, patterns...) }
}

// Server 返回 Kratos 多租户服务端中间件，应置于 loginuser.Server() 之后执行。
func Server(opts ...Option) middleware.Middleware {
	o := options{enabled: true}
	for _, opt := range opts {
		opt(&o)
	}
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			if !o.enabled {
				return next(tenant.WithIgnore(ctx, true), req)
			}

			tr, ok := transport.FromServerContext(ctx)
			if !ok {
				return next(ctx, req)
			}
			hdr := tr.RequestHeader()
			reqPath := requestPath(tr)

			tenantID, err := parseOptionalID(hdr.Get(contract.HeaderTenantID))
			if err != nil {
				return nil, contract.NewServiceError(contract.ErrorCode{
					Code: contract.BadRequest.Code,
					Msg:  "请求的租户标识格式不正确",
				})
			}

			// 1. 已登录用户：补全或校验越权。
			user, hasUser := loginuser.FromContext(ctx)
			if hasUser {
				if tenantID == 0 {
					tenantID = int64(user.TenantID)
				} else if tenantID != int64(user.TenantID) {
					return nil, contract.NewServiceError(contract.ErrorCode{
						Code: contract.Forbidden.Code,
						Msg:  "您无权访问该租户的数据",
					})
				}
			}

			if tenantID > 0 {
				ctx = tenant.WithTenantID(ctx, tenantID)
			}

			// 2. 非忽略 URL：必须有租户且通过合法性校验。
			if !matchAny(reqPath, o.ignoreURLs) {
				if tenantID == 0 {
					return nil, contract.NewServiceError(contract.ErrorCode{
						Code: contract.BadRequest.Code,
						Msg:  "请求的租户标识未传递，请进行排查",
					})
				}
				if o.validator != nil {
					if err := o.validator.ValidTenant(ctx, tenantID); err != nil {
						return nil, err
					}
				}
			} else if tenantID == 0 {
				ctx = tenant.WithIgnore(ctx, true)
			}

			// 3. visit-tenant-id 跨租户切换。
			if hasUser && !matchAny(reqPath, o.ignoreVisitURLs) {
				visitID, err := parseOptionalID(hdr.Get(contract.HeaderVisitTenantID))
				if err != nil {
					return nil, contract.NewServiceError(contract.ErrorCode{
						Code: contract.BadRequest.Code,
						Msg:  "请求的切换租户标识格式不正确",
					})
				}
				if visitID > 0 && visitID != tenantID {
					if o.permChecker == nil {
						return nil, contract.NewServiceError(contract.ErrorCode{
							Code: contract.Forbidden.Code,
							Msg:  "您无权切换租户",
						})
					}
					allow, err := o.permChecker.HasAnyPermissions(ctx, int64(user.ID), visitTenantPermission)
					if err != nil {
						return nil, err
					}
					if !allow {
						return nil, contract.NewServiceError(contract.ErrorCode{
							Code: contract.Forbidden.Code,
							Msg:  "您无权切换租户",
						})
					}
					ctx = tenant.WithTenantID(ctx, visitID)
					ctx = tenant.WithVisitTenantID(ctx, visitID)
				}
			}

			return next(ctx, req)
		}
	}
}

func parseOptionalID(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		return 0, strconv.ErrSyntax
	}
	return id, nil
}

func requestPath(tr transport.Transporter) string {
	if ht, ok := tr.(khttp.Transporter); ok && ht.Request() != nil {
		return ht.Request().URL.Path
	}
	return tr.Operation()
}

func matchAny(target string, patterns []string) bool {
	for _, p := range patterns {
		if p == target {
			return true
		}
		if strings.HasSuffix(p, "/**") {
			prefix := strings.TrimSuffix(p, "**")
			if strings.HasPrefix(target, prefix) || target == strings.TrimSuffix(prefix, "/") {
				return true
			}
			continue
		}
		if ok, err := path.Match(p, target); err == nil && ok {
			return true
		}
	}
	return false
}
