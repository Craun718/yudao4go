// Package smoke 用于在编译期锁定我们依赖的 Kratos v3 API 签名。
// 若升级 Kratos 导致签名变化，这里会第一时间编译失败。
package smoke

import (
	"context"
	"testing"

	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/registry"
	"github.com/go-kratos/kratos/v3/selector"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
)

// 编译期签名断言。
var (
	_ middleware.Middleware    = func(h middleware.Handler) middleware.Handler { return h }
	_ registry.Registrar       = (registry.Registrar)(nil)
	_ registry.Discovery       = (registry.Discovery)(nil)
	_ config.Source            = (config.Source)(nil)
	_ selector.NodeFilter      = func(context.Context, []selector.Node) []selector.Node { return nil }
	_ khttp.EncodeResponseFunc = func(w khttp.ResponseWriter, r *khttp.Request, v any) error { return nil }
	_ khttp.EncodeErrorFunc    = func(w khttp.ResponseWriter, r *khttp.Request, err error) {}
	_ khttp.DecodeResponseFunc = nil
	_ khttp.DecodeErrorFunc    = nil
	_ khttp.EncodeRequestFunc  = nil
)

func TestKratosV3Signatures(t *testing.T) {
	m := middleware.Chain(func(h middleware.Handler) middleware.Handler { return h })
	if m == nil {
		t.Fatal("Chain returned nil")
	}
}
