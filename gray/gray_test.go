package gray

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/go-kratos/kratos/v3/registry"
	"github.com/go-kratos/kratos/v3/selector"
	"github.com/go-kratos/kratos/v3/transport"
)

func makeNode(id, version, tag string) selector.Node {
	md := map[string]string{}
	if version != "" {
		md["version"] = version
	}
	if tag != "" {
		md["tag"] = tag
	}
	return selector.NewNode("http", id, &registry.ServiceInstance{
		ID:       id,
		Name:     "svc",
		Version:  version,
		Metadata: md,
	})
}

func ids(nodes []selector.Node) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n.Address()
	}
	return out
}

func TestNodeFilter(t *testing.T) {
	nodes := []selector.Node{
		makeNode("v1-notag", "1.0.0", ""),
		makeNode("v1-dev", "1.0.0", "dev"),
		makeNode("v2-notag", "2.0.0", ""),
		makeNode("v2-dev", "2.0.0", "dev"),
	}
	f := NodeFilter()

	// 1. 无 version 无 tag：过滤掉带 tag 的节点
	got := ids(f(context.Background(), nodes))
	if len(got) != 2 || got[0] != "v1-notag" || got[1] != "v2-notag" {
		t.Fatalf("no version no tag: %v", got)
	}

	// 2. 指定 version=2.0.0 无 tag：只剩 v2-notag
	got = ids(f(WithInfo(context.Background(), Info{Version: "2.0.0"}), nodes))
	if len(got) != 1 || got[0] != "v2-notag" {
		t.Fatalf("v2 no tag: %v", got)
	}

	// 3. 指定 version=2.0.0, tag=dev：只剩 v2-dev
	got = ids(f(WithInfo(context.Background(), Info{Version: "2.0.0", Tag: "dev"}), nodes))
	if len(got) != 1 || got[0] != "v2-dev" {
		t.Fatalf("v2 dev: %v", got)
	}

	// 4. version 不存在时降级全部，再按 tag=dev 过滤
	got = ids(f(WithInfo(context.Background(), Info{Version: "9.9.9", Tag: "dev"}), nodes))
	if len(got) != 2 || got[0] != "v1-dev" || got[1] != "v2-dev" {
		t.Fatalf("fallback version: %v", got)
	}

	// 5. tag 不存在时降级保留上一步结果
	got = ids(f(WithInfo(context.Background(), Info{Version: "1.0.0", Tag: "unknown"}), nodes))
	if len(got) != 2 || got[0] != "v1-notag" || got[1] != "v1-dev" {
		t.Fatalf("fallback tag: %v", got)
	}
}

func TestResolveTagHostname(t *testing.T) {
	h, _ := os.Hostname()
	if got := ResolveTag(hostNamePlaceholder); h != "" && got != h {
		t.Fatalf("got %q want %q", got, h)
	}
	if got := ResolveTag("feat-1"); got != "feat-1" {
		t.Fatal(got)
	}
}

type fakeHeader http.Header

func (h fakeHeader) Get(k string) string      { return http.Header(h).Get(k) }
func (h fakeHeader) Set(k, v string)          { http.Header(h).Set(k, v) }
func (h fakeHeader) Add(k, v string)          { http.Header(h).Add(k, v) }
func (h fakeHeader) Keys() []string           { return nil }
func (h fakeHeader) Values(k string) []string { return http.Header(h).Values(k) }

type fakeTransport struct{ hdr fakeHeader }

func (t fakeTransport) Kind() transport.Kind            { return transport.KindHTTP }
func (t fakeTransport) Endpoint() string                { return "" }
func (t fakeTransport) Operation() string               { return "" }
func (t fakeTransport) RequestHeader() transport.Header { return t.hdr }
func (t fakeTransport) ReplyHeader() transport.Header   { return fakeHeader{} }

func TestServerMiddleware(t *testing.T) {
	hdr := fakeHeader{}
	hdr.Set("version", "2.1.0")
	hdr.Set("tag", "alice")
	ctx := transport.NewServerContext(context.Background(), fakeTransport{hdr: hdr})

	var captured Info
	h := ServerMiddleware()(func(ctx context.Context, req any) (any, error) {
		captured, _ = FromContext(ctx)
		return "ok", nil
	})
	if _, err := h(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if captured.Version != "2.1.0" || captured.Tag != "alice" {
		t.Fatalf("unexpected captured: %+v", captured)
	}
}
