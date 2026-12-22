package response

type MCPTokenCreatedResponse struct {
	Token     string `json:"token"`
	TokenID   string `json:"token_id"`
	Name      string `json:"name"`
	MCPURL    string `json:"mcp_url"`
	ExpiresAt int64  `json:"expires_at"`
}

type MCPTokenSummaryResponse struct {
	TokenID   string `json:"token_id"`
	Name      string `json:"name"`
	IssuedAt  int64  `json:"issued_at"`
	ExpiresAt int64  `json:"expires_at"`
}
