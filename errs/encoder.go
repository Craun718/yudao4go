package errs

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-kratos/kratos/v3/encoding"
	_ "github.com/go-kratos/kratos/v3/encoding/json" // 注册 json codec
	khttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/Craun718/yudao4go/contract"
)

const contentTypeJSON = "application/json;charset=UTF-8"

// Encoder 输出与 yudao-cloud 一致的 CommonResult：
//   - 成功：{"code":0,"msg":"","data":...}；
//   - 失败：{"code":<code>,"msg":"...","data":null}；
//   - HTTP 状态码恒为 200（Java 的 GlobalExceptionHandler 也是如此，错误信息在 code 中）。
type Encoder struct {
	logger *slog.Logger
}

// Option 配置 Encoder。
type Option func(*Encoder)

// WithLogger 设置日志；未设置时使用 slog.Default()。仅用于记录 5xx/未知错误。
func WithLogger(l *slog.Logger) Option {
	return func(e *Encoder) {
		if l != nil {
			e.logger = l
		}
	}
}

// NewEncoder 创建编码器。
func NewEncoder(opts ...Option) *Encoder {
	e := &Encoder{logger: slog.Default()}
	for _, o := range opts {
		o(e)
	}
	return e
}

// ServerOptions 返回需要加到 khttp.NewServer 的选项：统一响应与错误编码器。
func (e *Encoder) ServerOptions() []khttp.ServerOption {
	return []khttp.ServerOption{
		khttp.ResponseEncoder(e.EncodeResponse),
		khttp.ErrorEncoder(e.EncodeError),
		// 路由未匹配不会进入 ErrorEncoder，需单独处理，保持与 Java 一致的 CommonResult 输出。
		khttp.NotFoundHandler(e.codeHandler(contract.NotFound)),
		khttp.MethodNotAllowedHandler(e.codeHandler(contract.MethodNotAllowed)),
	}
}

func (e *Encoder) codeHandler(ec contract.ErrorCode) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.EncodeError(w, r, contract.NewServiceError(ec))
	})
}

// EncodeResponse 实现 khttp.EncodeResponseFunc。
// 处理函数返回的若已经是 contract.CommonResult，则原样输出，否则包装为成功响应。
func (e *Encoder) EncodeResponse(w http.ResponseWriter, r *http.Request, v any) error {
	if res, ok := v.(contract.Result); ok {
		b, err := json.Marshal(res)
		if err != nil {
			return err
		}
		return write(w, b)
	}
	data := json.RawMessage("null")
	if v != nil {
		// 使用 Kratos 的 json codec，使 protobuf 消息按 protojson 输出。
		b, err := encoding.GetCodec("json").Marshal(v)
		if err != nil {
			return err
		}
		data = b
	}
	b, err := json.Marshal(contract.CommonResult[json.RawMessage]{Code: contract.Success.Code, Data: data})
	if err != nil {
		return err
	}
	return write(w, b)
}

// EncodeError 实现 khttp.EncodeErrorFunc。
func (e *Encoder) EncodeError(w http.ResponseWriter, r *http.Request, err error) {
	code, msg := Parse(err)
	if code >= 500 {
		e.logger.ErrorContext(r.Context(), "handle request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	}
	b, mErr := json.Marshal(contract.CommonResult[any]{Code: code, Msg: msg})
	if mErr != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	_ = write(w, b)
}

// EncodeDetailError writes the HTTP error status and a JSON object with a detail
// field. Business codes outside the HTTP error range map to a generic 500.
func (e *Encoder) EncodeDetailError(w http.ResponseWriter, r *http.Request, err error) {
	status, detail := Parse(err)
	if ke := ToKratos(err); ke != nil {
		status = int(ke.Code)
	}
	if status < 400 || status > 599 {
		status, detail = contract.InternalServerError.Code, contract.InternalServerError.Msg
	}
	if status >= 500 {
		e.logger.ErrorContext(r.Context(), "handle request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	}
	w.Header().Set("Content-Type", contentTypeJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		Detail string `json:"detail"`
	}{Detail: detail})
}

func write(w http.ResponseWriter, b []byte) error {
	w.Header().Set("Content-Type", contentTypeJSON)
	w.WriteHeader(http.StatusOK)
	_, err := w.Write(b)
	return err
}
