package cache

import (
	"context"
	"testing"

	"github.com/Craun718/yudao4go/tenant"
)

func TestKeyBuilder(t *testing.T) {
	kb := NewKeyBuilder(WithIgnorePrefixes("global_dict"))
	ctx := tenant.WithTenantID(context.Background(), 42)

	if got := kb.Key(ctx, "user_info", "1001"); got != "user_info:1001:42" {
		t.Fatalf("got %q", got)
	}
	if got := kb.Key(ctx, "user_count"); got != "user_count:42" {
		t.Fatalf("got %q", got)
	}
	if got := kb.Key(ctx, "global_dict", "sex"); got != "global_dict:sex" {
		t.Fatalf("ignored prefix got %q", got)
	}
	if got := kb.Key(tenant.WithIgnore(ctx, true), "user_info", "1001"); got != "user_info:1001" {
		t.Fatalf("ignored ctx got %q", got)
	}
	if got := kb.Key(context.Background(), "user_info", "1001"); got != "user_info:1001" {
		t.Fatalf("no tenant got %q", got)
	}
}
