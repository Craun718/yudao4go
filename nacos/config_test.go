package nacos

import (
	"testing"
	"time"

	kconfig "github.com/go-kratos/kratos/v3/config"

	yconfig "github.com/Craun718/yudao4go/config"

	"github.com/nacos-group/nacos-sdk-go/v2/clients/config_client"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
)

type fakeConfigClient struct {
	config_client.IConfigClient
	content  string
	err      error
	onChange func(string, string, string, string)
	canceled bool
}

func (f *fakeConfigClient) GetConfig(param vo.ConfigParam) (string, error) {
	return f.content, f.err
}

func (f *fakeConfigClient) ListenConfig(param vo.ConfigParam) error {
	f.onChange = param.OnChange
	return nil
}

func (f *fakeConfigClient) CancelListenConfig(param vo.ConfigParam) error {
	f.canceled = true
	return nil
}

func TestDefaultDataID(t *testing.T) {
	if got := DefaultDataID("demo-server", "local"); got != "demo-server-local.yaml" {
		t.Fatal(got)
	}
	if got := DefaultDataID("demo-server", ""); got != "demo-server.yaml" {
		t.Fatal(got)
	}
}

func TestConfigSourceLoadAndWatch(t *testing.T) {
	fc := &fakeConfigClient{content: "server:\n  port: 8080\n"}
	src := NewConfigSourceWithClient(fc, "", "demo-local.yaml")
	kvs, err := src.Load()
	if err != nil || len(kvs) != 1 || kvs[0].Format != "yaml" {
		t.Fatalf("Load: %v %+v", err, kvs)
	}

	w, err := src.Watch()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Stop()

	fc.onChange("dev", DefaultGroup, "demo-local.yaml", "server:\n  port: 9090\n")
	next, err := w.Next()
	if err != nil || len(next) != 1 || string(next[0].Value) != "server:\n  port: 9090\n" {
		t.Fatalf("Next: %v %+v", err, next)
	}
	if err := w.Stop(); err != nil || !fc.canceled {
		t.Fatalf("Stop: err=%v canceled=%v", err, fc.canceled)
	}
}

func TestConfigSourceOptionalEmpty(t *testing.T) {
	fc := &fakeConfigClient{content: ""}
	if _, err := NewConfigSourceWithClient(fc, "", "a.yaml").Load(); err == nil {
		t.Fatal("non-optional empty config must fail")
	}
	kvs, err := NewConfigSourceWithClient(fc, "", "a.yaml", WithOptional(true)).Load()
	if err != nil || len(kvs) != 0 {
		t.Fatalf("optional empty: %v %+v", err, kvs)
	}
}

func TestConfigSourceExpandEnv(t *testing.T) {
	t.Setenv("YUDAO_NACOS_PORT", "8081")
	fc := &fakeConfigClient{content: "server:\n  port: ${YUDAO_NACOS_PORT}\n"}
	cfg, err := yconfig.New(yconfig.Options{
		Dir: t.TempDir(), ExpandEnv: true,
		ExtraSources: []kconfig.Source{NewConfigSourceWithClient(fc, "", "demo.yaml")},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cfg.Close()
	var out struct{ Server struct{ Port int } }
	if err := cfg.Scan(&out); err != nil || out.Server.Port != 8081 {
		t.Fatalf("initial port = %d, err = %v", out.Server.Port, err)
	}
	updated := make(chan int64, 1)
	if err := cfg.Watch("server.port", func(_ string, value kconfig.Value) {
		port, _ := value.Int()
		updated <- port
	}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("YUDAO_NACOS_PORT", "8082")
	fc.onChange("", DefaultGroup, "demo.yaml", fc.content)
	select {
	case port := <-updated:
		if port != 8082 {
			t.Fatalf("updated port = %d", port)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Nacos config update was not observed")
	}
}
