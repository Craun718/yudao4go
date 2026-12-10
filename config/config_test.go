package config

import (
	"os"
	"path/filepath"
	"testing"

	kconfig "github.com/go-kratos/kratos/v3/config"
)

type memSource struct {
	kvs []*kconfig.KeyValue
}

func (m memSource) Load() ([]*kconfig.KeyValue, error) { return m.kvs, nil }
func (m memSource) Watch() (kconfig.Watcher, error)    { return noopWatcher{}, nil }

type noopWatcher struct{}

func (noopWatcher) Next() ([]*kconfig.KeyValue, error) { select {} }
func (noopWatcher) Stop() error                        { return nil }

func TestConfigMergeOrder(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "application.yaml"), []byte("app:\n  name: demo\n  port: 8000\n  env: base\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "application-local.yaml"), []byte("app:\n  port: 8080\n  env: local\n"), 0o600)

	nacosMock := memSource{kvs: []*kconfig.KeyValue{{
		Key:    "demo-local.yaml",
		Format: "yaml",
		Value:  []byte("app:\n  env: nacos\n"),
	}}}

	cfg, err := New(Options{
		Dir:          dir,
		Profile:      "local",
		ExtraSources: []kconfig.Source{nacosMock},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cfg.Close()

	var out struct {
		App struct {
			Name string `json:"name"`
			Port int    `json:"port"`
			Env  string `json:"env"`
		} `json:"app"`
	}
	if err := cfg.Scan(&out); err != nil {
		t.Fatal(err)
	}
	if out.App.Name != "demo" || out.App.Port != 8080 || out.App.Env != "nacos" {
		t.Fatalf("unexpected merge result: %+v", out.App)
	}
}
