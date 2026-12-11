package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	khttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/Craun718/yudao4go/contract"
	loginuser "github.com/Craun718/yudao4go/middleware/loginuser"
	"github.com/Craun718/yudao4go/rpc"
	"github.com/Craun718/yudao4go/rpc/system"
	tenant "github.com/Craun718/yudao4go/tenant"
)

type recordingValidator struct {
	err error
}

func (v *recordingValidator) ValidTenant(ctx context.Context, id int64) error {
	return v.err
}

func (v *recordingValidator) TenantIDList(ctx context.Context) ([]int64, error) {
	return nil, nil
}

type fakeSystemServer struct {
	t            *testing.T
	gotMethod    string
	gotPath      string
	gotQuery     string
	gotTenantID  string
	gotLoginUser *contract.LoginUser
}

func (s *fakeSystemServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.gotMethod = r.Method
	s.gotPath = r.URL.Path
	s.gotQuery = r.URL.Query().Encode()
	s.gotTenantID = r.Header.Get(contract.HeaderTenantID)
	if raw := r.Header.Get(contract.HeaderLoginUser); raw != "" {
		user, err := contract.DecodeLoginUserHeader(raw)
		if err != nil {
			s.t.Fatalf("decode login user header: %v", err)
		}
		s.gotLoginUser = user
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"code":0,"msg":"","data":true}`))
}

func loginHeader(t *testing.T, user *contract.LoginUser) string {
	t.Helper()
	raw, err := contract.EncodeLoginUserHeader(user)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func decodeResult(t *testing.T, body string) contract.CommonResult[json.RawMessage] {
	t.Helper()
	var result contract.CommonResult[json.RawMessage]
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatalf("decode response %q: %v", body, err)
	}
	return result
}

func TestRoutesWithoutNacos(t *testing.T) {
	validator := &recordingValidator{}
	srv := newTestServer(validator)

	tests := []struct {
		name string
		path string
		user *contract.LoginUser
		want string
	}{
		{name: "health", path: "/health", want: `{"code":0,"msg":"","data":"ok"}`},
		{
			name: "rpc ping",
			path: "/rpc-api/demo/ping?name=hello",
			user: &contract.LoginUser{ID: 42, TenantID: 7},
			want: `{"code":0,"msg":"","data":{"logged":true,"name":"hello","tenantId":7,"userId":42}}`,
		},
		{
			name: "profile",
			path: "/admin-api/demo/profile",
			user: &contract.LoginUser{
				ID:       42,
				TenantID: 7,
				Info:     map[string]string{"nickname": "Demo"},
			},
			want: `{"code":0,"msg":"","data":{"nickname":"Demo","tenantId":7,"userId":42}}`,
		},
		{
			name: "permission",
			path: "/admin-api/demo/permission",
			user: &contract.LoginUser{ID: 42, TenantID: 7},
			want: `{"code":0,"msg":"","data":{"hasPermission":true,"tenantId":7,"userId":42}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			if tt.user != nil {
				req.Header.Set(contract.HeaderLoginUser, loginHeader(t, tt.user))
			}
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || rec.Body.String() != tt.want {
				t.Fatalf("status=%d body=%q want=%q", rec.Code, rec.Body.String(), tt.want)
			}
		})
	}

}

func TestAdminRoutesRequireLogin(t *testing.T) {
	validator := &recordingValidator{}
	srv := newTestServer(validator)

	for _, path := range []string{"/admin-api/demo/profile", "/admin-api/demo/permission"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set(contract.HeaderTenantID, "7")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		result := decodeResult(t, rec.Body.String())
		if rec.Code != http.StatusOK || result.Code != contract.Unauthorized.Code {
			t.Fatalf("path=%s status=%d result=%+v", path, rec.Code, result)
		}
	}
}

func TestDirectSystemRPCTransmitsTenantAndLoginUser(t *testing.T) {
	if !canListen() {
		t.Skip("environment does not permit local listeners")
	}
	systemSrv := &fakeSystemServer{t: t}
	upstream := httptest.NewServer(systemSrv)
	t.Cleanup(upstream.Close)

	client, err := rpc.NewClient(context.Background(),
		rpc.WithEndpoint(upstream.URL),
		rpc.WithHeaderInjector(tenant.HeaderInjector()),
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx := tenant.WithTenantID(context.Background(), 7)
	ctx = loginuser.WithUser(ctx, &contract.LoginUser{ID: 42, TenantID: 7})

	systemClient := system.NewClient(client)
	allow, err := systemClient.HasAnyPermissions(ctx, 42, "demo:profile")
	if err != nil || !allow {
		t.Fatalf("HasAnyPermissions: allow=%v err=%v", allow, err)
	}

	if systemSrv.gotMethod != http.MethodGet {
		t.Fatalf("method=%s want=%s", systemSrv.gotMethod, http.MethodGet)
	}
	if systemSrv.gotPath != "/rpc-api/system/permission/has-any-permissions" {
		t.Fatalf("path=%s", systemSrv.gotPath)
	}
	wantQuery := strings.Join([]string{
		"permissions=demo%3Aprofile",
		"userId=" + strconv.FormatInt(42, 10),
	}, "&")
	if systemSrv.gotQuery != wantQuery {
		t.Fatalf("query=%q want=%q", systemSrv.gotQuery, wantQuery)
	}
	if systemSrv.gotTenantID != "7" {
		t.Fatalf("tenant header=%q want 7", systemSrv.gotTenantID)
	}
	if systemSrv.gotLoginUser == nil || int64(systemSrv.gotLoginUser.ID) != 42 {
		t.Fatalf("login user=%+v want id 42", systemSrv.gotLoginUser)
	}
}

func newTestServer(validator *recordingValidator) *khttp.Server {
	cfg := appConfig{Server: serverConfig{Addr: ":0", Version: "1.0.0"}}
	return newHTTPServer(cfg, validator, permissionAlwaysAllowed())
}

type alwaysAllowed struct{}

func (alwaysAllowed) HasAnyPermissions(context.Context, int64, ...string) (bool, error) {
	return true, nil
}

func (alwaysAllowed) HasAnyRoles(context.Context, int64, ...string) (bool, error) {
	return true, nil
}

func permissionAlwaysAllowed() alwaysAllowed { return alwaysAllowed{} }

func canListen() bool {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}
