package nacos

import (
	"maps"

	knacos "github.com/go-kratos/kratos/contrib/registry/nacos/v3"
	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/clients/naming_client"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
)

const (
	// MetadataVersion 与 yudao-cloud 灰度负载均衡匹配的实例版本号键名。
	MetadataVersion = "version"
	// MetadataTag 与 yudao-cloud EnvUtils 匹配的实例标签键名。
	MetadataTag = "tag"
)

// NewNamingClient 创建 nacos-sdk-go/v2 的服务发现客户端。
func NewNamingClient(cfg Config) (naming_client.INamingClient, error) {
	sc, err := ParseServerConfigs(cfg.Addr)
	if err != nil {
		return nil, err
	}
	cc := cfg.ClientConfig()
	return clients.NewNamingClient(vo.NacosClientParam{
		ClientConfig:  &cc,
		ServerConfigs: sc,
	})
}

// NewRegistry 创建同时满足 Kratos registry.Registrar 与 registry.Discovery 的 Nacos 注册中心封装。
func NewRegistry(cfg Config, opts ...knacos.Option) (*knacos.Registry, error) {
	cli, err := NewNamingClient(cfg)
	if err != nil {
		return nil, err
	}
	return NewRegistryWithClient(cli, cfg, opts...), nil
}

// NewRegistryWithClient 使用已有的 INamingClient 构造 Registry（便于单测注入 fake 或复用客户端）。
func NewRegistryWithClient(cli naming_client.INamingClient, cfg Config, opts ...knacos.Option) *knacos.Registry {
	c := cfg.WithDefaults()
	baseOpts := []knacos.Option{
		knacos.WithGroup(c.Group),
		knacos.WithCluster(c.Cluster),
		knacos.WithWeight(c.Weight),
		// yudao-cloud 网关与 Feign 均通过 HTTP 互访，默认 kind 设为 http。
		knacos.WithDefaultKind("http"),
	}
	baseOpts = append(baseOpts, opts...)
	return knacos.New(cli, baseOpts...)
}

// InstanceMetadata 构造注册到 Nacos 的实例 Metadata，写入 version 与可选 tag。
func InstanceMetadata(version, tag string, extra ...map[string]string) map[string]string {
	md := make(map[string]string)
	for _, m := range extra {
		maps.Copy(md, m)
	}
	if version != "" {
		md[MetadataVersion] = version
	}
	if tag != "" {
		md[MetadataTag] = tag
	}
	return md
}
