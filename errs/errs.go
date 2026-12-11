// Package errs 负责 yudao 错误码与 Kratos 错误之间的互转，以及输出 CommonResult 的 HTTP 编码器。
package errs

import (
	"errors"

	kerrors "github.com/go-kratos/kratos/v3/errors"

	"github.com/Craun718/yudao4go/contract"
)

// ReasonServiceError 是由 *contract.ServiceError 转成 Kratos 错误时使用的 reason。
const ReasonServiceError = "YUDAO_SERVICE_ERROR"

// Parse 把任意 error 解析成统一响应的 code/msg。规则：
//  1. *contract.ServiceError：原样输出（业务异常，消息可对用户展示）；
//  2. Kratos 错误且 code < 500：保留 code 与 message（如 400/401/403/404，参数校验、路由未找到等）；
//  3. 其余（含 Kratos 5xx、未知错误）：统一输出 500「系统异常」，不泄露内部细节。
//
// err 为 nil 时返回成功码。
func Parse(err error) (code int, msg string) {
	if err == nil {
		return contract.Success.Code, ""
	}
	var se *contract.ServiceError
	if errors.As(err, &se) {
		return se.Code, se.Msg
	}
	if ke := kerrors.FromError(err); ke != nil && ke.Code >= 400 && ke.Code < 500 {
		return int(ke.Code), ke.Message
	}
	return contract.InternalServerError.Code, contract.InternalServerError.Msg
}

// ToKratos 把 error 转成 Kratos 错误，便于在 Kratos 中间件/gRPC 中流转。
// *contract.ServiceError 保留业务码与消息（reason 固定为 ReasonServiceError）。
func ToKratos(err error) *kerrors.Error {
	if err == nil {
		return nil
	}
	var se *contract.ServiceError
	if errors.As(err, &se) {
		return kerrors.New(se.Code, ReasonServiceError, se.Msg).WithCause(err)
	}
	return kerrors.FromError(err)
}

// FromKratos 把 Kratos 错误还原成 *contract.ServiceError；err 为 nil 返回 nil。
func FromKratos(err error) *contract.ServiceError {
	if err == nil {
		return nil
	}
	code, msg := Parse(err)
	return &contract.ServiceError{Code: code, Msg: msg}
}
