package nacos

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	kconfig "github.com/go-kratos/kratos/v3/config"
	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/clients/config_client"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
)

// DefaultDataID 按 yudao-cloud 约定生成 Nacos 配置 DataID：${app}-${profile}.yaml。
// 若 profile 为空，则返回 ${app}.yaml。
func DefaultDataID(app, profile string) string {
	if profile == "" {
		return app + ".yaml"
	}
	return fmt.Sprintf("%s-%s.yaml", app, profile)
}

// NewConfigClient 创建 nacos-sdk-go/v2 的配置中心客户端。
func NewConfigClient(cfg Config) (config_client.IConfigClient, error) {
	sc, err := ParseServerConfigs(cfg.Addr)
	if err != nil {
		return nil, err
	}
	cc := cfg.ClientConfig()
	return clients.NewConfigClient(vo.NacosClientParam{
		ClientConfig:  &cc,
		ServerConfigs: sc,
	})
}

// ConfigSource 实现 Kratos config.Source，基于 nacos-sdk-go/v2（支持 Nacos 2.x gRPC）。
type ConfigSource struct {
	client   config_client.IConfigClient
	dataID   string
	group    string
	optional bool
}

// ConfigOption 配置 ConfigSource。
type ConfigOption func(*ConfigSource)

// WithOptional 当 Nacos 中不存在对应 DataID 时返回空配置而不是报错（对齐 Spring Boot optional:nacos:...）。
func WithOptional(optional bool) ConfigOption {
	return func(s *ConfigSource) { s.optional = optional }
}

// NewConfigSourceWithClient 使用已有的 IConfigClient 创建 config.Source。
func NewConfigSourceWithClient(client config_client.IConfigClient, group, dataID string, opts ...ConfigOption) kconfig.Source {
	if group == "" {
		group = DefaultGroup
	}
	s := &ConfigSource{client: client, group: group, dataID: dataID}
	for _, o := range opts {
		o(s)
	}
	return s
}

// NewConfigSource 创建 Nacos 配置源。
func NewConfigSource(cfg Config, dataID string, opts ...ConfigOption) (kconfig.Source, error) {
	cli, err := NewConfigClient(cfg)
	if err != nil {
		return nil, err
	}
	c := cfg.WithDefaults()
	return NewConfigSourceWithClient(cli, c.Group, dataID, opts...), nil
}

// Load 拉取配置内容。
func (s *ConfigSource) Load() ([]*kconfig.KeyValue, error) {
	content, err := s.client.GetConfig(vo.ConfigParam{
		DataId: s.dataID,
		Group:  s.group,
	})
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(content) == "" {
		if s.optional {
			return []*kconfig.KeyValue{}, nil
		}
		return nil, fmt.Errorf("nacos: empty config for dataId=%q group=%q", s.dataID, s.group)
	}
	return []*kconfig.KeyValue{{
		Key:    s.dataID,
		Value:  []byte(content),
		Format: strings.TrimPrefix(filepath.Ext(s.dataID), "."),
	}}, nil
}

// Watch 监听 Nacos 配置变更。
func (s *ConfigSource) Watch() (kconfig.Watcher, error) {
	ctx, cancel := context.WithCancel(context.Background())
	w := &configWatcher{
		dataID: s.dataID,
		group:  s.group,
		ch:     make(chan string, 1),
		ctx:    ctx,
		cancel: cancel,
		stopFn: s.client.CancelListenConfig,
	}
	if err := s.client.ListenConfig(vo.ConfigParam{
		DataId: s.dataID,
		Group:  s.group,
		OnChange: func(_, group, dataID, data string) {
			if dataID == w.dataID && group == w.group {
				select {
				case w.ch <- data:
				default:
					// 丢弃积压的旧通知，保留最新变更
					select {
					case <-w.ch:
					default:
					}
					select {
					case w.ch <- data:
					default:
					}
				}
			}
		},
	}); err != nil {
		cancel()
		return nil, err
	}
	return w, nil
}

type configWatcher struct {
	dataID string
	group  string
	ch     chan string
	ctx    context.Context
	cancel context.CancelFunc
	stopFn func(vo.ConfigParam) error
}

func (w *configWatcher) Next() ([]*kconfig.KeyValue, error) {
	select {
	case <-w.ctx.Done():
		return nil, w.ctx.Err()
	case content := <-w.ch:
		return []*kconfig.KeyValue{{
			Key:    w.dataID,
			Value:  []byte(content),
			Format: strings.TrimPrefix(filepath.Ext(w.dataID), "."),
		}}, nil
	}
}

func (w *configWatcher) Stop() error {
	w.cancel()
	if w.stopFn != nil {
		return w.stopFn(vo.ConfigParam{DataId: w.dataID, Group: w.group})
	}
	return nil
}
