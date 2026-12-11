# Go 服务接入 yudao-cloud 指南

本指南说明如何在基于 Kratos v3 的 Go 微服务中组装 `yudao4go.natsuu.top` 的各个模块。

## 1. 引入依赖

按 [README 的接入步骤](../README.md#快速接入) 将 `yudao-go` 克隆到业务服务目录旁，并在业务服务的 `go.mod` 中添加：

```go
replace yudao4go.natsuu.top => ../yudao-go
```

完整可运行示例见 [examples/demo](../examples/demo)。它使用独立 Go module、本地 `replace`、`application.yaml` + `application-local.yaml`，并覆盖本地直连与 Nacos 两种模式。

## 2. 典型服务组装代码

完整可编译示例见 [integration_wiring_test.go](../internal/smoke/integration_wiring_test.go)：

```go
// 1. Nacos 注册发现与配置
nacosCfg := nacos.Config{Addr: "127.0.0.1:8848", Namespace: "dev", Version: "1.0.0"}
reg, _ := nacos.NewRegistry(nacosCfg)
nacosSrc, _ := nacos.NewConfigSource(nacosCfg, nacos.DefaultDataID("demo-server", "local"), nacos.WithOptional(true))
cfg, _ := yconfig.New(yconfig.Options{Profile: "local", ExtraSources: []kconfig.Source{nacosSrc}})
_ = cfg

// 2. RPC 客户端（调 system-server）+ 租户校验器 + 权限检查器
rpcClient, _ := rpc.NewClient(ctx,
    rpc.WithService(system.ServiceName),
    rpc.WithDiscovery(reg),
    rpc.WithHeaderInjector(tenant.HeaderInjector()),
)
sysClient := system.NewClient(rpcClient)
tenantValidator := tenant.NewCachedValidator(sysClient)
permChecker := permission.NewCachedChecker(sysClient)

// 3. HTTP Server（CommonResult 编码器 + 中间件链）
enc := errs.NewEncoder()
opts := append(enc.ServerOptions(),
    khttp.Address(":8080"),
    khttp.Middleware(
        recovery.Recovery(),
        gray.ServerMiddleware(),
        loginuser.Server(),
        ytenant.Server(
            ytenant.WithValidator(tenantValidator),
            ytenant.WithVisitPermissionChecker(permChecker),
            ytenant.WithIgnoreURLs("/rpc-api/**", "/health"),
        ),
    ),
)
srv := khttp.NewServer(opts...)

// 4. 启动 Kratos App，写入 version/tag metadata 供网关灰度
app := kratos.New(
    kratos.Name("demo-server"),
    kratos.Version("1.0.0"),
    kratos.Metadata(nacos.InstanceMetadata("1.0.0", "")),
    kratos.Registrar(reg),
    kratos.Server(srv),
)
_ = app
```

本地和 Nacos YAML 可通过 `config.Options{ExpandEnv: true}` 启用环境变量展开，首次加载和热更新都会读取当前进程环境。
`${NAME}` 在变量缺失时保留原文，`${NAME:default}` 使用默认值。已设置的空变量优先于默认值，默认值可以包含冒号，例如 `${NACOS_ADDR:localhost:8848}`。
占据整个未加引号值的十进制整数可用于 `port: ${PORT:8080}`，引号内的值仍为字符串。启用该选项会改用环境变量解析，`KratosOpts` 仍可指定自定义 resolver。

## 3. yudao-gateway 路由配置

Kratos 的 Nacos 注册器会给 HTTP 服务名追加 `.http`。在 `yudao-gateway` 的 `application.yaml`（或 Nacos 动态路由）中使用实际注册名 `demo-server.http`：

```yaml
spring:
  cloud:
    gateway:
      routes:
        - id: demo-admin-api
          uri: grayLb://demo-server.http
          predicates:
            - Path=/admin-api/demo/**
        - id: demo-app-api
          uri: grayLb://demo-server.http
          predicates:
            - Path=/app-api/demo/**
```

## 4. Java 侧通过 Feign 调用 Go 服务

Go 服务注册为 `demo-server.http` 并暴露 `/rpc-api/demo/ping` 后，Java 侧可定义 Feign 接口：

```java
@FeignClient(name = "demo-server.http")
public interface DemoApi {
    @GetMapping("/rpc-api/demo/ping")
    CommonResult<String> ping(@RequestParam("name") String name);
}
```

## 数据库与 Redis

数据库驱动由业务模块按需安装。PostgreSQL 使用 `gorm.io/driver/postgres`，MySQL 使用 `gorm.io/driver/mysql`。把驱动创建的 Dialector 交给 `db.Open`。

```go
gdb, err := db.Open(ctx, postgres.Open(dsn), db.OpenOptions{
    Pool: db.PoolOptions{
        MaxOpenConns:    20,
        MaxIdleConns:    5,
        ConnMaxLifetime: 30 * time.Minute,
    },
    // Logger 接收 GORM logger，Plugins 接收 OTel tracing 等 GORM 插件。
})
```

`db.Open` 会验证连接、注册租户插件与审计回调。通过 `TenantOptions` 可以配置全局表或自定义租户列。业务查询应通过 `gdb.WithContext(ctx)` 传递租户与登录用户，服务退出时通过 `gdb.DB()` 取得连接池并关闭。

单机 Redis 使用 `github.com/redis/go-redis/v9` 的连接选项。以下示例中的 `cacheredis` 指本模块的 `cache/redis` 包，`goredis` 指 go-redis。

```go
client, err := cacheredis.Open(ctx, goredis.Options{Addr: redisAddr},
    cache.WithIgnorePrefixes("dict_data"))
// 成功创建后，由服务在退出时调用 client.Close()。
err = client.SetJSON(ctx, "order", order, 5*time.Minute, orderID)
err = client.GetJSON(ctx, "order", &order, orderID)
```

JSON 读写沿用 `cache.KeyBuilder`，从上下文追加租户后缀。正 TTL 设置有效期，零 TTL 长期保存。键缺失或过期时，`GetJSON` 返回 `cacheredis.ErrMiss`。设置 `YUDAO_REDIS_TEST_ADDR` 指向临时 Redis 实例后，运行 `go test ./cache/redis` 可验证读写、TTL 和租户隔离。
