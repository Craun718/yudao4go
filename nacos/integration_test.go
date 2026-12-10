//go:build integration

package nacos

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v3/registry"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
)

func testNacosConfig() Config {
	addr := os.Getenv("NACOS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8848"
	}
	ns := os.Getenv("NACOS_NAMESPACE")
	return Config{
		Addr:      addr,
		Namespace: ns,
		Username:  os.Getenv("NACOS_USERNAME"),
		Password:  os.Getenv("NACOS_PASSWORD"),
	}
}

func TestIntegrationRegistryLifecycle(t *testing.T) {
	cfg := testNacosConfig()
	reg, err := NewRegistry(cfg)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	si := &registry.ServiceInstance{
		ID:        "yudao-go-it-1",
		Name:      "yudao-go-it-svc",
		Version:   "1.2.3",
		Metadata:  InstanceMetadata("1.2.3", "it"),
		Endpoints: []string{"http://127.0.0.1:18080"},
	}

	if err := reg.Register(ctx, si); err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	t.Cleanup(func() {
		_ = reg.Deregister(context.Background(), si)
	})

	// Kratos 将协议后缀添加到注册名，发现时使用完整的 Nacos 服务名。
	serviceName := si.Name + ".http"
	var found []*registry.ServiceInstance
	var lookupErr error
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		found, lookupErr = reg.GetService(ctx, serviceName)
		if lookupErr == nil && len(found) > 0 {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if lookupErr != nil || len(found) == 0 {
		t.Fatalf("service %s not discovered in time: %v", serviceName, lookupErr)
	}
	if found[0].Metadata[MetadataVersion] != "1.2.3" || found[0].Metadata[MetadataTag] != "it" {
		t.Fatalf("unexpected metadata: %+v", found[0].Metadata)
	}

	if err := reg.Deregister(ctx, si); err != nil {
		t.Fatalf("Deregister failed: %v", err)
	}
}

func TestIntegrationConfigSource(t *testing.T) {
	cfg := testNacosConfig()
	cli, err := NewConfigClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	dataID := DefaultDataID("yudao-go-it", "test")
	const content = "app:\n  name: yudao-go-it\n"
	ok, err := cli.PublishConfig(vo.ConfigParam{
		DataId:  dataID,
		Group:   DefaultGroup,
		Content: content,
		Type:    "yaml",
	})
	if err != nil || !ok {
		t.Fatalf("PublishConfig: ok=%v err=%v", ok, err)
	}
	t.Cleanup(func() {
		_, _ = cli.DeleteConfig(vo.ConfigParam{DataId: dataID, Group: DefaultGroup})
	})

	src := NewConfigSourceWithClient(cli, DefaultGroup, dataID)
	// 配置发布成功后，Nacos 仍需要将变更同步到查询缓存。
	deadline := time.Now().Add(10 * time.Second)
	for {
		kvs, err := src.Load()
		if err == nil && len(kvs) == 1 && string(kvs[0].Value) == content {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("Load did not return published config %s: err=%v, entries=%d", dataID, err, len(kvs))
		}
		time.Sleep(250 * time.Millisecond)
	}
}
