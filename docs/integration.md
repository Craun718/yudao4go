# Go 服务接入 yudao-cloud 指南

本指南说明如何在基于 Kratos v3 的 Go 微服务中组装 `yudao4go.natsuu.top` 的各个模块。

## 1. 引入依赖

若暂未部署私有 Go proxy / vanities 域名，可在业务服务 `go.mod` 中配置：

```text
GOPRIVATE=yudao4go.natsuu.top
```

并在开发机使用本地 `replace`（或指向私有 Git 仓库）：

```go
replace yudao4go.natsuu.top => /Users/sander/coding/lib/yudao-go
```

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

## 3. yudao-gateway 路由配置

在 `yudao-gateway` 的 `application.yaml`（或 Nacos 动态路由）添加：

```yaml
spring:
  cloud:
    gateway:
      routes:
        - id: demo-admin-api
          uri: grayLb://demo-server
          predicates:
            - Path=/admin-api/demo/**
        - id: demo-app-api
          uri: grayLb://demo-server
          predicates:
            - Path=/app-api/demo/**
```

## 4. Java 侧通过 Feign 调用 Go 服务

Go 服务注册为 `demo-server` 并暴露 `/rpc-api/demo/ping` 后，Java 侧直接定义 Feign 接口：

```java
@FeignClient(name = "demo-server")
public interface DemoApi {
    @GetMapping("/rpc-api/demo/ping")
    CommonResult<String> ping(@RequestParam("name") String name);
}
```
