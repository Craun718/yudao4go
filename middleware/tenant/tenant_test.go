package tenant

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	khttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/errs"
	"github.com/Craun718/yudao4go/middleware/loginuser"
	"github.com/Craun718/yudao4go/tenant"
)

type fakeValidator struct{ err error }

func (f fakeValidator) ValidTenant(_ context.Context, _ int64) error { return f.err }
func (f fakeValidator) TenantIDList(_ context.Context) ([]int64, error) {
	return nil, nil
}

type fakePerm struct{ allow bool }

func (f fakePerm) HasAnyPermissions(_ context.Context, _ int64, _ ...string) (bool, error) {
	return f.allow, nil
}
func (f fakePerm) HasAnyRoles(_ context.Context, _ int64, _ ...string) (bool, error) {
	return f.allow, nil
}

type fakeHeader http.Header

func (h fakeHeader) Get(k string) string      { return http.Header(h).Get(k) }
func (h fakeHeader) Set(k, v string)          { http.Header(h).Set(k, v) }
func (h fakeHeader) Add(k, v string)          { http.Header(h).Add(k, v) }
func (h fakeHeader) Keys() []string           { return nil }
func (h fakeHeader) Values(k string) []string { return http.Header(h).Values(k) }

type fakeTransport struct {
	hdr fakeHeader
	op  string
}

func (t fakeTransport) Kind() transport.Kind            { return transport.KindHTTP }
func (t fakeTransport) Endpoint() string                { return "" }
func (t fakeTransport) Operation() string               { return t.op }
func (t fakeTransport) RequestHeader() transport.Header { return t.hdr }
func (t fakeTransport) ReplyHeader() transport.Header   { return fakeHeader{} }

func callMW(mw middleware.Middleware, op string, hdrs map[string]string, u *contract.LoginUser) (context.Context, error) {
	h := fakeHeader{}
	for k, v := range hdrs {
		h.Set(k, v)
	}
	ctx := transport.NewServerContext(context.Background(), fakeTransport{hdr: h, op: op})
	if u != nil {
		ctx = loginuser.WithUser(ctx, u)
	}
	var captured context.Context
	_, err := mw(func(c context.Context, req any) (any, error) {
		captured = c
		return "ok", nil
	})(ctx, nil)
	return captured, err
}

func TestTenantMiddlewareBranches(t *testing.T) {
	mw := Server(
		WithValidator(fakeValidator{}),
		WithIgnoreURLs("/admin-api/open/**", "/health"),
		WithIgnoreVisitURLs("/admin-api/profile"),
		WithVisitPermissionChecker(fakePerm{allow: true}),
	)

	// 1. 无用户无租户非忽略 URL -> 400
	_, err := callMW(mw, "/admin-api/order/list", nil, nil)
	var se *contract.ServiceError
	if !errors.As(err, &se) || se.Code != 400 {
		t.Fatalf("missing tenant: %v", err)
	}

	// 2. 无用户无租户忽略 URL -> 放行且标记 Ignore
	ctx, err := callMW(mw, "/admin-api/open/callback", nil, nil)
	if err != nil || !tenant.IsIgnore(ctx) {
		t.Fatalf("ignore url: err=%v ignore=%v", err, tenant.IsIgnore(ctx))
	}

	// 3. 登录用户未传 tenant-id -> 使用用户租户
	u := &contract.LoginUser{ID: 1, TenantID: 7}
	ctx, err = callMW(mw, "/admin-api/order/list", nil, u)
	if err != nil {
		t.Fatal(err)
	}
	if id, _ := tenant.TenantID(ctx); id != 7 {
		t.Fatalf("expected tenant 7, got %d", id)
	}

	// 4. 登录用户传递其他租户 -> 403 越权
	_, err = callMW(mw, "/admin-api/order/list", map[string]string{contract.HeaderTenantID: "8"}, u)
	if !errors.As(err, &se) || se.Code != 403 {
		t.Fatalf("cross-tenant: %v", err)
	}

	// 5. visit-tenant-id 切换租户
	ctx, err = callMW(mw, "/admin-api/order/list", map[string]string{contract.HeaderVisitTenantID: "99"}, u)
	if err != nil {
		t.Fatal(err)
	}
	if id, _ := tenant.TenantID(ctx); id != 99 {
		t.Fatalf("expected visited tenant 99, got %d", id)
	}

	// 6. ignoreVisitURLs 不切换租户
	ctx, err = callMW(mw, "/admin-api/profile", map[string]string{contract.HeaderVisitTenantID: "99"}, u)
	if err != nil {
		t.Fatal(err)
	}
	if id, _ := tenant.TenantID(ctx); id != 7 {
		t.Fatalf("ignoreVisitURLs should keep 7, got %d", id)
	}

	// 7. 无权限切换租户 -> 403
	mwDeny := Server(WithVisitPermissionChecker(fakePerm{allow: false}))
	_, err = callMW(mwDeny, "/admin-api/order/list", map[string]string{contract.HeaderVisitTenantID: "99"}, u)
	if !errors.As(err, &se) || se.Code != 403 {
		t.Fatalf("deny visit: %v", err)
	}

	// 8. 租户校验失败（如已禁用）
	mwInvalid := Server(WithValidator(fakeValidator{err: contract.NewServiceError(contract.ErrorCode{Code: 1002015002, Msg: "租户已禁用"})}))
	_, err = callMW(mwInvalid, "/admin-api/order/list", map[string]string{contract.HeaderTenantID: "5"}, nil)
	if !errors.As(err, &se) || se.Code != 1002015002 {
		t.Fatalf("invalid tenant: %v", err)
	}
}

func TestTenantMiddlewareThroughKratosHTTPServer(t *testing.T) {
	enc := errs.NewEncoder()
	srv := khttp.NewServer(
		append(enc.ServerOptions(), khttp.Middleware(loginuser.Server(), Server()))...,
	)
	srv.Route("/").GET("/admin-api/demo", func(ctx khttp.Context) error {
		h := ctx.Middleware(func(c context.Context, _ any) (any, error) {
			id, _ := tenant.TenantID(c)
			return map[string]int64{"tenantId": id}, nil
		})
		res, err := h(ctx, nil)
		return ctx.Returns(res, err)
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin-api/demo", nil)
	hdr, _ := contract.EncodeLoginUserHeader(&contract.LoginUser{ID: 1, TenantID: 12})
	req.Header.Set(contract.HeaderLoginUser, hdr)
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != `{"code":0,"msg":"","data":{"tenantId":12}}` {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
