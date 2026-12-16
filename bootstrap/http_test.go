package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/errs"
	"github.com/Craun718/yudao4go/middleware/loginuser"
	"github.com/go-kratos/kratos/v3/middleware"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
)

func TestHealthRoute(t *testing.T) {
	srv := NewHTTPServer(HTTP{}, nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want 200", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal /healthz response: %v", err)
	}
	if body["status"] != "UP" {
		t.Fatalf("GET /healthz status field = %q, want UP", body["status"])
	}
}

func TestRunSetup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bootstrap.yaml")
	t.Setenv("BOOTSTRAP_TEST_DB", "test.db")
	if err := os.WriteFile(path, []byte("database:\n  path: ${BOOTSTRAP_TEST_DB}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	stop := errors.New("database initialization failed")
	err := Run(Options{
		ConfigPath: path,
		Setup: func(_ *khttp.Server, scan func(any) error) error {
			var cfg struct {
				Database struct {
					Path string `json:"path"`
				} `json:"database"`
			}
			if err := scan(&cfg); err != nil {
				t.Fatal(err)
			}
			if cfg.Database.Path != "test.db" {
				t.Fatalf("database path = %q, want test.db", cfg.Database.Path)
			}
			return stop
		},
		RegisterRoutes: func(*khttp.Server) {
			t.Fatal("registered routes after setup failure")
		},
	})
	if !errors.Is(err, stop) {
		t.Fatalf("Run error = %v, want %v", err, stop)
	}
}

func TestHTTPAdminRoutes(t *testing.T) {
	encoder := errs.NewEncoder()
	srv := newHTTPServer(HTTP{}, nil, []middleware.Middleware{loginuser.Server()},
		func(w http.ResponseWriter, r *http.Request, err error) {
			if strings.HasPrefix(r.URL.Path, "/api/v1/") {
				encoder.EncodeDetailError(w, r, err)
				return
			}
			encoder.EncodeError(w, r, err)
		})
	srv.Use("/api/v1/admin/*", loginuser.RequireUserType(contract.UserTypeAdmin))
	srv.Route("/").GET("/api/v1/admin/domains", func(ctx khttp.Context) error {
		out, err := ctx.Middleware(func(ctx context.Context, _ any) (any, error) {
			if loginuser.UserID(ctx) != 42 {
				return nil, errors.New("unexpected user")
			}
			return map[string]string{"status": "ok"}, nil
		})(ctx, nil)
		if err != nil {
			return err
		}
		return ctx.JSON(http.StatusOK, out)
	})
	srv.Route("/").GET("/api/v1/public", func(ctx khttp.Context) error {
		_, err := ctx.Middleware(func(context.Context, any) (any, error) { return nil, nil })(ctx, nil)
		if err != nil {
			return err
		}
		return ctx.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})
	for _, tt := range []struct {
		name, method, path string
		userType, status   int
		body               string
	}{
		{"missing", "GET", "/api/v1/admin/domains", 0, 401, `{"detail":"账号未登录"}`},
		{"member", "GET", "/api/v1/admin/domains", 1, 403, `{"detail":"没有该操作权限"}`},
		{"admin", "GET", "/api/v1/admin/domains", 2, 200, `{"status":"ok"}`},
		{"public", "GET", "/api/v1/public", 0, 200, `{"status":"ok"}`},
		{"not found", "GET", "/api/v1/missing", 0, 404, `{"detail":"请求未找到"}`},
		{"wrong method", "POST", "/api/v1/admin/domains", 0, 405, `{"detail":"请求方法不正确"}`},
		{"default contract", "GET", "/missing", 0, 200, `{"code":404,"msg":"请求未找到","data":null}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			if tt.userType != 0 {
				hdr, err := contract.EncodeLoginUserHeader(&contract.LoginUser{ID: 42, UserType: tt.userType})
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set(contract.HeaderLoginUser, hdr)
			}
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)
			if rec.Code != tt.status || strings.TrimSpace(rec.Body.String()) != tt.body {
				t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body.String(), tt.status, tt.body)
			}
		})
	}
}
