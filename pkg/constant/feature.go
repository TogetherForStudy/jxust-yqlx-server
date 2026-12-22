package constant

// Feature Keys
// features 表的功能标识，配合 middleware.RequireFeature 使用。
// 语义：is_enabled=true 且用户命中 user_ids 或 role_ids 才可访问；is_enabled=false 时不作门控（功能公开）。
// 注意：feature_key 查不到记录时 IsFeatureEnabled 返回 false，门控会静默失效，
// 因此新增 key 时必须在 features 表中建好记录（启动时会校验，见 router.NewRouter）。
const (
	// FeatureMCP MCP 内测：开启后仅白名单用户可签发 MCP Token 并调用 MCP 服务
	FeatureMCP = "feature.mcp"
)
