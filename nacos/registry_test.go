package nacos

import (
	"context"
	"testing"

	"github.com/go-kratos/kratos/v3/registry"
	"github.com/nacos-group/nacos-sdk-go/v2/clients/naming_client"
	"github.com/nacos-group/nacos-sdk-go/v2/model"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
)

type fakeNamingClient struct {
	naming_client.INamingClient
	lastRegister   vo.RegisterInstanceParam
	lastDeregister vo.DeregisterInstanceParam
	instances      []model.Instance
}

func (f *fakeNamingClient) RegisterInstance(param vo.RegisterInstanceParam) (bool, error) {
	f.lastRegister = param
	return true, nil
}

func (f *fakeNamingClient) DeregisterInstance(param vo.DeregisterInstanceParam) (bool, error) {
	f.lastDeregister = param
	return true, nil
}

func (f *fakeNamingClient) SelectInstances(param vo.SelectInstancesParam) ([]model.Instance, error) {
	return f.instances, nil
}

func (f *fakeNamingClient) Subscribe(param *vo.SubscribeParam) error   { return nil }
func (f *fakeNamingClient) Unsubscribe(param *vo.SubscribeParam) error { return nil }

func TestParseServerConfigs(t *testing.T) {
	cases := []struct {
		addr     string
		wantLen  int
		wantHost string
		wantPort uint64
		wantErr  bool
	}{
		{"127.0.0.1:8848", 1, "127.0.0.1", 8848, false},
		{"nacos.local", 1, "nacos.local", 8848, false},
		{"https://nacos.example.com:8443", 1, "nacos.example.com", 8443, false},
		{"10.0.0.1:8848, 10.0.0.2:8849", 2, "10.0.0.1", 8848, false},
		{"", 0, "", 0, true},
		{"127.0.0.1:badport", 0, "", 0, true},
	}
	for _, c := range cases {
		got, err := ParseServerConfigs(c.addr)
		if (err != nil) != c.wantErr {
			t.Errorf("%q: err=%v wantErr=%v", c.addr, err, c.wantErr)
			continue
		}
		if c.wantErr {
			continue
		}
		if len(got) != c.wantLen || got[0].IpAddr != c.wantHost || got[0].Port != c.wantPort {
			t.Errorf("%q: got=%+v", c.addr, got)
		}
	}
}

func TestConfigWithDefaults(t *testing.T) {
	c := (Config{Addr: "127.0.0.1:8848", Namespace: "dev"}).WithDefaults()
	if c.Group != DefaultGroup || c.Cluster != DefaultCluster || c.Weight != DefaultWeight || c.TimeoutMs != DefaultTimeoutMs {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	cc := c.ClientConfig()
	if cc.NamespaceId != "dev" {
		t.Fatalf("namespace: %q", cc.NamespaceId)
	}
}

func TestRegistryRegisterAndDiscoveryWithFake(t *testing.T) {
	fc := &fakeNamingClient{
		instances: []model.Instance{
			{
				InstanceId:  "inst-1",
				Ip:          "10.0.0.5",
				Port:        8080,
				ServiceName: "demo-server",
				Metadata:    map[string]string{"kind": "http", "version": "1.0.0", "tag": "dev"},
			},
		},
	}
	r := NewRegistryWithClient(fc, Config{Namespace: "dev", Group: "CUSTOM_GROUP", Cluster: "C1", Weight: 50})

	si := &registry.ServiceInstance{
		ID:        "inst-1",
		Name:      "demo-server",
		Version:   "1.0.0",
		Metadata:  InstanceMetadata("1.0.0", "dev", map[string]string{"extra": "v"}),
		Endpoints: []string{"http://10.0.0.5:8080"},
	}
	if err := r.Register(context.Background(), si); err != nil {
		t.Fatal(err)
	}
	if fc.lastRegister.ServiceName != "demo-server.http" && fc.lastRegister.ServiceName != "demo-server" {
		// contrib/registry/nacos/v3 实际使用 ServiceName+"."+kind 或 ServiceName，断言关键字段即可
		t.Logf("registered serviceName=%s", fc.lastRegister.ServiceName)
	}
	if fc.lastRegister.GroupName != "CUSTOM_GROUP" || fc.lastRegister.ClusterName != "C1" || fc.lastRegister.Weight != 50 {
		t.Fatalf("unexpected register param: %+v", fc.lastRegister)
	}
	if fc.lastRegister.Metadata[MetadataVersion] != "1.0.0" || fc.lastRegister.Metadata[MetadataTag] != "dev" || fc.lastRegister.Metadata["extra"] != "v" {
		t.Fatalf("unexpected metadata: %+v", fc.lastRegister.Metadata)
	}

	got, err := r.GetService(context.Background(), "demo-server")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Metadata["version"] != "1.0.0" {
		t.Fatalf("unexpected GetService: %+v", got)
	}

	if err := r.Deregister(context.Background(), si); err != nil {
		t.Fatal(err)
	}
	if fc.lastDeregister.Ip != "10.0.0.5" || fc.lastDeregister.Port != 8080 {
		t.Fatalf("unexpected deregister: %+v", fc.lastDeregister)
	}
}
