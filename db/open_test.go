package db

import (
	"context"
	"errors"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/middleware/loginuser"
	"github.com/Craun718/yudao4go/tenant"
)

type testPlugin struct{ initialized bool }

func (*testPlugin) Name() string { return "test-otel" }

func (p *testPlugin) Initialize(*gorm.DB) error {
	p.initialized = true
	return nil
}

func TestOpen(t *testing.T) {
	ctx := context.Background()
	log := logger.Default.LogMode(logger.Silent)
	plugin := &testPlugin{}
	gdb, err := Open(ctx, sqlite.Open(":memory:"), OpenOptions{
		Pool: PoolOptions{MaxOpenConns: 1, MaxIdleConns: 1}, Logger: log,
		Plugins: []gorm.Plugin{plugin},
	})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	if err := pool.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	if pool.Stats().MaxOpenConnections != 1 || gdb.Logger != log || !plugin.initialized {
		t.Fatal("pool, logger or plugin was not configured")
	}
	if err := gdb.AutoMigrate(&sampleItem{}); err != nil {
		t.Fatal(err)
	}

	first := loginuser.WithUser(tenant.WithTenantID(ctx, 1), &contract.LoginUser{ID: 88})
	second := tenant.WithTenantID(ctx, 2)
	item := sampleItem{Name: "alpha"}
	if err := gdb.WithContext(first).Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	if item.TenantID != 1 || item.Creator != "88" || item.Updater != "88" {
		t.Fatalf("unexpected created item: %+v", item)
	}
	var got sampleItem
	if err := gdb.WithContext(second).First(&got, item.ID).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("second tenant lookup: %v", err)
	}
	update := loginuser.WithUser(first, &contract.LoginUser{ID: 99})
	if err := gdb.WithContext(update).Model(&item).Update("name", "beta").Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.WithContext(first).First(&got, item.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Name != "beta" || got.Creator != "88" || got.Updater != "99" {
		t.Fatalf("unexpected updated item: %+v", got)
	}
}

func TestOpenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if gdb, err := Open(ctx, sqlite.Open(":memory:"), OpenOptions{}); gdb != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("Open returned db=%v err=%v", gdb, err)
	}
}
