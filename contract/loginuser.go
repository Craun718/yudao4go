package contract

import (
	"encoding/json"
	"fmt"
	"net/url"
)

// UserTypeAdmin 对应 Yudao 后台用户类型。
const UserTypeAdmin = 2

// LoginUser.Info 中的常用键，对应 Java 的 LoginUser.INFO_KEY_*。
const (
	InfoKeyNickname = "nickname"
	InfoKeyDeptID   = "deptId"
)

// LoginUser 登录用户，对应 Java 的 LoginUser。网关认证通过后以 HeaderLoginUser 头传给下游服务。
type LoginUser struct {
	ID       Int64             `json:"id"`
	UserType int               `json:"userType"`
	Info     map[string]string `json:"info,omitempty"`
	TenantID Int64             `json:"tenantId"`
	Scopes   []string          `json:"scopes,omitempty"`
	// ExpiresTime 令牌过期时间，网关校验后下发，可能为空。
	ExpiresTime *Time `json:"expiresTime,omitempty"`
	// VisitTenantID 管理员切换访问的租户，由租户中间件设置。
	VisitTenantID Int64 `json:"visitTenantId,omitempty"`
}

// Nickname 返回 Info 中的昵称。
func (u *LoginUser) Nickname() string { return u.Info[InfoKeyNickname] }

// EncodeLoginUserHeader 把登录用户编码为 HeaderLoginUser 头的值：JSON 后做 URL 编码（避免中文乱码）。
func EncodeLoginUserHeader(u *LoginUser) (string, error) {
	b, err := json.Marshal(u)
	if err != nil {
		return "", fmt.Errorf("contract: marshal login user: %w", err)
	}
	return url.QueryEscape(string(b)), nil
}

// DecodeLoginUserHeader 解析 HeaderLoginUser 头的值。空串返回 (nil, nil)。
func DecodeLoginUserHeader(v string) (*LoginUser, error) {
	if v == "" {
		return nil, nil
	}
	raw, err := url.QueryUnescape(v)
	if err != nil {
		return nil, fmt.Errorf("contract: unescape login user header: %w", err)
	}
	var u LoginUser
	if err := json.Unmarshal([]byte(raw), &u); err != nil {
		return nil, fmt.Errorf("contract: unmarshal login user header: %w", err)
	}
	return &u, nil
}
