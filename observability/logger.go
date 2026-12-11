package observability

import (
	"context"
	"io"
	"log/slog"
	"os"

	"go.opentelemetry.io/otel/trace"

	"github.com/Craun718/yudao4go/middleware/loginuser"
	"github.com/Craun718/yudao4go/tenant"
)

// ContextHandler 包装任意 slog.Handler，自动从 context 提取 trace_id、span_id、tenant_id 与 user_id。
type ContextHandler struct {
	next slog.Handler
}

// WrapHandler 包装底层 slog.Handler。
func WrapHandler(next slog.Handler) *ContextHandler {
	return &ContextHandler{next: next}
}

// NewLogger 创建输出 JSON 日志并自动附带链路与租户字段的 *slog.Logger。
func NewLogger(w io.Writer, level slog.Level) *slog.Logger {
	if w == nil {
		w = os.Stdout
	}
	return slog.New(WrapHandler(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})))
}

func (h *ContextHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *ContextHandler) Handle(ctx context.Context, r slog.Record) error {
	if ctx != nil {
		if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
			r.AddAttrs(
				slog.String("trace_id", sc.TraceID().String()),
				slog.String("span_id", sc.SpanID().String()),
			)
		}
		if tid, ok := tenant.TenantID(ctx); ok {
			r.AddAttrs(slog.Int64("tenant_id", tid))
		}
		if uid := loginuser.UserID(ctx); uid > 0 {
			r.AddAttrs(slog.Int64("user_id", uid))
		}
	}
	return h.next.Handle(ctx, r)
}

func (h *ContextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &ContextHandler{next: h.next.WithAttrs(attrs)}
}

func (h *ContextHandler) WithGroup(name string) slog.Handler {
	return &ContextHandler{next: h.next.WithGroup(name)}
}
