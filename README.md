# yudao-go

`yudao-cloud` 的 Go 公共基座库（基于 Kratos v3）：提供适配器、中间件与公共基础设施代码，使新的 Go 微服务可以无缝接入 `yudao-cloud` 的 Nacos 注册配置、网关 `login-user` 鉴权、行级多租户、灰度路由与内部 RPC 体系。

> 本仓库仅提供公共代码基座，不含任何业务微服务实现。

## 包一览

| Package | 职责 |
|---|---|
| `contract` | 零外部依赖协议层：`CommonResult[T]`、`ErrorCode`、`PageParam`/`PageResult[T]`、`LoginUser`、请求头常量、`Int64`/`Time` |
| `errs` | `ErrorCode` 与 Kratos 错误互转、统一输出 `CommonResult`（HTTP 200）的 `ResponseEncoder`/`ErrorEncoder` |
| `nacos` | 基于 `nacos-sdk-go/v2` 的 Kratos `Registrar`/`Discovery` 与 `config.Source` 封装 |
| `config` | 按 `application.yaml` -> `application-{profile}.yaml` -> Nacos 顺序加载与合并 |
| `gray` | 对齐网关 `GrayLoadBalancer` 的按 `version` 与 `tag` 灰度 `selector.NodeFilter` 与入站中间件 |
| `middleware/loginuser` | 解析网关注入的 `login-user` 头与 `RequireLogin` 中间件 |
| `middleware/permission` | 对接 `system-server` 的权限/角色校验中间件（带 1 分钟本地缓存） |
| `middleware/tenant` | 对齐 `TenantSecurityWebFilter` 与 `TenantVisitContextInterceptor` 的多租户中间件 |
| `rpc` | 基于 Kratos `http.Client` + 服务发现 + 灰度的内部 RPC 客户端（头透传、`CommonResult` 解码、GET 重试） |
| `rpc/system` | `system-server` 租户校验与权限 RPC 封装 |
| `tenant` | 租户上下文、`RunIgnore`/`RunAs`、`HeaderInjector` 与带缓存的 `CachedValidator` |
| `tenant/gormtenant` | `gorm.Plugin` 行级多租户自动过滤与自动填充 |
| `db` | `BaseModel`/`TenantModel`、审计字段回调与 `Paginate[T]` |
| `cache` | 多租户感知缓存 Key 构造规则 |
| `mq` | 不绑定具体 Broker 的 `Publisher`/`Subscriber` 抽象与租户头透传 |
| `observability` | OpenTelemetry 初始化与自动附带 `trace_id`/`tenant_id`/`user_id` 的 `slog.Handler` |

## 文档与验证

- [接入指南](docs/integration.md)
- [接入约定与规范](docs/conventions.md)
- [Kratos v3 冒烟结论](docs/kratos-v3-notes.md)

```bash
# 编译、vet 与竞态测试
make check

# Nacos 2.x 集成测试（需先 docker compose -f docker-compose.test.yml up -d）
go test -tags=integration ./nacos/...
```
