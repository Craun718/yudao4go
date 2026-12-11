// Package mq 提供不绑定具体 Broker（RocketMQ/Kafka/RabbitMQ/Redis）的消息发布/订阅抽象，
// 以及多租户与登录上下文在消息头中的注入与恢复（对齐 yudao-cloud Tenant*MessageInterceptor）。
package mq

import (
	"context"
	"strconv"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/tenant"
)

// Message 表示一条待发布或已消费的通用消息。
type Message struct {
	Topic   string
	Key     string
	Body    []byte
	Headers map[string]string
}

// Publisher 消息发布接口，由具体 MQ 适配器实现。
type Publisher interface {
	Publish(ctx context.Context, msg *Message) error
}

// Handler 消息消费处理函数。
type Handler func(ctx context.Context, msg *Message) error

// Subscriber 消息订阅接口，由具体 MQ 适配器实现。
type Subscriber interface {
	Subscribe(ctx context.Context, topic string, h Handler) error
}

// InjectTenantHeaders 把上下文中的 tenant-id 与 visit-tenant-id 写入 msg.Headers（不覆盖已有值）。
func InjectTenantHeaders(ctx context.Context, msg *Message) {
	if msg == nil {
		return
	}
	if msg.Headers == nil {
		msg.Headers = make(map[string]string)
	}
	if _, exists := msg.Headers[contract.HeaderTenantID]; !exists {
		if id, ok := tenant.TenantID(ctx); ok {
			msg.Headers[contract.HeaderTenantID] = strconv.FormatInt(id, 10)
		}
	}
	if _, exists := msg.Headers[contract.HeaderVisitTenantID]; !exists {
		if vid, ok := tenant.VisitTenantID(ctx); ok {
			msg.Headers[contract.HeaderVisitTenantID] = strconv.FormatInt(vid, 10)
		}
	}
}

// ExtractTenantContext 从 msg.Headers 恢复 tenant-id 与 visit-tenant-id 到 context。
func ExtractTenantContext(ctx context.Context, msg *Message) context.Context {
	if msg == nil || len(msg.Headers) == 0 {
		return ctx
	}
	if raw := msg.Headers[contract.HeaderTenantID]; raw != "" {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			ctx = tenant.WithTenantID(ctx, id)
		}
	}
	if raw := msg.Headers[contract.HeaderVisitTenantID]; raw != "" {
		if vid, err := strconv.ParseInt(raw, 10, 64); err == nil && vid > 0 {
			ctx = tenant.WithVisitTenantID(ctx, vid)
		}
	}
	return ctx
}

// WithTenantPublisher 包装 Publisher，在每次发布前自动注入租户头。
func WithTenantPublisher(next Publisher) Publisher {
	return publisherFunc(func(ctx context.Context, msg *Message) error {
		InjectTenantHeaders(ctx, msg)
		return next.Publish(ctx, msg)
	})
}

// WithTenantHandler 包装消费 Handler，在调用业务处理函数前自动恢复租户上下文。
func WithTenantHandler(next Handler) Handler {
	return func(ctx context.Context, msg *Message) error {
		return next(ExtractTenantContext(ctx, msg), msg)
	}
}

type publisherFunc func(ctx context.Context, msg *Message) error

func (f publisherFunc) Publish(ctx context.Context, msg *Message) error { return f(ctx, msg) }
