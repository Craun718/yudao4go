// Package config 封装按 yudao-cloud 约定顺序加载与合并本地 YAML 与 Nacos 配置：
// 加载优先级由低到高为：本地基础文件 -> 本地 profile 文件 -> 额外自定义 Source（如 Nacos）。
package config

import (
	"os"
	"path/filepath"

	kconfig "github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/file"
)

// Options 配置加载选项。
type Options struct {
	// Dir 本地配置文件目录，默认 "."。
	Dir string
	// BaseFile 基础文件名，默认 "application.yaml"（存在时加载）。
	BaseFile string
	// Profile 当前环境名（如 "local"、"dev"），非空时尝试加载 application-${profile}.yaml。
	Profile string
	// ExtraSources 追加的配置源（通常放 Nacos ConfigSource），后者覆盖前者。
	ExtraSources []kconfig.Source
	// ExpandEnv 在 YAML 值中展开环境变量占位符，默认关闭。
	ExpandEnv bool
	// KratosOpts 透传给 kconfig.New 的其他选项。
	KratosOpts []kconfig.Option
}

// New 构造并加载 Kratos Config；若需合并 Nacos，可通过 ExtraSources 传入 nacos.NewConfigSource。
func New(opts Options) (kconfig.Config, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	if opts.BaseFile == "" {
		opts.BaseFile = "application.yaml"
	}

	var sources []kconfig.Source
	for _, name := range localFiles(opts.BaseFile, opts.Profile) {
		p := filepath.Join(opts.Dir, name)
		if _, err := os.Stat(p); err == nil {
			sources = append(sources, file.NewSource(p))
		}
	}
	sources = append(sources, opts.ExtraSources...)

	if opts.ExpandEnv {
		for i, source := range sources {
			sources[i] = envSource{source}
		}
	}
	kOpts := []kconfig.Option{kconfig.WithSource(sources...)}
	if opts.ExpandEnv {
		// Kratos 的默认 resolver 会删除未解析的占位符。
		kOpts = append(kOpts, kconfig.WithResolver(func(map[string]any) error { return nil }))
	}
	c := kconfig.New(append(kOpts, opts.KratosOpts...)...)
	if err := c.Load(); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

func localFiles(baseFile, profile string) []string {
	if profile == "" {
		return []string{baseFile}
	}
	ext := filepath.Ext(baseFile)
	stem := baseFile[:len(baseFile)-len(ext)]
	return []string{baseFile, stem + "-" + profile + ext}
}
