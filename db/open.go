package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Craun718/yudao4go/tenant/gormtenant"
)

// PoolOptions 配置 SQL 连接池。零值保留 database/sql 的默认设置。
type PoolOptions struct {
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
}

// OpenOptions 配置连接池、日志、租户规则和附加插件（例如 OTel tracing 插件）。
type OpenOptions struct {
	Pool          PoolOptions
	Logger        logger.Interface
	TenantOptions []gormtenant.Option
	Plugins       []gorm.Plugin
}

// Open 初始化 GORM、验证数据库连接，并注册租户插件和审计回调。
// 调用方选择 Dialector，并在服务退出时通过 DB() 获取并关闭 SQL 连接池。
func Open(ctx context.Context, dialector gorm.Dialector, opts OpenOptions) (*gorm.DB, error) {
	if dialector == nil {
		return nil, errors.New("db: missing GORM dialector")
	}
	gdb, err := gorm.Open(dialector, &gorm.Config{Logger: opts.Logger, DisableAutomaticPing: true})
	if err != nil {
		return nil, fmt.Errorf("db: open: %w", err)
	}
	pool, err := gdb.DB()
	if err != nil {
		return nil, fmt.Errorf("db: get connection pool: %w", err)
	}

	if opts.Pool.MaxOpenConns != 0 {
		pool.SetMaxOpenConns(opts.Pool.MaxOpenConns)
	}
	if opts.Pool.MaxIdleConns != 0 {
		pool.SetMaxIdleConns(opts.Pool.MaxIdleConns)
	}
	pool.SetConnMaxLifetime(opts.Pool.ConnMaxLifetime)
	pool.SetConnMaxIdleTime(opts.Pool.ConnMaxIdleTime)

	if err := pool.PingContext(ctx); err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	if err := gdb.Use(gormtenant.New(opts.TenantOptions...)); err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("db: register tenant plugin: %w", err)
	}
	if err := RegisterAuditCallbacks(gdb); err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("db: register audit callbacks: %w", err)
	}
	for _, plugin := range opts.Plugins {
		if err := gdb.Use(plugin); err != nil {
			_ = pool.Close()
			return nil, fmt.Errorf("db: register plugin %q: %w", plugin.Name(), err)
		}
	}
	return gdb, nil
}
