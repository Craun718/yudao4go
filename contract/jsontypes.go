package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// maxSafeInteger 是 JavaScript 的最大安全整数。Java 侧 NumberSerializer 会把超出范围的 Long 序列化为字符串。
const maxSafeInteger int64 = 9007199254740991

// Int64 兼容 Java 侧 Long 的序列化规则：安全范围内是 JSON 数字，超出范围是字符串。
// 反序列化同时接受数字、数字字符串与 null；序列化规则与 Java 保持一致。
type Int64 int64

// UnmarshalJSON 实现 json.Unmarshaler。
func (v *Int64) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if bytes.Equal(b, []byte("null")) {
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return nil
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return fmt.Errorf("contract: invalid int64 string %q: %w", s, err)
		}
		*v = Int64(n)
		return nil
	}
	n, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil {
		return fmt.Errorf("contract: invalid int64 %s: %w", b, err)
	}
	*v = Int64(n)
	return nil
}

// MarshalJSON 实现 json.Marshaler，规则同 Java 的 NumberSerializer。
func (v Int64) MarshalJSON() ([]byte, error) {
	n := int64(v)
	if n > -maxSafeInteger && n < maxSafeInteger {
		return []byte(strconv.FormatInt(n, 10)), nil
	}
	return []byte(`"` + strconv.FormatInt(n, 10) + `"`), nil
}

// Time 对应 Java 的 LocalDateTime：序列化为毫秒时间戳。
// 反序列化兼容 Java 侧 TimestampLocalDateTimeDeserializer 的三种输入：毫秒时间戳（数字或数字字符串）、
// ISO-8601（带或不带时区；不带时区时按本机时区解释，与 Java 的系统默认时区行为一致）、常见日期时间字符串。
type Time struct {
	time.Time
}

// NewTime 包装 time.Time。
func NewTime(t time.Time) Time { return Time{Time: t} }

// MarshalJSON 输出毫秒时间戳。
func (t Time) MarshalJSON() ([]byte, error) {
	return []byte(strconv.FormatInt(t.UnixMilli(), 10)), nil
}

// UnmarshalJSON 解析毫秒时间戳或日期时间字符串。
func (t *Time) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if bytes.Equal(b, []byte("null")) {
		return nil
	}
	var text string
	if len(b) > 0 && b[0] == '"' {
		if err := json.Unmarshal(b, &text); err != nil {
			return err
		}
	} else {
		text = string(b)
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if ms, err := strconv.ParseInt(text, 10, 64); err == nil {
		t.Time = time.UnixMilli(ms)
		return nil
	}
	for _, layout := range timeLayouts {
		var (
			parsed time.Time
			err    error
		)
		if strings.Contains(layout, "Z07") {
			parsed, err = time.Parse(layout, text)
		} else {
			parsed, err = time.ParseInLocation(layout, text, time.Local)
		}
		if err == nil {
			t.Time = parsed
			return nil
		}
	}
	return fmt.Errorf("contract: unsupported time format %q", text)
}

var timeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05",
	"2006-01-02",
}
