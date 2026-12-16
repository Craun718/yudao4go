package errs

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	khttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/Craun718/yudao4go/contract"
)

func newServer(t *testing.T) *khttp.Server {
	t.Helper()
	enc := NewEncoder(WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	srv := khttp.NewServer(enc.ServerOptions()...)
	r := srv.Route("/")
	r.GET("/data", func(ctx khttp.Context) error { return ctx.Result(200, map[string]any{"id": 7}) })
	r.GET("/nil", func(ctx khttp.Context) error { return ctx.Result(200, nil) })
	r.GET("/wrapped", func(ctx khttp.Context) error {
		return ctx.Result(200, contract.Ok(contract.NewPageResult([]int{1}, 1)))
	})
	r.GET("/biz", func(ctx khttp.Context) error { return contract.NewServiceError(contract.Forbidden) })
	r.GET("/boom", func(ctx khttp.Context) error { return errors.New("secret") })
	return srv
}

func do(t *testing.T, h http.Handler, path string) (int, string, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code, rec.Header().Get("Content-Type"), strings.TrimSpace(rec.Body.String())
}

func assertJSON(t *testing.T, got, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Fatalf("invalid json %q: %v", got, err)
	}
	_ = json.Unmarshal([]byte(want), &w)
	gb, _ := json.Marshal(g)
	wb, _ := json.Marshal(w)
	if string(gb) != string(wb) {
		t.Fatalf("got %s want %s", gb, wb)
	}
}

func TestEncoderThroughKratosServer(t *testing.T) {
	srv := newServer(t)
	cases := []struct{ path, want string }{
		{"/data", `{"code":0,"msg":"","data":{"id":7}}`},
		{"/nil", `{"code":0,"msg":"","data":null}`},
		{"/wrapped", `{"code":0,"msg":"","data":{"list":[1],"total":1}}`},
		{"/biz", `{"code":403,"msg":"没有该操作权限","data":null}`},
		{"/boom", `{"code":500,"msg":"系统异常","data":null}`},
		{"/missing", `{"code":404,"msg":"请求未找到","data":null}`},
	}
	for _, c := range cases {
		status, ct, body := do(t, srv, c.path)
		if status != http.StatusOK {
			t.Errorf("%s: HTTP status %d, Java 风格要求恒为 200", c.path, status)
		}
		if ct != contentTypeJSON {
			t.Errorf("%s: content-type %q", c.path, ct)
		}
		assertJSON(t, body, c.want)
	}
}

func TestEncoderDoesNotLeakInternalError(t *testing.T) {
	_, _, body := do(t, newServer(t), "/boom")
	if strings.Contains(body, "secret") {
		t.Fatalf("leaked: %s", body)
	}
}

func TestMethodNotAllowed(t *testing.T) {
	rec := httptest.NewRecorder()
	newServer(t).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/data", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	assertJSON(t, rec.Body.String(), `{"code":405,"msg":"请求方法不正确","data":null}`)
}

func TestEncodeDetailError(t *testing.T) {
	enc := NewEncoder(WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	for _, tt := range []struct {
		err    error
		status int
		body   string
	}{
		{contract.NewServiceError(contract.Locked), http.StatusLocked, `{"detail":"请求失败，请稍后重试"}`},
		{kerrors.New(http.StatusServiceUnavailable, "DEPENDENCY", "internal dependency"), http.StatusServiceUnavailable, `{"detail":"系统异常"}`},
		{contract.NewServiceError(contract.RepeatedRequests), http.StatusInternalServerError, `{"detail":"系统异常"}`},
		{errors.New("internal dependency"), http.StatusInternalServerError, `{"detail":"系统异常"}`},
	} {
		rec := httptest.NewRecorder()
		enc.EncodeDetailError(rec, httptest.NewRequest(http.MethodGet, "/", nil), tt.err)
		if rec.Code != tt.status {
			t.Errorf("%v: status = %d, want %d", tt.err, rec.Code, tt.status)
		}
		assertJSON(t, rec.Body.String(), tt.body)
	}
}
