# Kratos v3 冒烟结论

核实日期：2026-12-10。

## 版本
- `github.com/go-kratos/kratos/v3 v3.0.0`（2026-06-26 发布），go.mod 要求 `go 1.25.0`。
- **grpc 必须升级到 ≥ v1.85**：Go 1.27 把 http2 服务端并入标准库，`golang.org/x/net/http2` 默认不再编译服务端（`//go:build !(go1.27 && !http2legacy)`），
  Kratos v3.0.0 依赖的 `grpc v1.81.0` 在 Go 1.27 下无法编译（`undefined: http2.TrailerPrefix`）。
  本仓库已升级到 `grpc v1.85.1`，连带 `go` 指令变为 `1.26.0`（grpc 的要求）。
- 因此本库最低 Go 版本为 **1.26**（原计划 1.25）。

## 已确认的签名（由 `internal/smoke` 编译期锁定）
- `middleware.Middleware = func(Handler) Handler`，`Handler = func(ctx, req any) (any, error)`，`middleware.Chain(...)`。
- `registry.Registrar{Register,Deregister}`、`registry.Discovery{GetService,Watch}`、`registry.ServiceInstance{ID,Name,Version,Metadata,Endpoints}`。
- `config.Source{Load() ([]*KeyValue, error); Watch() (Watcher, error)}`。
- `selector.NodeFilter = func(context.Context, []Node) []Node`。
- `transport/http`：`EncodeResponseFunc(w, r, any) error`、`EncodeErrorFunc(w, r, err)`、`DecodeResponseFunc`、`DecodeErrorFunc`、`EncodeRequestFunc`；
  客户端选项含 `WithDiscovery`、`WithNodeFilter`、`WithMiddleware`、`WithResponseDecoder`、`WithErrorDecoder`。
- 以上与 v2 基本同形，迁移成本低。

## Nacos contrib（独立 module，无正式 tag，仅 pseudo-version）
- `github.com/go-kratos/kratos/contrib/registry/nacos/v3 v3.0.0-20261123032133-56cfd65deee9`
  依赖 `kratos/v3 v3.0.0`、`nacos-sdk-go/v2 v2.3.5`（兼容 Nacos 2.x）。`contrib/config/nacos/v3` 同版本存在。
- 结论：**可用，走 contrib 封装**；在 commit 6 实际引入时再验证编译，若失败则改自实现 `registry`。

## 环境注意
- 沙箱内无法写 Go 模块缓存；拉取新依赖（`go get` / `go mod tidy`）需在沙箱外执行。
