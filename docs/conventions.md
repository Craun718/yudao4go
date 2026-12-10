# 接入约定与规范

本文档约定 Go 微服务接入 `yudao-cloud` 时必须遵守的协议与边界。

## 1. 请求头与信任边界

- `login-user`：由 `yudao-gateway` 验签/鉴权后注入的 URL 编码 JSON，包含 `id`、`userType`、`tenantId`、`scopes`、`expiresTime` 等。
- `tenant-id` / `visit-tenant-id`：租户编号与管理员切换租户编号。
- `data-permission-enable`：数据权限开关（仅允许内部 RPC 传递，网关会对外部请求剥离）。
- `version` / `tag`：灰度版本号与环境标签（`tag` 为 `${HOSTNAME}` 时由服务解析为本机主机名）。

> **安全边界**：`yudao-gateway` 在请求进入时先剥离外部伪造的 `login-user` 与 `data-permission-enable`；Go 服务直接信任来自网关或内部 RPC 的 `login-user`，因此 **Go 服务不得直接暴露到公网**，仅限内网 / 集群内由网关或内部服务访问。

## 2. 统一响应与错误码

- HTTP 状态码：业务错误与 4xx/5xx 统一通过 `errs.Encoder` 输出 HTTP `200`，错误信息放在 JSON 响应体的 `code` / `msg` 中（与 Java `GlobalExceptionHandler` 一致）。
- 成功响应：`{"code":0,"msg":"","data":...}`。
- 业务错误码区间（10 位整数 `1-SSS-MMM-EEE`，参照 `ServiceErrorCodeRange.java`）：
  - Java 已占用：`1-001`（infra）至 `1-023`（ai 前段）。
  - **建议 Go 新微服务从 `1-030-000-000` 起步**，按模块顺序递增（如 `1-030`、`1-031`...），避免与 Java 模块冲突。
- `Long` 与 `LocalDateTime`：
  - 超出 JS 安全整数（`±9007199254740991`）的 `int64` 使用 `contract.Int64` 序列化为字符串；
  - 时间字段在需要毫秒时间戳兼容时使用 `contract.Time`。

## 3. 多租户与数据库

- 隔离方式：**共享库、共享表、行级隔离**（`tenant_id` 列），与 `yudao-cloud` 保持一致。
- 所有需要租户隔离的表嵌入 `db.TenantModel`，全局表嵌入 `db.BaseModel` 或加入 `gormtenant.WithIgnoreTables(...)`。
- 原生 SQL（`db.Raw` / `db.Exec`）不会被 `gormtenant` 自动注入 `tenant_id = ?`，编写原生 SQL 时必须手动拼接租户条件或使用 `tenant.RequiredTenantID(ctx)`。

## 4. 内部 RPC 约定

- 路径前缀统一使用 `contract.RPCAPIPrefix`（`/rpc-api`），例如 `/rpc-api/<module>/<resource>/<action>`。
- Go 调 Java：使用 `rpc.NewClient`（自动携带 `login-user`、`tenant-id`、`visit-tenant-id`、`data-permission-enable`、`version`、`tag`）。
- Java 调 Go：Go 服务暴露 `/rpc-api/...` HTTP 接口，Java 侧编写对应的 `@FeignClient(name = "<go-service-name>")` 接口即可。
