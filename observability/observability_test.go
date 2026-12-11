package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/middleware/loginuser"
	"github.com/Craun718/yudao4go/tenant"
)

func TestInitTracingAndContextLogger(t *testing.T) {
	exp := tracetest.NewInMemoryExporter()
	shutdown, err := InitTracing(context.Background(), TracingConfig{
		ServiceName:    "demo-svc",
		ServiceVersion: "1.0.0",
		Exporter:       exp,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = shutdown(context.Background()) }()

	var buf bytes.Buffer
	logger := NewLogger(&buf, slog.LevelInfo)

	ctx, span := otel.Tracer("test").Start(context.Background(), "op")
	ctx = tenant.WithTenantID(ctx, 77)
	ctx = loginuser.WithUser(ctx, &contract.LoginUser{ID: 88})

	logger.InfoContext(ctx, "hello")
	span.End()
	if tp, ok := otel.GetTracerProvider().(*sdktrace.TracerProvider); ok {
		_ = tp.ForceFlush(context.Background())
	}

	var row map[string]any
	if err := json.Unmarshal(buf.Bytes(), &row); err != nil {
		t.Fatalf("invalid log json %q: %v", buf.String(), err)
	}
	if row["trace_id"] == "" || row["span_id"] == "" {
		t.Fatalf("missing trace fields: %+v", row)
	}
	if row["tenant_id"] != float64(77) || row["user_id"] != float64(88) {
		t.Fatalf("missing tenant/user fields: %+v", row)
	}
	if len(exp.GetSpans()) != 1 || exp.GetSpans()[0].Name != "op" {
		t.Fatalf("unexpected spans: %+v", exp.GetSpans())
	}
}
