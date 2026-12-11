package tenant

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Craun718/yudao4go/contract"
)

type fakeHeader http.Header

func (h fakeHeader) Get(k string) string      { return http.Header(h).Get(k) }
func (h fakeHeader) Set(k, v string)          { http.Header(h).Set(k, v) }
func (h fakeHeader) Add(k, v string)          { http.Header(h).Add(k, v) }
func (h fakeHeader) Keys() []string           { return nil }
func (h fakeHeader) Values(k string) []string { return http.Header(h).Values(k) }

func TestContextHelpers(t *testing.T) {
	ctx := context.Background()
	if _, err := RequiredTenantID(ctx); !errors.Is(err, ErrMissingTenantID) {
		t.Fatalf("expected ErrMissingTenantID, got %v", err)
	}

	ctx = WithTenantID(ctx, 10)
	if id, err := RequiredTenantID(ctx); err != nil || id != 10 {
		t.Fatalf("got %d %v", id, err)
	}

	if err := RunIgnore(ctx, func(c context.Context) error {
		if !IsIgnore(c) {
			t.Fatal("must be ignore")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if IsIgnore(ctx) {
		t.Fatal("outer ctx must not be mutated")
	}

	ignored := WithIgnore(ctx, true)
	if err := RunAs(ignored, 20, func(c context.Context) error {
		if IsIgnore(c) {
			t.Fatal("RunAs must clear ignore")
		}
		if id, _ := TenantID(c); id != 20 {
			t.Fatalf("got %d", id)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	hdr := fakeHeader{}
	HeaderInjector()(WithVisitTenantID(ctx, 99), hdr)
	if hdr.Get(contract.HeaderTenantID) != "10" || hdr.Get(contract.HeaderVisitTenantID) != "99" {
		t.Fatalf("headers: %+v", hdr)
	}
}

type fakeSystemAPI struct {
	validCalls atomic.Int32
	listCalls  atomic.Int32
	err        error
}

func (f *fakeSystemAPI) ValidTenant(_ context.Context, _ int64) error {
	f.validCalls.Add(1)
	return f.err
}

func (f *fakeSystemAPI) GetTenantIDList(_ context.Context) ([]int64, error) {
	f.listCalls.Add(1)
	return []int64{1, 2}, nil
}

func TestCachedValidator(t *testing.T) {
	now := time.Unix(1000, 0)
	api := &fakeSystemAPI{}
	v := NewCachedValidator(api, WithCacheTTL(time.Minute), withNow(func() time.Time { return now }))

	for i := 0; i < 3; i++ {
		if err := v.ValidTenant(context.Background(), 1); err != nil {
			t.Fatal(err)
		}
		if ids, err := v.TenantIDList(context.Background()); err != nil || len(ids) != 2 {
			t.Fatal(err)
		}
	}
	if api.validCalls.Load() != 1 || api.listCalls.Load() != 1 {
		t.Fatalf("calls valid=%d list=%d", api.validCalls.Load(), api.listCalls.Load())
	}

	now = now.Add(61 * time.Second)
	_ = v.ValidTenant(context.Background(), 1)
	_, _ = v.TenantIDList(context.Background())
	if api.validCalls.Load() != 2 || api.listCalls.Load() != 2 {
		t.Fatalf("after TTL valid=%d list=%d", api.validCalls.Load(), api.listCalls.Load())
	}
}
