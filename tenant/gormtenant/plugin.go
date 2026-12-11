// Package gormtenant 提供基于 gorm.Plugin 的行级多租户隔离插件，
// 对齐 yudao-cloud MyBatis-Plus TenantDatabaseInterceptor：
//   - Query / Row / Update / Delete 自动附加 WHERE <table.tenant_id> = ?；
//   - Create 自动填充 tenant_id；
//   - 上下文标记 Ignore 或命中 IgnoreTables 或模型无 tenant_id 列时跳过；
//   - 未忽略且上下文缺失租户编号时直接报错（tenant.ErrMissingTenantID）。
//
// 注意：原生 SQL（db.Raw/Exec）不会被自动改写，需调用方自行保证租户条件。
package gormtenant

import (
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Craun718/yudao4go/tenant"
)

const defaultColumn = "tenant_id"

// Plugin 实现 gorm.Plugin。
type Plugin struct {
	column       string
	ignoreTables map[string]struct{}
}

// Option 配置 Plugin。
type Option func(*Plugin)

// WithColumn 自定义租户列名，默认 "tenant_id"。
func WithColumn(col string) Option {
	return func(p *Plugin) {
		if col != "" {
			p.column = col
		}
	}
}

// WithIgnoreTables 配置忽略多租户的表名（大小写不敏感）。
func WithIgnoreTables(tables ...string) Option {
	return func(p *Plugin) {
		for _, t := range tables {
			if t != "" {
				p.ignoreTables[strings.ToLower(t)] = struct{}{}
			}
		}
	}
}

// New 创建 gorm 多租户插件。
func New(opts ...Option) *Plugin {
	p := &Plugin{
		column:       defaultColumn,
		ignoreTables: make(map[string]struct{}),
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

// Name 实现 gorm.Plugin。
func (p *Plugin) Name() string { return "yudao:tenant" }

// Initialize 实现 gorm.Plugin，注册 Create/Query/Row/Update/Delete 回调。
func (p *Plugin) Initialize(db *gorm.DB) error {
	if err := db.Callback().Create().Before("gorm:create").Register("yudao:tenant_create", p.beforeCreate); err != nil {
		return err
	}
	if err := db.Callback().Query().Before("gorm:query").Register("yudao:tenant_query", p.beforeFilter); err != nil {
		return err
	}
	if err := db.Callback().Row().Before("gorm:row").Register("yudao:tenant_row", p.beforeFilter); err != nil {
		return err
	}
	if err := db.Callback().Update().Before("gorm:update").Register("yudao:tenant_update", p.beforeFilter); err != nil {
		return err
	}
	return db.Callback().Delete().Before("gorm:delete").Register("yudao:tenant_delete", p.beforeFilter)
}

func (p *Plugin) shouldIgnore(tx *gorm.DB) bool {
	if tx == nil || tx.Statement == nil {
		return true
	}
	if tenant.IsIgnore(tx.Statement.Context) {
		return true
	}
	if tx.Statement.Table != "" {
		if _, ok := p.ignoreTables[strings.ToLower(tx.Statement.Table)]; ok {
			return true
		}
	}
	// 若绑定了模型 Schema，检查表名与是否存在 tenant_id 列；不含该列的全局表自动忽略。
	if s := tx.Statement.Schema; s != nil {
		if _, ok := p.ignoreTables[strings.ToLower(s.Table)]; ok {
			return true
		}
		if s.LookUpField(p.column) == nil {
			return true
		}
	} else if tx.Statement.Table == "" {
		// 纯 Raw SQL 无 Table 与 Schema 时不拦截（已在包注释提示）。
		return true
	}
	return false
}

func (p *Plugin) beforeCreate(tx *gorm.DB) {
	if p.shouldIgnore(tx) {
		return
	}
	tid, err := tenant.RequiredTenantID(tx.Statement.Context)
	if err != nil {
		_ = tx.AddError(err)
		return
	}
	if s := tx.Statement.Schema; s != nil {
		if f := s.LookUpField(p.column); f != nil {
			if val, isZero := f.ValueOf(tx.Statement.Context, tx.Statement.ReflectValue); isZero || val == int64(0) {
				tx.Statement.SetColumn(p.column, tid)
			}
		}
	}
}

func (p *Plugin) beforeFilter(tx *gorm.DB) {
	if p.shouldIgnore(tx) {
		return
	}
	tid, err := tenant.RequiredTenantID(tx.Statement.Context)
	if err != nil {
		_ = tx.AddError(err)
		return
	}
	tx.Statement.AddClause(clause.Where{
		Exprs: []clause.Expression{
			clause.Eq{
				Column: clause.Column{Table: clause.CurrentTable, Name: p.column},
				Value:  tid,
			},
		},
	})
}
