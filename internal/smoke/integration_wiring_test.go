package smoke

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	khttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/errs"
	"github.com/Craun718/yudao4go/gray"
	"github.com/Craun718/yudao4go/middleware/loginuser"
	"github.com/Craun718/yudao4go/middleware/permission"
	"github.com/Craun718/yudao4go/middleware/tenant"
	"github.com/Craun718/yudao4go/nacos"
	"github.com/Craun718/yudao4go/rpc"
	"github.com/Craun718/yudao4go/rpc/system"
	ytenant "github.com/Craun718/yudao4go/tenant"
)

// 验证 docs/integration.md 中的典型组装代码能够编译并跑通请求链。
func TestIntegrationWiringCompilesAndRuns(t *testing.T) {
	ctx := context.Background()

	rpcClient, err := rpc.NewClient(ctx,
		rpc.WithEndpoint("http://127.0.0.1:48081"),
		rpc.WithHeaderInjector(ytenant.HeaderInjector()),
	)
	if err != nil {
		t.Fatal(err)
	}
	sysClient := system.NewClient(rpcClient)
	_ = ytenant.NewCachedValidator(sysClient)
	_ = permission.NewCachedChecker(sysClient)

	enc := errs.NewEncoder()
	opts := append(enc.ServerOptions(),
		khttp.Middleware(
			recovery.Recovery(),
			gray.ServerMiddleware(),
			loginuser.Server(),
			tenant.Server(tenant.WithIgnoreURLs("/health")),
		),
	)
	srv := khttp.NewServer(opts...)
	srv.Route("/").GET("/health", func(ctx khttp.Context) error {
		h := ctx.Middleware(func(c context.Context, _ any) (any, error) {
			return map[string]bool{"ok": ytenant.IsIgnore(c)}, nil
		})
		res, err := h(ctx, nil)
		return ctx.Returns(res, err)
	})

	_ = kratos.New(
		kratos.Name("demo-server"),
		kratos.Version("1.0.0"),
		kratos.Metadata(nacos.InstanceMetadata("1.0.0", "")),
		kratos.Server(srv),
	)

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != `{"code":0,"msg":"","data":{"ok":true}}` {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	_ = contract.RPCAPIPrefix
}
