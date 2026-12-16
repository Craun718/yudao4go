package bootstrap

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	yconfig "github.com/Craun718/yudao4go/config"
	"github.com/Craun718/yudao4go/nacos"
	kconfig "github.com/go-kratos/kratos/v3/config"
)

// Config holds the top-level service configuration.
type Config struct {
	App    App    `json:"app" yaml:"app"`
	Server Server `json:"server" yaml:"server"`
	Nacos  Nacos  `json:"nacos" yaml:"nacos"`
}

type App struct {
	Name    string `json:"name" yaml:"name"`
	Version string `json:"version" yaml:"version"`
	Env     string `json:"env" yaml:"env"`
}

type Server struct {
	HTTP HTTP `json:"http" yaml:"http"`
}

type HTTP struct {
	Addr    string `json:"addr" yaml:"addr"`
	Timeout string `json:"timeout" yaml:"timeout"`
}

// TimeoutDuration parses the HTTP timeout string, defaulting to 10s.
func (h HTTP) TimeoutDuration() time.Duration {
	if h.Timeout == "" {
		return 10 * time.Second
	}
	d, err := time.ParseDuration(h.Timeout)
	if err != nil {
		return 10 * time.Second
	}
	return d
}

type Nacos struct {
	Enabled    bool   `json:"enabled" yaml:"enabled"`
	ServerAddr string `json:"serverAddr" yaml:"serverAddr"`
	Username   string `json:"username" yaml:"username"`
	Password   string `json:"password" yaml:"password"`
	Namespace  string `json:"namespace" yaml:"namespace"`
	Group      string `json:"group" yaml:"group"`
	DataID     string `json:"dataId" yaml:"dataId"`
}

func (c Nacos) Options() nacos.Config {
	return nacos.Config{Addr: c.ServerAddr, Namespace: c.Namespace, Group: c.Group, Username: c.Username, Password: c.Password}
}

type loadedConfig struct {
	Config
	raw json.RawMessage
}

func (c *loadedConfig) scan(out any) error {
	return json.Unmarshal(c.raw, out)
}

func loadLocal(path string) (*loadedConfig, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	return load(yconfig.Options{Dir: filepath.Dir(path), BaseFile: filepath.Base(path), ExpandEnv: true}, Config{})
}

// loadRemote keeps the local config if the optional remote source cannot be loaded.
func loadRemote(path string, local *loadedConfig, source kconfig.Source, logger *slog.Logger) *loadedConfig {
	merged, err := load(yconfig.Options{Dir: filepath.Dir(path), BaseFile: filepath.Base(path), ExpandEnv: true, ExtraSources: []kconfig.Source{source}}, local.Config)
	if err != nil {
		logger.Warn("using local configuration", "dataId", local.Nacos.DataID, "error", err)
		return local
	}
	return merged
}

func load(options yconfig.Options, defaults Config) (*loadedConfig, error) {
	cfg, err := yconfig.New(options)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	defer cfg.Close()
	out := &loadedConfig{Config: defaults}
	if err := cfg.Scan(&out.raw); err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	if err := out.scan(&out.Config); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}
	return out, nil
}
