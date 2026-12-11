package system

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	khttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/rpc"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newMockSystem(t *testing.T, h http.Handler) *Client {
	t.Helper()
	rc, err := rpc.NewClient(
		context.Background(),
		rpc.WithEndpoint("http://system-server.mock"),
		rpc.WithKratosOptions(khttp.WithTransport(roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			res := rec.Result()
			res.Request = r
			return res, nil
		}))),
	)
	if err != nil {
		t.Fatal(err)
	}
	return NewClient(rc)
}

func TestSystemClientAPIs(t *testing.T) {
	sc := newMockSystem(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rpc-api/system/tenant/id-list":
			_, _ = w.Write([]byte(`{"code":0,"msg":"","data":[1,2,"9007199254740993"]}`))
		case "/rpc-api/system/tenant/valid":
			if r.URL.Query().Get("id") == "99" {
				_, _ = w.Write([]byte(`{"code":1002015002,"msg":"租户已禁用","data":null}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"msg":"","data":true}`))
		case "/rpc-api/system/permission/has-any-permissions":
			if r.URL.Query().Get("userId") == "1" && len(r.URL.Query()["permissions"]) == 2 {
				_, _ = w.Write([]byte(`{"code":0,"msg":"","data":true}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"msg":"","data":false}`))
		case "/rpc-api/system/permission/has-any-roles":
			_, _ = w.Write([]byte(`{"code":0,"msg":"","data":true}`))
		case "/rpc-api/system/permission/get-dept-data-permission":
			_, _ = w.Write([]byte(`{"code":0,"msg":"","data":{"all":false,"self":true,"deptIds":[10,20]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	ctx := context.Background()
	ids, err := sc.GetTenantIDList(ctx)
	if err != nil || len(ids) != 3 || ids[2] != 9007199254740993 {
		t.Fatalf("GetTenantIDList: %v %v", ids, err)
	}

	if err := sc.ValidTenant(ctx, 1); err != nil {
		t.Fatalf("ValidTenant(1): %v", err)
	}
	err = sc.ValidTenant(ctx, 99)
	var se *contract.ServiceError
	if !errors.As(err, &se) || se.Code != 1002015002 {
		t.Fatalf("ValidTenant(99): %v", err)
	}

	ok, err := sc.HasAnyPermissions(ctx, 1, "system:user:query", "system:user:create")
	if err != nil || !ok {
		t.Fatalf("HasAnyPermissions: %v %v", ok, err)
	}
	ok, err = sc.HasAnyRoles(ctx, 1, "admin")
	if err != nil || !ok {
		t.Fatalf("HasAnyRoles: %v %v", ok, err)
	}
	dp, err := sc.GetDeptDataPermission(ctx, 1)
	if err != nil || dp.All || !dp.Self || len(dp.DeptIDs) != 2 {
		t.Fatalf("GetDeptDataPermission: %+v %v", dp, err)
	}
}
