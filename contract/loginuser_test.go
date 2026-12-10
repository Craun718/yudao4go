package contract

import (
	"encoding/json"
	"net/url"
	"os"
	"testing"
	"time"
)

// 契约样例：与 Java 网关 SecurityFrameworkUtils.setLoginUserHeader 产出的 JSON 结构一致
// （LocalDateTime 为毫秒时间戳，字段名为 Lombok 默认的驼峰）。
func TestDecodeLoginUserFromJavaSample(t *testing.T) {
	raw, err := os.ReadFile("../testdata/login-user.json")
	if err != nil {
		t.Fatal(err)
	}
	// Java 使用 URLEncoder.encode(json, UTF-8)，空格会编码成 '+'
	header := url.QueryEscape(string(raw))
	u, err := DecodeLoginUserHeader(header)
	if err != nil {
		t.Fatal(err)
	}
	if u.ID != 1 || u.UserType != 2 || u.TenantID != 1 {
		t.Fatalf("%+v", u)
	}
	if u.Nickname() != "芋道" || u.Info[InfoKeyDeptID] != "103" {
		t.Fatalf("info: %+v", u.Info)
	}
	if len(u.Scopes) != 2 || u.Scopes[0] != "user.read" {
		t.Fatalf("scopes: %v", u.Scopes)
	}
	if u.ExpiresTime == nil || u.ExpiresTime.UnixMilli() != 1765350000000 {
		t.Fatalf("expires: %v", u.ExpiresTime)
	}
}

func TestDecodeLoginUserHeaderJavaEncodedSpace(t *testing.T) {
	// Java URLEncoder 把空格编码成 '+'，且不转义 '*'；Go 的解码需都能处理。
	u, err := DecodeLoginUserHeader("%7B%22id%22%3A1%2C%22info%22%3A%7B%22nickname%22%3A%22a+b*%22%7D%7D")
	if err != nil {
		t.Fatal(err)
	}
	if u.Nickname() != "a b*" {
		t.Fatalf("%q", u.Nickname())
	}
}

func TestLoginUserHeaderRoundTrip(t *testing.T) {
	exp := NewTime(time.UnixMilli(1765350000123))
	in := &LoginUser{ID: 9, UserType: 1, TenantID: 3, Scopes: []string{"s"}, ExpiresTime: &exp,
		Info: map[string]string{InfoKeyNickname: "中文 name"}, VisitTenantID: 5}
	h, err := EncodeLoginUserHeader(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := DecodeLoginUserHeader(h)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 9 || out.TenantID != 3 || out.VisitTenantID != 5 || out.Nickname() != "中文 name" ||
		out.ExpiresTime.UnixMilli() != 1765350000123 {
		t.Fatalf("%+v", out)
	}
}

func TestDecodeLoginUserHeaderEmptyAndInvalid(t *testing.T) {
	if u, err := DecodeLoginUserHeader(""); u != nil || err != nil {
		t.Fatalf("empty: %v %v", u, err)
	}
	if _, err := DecodeLoginUserHeader("%zz"); err == nil {
		t.Fatal("bad escape must fail")
	}
	if _, err := DecodeLoginUserHeader(url.QueryEscape("not json")); err == nil {
		t.Fatal("bad json must fail")
	}
}

func TestInt64JavaLongRules(t *testing.T) {
	var v struct {
		A Int64 `json:"a"`
		B Int64 `json:"b"`
		C Int64 `json:"c"`
	}
	// 数字、超出 JS 安全范围被 Java 序列化成的字符串、null 都要能解析
	if err := json.Unmarshal([]byte(`{"a":12,"b":"9223372036854775807","c":null}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.A != 12 || v.B != 9223372036854775807 || v.C != 0 {
		t.Fatalf("%+v", v)
	}
	b, _ := json.Marshal(struct {
		Small Int64 `json:"small"`
		Big   Int64 `json:"big"`
	}{1, 9007199254740993})
	if string(b) != `{"small":1,"big":"9007199254740993"}` {
		t.Fatal(string(b))
	}
}

func TestTimeFormats(t *testing.T) {
	cases := []struct {
		in   string
		want func() time.Time
	}{
		{`1765350000000`, func() time.Time { return time.UnixMilli(1765350000000) }},
		{`"1765350000000"`, func() time.Time { return time.UnixMilli(1765350000000) }},
		{`"2026-12-10T15:00:00Z"`, func() time.Time { return time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC) }},
		{`"2026-12-10T23:00:00+08:00"`, func() time.Time { return time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC) }},
		{`"2026-12-10T23:00:00"`, func() time.Time { return time.Date(2026, 12, 10, 23, 0, 0, 0, time.Local) }},
		{`"2026-12-10 23:00:00"`, func() time.Time { return time.Date(2026, 12, 10, 23, 0, 0, 0, time.Local) }},
		{`"2026-12-10"`, func() time.Time { return time.Date(2026, 12, 10, 0, 0, 0, 0, time.Local) }},
	}
	for _, c := range cases {
		var tm Time
		if err := json.Unmarshal([]byte(c.in), &tm); err != nil {
			t.Errorf("%s: %v", c.in, err)
			continue
		}
		if !tm.Equal(c.want()) {
			t.Errorf("%s: got %v want %v", c.in, tm.Time, c.want())
		}
	}
	var tm Time
	if err := json.Unmarshal([]byte(`"garbage"`), &tm); err == nil {
		t.Fatal("garbage must fail")
	}
	b, _ := json.Marshal(NewTime(time.UnixMilli(42)))
	if string(b) != "42" {
		t.Fatal(string(b))
	}
}
