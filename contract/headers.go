package contract

// 与 yudao-cloud 约定的请求头与路径常量。
const (
	// HeaderAuthorization 认证头，值形如 "Bearer xxx"，仅网关解析。
	HeaderAuthorization = "Authorization"
	// HeaderLoginUser 网关认证通过后注入的登录用户（URL 编码的 JSON），也用于服务间调用透传。
	HeaderLoginUser = "login-user"
	// HeaderTenantID 租户编号。
	HeaderTenantID = "tenant-id"
	// HeaderVisitTenantID 管理员切换访问的租户编号。
	HeaderVisitTenantID = "visit-tenant-id"
	// HeaderDataPermissionEnable 数据权限开关，仅允许服务间调用传递，外部请求会被网关剥离。
	HeaderDataPermissionEnable = "data-permission-enable"

	// RPCAPIPrefix 服务间调用的接口前缀，对应 Java 的 RpcConstants.RPC_API_PREFIX。
	RPCAPIPrefix = "/rpc-api"
)

const (
	// HeaderVersion 灰度版本号请求头，对应网关 GrayLoadBalancer。
	HeaderVersion = "version"
	// HeaderTag 环境标签请求头，对应网关 EnvUtils。
	HeaderTag = "tag"
)
