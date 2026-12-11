package gormtenant_test

import (
	"context"
	"errors"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/Craun718/yudao4go/db"
	"github.com/Craun718/yudao4go/tenant"
	"github.com/Craun718/yudao4go/tenant/gormtenant"
)

type orderDO struct {
	ID    int64  `gorm:"primaryKey;autoIncrement"`
	Title string `gorm:"size:64"`
	db.TenantModel
}

type globalDictDO struct {
	ID   int64  `gorm:"primaryKey;autoIncrement"`
	Code string `gorm:"size:32"`
	db.BaseModel
}

type ignoredCfgDO struct {
	ID       int64  `gorm:"primaryKey;autoIncrement"`
	TenantID int64  `gorm:"column:tenant_id"`
	Key      string `gorm:"size:32"`
}

func (ignoredCfgDO) TableName() string { return "ignored_cfgs" }

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Use(gormtenant.New(gormtenant.WithIgnoreTables("ignored_cfgs"))); err != nil {
		t.Fatal(err)
	}
	if err := gdb.AutoMigrate(&orderDO{}, &globalDictDO{}, &ignoredCfgDO{}); err != nil {
		t.Fatal(err)
	}
	return gdb
}

func TestGormTenantIsolation(t *testing.T) {
	gdb := openTestDB(t)
	ctx1 := tenant.WithTenantID(context.Background(), 1)
	ctx2 := tenant.WithTenantID(context.Background(), 2)

	// 1. Create 自动填充 tenant_id
	o1 := orderDO{Title: "t1-order"}
	if err := gdb.WithContext(ctx1).Create(&o1).Error; err != nil {
		t.Fatal(err)
	}
	if o1.TenantID != 1 {
		t.Fatalf("expected tenant_id=1, got %d", o1.TenantID)
	}

	o2 := orderDO{Title: "t2-order"}
	if err := gdb.WithContext(ctx2).Create(&o2).Error; err != nil {
		t.Fatal(err)
	}

	// 2. Query 跨租户不可见
	var list1 []orderDO
	if err := gdb.WithContext(ctx1).Find(&list1).Error; err != nil {
		t.Fatal(err)
	}
	if len(list1) != 1 || list1[0].Title != "t1-order" {
		t.Fatalf("tenant 1 list: %+v", list1)
	}

	// 3. Update 无法改到其他租户的数据
	res := gdb.WithContext(ctx1).Model(&orderDO{}).Where("id = ?", o2.ID).Update("title", "hacked")
	if res.Error != nil || res.RowsAffected != 0 {
		t.Fatalf("cross-tenant update rows=%d err=%v", res.RowsAffected, res.Error)
	}

	// 4. Delete 无法删到其他租户的数据
	res = gdb.WithContext(ctx1).Where("id = ?", o2.ID).Delete(&orderDO{})
	if res.Error != nil || res.RowsAffected != 0 {
		t.Fatalf("cross-tenant delete rows=%d err=%v", res.RowsAffected, res.Error)
	}

	// 5. RunIgnore 可以查到所有租户的数据
	var all []orderDO
	if err := tenant.RunIgnore(context.Background(), func(c context.Context) error {
		return gdb.WithContext(c).Find(&all).Error
	}); err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("ignore expected 2 rows, got %d", len(all))
	}

	// 6. 缺租户且未 Ignore 时报错 ErrMissingTenantID
	err := gdb.WithContext(context.Background()).Find(&all).Error
	if !errors.Is(err, tenant.ErrMissingTenantID) {
		t.Fatalf("expected ErrMissingTenantID, got %v", err)
	}
	err = gdb.WithContext(context.Background()).Create(&orderDO{Title: "no-tenant"}).Error
	if !errors.Is(err, tenant.ErrMissingTenantID) {
		t.Fatalf("create without tenant expected ErrMissingTenantID, got %v", err)
	}
}

func TestGormTenantIgnoreTablesAndNonTenantModels(t *testing.T) {
	gdb := openTestDB(t)
	// 无 tenant_id 列的表（globalDictDO）与 IgnoreTables（ignoredCfgDO）在无租户 ctx 下也正常读写
	if err := gdb.Create(&globalDictDO{Code: "dict-1"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&ignoredCfgDO{Key: "k1"}).Error; err != nil {
		t.Fatal(err)
	}
	var cfgs []ignoredCfgDO
	if err := gdb.Find(&cfgs).Error; err != nil || len(cfgs) != 1 {
		t.Fatalf("ignored table: %v %+v", err, cfgs)
	}
}
