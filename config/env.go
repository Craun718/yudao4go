package config

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	kconfig "github.com/go-kratos/kratos/v3/config"
	"gopkg.in/yaml.v3"
)

type envSource struct{ kconfig.Source }

func (s envSource) Load() ([]*kconfig.KeyValue, error) {
	values, err := s.Source.Load()
	if err != nil {
		return nil, err
	}
	return expandYAML(values)
}

func (s envSource) Watch() (kconfig.Watcher, error) {
	watcher, err := s.Source.Watch()
	if err != nil {
		return nil, err
	}
	return envWatcher{watcher}, nil
}

type envWatcher struct{ kconfig.Watcher }

func (w envWatcher) Next() ([]*kconfig.KeyValue, error) {
	values, err := w.Watcher.Next()
	if err != nil {
		return nil, err
	}
	return expandYAML(values)
}

var envPlaceholder = regexp.MustCompile(`\$\{[A-Za-z_][A-Za-z0-9_]*(?::[^{}]*)?\}`)

func expandYAML(values []*kconfig.KeyValue) ([]*kconfig.KeyValue, error) {
	expanded := make([]*kconfig.KeyValue, len(values))
	for i, kv := range values {
		if kv.Format != "yaml" && kv.Format != "yml" {
			expanded[i] = kv
			continue
		}
		var node yaml.Node
		if err := yaml.Unmarshal(kv.Value, &node); err != nil {
			return nil, fmt.Errorf("config: parse %q: %w", kv.Key, err)
		}
		expandYAMLValue(&node)
		data, err := yaml.Marshal(&node)
		if err != nil {
			return nil, fmt.Errorf("config: encode %q: %w", kv.Key, err)
		}
		expanded[i] = &kconfig.KeyValue{Key: kv.Key, Format: "yaml", Value: data}
	}
	return expanded, nil
}

func expandYAMLValue(node *yaml.Node) {
	switch node.Kind {
	case yaml.MappingNode:
		for i := 1; i < len(node.Content); i += 2 {
			expandYAMLValue(node.Content[i])
		}
	case yaml.DocumentNode, yaml.SequenceNode:
		for _, child := range node.Content {
			expandYAMLValue(child)
		}
	case yaml.ScalarNode:
		if node.Tag != "!!str" {
			return
		}
		original := node.Value
		node.Value = envPlaceholder.ReplaceAllStringFunc(original, func(placeholder string) string {
			name, fallback, hasFallback := strings.Cut(placeholder[2:len(placeholder)-1], ":")
			if value, exists := os.LookupEnv(name); exists {
				return value
			}
			if hasFallback {
				return fallback
			}
			return placeholder
		})

		// Unquoted integer placeholders can populate typed fields such as ports.
		if node.Style == 0 && node.Value != original && envPlaceholder.FindString(original) == original {
			if number, err := strconv.ParseInt(node.Value, 10, 64); err == nil {
				node.Tag = "!!int"
				node.Value = strconv.FormatInt(number, 10)
			}
		}
	}
}
