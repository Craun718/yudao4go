# yudao4go examples

本目录包含两类示例：

- `demo`：独立 Go module 的 Kratos 微服务示例，用于验证根模块可通过本地 `replace` 被外部业务服务使用。
- `yudao-cloud`：Git submodule 固定的 `yudao-cloud` 源码备份，用于版本对照与协议查阅，不在本仓库 CI 中编译 Java 工程。

## yudao-cloud source backup

| Item | Value |
|---|---|
| Path | `examples/yudao-cloud` |
| Upstream | <https://github.com/YunaiV/yudao-cloud> |
| Tag | `v2026.10(jdk8/11)` |
| Commit | `75bc1d58ed20ac26772c9e40070209f39ffdda2f` |
| License | Apache License 2.0 |

仓库中只提交 submodule 的 gitlink，不提交完整 Java 源码。检出后可执行：

```bash
git submodule update --init --recursive
git -C examples/yudao-cloud rev-parse HEAD
```

## demo service

`demo` 的 `go.mod` 使用：

```text
replace github.com/Craun718/yudao4go => ../..
```

默认读取 `application.yaml` 与 `application-local.yaml`。`nacos.addr` 为空时使用本地直连 `system-server`；非空时启用 Nacos 注册发现与配置中心。示例暴露：

- `GET /health`
- `GET /rpc-api/demo/ping?name=xxx`
- `GET /admin-api/demo/profile`
- `GET /admin-api/demo/permission`

本地检查：

```bash
make check-example
```

Nacos 集成检查会启动 `docker-compose.test.yml` 中的 Nacos 2.4.3：

```bash
make example-integration
```
