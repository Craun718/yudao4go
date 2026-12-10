package nacos

import (
	"testing"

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
