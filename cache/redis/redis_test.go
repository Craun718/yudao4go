package redis

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/Craun718/yudao4go/cache"
	"github.com/Craun718/yudao4go/tenant"
)

func TestJSON(t *testing.T) {
	addr := os.Getenv("YUDAO_REDIS_TEST_ADDR")
	if addr == "" {
		t.Skip("set YUDAO_REDIS_TEST_ADDR to a disposable Redis instance")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := Open(ctx, goredis.Options{Addr: addr}, cache.WithIgnorePrefixes("yudao-test-global"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	first := tenant.WithTenantID(ctx, 1)
	second := tenant.WithTenantID(ctx, 2)
	part := time.Now().Format(time.RFC3339Nano)
	input := struct{ Name string }{"demo"}
	var got struct{ Name string }
	const prefix = "yudao-test"
	const ttl = 2 * time.Second
	if err := client.SetJSON(first, prefix, input, ttl, part); err != nil {
		t.Fatal(err)
	}
	if err := client.GetJSON(second, prefix, &got, part); !errors.Is(err, ErrMiss) {
		t.Fatalf("second tenant lookup: %v", err)
	}
	if err := client.GetJSON(first, prefix, &got, part); err != nil || got != input {
		t.Fatalf("read got=%+v err=%v", got, err)
	}
	remaining, err := client.PTTL(ctx, cache.NewKeyBuilder().Key(first, prefix, part)).Result()
	if err != nil || remaining <= 0 || remaining > ttl {
		t.Fatalf("unexpected TTL: %v, err=%v", remaining, err)
	}
	if err := client.SetJSON(first, "yudao-test-global", input, ttl, part); err != nil {
		t.Fatal(err)
	}
	if err := client.GetJSON(second, "yudao-test-global", &got, part); err != nil || got != input {
		t.Fatalf("global read got=%+v err=%v", got, err)
	}
}
