// Package nacos 封装 Kratos v3 的 Nacos 注册发现与配置源，配置字段与默认值对齐 yudao-cloud。
package nacos

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
)

const (
	DefaultPort      = 8848
	DefaultGroup     = constant.DEFAULT_GROUP
	DefaultCluster   = "DEFAULT"
	DefaultWeight    = 100
	DefaultTimeoutMs = 5000
	DefaultLogLevel  = "warn"
)

// Config 对齐 yudao-cloud 的 spring.cloud.nacos.* 配置项。
type Config struct {
	// Addr Nacos 服务地址，支持 "127.0.0.1:8848"、逗号分隔多节点或带 http:// 前缀。
	Addr      string  `json:"addr" yaml:"addr"`
	Namespace string  `json:"namespace" yaml:"namespace"`
	Group     string  `json:"group" yaml:"group"`
	Username  string  `json:"username" yaml:"username"`
	Password  string  `json:"password" yaml:"password"`
	Cluster   string  `json:"cluster" yaml:"cluster"`
	Weight    float64 `json:"weight" yaml:"weight"`
	// Version 实例版本号，对应 yudao 灰度 metadata["version"]。
	Version   string `json:"version" yaml:"version"`
	TimeoutMs uint64 `json:"timeoutMs" yaml:"timeoutMs"`
	LogDir    string `json:"logDir" yaml:"logDir"`
	CacheDir  string `json:"cacheDir" yaml:"cacheDir"`
	LogLevel  string `json:"logLevel" yaml:"logLevel"`
}

// WithDefaults 返回填充了默认值的 Config 副本。
func (c Config) WithDefaults() Config {
	if c.Group == "" {
		c.Group = DefaultGroup
	}
	if c.Cluster == "" {
		c.Cluster = DefaultCluster
	}
	if c.Weight <= 0 {
		c.Weight = DefaultWeight
	}
	if c.TimeoutMs == 0 {
		c.TimeoutMs = DefaultTimeoutMs
	}
	if c.LogLevel == "" {
		c.LogLevel = DefaultLogLevel
	}
	if c.LogDir == "" {
		c.LogDir = filepath.Join(os.TempDir(), "yudao-go", "nacos", "log")
	}
	if c.CacheDir == "" {
		c.CacheDir = filepath.Join(os.TempDir(), "yudao-go", "nacos", "cache")
	}
	return c
}

// ParseServerConfigs 把逗号分隔的 Nacos 地址解析为 ServerConfig 切片。
func ParseServerConfigs(addr string) ([]constant.ServerConfig, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return nil, errors.New("nacos: addr is empty")
	}
	parts := strings.Split(addr, ",")
	out := make([]constant.ServerConfig, 0, len(parts))
	for _, raw := range parts {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		scheme := "http"
		hostport := raw
		if strings.Contains(raw, "://") {
			u, err := url.Parse(raw)
			if err != nil {
				return nil, fmt.Errorf("nacos: invalid addr %q: %w", raw, err)
			}
			scheme = u.Scheme
			hostport = u.Host
		}
		host, portStr, err := net.SplitHostPort(hostport)
		port := uint64(DefaultPort)
		if err != nil {
			// 未显式指定端口时使用默认 8848。
			host = hostport
		} else {
			p, pErr := strconv.ParseUint(portStr, 10, 64)
			if pErr != nil {
				return nil, fmt.Errorf("nacos: invalid port in %q: %w", raw, pErr)
			}
			port = p
		}
		if host == "" {
			return nil, fmt.Errorf("nacos: empty host in %q", raw)
		}
		out = append(out, *constant.NewServerConfig(host, port, constant.WithScheme(scheme)))
	}
	if len(out) == 0 {
		return nil, errors.New("nacos: addr has no valid endpoint")
	}
	return out, nil
}

// ClientConfig 构造 nacos-sdk-go 的 ClientConfig。
func (c Config) ClientConfig() constant.ClientConfig {
	cfg := c.WithDefaults()
	return *constant.NewClientConfig(
		constant.WithNamespaceId(cfg.Namespace),
		constant.WithUsername(cfg.Username),
		constant.WithPassword(cfg.Password),
		constant.WithTimeoutMs(cfg.TimeoutMs),
		constant.WithNotLoadCacheAtStart(true),
		constant.WithLogDir(cfg.LogDir),
		constant.WithCacheDir(cfg.CacheDir),
		constant.WithLogLevel(cfg.LogLevel),
	)
}
