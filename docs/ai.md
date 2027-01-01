# 学习对话与 MCP

## 学习对话

配置 `LLM_BASE_URL`、`LLM_MODEL` 和 `LLM_API_KEY`。可通过 `RAGFLOW_MCP_URL` 和 `RAGFLOW_API_KEY` 接入检索服务。聊天需要登录且拥有 `chat.study` 权限。以下命令假定 `BASE_URL` 为站点根地址，`ACCESS_TOKEN` 为有效的业务访问凭据。

```sh
curl -sS "$BASE_URL/api/v0/chat/conversations" \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H 'Content-Type: application/json' \
  -H "X-Idempotency-Key: $(uuidgen)" \
  -d '{"title":"微积分复习"}'
```

把创建结果中的会话 ID 填入 `conversation_id`，再发一条消息。服务端加载历史消息并保存本轮结果。

```sh
curl -N "$BASE_URL/api/v0/chat/conversation" \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"conversation_id":1,"message":{"role":"user","content":"如何理解导数？"}}'
```

响应类型为 `text/event-stream`。按空行拆分事件，解码 `data:` 后的 JSON，按 `type` 处理 `start`、`content`、`tool_call`、`tool_result`、`interrupt` 和 `end`。中断恢复时向同一入口传 `conversation_id`、`checkpoint_id` 和 `resume_input`。代理需支持流式转发。

历史列表使用 `GET /api/v0/chat/conversations`，单个会话支持读取、改名、删除和 `GET /api/v0/chat/conversations/{id}/export` 导出。请求结构见[对话 DTO](../internal/dto/chat.go)。

## 外部 MCP 客户端

MCP 的 GET 监听流每 20 秒发送一次协议 `ping`。反向代理按[站点配置](../deployment/mcp.ntrun.com.conf)关闭缓冲，读取超时为 300 秒。发布切流结束后，脚本向支持 `mcp_drain` 的旧进程发送 `SIGUSR1`，让监听流结束并由客户端重连。在途 POST 继续处理。

1. 用户需要 `mcp.token` 权限。签发及访问 MCP 服务时还会检查 `feature.mcp`，配置见[功能白名单](authentication.md)。
2. 在业务站点调用 `POST /api/v0/mcp/tokens`。保存返回的 `token` 与 `mcp_url`，完整凭据仅签发时显示。签发新凭据会替换旧凭据。
3. 在支持 Streamable HTTP 的客户端配置返回的 URL，使用 `Authorization: Bearer <mcp_token>`。配置 `MCP_HOST` 后，`/api/mcp` 仅在对应主机生效。工具执行时分别检查业务权限。
4. `GET /api/v0/mcp/tokens` 可查看脱敏列表，`DELETE /api/v0/mcp/tokens/{id}` 可撤销指定凭据。
