package db

import (
	"context"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/middleware/loginuser"
)

type sampleItem struct {
	ID   int64  `gorm:"primaryKey;autoIncrement"`
	Name string `gorm:"size:64"`
	TenantModel
}

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := RegisterAuditCallbacks(gdb); err != nil {
		t.Fatal(err)
	}
	if err := gdb.AutoMigrate(&sampleItem{}); err != nil {
		t.Fatal(err)
	}
	return gdb
}

func TestAuditCallbacksAndSoftDelete(t *testing.T) {
	gdb := openTestDB(t)
	ctx := loginuser.WithUser(context.Background(), &contract.LoginUser{ID: 88, TenantID: 1})

	item := sampleItem{Name: "alpha"}
	if err := gdb.WithContext(ctx).Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	if item.Creator != "88" || item.Updater != "88" || item.Deleted != 0 {
		t.Fatalf("unexpected created item: %+v", item)
	}

	ctx2 := loginuser.WithUser(context.Background(), &contract.LoginUser{ID: 99, TenantID: 1})
	if err := gdb.WithContext(ctx2).Model(&item).Update("name", "beta").Error; err != nil {
		t.Fatal(err)
	}
	var got sampleItem
	if err := gdb.First(&got, item.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Updater != "99" || got.Name != "beta" {
		t.Fatalf("unexpected updated item: %+v", got)
	}

	// 软删除后默认查询不可见
	if err := gdb.Delete(&item).Error; err != nil {
		t.Fatal(err)
	}
	var cnt int64
	if err := gdb.Model(&sampleItem{}).Count(&cnt).Error; err != nil || cnt != 0 {
		t.Fatalf("soft delete count=%d err=%v", cnt, err)
	}
}

func TestPaginate(t *testing.T) {
	gdb := openTestDB(t)
	for i := 0; i < 5; i++ {
		_ = gdb.Create(&sampleItem{Name: "item"}).Error
	}

	page, err := Paginate[sampleItem](gdb.Model(&sampleItem{}).Order("id asc"), contract.PageParam{PageNo: 2, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 5 || len(page.List) != 2 || page.List[0].ID != 3 {
		t.Fatalf("unexpected page: %+v", page)
	}

	all, err := Paginate[sampleItem](gdb.Model(&sampleItem{}), contract.PageParam{PageNo: 1, PageSize: contract.PageSizeNone})
	if err != nil || len(all.List) != 5 {
		t.Fatalf("PageSizeNone: %+v %v", all, err)
	}
}
