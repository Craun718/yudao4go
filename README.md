# yudao4go

[![CI](https://github.com/Craun718/yudao4go/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/Craun718/yudao4go/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)

`yudao4go` 是为在 [yudao-cloud](https://github.com/YunaiV/yudao-cloud) 中接入 Go 微服务设计的公共库。目前适配 `yudao-cloud` `v2026.10`（JDK 8/11）。它帮助基于 Kratos v3 的微服务使用 Nacos 注册发现与配置、解析网关注入的登录身份、校验权限、隔离租户数据，并通过服务发现和灰度规则调用内部服务。

## 快速接入

需要 Go 1.26 或更新版本。发布 `v0.1.0` 后，在已初始化 Go module 的业务服务目录执行以下命令：

```bash
go get github.com/Craun718/yudao4go@v0.1.0
```

在业务代码中导入 `github.com/Craun718/yudao4go/contract`，即可使用与 `yudao-cloud` 对齐的 `CommonResult[T]`、`PageResult[T]` 和 `LoginUser`。完整服务组装示例见 [接入指南](docs/integration.md) 和 [组装冒烟测试](internal/smoke/integration_wiring_test.go)。

可运行的独立业务服务示例见 [examples/demo](examples/demo)，`yudao-cloud` 源码备份见 [examples/README.md](examples/README.md)。

接入真实环境时，准备可访问的 Nacos 2.x。使用权限、角色或租户远程校验时，还需要可发现的 `system-server`。`login-user` 由可信网关注入，服务入口的信任边界见 [接入约定](docs/conventions.md)。

## 包一览

| Package | 职责 |
|---|---|
| `contract` | 零外部依赖协议层：`CommonResult[T]`、`ErrorCode`、`PageParam`/`PageResult[T]`、`LoginUser`、请求头常量、`Int64`/`Time` |
| `errs` | `ErrorCode` 与 Kratos 错误互转、统一输出 `CommonResult`（HTTP 200）的 `ResponseEncoder`/`ErrorEncoder` |
| `nacos` | 基于 `nacos-sdk-go/v2` 的 Kratos `Registrar`/`Discovery` 与 `config.Source` 封装 |
| `config` | 按 `application.yaml` -> `application-{profile}.yaml` -> Nacos 顺序加载与合并 |
| `gray` | 对齐网关 `GrayLoadBalancer` 的按 `version` 与 `tag` 灰度 `selector.NodeFilter` 与入站中间件 |
| `middleware/loginuser` | 解析网关注入的 `login-user` 头，提供 `RequireLogin` 与 `RequireUserType` |
| `bootstrap` | 组装并启动 HTTP 服务，支持 Nacos 配置与注册、业务初始化及 HTTP 扩展 |
| `middleware/permission` | 对接 `system-server` 的权限/角色校验中间件（带 1 分钟本地缓存） |
| `middleware/tenant` | 对齐 `TenantSecurityWebFilter` 与 `TenantVisitContextInterceptor` 的多租户中间件 |
| `rpc` | 基于 Kratos `http.Client` + 服务发现 + 灰度的内部 RPC 客户端（头透传、`CommonResult` 解码、GET 重试） |
| `rpc/system` | `system-server` 租户校验与权限 RPC 封装 |
| `tenant` | 租户上下文、`RunIgnore`/`RunAs`、`HeaderInjector` 与带缓存的 `CachedValidator` |
| `tenant/gormtenant` | `gorm.Plugin` 行级多租户自动过滤与自动填充 |
| `db` | GORM 初始化、`BaseModel`/`TenantModel`、审计字段回调与 `Paginate[T]` |
| `cache` | 多租户感知缓存 Key 构造规则 |
| `cache/redis` | 单机 Redis 初始化与支持 TTL 的多租户 JSON 缓存 |
| `mq` | 不绑定具体 Broker 的 `Publisher`/`Subscriber` 抽象与租户头透传 |
| `observability` | OpenTelemetry 初始化与自动附带 `trace_id`/`tenant_id`/`user_id` 的 `slog.Handler` |

## 文档

- [接入指南](docs/integration.md)
- [接入约定与规范](docs/conventions.md)
- [Kratos v3 冒烟结论](docs/kratos-v3-notes.md)
- [示例与 yudao-cloud 源码备份](examples/README.md)

## 持续集成

[GitHub Actions](https://github.com/Craun718/yudao4go/actions/workflows/ci.yml) 在推送和拉取请求时运行 `make check`，覆盖编译、`go vet` 和全包竞态测试。独立的集成测试作业通过 Docker Compose 启动 Nacos 2.4.3，验证服务注册发现与配置读取。

## 许可证

本项目采用 [Apache License 2.0](LICENSE)。
