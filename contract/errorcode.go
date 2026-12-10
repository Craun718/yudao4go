// Package contract 定义与 yudao-cloud（Java）互通的协议类型：统一响应、错误码、分页、登录用户与请求头。
// 本包仅依赖标准库。
package contract

import (
	"fmt"
	"strings"
)

// ErrorCode 错误码，对应 Java 的 ErrorCode。
type ErrorCode struct {
	Code int
	Msg  string
}

// 全局错误码，对应 Java 的 GlobalErrorCodeConstants。0-999 为系统保留。
var (
	Success = ErrorCode{0, "成功"}

	// 客户端错误段
	BadRequest       = ErrorCode{400, "请求参数不正确"}
	Unauthorized     = ErrorCode{401, "账号未登录"}
	Forbidden        = ErrorCode{403, "没有该操作权限"}
	NotFound         = ErrorCode{404, "请求未找到"}
	MethodNotAllowed = ErrorCode{405, "请求方法不正确"}
	Locked           = ErrorCode{423, "请求失败，请稍后重试"} // 并发请求，不允许
	TooManyRequests  = ErrorCode{429, "请求过于频繁，请稍后重试"}

	// 服务端错误段
	InternalServerError = ErrorCode{500, "系统异常"}
	NotImplemented      = ErrorCode{501, "功能未实现/未开启"}
	ErrorConfiguration  = ErrorCode{502, "错误的配置项"}

	// 自定义错误段
	RepeatedRequests = ErrorCode{900, "重复请求，请稍后重试"}
	DemoDeny         = ErrorCode{901, "演示模式，禁止写操作"}
	Unknown          = ErrorCode{999, "未知错误"}
)

// ServiceError 业务异常，对应 Java 的 ServiceException。
type ServiceError struct {
	Code int
	Msg  string
}

func (e *ServiceError) Error() string {
	return fmt.Sprintf("code=%d msg=%s", e.Code, e.Msg)
}

// NewServiceError 由错误码创建业务异常。params 依次替换消息中的 "{}" 占位符（对齐 Java 的 ServiceExceptionUtil）。
func NewServiceError(ec ErrorCode, params ...any) *ServiceError {
	return &ServiceError{Code: ec.Code, Msg: FormatMsg(ec.Msg, params...)}
}

// FormatMsg 依次用 params 替换 msg 中的 "{}"；占位符多于参数时保留原样。
func FormatMsg(msg string, params ...any) string {
	if len(params) == 0 || !strings.Contains(msg, "{}") {
		return msg
	}
	var b strings.Builder
	rest := msg
	for _, p := range params {
		i := strings.Index(rest, "{}")
		if i < 0 {
			break
		}
		b.WriteString(rest[:i])
		fmt.Fprint(&b, p)
		rest = rest[i+2:]
	}
	b.WriteString(rest)
	return b.String()
}
