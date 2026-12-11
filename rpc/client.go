// Package rpc 提供调用 yudao-cloud Java/Go 内部服务的 HTTP 客户端：
// 基于 Kratos v3 http.Client + Discovery + 灰度过滤，自动透传网关/租户请求头并解码 CommonResult。
package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/registry"
	"github.com/go-kratos/kratos/v3/selector"
	"github.com/go-kratos/kratos/v3/transport"
	khttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/gray"
	"github.com/Craun718/yudao4go/middleware/loginuser"
)

// HeaderInjector 用于向出站 RPC 请求注入自定义上下文头（例如由 tenant 包注入 tenant-id）。
type HeaderInjector func(ctx context.Context, h transport.Header)

// Client 调用远程 yudao 微服务的 HTTP 客户端。
type Client struct {
	hc         *khttp.Client
	getRetries int
}

// Option 配置 Client。
type Option func(*options)

type options struct {
	endpoint   string
	discovery  registry.Discovery
	timeout    time.Duration
	getRetries int
	filters    []selector.NodeFilter
	mw         []middleware.Middleware
	injectors  []HeaderInjector
	kratosOpts []khttp.ClientOption
}

// WithEndpoint 指定目标服务地址（直连如 "http://127.0.0.1:48081" 或服务发现如 "discovery:///system-server"）。
func WithEndpoint(endpoint string) Option {
	return func(o *options) { o.endpoint = endpoint }
}

// WithService 使用服务名构造 "discovery:///<name>" 并配合 Discovery 进行负载均衡。
func WithService(serviceName string) Option {
	return func(o *options) { o.endpoint = "discovery:///" + strings.TrimPrefix(serviceName, "/") }
}

// WithDiscovery 注入服务发现（例如 nacos.NewRegistry 返回的实例）。
func WithDiscovery(d registry.Discovery) Option {
	return func(o *options) { o.discovery = d }
}

// WithTimeout 设置单次请求超时，默认 5s。
func WithTimeout(d time.Duration) Option {
	return func(o *options) { o.timeout = d }
}

// WithGetRetries 设置幂等 GET 请求在遇到网络错误或 5xx 时的最大重试次数（默认 0）。
func WithGetRetries(n int) Option {
	return func(o *options) { o.getRetries = n }
}

// WithNodeFilter 追加节点过滤器；默认已内置 gray.NodeFilter()。
func WithNodeFilter(filters ...selector.NodeFilter) Option {
	return func(o *options) { o.filters = append(o.filters, filters...) }
}

// WithMiddleware 追加 Kratos 客户端中间件。
func WithMiddleware(m ...middleware.Middleware) Option {
	return func(o *options) { o.mw = append(o.mw, m...) }
}

// WithHeaderInjector 注册出站请求头注入器。
func WithHeaderInjector(fns ...HeaderInjector) Option {
	return func(o *options) { o.injectors = append(o.injectors, fns...) }
}

// WithKratosOptions 透传原生 Kratos http.ClientOption。
func WithKratosOptions(opts ...khttp.ClientOption) Option {
	return func(o *options) { o.kratosOpts = append(o.kratosOpts, opts...) }
}

// NewClient 创建 RPC 客户端。
func NewClient(ctx context.Context, opts ...Option) (*Client, error) {
	o := options{
		timeout: 5 * time.Second,
		filters: []selector.NodeFilter{gray.NodeFilter()},
	}
	for _, opt := range opts {
		opt(&o)
	}
	if o.endpoint == "" {
		return nil, errors.New("rpc: endpoint or service name is required")
	}

	mws := make([]middleware.Middleware, 0, 1+len(o.mw))
	mws = append(mws, propagateHeadersMiddleware(o.injectors))
	mws = append(mws, o.mw...)

	kOpts := []khttp.ClientOption{
		khttp.WithEndpoint(o.endpoint),
		khttp.WithTimeout(o.timeout),
		khttp.WithNodeFilter(o.filters...),
		khttp.WithMiddleware(mws...),
		khttp.WithResponseDecoder(decodeCommonResult),
		khttp.WithErrorDecoder(decodeCommonResultError),
	}
	if o.discovery != nil {
		kOpts = append(kOpts, khttp.WithDiscovery(o.discovery))
	}
	kOpts = append(kOpts, o.kratosOpts...)

	hc, err := khttp.NewClient(ctx, kOpts...)
	if err != nil {
		return nil, err
	}
	return &Client{hc: hc, getRetries: max(0, o.getRetries)}, nil
}

// Invoke 发送任意 HTTP 方法请求并把 CommonResult.Data 解码到 reply（reply 可为 nil）。
func (c *Client) Invoke(ctx context.Context, method, path string, args, reply any, opts ...khttp.CallOption) error {
	return c.hc.Invoke(ctx, method, path, args, reply, opts...)
}

