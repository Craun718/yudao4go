package mq

import (
	"context"
	"testing"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/tenant"
)

type memBroker struct {
	handlers map[string]Handler
}

func newMemBroker() *memBroker {
	return &memBroker{handlers: make(map[string]Handler)}
}

func (b *memBroker) Publish(ctx context.Context, msg *Message) error {
	if h, ok := b.handlers[msg.Topic]; ok {
		return h(context.Background(), msg) // 模拟跨进程：消费端起点为干净 context
	}
	return nil
}

func (b *memBroker) Subscribe(_ context.Context, topic string, h Handler) error {
	b.handlers[topic] = h
	return nil
}

func TestTenantRoundTrip(t *testing.T) {
	broker := newMemBroker()
	var gotTenant, gotVisit int64

	_ = broker.Subscribe(context.Background(), "order.created", WithTenantHandler(func(ctx context.Context, msg *Message) error {
		gotTenant, _ = tenant.TenantID(ctx)
		gotVisit, _ = tenant.VisitTenantID(ctx)
		return nil
	}))

	pub := WithTenantPublisher(broker)
	sendCtx := tenant.WithVisitTenantID(tenant.WithTenantID(context.Background(), 101), 202)
	msg := &Message{Topic: "order.created", Body: []byte(`{"id":1}`)}
	if err := pub.Publish(sendCtx, msg); err != nil {
		t.Fatal(err)
	}

	if msg.Headers[contract.HeaderTenantID] != "101" || msg.Headers[contract.HeaderVisitTenantID] != "202" {
		t.Fatalf("headers: %+v", msg.Headers)
	}
	if gotTenant != 101 || gotVisit != 202 {
		t.Fatalf("consumer ctx: tenant=%d visit=%d", gotTenant, gotVisit)
	}
}
