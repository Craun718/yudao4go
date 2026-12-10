package contract

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestCommonResultDecodeJavaSample(t *testing.T) {
	// Java 成功响应：{"code":0,"data":{"list":[1,2],"total":2},"msg":""}
	var r CommonResult[PageResult[int]]
	if err := json.Unmarshal([]byte(`{"code":0,"data":{"list":[1,2],"total":2},"msg":""}`), &r); err != nil {
		t.Fatal(err)
	}
	if !r.IsSuccess() || r.Data.Total != 2 || len(r.Data.List) != 2 {
		t.Fatalf("unexpected: %+v", r)
	}
	data, err := r.CheckedData()
	if err != nil || data.Total != 2 {
		t.Fatalf("CheckedData: %v %v", data, err)
	}
}

func TestCommonResultError(t *testing.T) {
	var r CommonResult[string]
	if err := json.Unmarshal([]byte(`{"code":401,"data":null,"msg":"账号未登录"}`), &r); err != nil {
		t.Fatal(err)
	}
	if !r.IsError() {
		t.Fatal("want error")
	}
	_, err := r.CheckedData()
	var se *ServiceError
	if !errors.As(err, &se) || se.Code != 401 || se.Msg != "账号未登录" {
		t.Fatalf("unexpected err: %v", err)
	}
}

func TestFailZeroCodeIsNotSuccess(t *testing.T) {
	r := Fail[string](0, "x")
	if r.IsSuccess() || r.Code != Unknown.Code {
		t.Fatalf("zero code must not look like success: %+v", r)
	}
}

func TestOkMarshal(t *testing.T) {
	b, _ := json.Marshal(Ok("hi"))
	if string(b) != `{"code":0,"msg":"","data":"hi"}` {
		t.Fatal(string(b))
	}
}

func TestFormatMsg(t *testing.T) {
	cases := []struct {
		msg    string
		params []any
		want   string
	}{
		{"用户({})不存在", []any{12}, "用户(12)不存在"},
		{"{}和{}", []any{"a", "b"}, "a和b"},
		{"{}和{}", []any{"a"}, "a和{}"},
		{"无占位符", []any{1}, "无占位符"},
		{"{}", nil, "{}"},
	}
	for _, c := range cases {
		if got := FormatMsg(c.msg, c.params...); got != c.want {
			t.Errorf("FormatMsg(%q,%v)=%q want %q", c.msg, c.params, got, c.want)
		}
	}
}

func TestNewServiceError(t *testing.T) {
	e := NewServiceError(ErrorCode{1_002_001_000, "租户({})已过期"}, 7)
	if e.Code != 1002001000 || e.Msg != "租户(7)已过期" {
		t.Fatalf("%+v", e)
	}
}
