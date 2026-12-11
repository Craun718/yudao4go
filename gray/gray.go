// Package gray 实现与 yudao-cloud 网关 GrayLoadBalancer 一致的灰度路由与环境标签过滤。
package gray

import (
	"context"
	"os"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/selector"
	"github.com/go-kratos/kratos/v3/transport"

	"github.com/Craun718/yudao4go/contract"
)

const hostNamePlaceholder = "${HOSTNAME}"

type ctxKey struct{}

// Info 保存当前请求的灰度版本号与环境标签。
type Info struct {
	Version string
	Tag     string
}

// WithInfo 把灰度信息写入 context。
func WithInfo(ctx context.Context, info Info) context.Context {
	return context.WithValue(ctx, ctxKey{}, info)
}

// FromContext 从 context 读取灰度信息。
func FromContext(ctx context.Context) (Info, bool) {
	if ctx == nil {
		return Info{}, false
	}
	v, ok := ctx.Value(ctxKey{}).(Info)
	return v, ok
}

// ResolveTag 解析 tag 值：若为 "${HOSTNAME}"，替换为本机主机名（对齐 Java EnvUtils）。
func ResolveTag(tag string) string {
	if tag == hostNamePlaceholder {
		if h, err := os.Hostname(); err == nil && h != "" {
			return h
		}
	}
	return tag
}

// ServerMiddleware 从入站请求头读取 version 与 tag 并写入 context，供后续 RPC 调用路由与透传。
func ServerMiddleware() middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			if tr, ok := transport.FromServerContext(ctx); ok {
				h := tr.RequestHeader()
				v := h.Get(contract.HeaderVersion)
				t := ResolveTag(h.Get(contract.HeaderTag))
				if v != "" || t != "" {
					ctx = WithInfo(ctx, Info{Version: v, Tag: t})
				}
			}
			return next(ctx, req)
		}
	}
}

// NodeFilter 返回实现 Kratos selector.NodeFilter 的灰度过滤器，规则完全对齐 yudao-cloud GrayLoadBalancer：
//  1. 按 version 匹配 metadata["version"]（兼容 node.Version()）；无匹配时降级返回全部节点；
//  2. 按 tag 过滤：无 tag 时优先过滤掉带 tag 的节点；有 tag 时匹配 metadata["tag"]；无匹配时降级保留上一步结果。
func NodeFilter() selector.NodeFilter {
	return func(ctx context.Context, nodes []selector.Node) []selector.Node {
		if len(nodes) == 0 {
			return nodes
		}
		info, _ := FromContext(ctx)

		chosen := filterByVersion(nodes, info.Version)
		chosen = filterByTag(chosen, info.Tag)
		return chosen
	}
}

func filterByVersion(nodes []selector.Node, version string) []selector.Node {
	if version == "" {
		return nodes
	}
	matched := make([]selector.Node, 0, len(nodes))
	for _, n := range nodes {
		v := n.Metadata()[contract.HeaderVersion]
		if v == "" {
			v = n.Version()
		}
		if v == version {
			matched = append(matched, n)
		}
	}
	if len(matched) == 0 {
		return nodes
	}
	return matched
}

func filterByTag(nodes []selector.Node, tag string) []selector.Node {
	matched := make([]selector.Node, 0, len(nodes))
	if tag == "" {
		for _, n := range nodes {
			if n.Metadata()[contract.HeaderTag] == "" {
				matched = append(matched, n)
			}
		}
	} else {
		for _, n := range nodes {
			if n.Metadata()[contract.HeaderTag] == tag {
				matched = append(matched, n)
			}
		}
	}
	if len(matched) == 0 {
		return nodes
	}
	return matched
}
