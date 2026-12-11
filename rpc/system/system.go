// Package system 封装对 yudao-cloud system-server 的常用基础 RPC 调用（租户校验、权限校验）。
package system

import (
	"context"
	"net/url"
	"strconv"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/rpc"
)

// ServiceName system 服务在 Nacos 注册的名称。
const ServiceName = "system-server"

const (
	tenantPrefix     = contract.RPCAPIPrefix + "/system/tenant"
	permissionPrefix = contract.RPCAPIPrefix + "/system/permission"
)

// Client 封装 system-server 的常用基础 RPC。
type Client struct {
	rpc *rpc.Client
}

// NewClient 基于已有 rpc.Client 创建 system 客户端。
func NewClient(c *rpc.Client) *Client {
	return &Client{rpc: c}
}

// GetTenantIDList 获得所有开启的租户编号列表。
func (c *Client) GetTenantIDList(ctx context.Context) ([]int64, error) {
	var raw []contract.Int64
	if err := c.rpc.Get(ctx, tenantPrefix+"/id-list", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]int64, len(raw))
	for i, v := range raw {
		out[i] = int64(v)
	}
	return out, nil
}

// ValidTenant 校验租户是否合法（不存在、被禁用或已过期时返回 *contract.ServiceError）。
func (c *Client) ValidTenant(ctx context.Context, id int64) error {
	q := url.Values{"id": {strconv.FormatInt(id, 10)}}
	var ok bool
	return c.rpc.Get(ctx, tenantPrefix+"/valid", q, &ok)
}

// HasAnyPermissions 判断用户是否拥有任意一个指定权限。
func (c *Client) HasAnyPermissions(ctx context.Context, userID int64, permissions ...string) (bool, error) {
	q := url.Values{"userId": {strconv.FormatInt(userID, 10)}}
	for _, p := range permissions {
		q.Add("permissions", p)
	}
	var ok bool
	if err := c.rpc.Get(ctx, permissionPrefix+"/has-any-permissions", q, &ok); err != nil {
		return false, err
	}
	return ok, nil
}

// HasAnyRoles 判断用户是否拥有任意一个指定角色。
func (c *Client) HasAnyRoles(ctx context.Context, userID int64, roles ...string) (bool, error) {
	q := url.Values{"userId": {strconv.FormatInt(userID, 10)}}
	for _, r := range roles {
		q.Add("roles", r)
	}
	var ok bool
	if err := c.rpc.Get(ctx, permissionPrefix+"/has-any-roles", q, &ok); err != nil {
		return false, err
	}
	return ok, nil
}

// DeptDataPermission 部门数据权限，对应 Java 的 DeptDataPermissionRespDTO。
type DeptDataPermission struct {
	All     bool             `json:"all"`
	Self    bool             `json:"self"`
	DeptIDs []contract.Int64 `json:"deptIds"`
}

// GetDeptDataPermission 获得登录用户的部门数据权限。
func (c *Client) GetDeptDataPermission(ctx context.Context, userID int64) (*DeptDataPermission, error) {
	q := url.Values{"userId": {strconv.FormatInt(userID, 10)}}
	var resp DeptDataPermission
	if err := c.rpc.Get(ctx, permissionPrefix+"/get-dept-data-permission", q, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}
