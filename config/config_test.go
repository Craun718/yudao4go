package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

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

func TestExpandEnv(t *testing.T) {
	t.Setenv("YUDAO_CONFIG_EMPTY", "")
	t.Setenv("YUDAO_CONFIG_PORT", "9090")
	t.Setenv("YUDAO_CONFIG_LITERAL", "a: b # c\nnext: line")
	for _, name := range []string{"YUDAO_CONFIG_MISSING", "YUDAO_CONFIG_ENDPOINT"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	base := filepath.Join(dir, "application.yaml")
	content := `app:
  port: ${YUDAO_CONFIG_PORT:8080}
  endpoint: ${YUDAO_CONFIG_ENDPOINT:http://localhost:8848}
  empty: ${YUDAO_CONFIG_EMPTY:fallback}
  missing: ${YUDAO_CONFIG_MISSING}
  literal: ${YUDAO_CONFIG_LITERAL}
  profile: base
  source: base
`
	if err := os.WriteFile(base, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	profile := filepath.Join(dir, "application-local.yaml")
	if err := os.WriteFile(profile, []byte("app: {profile: local, source: local}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	src := memSource{kvs: []*kconfig.KeyValue{{
		Key: "remote.yaml", Format: "yaml", Value: []byte("app:\n  source: ${YUDAO_CONFIG_MISSING:nacos}\n"),
	}}}
	cfg, err := New(Options{Dir: dir, Profile: "local", ExpandEnv: true, ExtraSources: []kconfig.Source{src}})
	if err != nil {
		t.Fatal(err)
	}
	defer cfg.Close()

	var out struct {
		App struct {
			Port                                               int
			Endpoint, Empty, Missing, Literal, Profile, Source string
		}
	}
	if err := cfg.Scan(&out); err != nil {
		t.Fatal(err)
	}
	app := out.App
	if app.Port != 9090 || app.Endpoint != "http://localhost:8848" || app.Empty != "" ||
		app.Missing != "${YUDAO_CONFIG_MISSING}" || app.Literal != "a: b # c\nnext: line" ||
		app.Profile != "local" || app.Source != "nacos" {
		t.Fatalf("unexpected settings: %+v", app)
	}

	updated := make(chan int64, 1)
	if err := cfg.Watch("app.port", func(_ string, v kconfig.Value) {
		port, _ := v.Int()
		updated <- port
	}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("YUDAO_CONFIG_PORT", "9191")
	if err := os.WriteFile(base, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case port := <-updated:
		if port != 9191 {
			t.Fatalf("updated port = %d", port)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("local config update was not observed")
	}

	disabled, err := New(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer disabled.Close()
	if port, err := disabled.Value("app.port").String(); err != nil || port != "8080" {
		t.Fatalf("disabled port = %q, err = %v", port, err)
	}
}
