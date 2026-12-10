// Package observability 提供 OpenTelemetry 链路追踪初始化与自动注入 trace_id/tenant_id/user_id 的 slog 处理器。
package observability

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// TracingConfig OpenTelemetry 初始化配置。
type TracingConfig struct {
	ServiceName    string
	ServiceVersion string
	// OTLPEndpoint OTLP gRPC 上报地址（例如 SkyWalking OAP 的 "127.0.0.1:11800" 或 OTel Collector "127.0.0.1:4317"）。
	OTLPEndpoint string
	Insecure     bool
	// SampleRate 采样率 [0, 1]，<=0 时默认 1.0（全采样）。
	SampleRate float64
	// Exporter 可选自定义导出器（单测或特殊协议使用），非空时优先于 OTLPEndpoint。
	Exporter sdktrace.SpanExporter
}

// InitTracing 初始化全局 TracerProvider 与 W3C TraceContext Propagator，返回停机清理函数。
func InitTracing(ctx context.Context, cfg TracingConfig) (func(context.Context) error, error) {
	if cfg.ServiceName == "" {
		return nil, errors.New("observability: ServiceName is required")
	}

	exp := cfg.Exporter
	if exp == nil && cfg.OTLPEndpoint != "" {
		opts := []otlptracegrpc.Option{otlptracegrpc.WithEndpoint(cfg.OTLPEndpoint)}
		if cfg.Insecure {
			opts = append(opts, otlptracegrpc.WithInsecure())
		}
		var err error
		exp, err = otlptracegrpc.New(ctx, opts...)
		if err != nil {
			return nil, err
		}
	}

	attrs := []resource.Option{
		resource.WithAttributes(
			semconv.ServiceName(cfg.ServiceName),
			semconv.ServiceVersion(cfg.ServiceVersion),
		),
	}
	res, err := resource.New(ctx, attrs...)
	if err != nil {
		return nil, err
	}

	rate := cfg.SampleRate
	if rate <= 0 || rate > 1 {
		rate = 1.0
	}

	tpOpts := []sdktrace.TracerProviderOption{
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(rate))),
	}
	if exp != nil {
		tpOpts = append(tpOpts, sdktrace.WithBatcher(exp))
	}

	tp := sdktrace.NewTracerProvider(tpOpts...)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
	return tp.Shutdown, nil
}
