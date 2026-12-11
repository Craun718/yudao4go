package permission

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/middleware/loginuser"
)

type fakeChecker struct {
	calls atomic.Int32
	allow bool
	err   error
}

func (f *fakeChecker) HasAnyPermissions(_ context.Context, _ int64, _ ...string) (bool, error) {
	f.calls.Add(1)
	return f.allow, f.err
}

func (f *fakeChecker) HasAnyRoles(_ context.Context, _ int64, _ ...string) (bool, error) {
	f.calls.Add(1)
	return f.allow, f.err
}

func TestRequirePermissionsAndRoles(t *testing.T) {
	okHandler := func(ctx context.Context, req any) (any, error) { return "ok", nil }

	// 1. 未登录 -> 401
	fc := &fakeChecker{allow: true}
	_, err := RequirePermissions(fc, "a:b")(okHandler)(context.Background(), nil)
	var se *contract.ServiceError
	if !errors.As(err, &se) || se.Code != 401 {
		t.Fatalf("unauthenticated: %v", err)
	}

	// 2. 已登录无权限 -> 403
	ctx := loginuser.WithUser(context.Background(), &contract.LoginUser{ID: 1})
	fc.allow = false
	_, err = RequirePermissions(fc, "a:b")(okHandler)(ctx, nil)
	if !errors.As(err, &se) || se.Code != 403 {
		t.Fatalf("forbidden: %v", err)
	}

	// 3. 已登录有角色 -> 放行
	fc.allow = true
	res, err := RequireRoles(fc, "admin")(okHandler)(ctx, nil)
	if err != nil || res != "ok" {
		t.Fatalf("allow: %v %v", res, err)
	}
}

func TestCachedCheckerTTL(t *testing.T) {
	now := time.Unix(1000, 0)
	fc := &fakeChecker{allow: true}
	cc := NewCachedChecker(fc, WithCacheTTL(time.Minute), withNow(func() time.Time { return now }))

	ctx := context.Background()
	for i := 0; i < 3; i++ {
		allow, err := cc.HasAnyPermissions(ctx, 7, "sys:user:list")
		if err != nil || !allow {
			t.Fatal(err)
		}
	}
	if fc.calls.Load() != 1 {
		t.Fatalf("expected 1 delegate call within TTL, got %d", fc.calls.Load())
	}

	now = now.Add(61 * time.Second)
	_, _ = cc.HasAnyPermissions(ctx, 7, "sys:user:list")
	if fc.calls.Load() != 2 {
		t.Fatalf("expected refresh after TTL, got %d", fc.calls.Load())
	}
}