// Get 发送 GET 请求；query 可为 nil。遇到非业务错误（网络错误/5xx）时按 WithGetRetries 重试。
func (c *Client) Get(ctx context.Context, path string, query url.Values, reply any, opts ...khttp.CallOption) error {
	fullPath := appendQuery(path, query)
	var err error
	for attempt := 0; attempt <= c.getRetries; attempt++ {
		err = c.hc.Invoke(ctx, http.MethodGet, fullPath, nil, reply, opts...)
		if err == nil || !isRetryable(err) {
			return err
		}
	}
	return err
}

// Post 发送 POST JSON 请求。
func (c *Client) Post(ctx context.Context, path string, body, reply any, opts ...khttp.CallOption) error {
	return c.hc.Invoke(ctx, http.MethodPost, path, body, reply, opts...)
}

// Put 发送 PUT JSON 请求。
func (c *Client) Put(ctx context.Context, path string, body, reply any, opts ...khttp.CallOption) error {
	return c.hc.Invoke(ctx, http.MethodPut, path, body, reply, opts...)
}

// Delete 发送 DELETE 请求。
func (c *Client) Delete(ctx context.Context, path string, query url.Values, reply any, opts ...khttp.CallOption) error {
	return c.hc.Invoke(ctx, http.MethodDelete, appendQuery(path, query), nil, reply, opts...)
}

func appendQuery(path string, query url.Values) string {
	if len(query) == 0 {
		return path
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + query.Encode()
}

func isRetryable(err error) bool {
	var se *contract.ServiceError
	if errors.As(err, &se) {
		return false
	}
	if ke := kerrors.FromError(err); ke != nil && ke.Code >= 400 && ke.Code < 500 {
		return false
	}
	return true
}

func decodeCommonResult(_ context.Context, res *http.Response, out any) error {
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return fmt.Errorf("rpc: read response: %w", err)
	}
	var raw contract.CommonResult[json.RawMessage]
	if err := json.Unmarshal(body, &raw); err != nil {
		return fmt.Errorf("rpc: unmarshal CommonResult: %w", err)
	}
	if err := raw.Err(); err != nil {
		return err
	}
	if out == nil || len(raw.Data) == 0 || string(raw.Data) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw.Data, out); err != nil {
		return fmt.Errorf("rpc: unmarshal CommonResult.data: %w", err)
	}
	return nil
}

func decodeCommonResultError(_ context.Context, res *http.Response) error {
	if res.StatusCode >= 200 && res.StatusCode <= 299 {
		return nil
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err == nil && len(body) > 0 {
		var raw contract.CommonResult[json.RawMessage]
		if json.Unmarshal(body, &raw) == nil && raw.Code != contract.Success.Code {
			return raw.Err()
		}
	}
	return kerrors.Newf(res.StatusCode, "HTTP_ERROR", "rpc: http status %d", res.StatusCode)
}

var passThroughHeaders = []string{
	contract.HeaderTenantID,
	contract.HeaderVisitTenantID,
	contract.HeaderDataPermissionEnable,
}

func propagateHeadersMiddleware(injectors []HeaderInjector) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			ctr, ok := transport.FromClientContext(ctx)
			if !ok {
				return next(ctx, req)
			}
			out := ctr.RequestHeader()

			// 1. 登录用户优先从已解析的 context 编码；若无，则尝试从入站请求头透传。
			if out.Get(contract.HeaderLoginUser) == "" {
				if u, ok := loginuser.FromContext(ctx); ok {
					if encoded, err := contract.EncodeLoginUserHeader(u); err == nil {
						out.Set(contract.HeaderLoginUser, encoded)
					}
				}
			}

			// 2. 从入站请求头透传租户与数据权限头（不覆盖已设置的出站头）。
			if str, ok := transport.FromServerContext(ctx); ok {
				in := str.RequestHeader()
				if out.Get(contract.HeaderLoginUser) == "" {
					if v := in.Get(contract.HeaderLoginUser); v != "" {
						out.Set(contract.HeaderLoginUser, v)
					}
				}
				for _, k := range passThroughHeaders {
					if out.Get(k) == "" {
						if v := in.Get(k); v != "" {
							out.Set(k, v)
						}
					}
				}
			}

			// 3. 灰度信息透传。
			if gi, ok := gray.FromContext(ctx); ok {
				if gi.Version != "" && out.Get(contract.HeaderVersion) == "" {
					out.Set(contract.HeaderVersion, gi.Version)
				}
				if gi.Tag != "" && out.Get(contract.HeaderTag) == "" {
					out.Set(contract.HeaderTag, gi.Tag)
				}
			}

			// 4. 执行外部注入器（如 tenant 包注入最终 tenant-id）。
			for _, fn := range injectors {
				if fn != nil {
					fn(ctx, out)
				}
			}
			return next(ctx, req)
		}
	}
}
