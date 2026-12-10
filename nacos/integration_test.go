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

	// 等待 Nacos 服务列表同步
	var found []*registry.ServiceInstance
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		list, err := reg.GetService(ctx, si.Name)
		if err == nil && len(list) > 0 {
			found = list
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if len(found) == 0 {
		t.Fatalf("service %s not discovered in time", si.Name)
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
	ok, err := cli.PublishConfig(vo.ConfigParam{
		DataId:  dataID,
		Group:   DefaultGroup,
		Content: "app:\n  name: yudao-go-it\n",
		Type:    "yaml",
	})
	if err != nil || !ok {
		t.Fatalf("PublishConfig: ok=%v err=%v", ok, err)
	}
	t.Cleanup(func() {
		_, _ = cli.DeleteConfig(vo.ConfigParam{DataId: dataID, Group: DefaultGroup})
	})

	src := NewConfigSourceWithClient(cli, DefaultGroup, dataID)
	kvs, err := src.Load()
	if err != nil || len(kvs) != 1 || string(kvs[0].Value) == "" {
		t.Fatalf("Load: err=%v kvs=%+v", err, kvs)
	}
}
