// Package db 提供基于 gorm 的基础数据模型（对齐 yudao BaseDO/TenantBaseDO）、审计字段自动填充与分页查询辅助。
package db

import (
	"strconv"
	"time"

	"gorm.io/gorm"
	"gorm.io/plugin/soft_delete"

	"github.com/Craun718/yudao4go/middleware/loginuser"
)

// BaseModel 通用基础字段，对应 Java 的 BaseDO（含 0/1 标记逻辑删除）。
type BaseModel struct {
	CreateTime time.Time             `gorm:"column:create_time;autoCreateTime" json:"createTime"`
	UpdateTime time.Time             `gorm:"column:update_time;autoUpdateTime" json:"updateTime"`
	Creator    string                `gorm:"column:creator;type:varchar(64);default:''" json:"creator"`
	Updater    string                `gorm:"column:updater;type:varchar(64);default:''" json:"updater"`
	Deleted    soft_delete.DeletedAt `gorm:"column:deleted;softDelete:flag;default:0" json:"deleted"`
}

// TenantModel 多租户基础字段，对应 Java 的 TenantBaseDO。
type TenantModel struct {
	BaseModel
	TenantID int64 `gorm:"column:tenant_id;not null;default:0" json:"tenantId"`
}

// RegisterAuditCallbacks 注册 gorm 回调：在 Create/Update 时从 context 自动填充 Creator / Updater。
func RegisterAuditCallbacks(gdb *gorm.DB) error {
	if err := gdb.Callback().Create().Before("gorm:create").Register("yudao:audit_create", func(tx *gorm.DB) {
		uid := currentUserIDStr(tx)
		if uid == "" || tx.Statement.Schema == nil {
			return
		}
		if f := tx.Statement.Schema.LookUpField("Creator"); f != nil {
			if _, isZero := f.ValueOf(tx.Statement.Context, tx.Statement.ReflectValue); isZero {
				tx.Statement.SetColumn("creator", uid)
			}
		}
		if f := tx.Statement.Schema.LookUpField("Updater"); f != nil {
			if _, isZero := f.ValueOf(tx.Statement.Context, tx.Statement.ReflectValue); isZero {
				tx.Statement.SetColumn("updater", uid)
			}
		}
	}); err != nil {
		return err
	}

	return gdb.Callback().Update().Before("gorm:update").Register("yudao:audit_update", func(tx *gorm.DB) {
		uid := currentUserIDStr(tx)
		if uid == "" || tx.Statement.Schema == nil {
			return
		}
		if tx.Statement.Schema.LookUpField("Updater") != nil {
			tx.Statement.SetColumn("updater", uid)
		}
	})
}

func currentUserIDStr(tx *gorm.DB) string {
	if tx == nil || tx.Statement == nil || tx.Statement.Context == nil {
		return ""
	}
	id := loginuser.UserID(tx.Statement.Context)
	if id <= 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}
