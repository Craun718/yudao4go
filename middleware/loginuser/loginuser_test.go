package loginuser

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"

	"github.com/Craun718/yudao4go/contract"
)

type fakeHeader http.Header

func (h fakeHeader) Get(k string) string      { return http.Header(h).Get(k) }
func (h fakeHeader) Set(k, v string)          { http.Header(h).Set(k, v) }
func (h fakeHeader) Add(k, v string)          { http.Header(h).Add(k, v) }
func (h fakeHeader) Keys() []string           { return nil }
func (h fakeHeader) Values(k string) []string { return http.Header(h).Values(k) }

type fakeTransport struct{ hdr fakeHeader }

func (t fakeTransport) Kind() transport.Kind            { return transport.KindHTTP }
func (t fakeTransport) Endpoint() string                { return "" }
func (t fakeTransport) Operation() string               { return "" }
func (t fakeTransport) RequestHeader() transport.Header { return t.hdr }
func (t fakeTransport) ReplyHeader() transport.Header   { return fakeHeader{} }

func ctxWithHeader(v string) context.Context {
	h := fakeHeader{}
	if v != "" {
		h.Set(contract.HeaderLoginUser, v)
	}
	return transport.NewServerContext(context.Background(), fakeTransport{hdr: h})
}

func TestServerAndRequireLogin(t *testing.T) {
	now := time.UnixMilli(1765350000000)
	expFuture := contract.NewTime(now.Add(time.Minute))
	expPast := contract.NewTime(now.Add(-time.Minute))

	validHdr, _ := contract.EncodeLoginUserHeader(&contract.LoginUser{
		ID: 42, UserType: 2, TenantID: 1, ExpiresTime: &expFuture,
	})
	expiredHdr, _ := contract.EncodeLoginUserHeader(&contract.LoginUser{
		ID: 42, UserType: 2, TenantID: 1, ExpiresTime: &expPast,
	})

	chain := middleware.Chain(Server(withNow(func() time.Time { return now })), RequireLogin())

	// 1. 有效头
	var gotID int64
	_, err := chain(func(ctx context.Context, req any) (any, error) {
		gotID = UserID(ctx)
		return "ok", nil
	})(ctxWithHeader(validHdr), nil)
	if err != nil || gotID != 42 {
		t.Fatalf("valid: err=%v id=%d", err, gotID)
	}

	// 2. 无头 -> Server 放行，RequireLogin 返回 401
	_, err = chain(func(ctx context.Context, req any) (any, error) {
		t.Fatal("should not reach handler")
		return nil, nil
	})(ctxWithHeader(""), nil)
	var se *contract.ServiceError
	if !errors.As(err, &se) || se.Code != 401 {
		t.Fatalf("missing header: %v", err)
	}

	// 3. 仅 Server 无 RequireLogin 时，无头放行且无用户
	_, err = Server()(func(ctx context.Context, req any) (any, error) {
		if _, ok := FromContext(ctx); ok {
			t.Fatal("must not have user")
		}
		return "ok", nil
	})(ctxWithHeader(""), nil)
	if err != nil {
		t.Fatal(err)
	}

	// 4. 过期头 -> 视为未登录 -> RequireLogin 返回 401
	_, err = chain(func(ctx context.Context, req any) (any, error) {
		t.Fatal("expired should not pass")
		return nil, nil
	})(ctxWithHeader(expiredHdr), nil)
	if !errors.As(err, &se) || se.Code != 401 {
		t.Fatalf("expired header: %v", err)
	}

	// 5. 非法头（如伪造非 JSON）-> Server 直接返回 401
	_, err = Server()(func(ctx context.Context, req any) (any, error) {
		t.Fatal("invalid header must be rejected")
		return nil, nil
	})(ctxWithHeader("%zz"), nil)
	if !errors.As(err, &se) || se.Code != 401 {
		t.Fatalf("invalid header: %v", err)
	}
}
