package constant

// Feature Keys
// features 表的功能标识，配合 middleware.RequireFeature 使用。
// RequireFeature 要求功能已启用且用户或角色命中授权。缺失或停用时拒绝访问。
// 因此新增 key 时必须在 features 表中建好记录（启动时会校验，见 router.NewRouter）。
const (
	// FeatureMCP MCP 内测：签发 MCP Token 和调用 MCP 服务时检查白名单
	FeatureMCP = "feature.mcp"
)
