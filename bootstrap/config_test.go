package bootstrap

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	kconfig "github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/file"
)

func TestLoadRemote(t *testing.T) {
	t.Setenv("HOMEPAGE_SERVER_PORT", "49096")
	t.Setenv("TEST_STORAGE_DIR", "/data/images")
	dir := t.TempDir()
	localPath := filepath.Join(dir, "bootstrap.yaml")
	remotePath := filepath.Join(dir, "remote.yaml")
	if err := os.WriteFile(localPath, []byte("server:\n  http:\n    addr: 0.0.0.0:${HOMEPAGE_SERVER_PORT:48096}\n    timeout: 10s\nnacos:\n  serverAddr: ${NACOS_TEST_ADDR:localhost:8848}\nstorage:\n  directory: ${TEST_STORAGE_DIR:/local/images}\n  limit: 10\n"), 0600); err != nil {
		t.Fatal(err)
	}
	local, err := loadLocal(localPath)
	if err != nil {
		t.Fatal(err)
	}
	if local.Server.HTTP.Addr != "0.0.0.0:49096" || local.Nacos.ServerAddr != "localhost:8848" {
		t.Fatalf("unexpected expanded bootstrap: %+v", local)
	}
	if err := os.WriteFile(remotePath, []byte("server:\n  http:\n    timeout: 3s\napp:\n  name: remote-name\nstorage:\n  limit: 20\n"), 0600); err != nil {
		t.Fatal(err)
	}
	remote := loadRemote(localPath, local, file.NewSource(remotePath), slog.Default())
	if remote.Server.HTTP.Timeout != "3s" || remote.Server.HTTP.Addr != local.Server.HTTP.Addr {
		t.Fatalf("unexpected merged HTTP config: %+v", remote.Server.HTTP)
	}
	if remote.App.Name != "remote-name" {
		t.Fatalf("unexpected merged app config: %+v", remote.App)
	}
	var business struct {
		Storage struct {
			Directory string `json:"directory"`
			Limit     int    `json:"limit"`
		} `json:"storage"`
	}
	if err := remote.scan(&business); err != nil {
		t.Fatal(err)
	}
	if business.Storage.Directory != "/data/images" || business.Storage.Limit != 20 {
		t.Fatalf("unexpected merged business config: %+v", business)
	}

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	fallback := loadRemote(localPath, local, failingSource{}, logger)
	if fallback != local {
		t.Fatalf("remote load failure changed the local config: %+v", fallback)
	}
	if err := fallback.scan(&business); err != nil {
		t.Fatal(err)
	}
	if business.Storage.Directory != "/data/images" || business.Storage.Limit != 10 {
		t.Fatalf("unexpected local fallback business config: %+v", business)
	}
	if !strings.Contains(logs.String(), "using local configuration") {
		t.Fatalf("missing fallback warning in %q", logs.String())
	}
}

type failingSource struct{}

func (failingSource) Load() ([]*kconfig.KeyValue, error) {
	return nil, errors.New("remote read failed")
}

func (failingSource) Watch() (kconfig.Watcher, error) {
	return nil, errors.New("remote watch unavailable")
}
