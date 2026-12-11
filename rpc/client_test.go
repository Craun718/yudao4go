package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/go-kratos/kratos/v3/transport"
	khttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/gray"
	"github.com/Craun718/yudao4go/middleware/loginuser"
)

type fakeHeader http.Header

func (h fakeHeader) Get(k string) string      { return http.Header(h).Get(k) }
func (h fakeHeader) Set(k, v string)          { http.Header(h).Set(k, v) }
func (h fakeHeader) Add(k, v string)          { http.Header(h).Add(k, v) }
func (h fakeHeader) Keys() []string           { return nil }
func (h fakeHeader) Values(k string) []string { return http.Header(h).Values(k) }

type fakeServerTransport struct{ hdr fakeHeader }

func (t fakeServerTransport) Kind() transport.Kind            { return transport.KindHTTP }
func (t fakeServerTransport) Endpoint() string                { return "" }
func (t fakeServerTransport) Operation() string               { return "" }
func (t fakeServerTransport) RequestHeader() transport.Header { return t.hdr }
func (t fakeServerTransport) ReplyHeader() transport.Header   { return fakeHeader{} }

// roundTripFunc 用内存 Handler 模拟远端服务，避免在无网络沙箱中绑定本地端口。
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func handlerTransport(h http.Handler) http.RoundTripper {
	return roundTripFunc(func(r *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		res := rec.Result()
		res.Request = r
		return res, nil
	})
}

func TestClientHeaderPropagationAndCommonResult(t *testing.T) {
	var gotHeaders http.Header
	var gotQuery string
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders = r.Header.Clone()
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"","data":{"ok":true}}`))
	})

	c, err := NewClient(context.Background(),
		WithEndpoint("http://system-server.mock"),
		WithKratosOptions(khttp.WithTransport(handlerTransport(h))),
		WithHeaderInjector(func(ctx context.Context, hdr transport.Header) {
			hdr.Set("X-Custom", "abc")
		}),
	)
	if err != nil {
		t.Fatal(err)
	}

	inHdr := fakeHeader{}
	inHdr.Set(contract.HeaderTenantID, "99")
	inHdr.Set(contract.HeaderVisitTenantID, "100")
	inHdr.Set(contract.HeaderDataPermissionEnable, "false")
	ctx := transport.NewServerContext(context.Background(), fakeServerTransport{hdr: inHdr})
	ctx = loginuser.WithUser(ctx, &contract.LoginUser{ID: 7, TenantID: 99})
	ctx = gray.WithInfo(ctx, gray.Info{Version: "2.0.0", Tag: "canary"})

	var out struct {
		OK bool `json:"ok"`
	}
	q := url.Values{"userId": {"7"}}
	if err := c.Get(ctx, contract.RPCAPIPrefix+"/system/user/get", q, &out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || gotQuery != "userId=7" {
		t.Fatalf("out=%+v query=%q", out, gotQuery)
	}
	if gotHeaders.Get(contract.HeaderTenantID) != "99" ||
		gotHeaders.Get(contract.HeaderVisitTenantID) != "100" ||
		gotHeaders.Get(contract.HeaderDataPermissionEnable) != "false" ||
		gotHeaders.Get(contract.HeaderVersion) != "2.0.0" ||
		gotHeaders.Get(contract.HeaderTag) != "canary" ||
		gotHeaders.Get("X-Custom") != "abc" {
		t.Fatalf("unexpected headers: %+v", gotHeaders)
	}
	u, err := contract.DecodeLoginUserHeader(gotHeaders.Get(contract.HeaderLoginUser))
	if err != nil || u == nil || u.ID != 7 {
		t.Fatalf("login-user header decode: %v %+v", err, u)
	}
}

func TestClientBusinessErrorAndRetry(t *testing.T) {
	var calls atomic.Int32
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		switch r.URL.Path {
		case "/biz-err":
			_, _ = w.Write([]byte(`{"code":1002001000,"msg":"租户不存在","data":null}`))
		case "/flaky-get":
			if n == 1 {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"msg":"","data":"recovered"}`))
		case "/post-once":
			w.WriteHeader(http.StatusBadGateway)
		}
	})

	c, err := NewClient(context.Background(),
		WithEndpoint("http://system-server.mock"),
		WithKratosOptions(khttp.WithTransport(handlerTransport(h))),
		WithGetRetries(1),
	)
	if err != nil {
		t.Fatal(err)
	}

	// 1. 业务错误不重试且返回 *contract.ServiceError
	calls.Store(0)
	err = c.Get(context.Background(), "/biz-err", nil, nil)
	var se *contract.ServiceError
	if !errors.As(err, &se) || se.Code != 1002001000 || se.Msg != "租户不存在" || calls.Load() != 1 {
		t.Fatalf("biz-err: err=%v calls=%d", err, calls.Load())
	}

	// 2. GET 502 重试成功
	calls.Store(0)
	var res string
	if err := c.Get(context.Background(), "/flaky-get", nil, &res); err != nil || res != "recovered" || calls.Load() != 2 {
		t.Fatalf("flaky-get: err=%v res=%q calls=%d", err, res, calls.Load())
	}

	// 3. POST 非幂等不重试
	calls.Store(0)
	_ = c.Post(context.Background(), "/post-once", json.RawMessage(`{}`), nil)
	if calls.Load() != 1 {
		t.Fatalf("post must not retry, calls=%d", calls.Load())
	}
}
