package contract

// CommonResult 统一响应，对应 Java 的 CommonResult。成功时 Code 为 0。
type CommonResult[T any] struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data T      `json:"data"`
}

// Ok 构造成功响应。
func Ok[T any](data T) CommonResult[T] {
	return CommonResult[T]{Code: Success.Code, Msg: "", Data: data}
}

// Fail 由 code/msg 构造失败响应。code 为 0 时按未知错误处理，避免把失败伪装成成功。
func Fail[T any](code int, msg string) CommonResult[T] {
	if code == Success.Code {
		code, msg = Unknown.Code, Unknown.Msg
	}
	return CommonResult[T]{Code: code, Msg: msg}
}

// FailWith 由错误码构造失败响应，params 替换消息中的 "{}"。
func FailWith[T any](ec ErrorCode, params ...any) CommonResult[T] {
	return Fail[T](ec.Code, FormatMsg(ec.Msg, params...))
}

// IsSuccess 是否成功。
func (r CommonResult[T]) IsSuccess() bool { return r.Code == Success.Code }

// IsError 是否失败。
func (r CommonResult[T]) IsError() bool { return !r.IsSuccess() }

// Err 失败时返回对应的 *ServiceError，成功返回 nil。对应 Java 的 checkError。
func (r CommonResult[T]) Err() error {
	if r.IsSuccess() {
		return nil
	}
	return &ServiceError{Code: r.Code, Msg: r.Msg}
}

// CheckedData 失败时返回错误，成功返回 Data。对应 Java 的 getCheckedData。
func (r CommonResult[T]) CheckedData() (T, error) {
	if err := r.Err(); err != nil {
		var zero T
		return zero, err
	}
	return r.Data, nil
}

// Result 是所有 CommonResult[T] 的标记接口，用于判断某个值是否已经是统一响应，避免重复包装。
type Result interface{ isCommonResult() }

func (CommonResult[T]) isCommonResult() {}
