package errs

import (
	"errors"
	"fmt"
	"testing"

	kerrors "github.com/go-kratos/kratos/v3/errors"

	"github.com/Craun718/yudao4go/contract"
)

func TestParse(t *testing.T) {
	biz := contract.NewServiceError(contract.ErrorCode{Code: 1002003000, Msg: "用户({})不存在"}, 5)
	cases := []struct {
		name string
		err  error
		code int
		msg  string
	}{
		{"nil", nil, 0, ""},
		{"service error", biz, 1002003000, "用户(5)不存在"},
		{"wrapped service error", fmt.Errorf("ctx: %w", biz), 1002003000, "用户(5)不存在"},
		{"kratos 400", kerrors.BadRequest("VALIDATOR", "name 不能为空"), 400, "name 不能为空"},
		{"kratos 404", kerrors.NotFound("X", "未找到"), 404, "未找到"},
		{"kratos 500 hides detail", kerrors.InternalServer("DB", "sql: secret"), 500, contract.InternalServerError.Msg},
		{"plain error hides detail", errors.New("dial tcp 10.0.0.1: refused"), 500, contract.InternalServerError.Msg},
	}
	for _, c := range cases {
		code, msg := Parse(c.err)
		if code != c.code || msg != c.msg {
			t.Errorf("%s: got (%d,%q) want (%d,%q)", c.name, code, msg, c.code, c.msg)
		}
	}
}

func TestToKratosAndBack(t *testing.T) {
	biz := contract.NewServiceError(contract.Forbidden)
	ke := ToKratos(biz)
	if ke.Reason != ReasonServiceError || int(ke.Code) != 403 || ke.Message != contract.Forbidden.Msg {
		t.Fatalf("%+v", ke)
	}
	back := FromKratos(ke)
	if back.Code != 403 || back.Msg != contract.Forbidden.Msg {
		t.Fatalf("%+v", back)
	}
	if ToKratos(nil) != nil || FromKratos(nil) != nil {
		t.Fatal("nil must map to nil")
	}
}

func TestToKratosPreservesLargeBizCode(t *testing.T) {
	ke := ToKratos(contract.NewServiceError(contract.ErrorCode{Code: 1_022_001_001, Msg: "x"}))
	if int(ke.Code) != 1022001001 {
		t.Fatalf("code overflow: %d", ke.Code)
	}
}
