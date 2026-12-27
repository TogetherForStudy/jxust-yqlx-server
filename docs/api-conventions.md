# HTTP 接口约定

业务 API 前缀为 `/api/v0`。完整路径、字段与权限见 [OpenAPI](openapi/openapi.json)。健康检查位于 `/health`，MCP 入口位于 `/api/mcp`，签名图片位于 `/images/`。

## 请求与响应

对需要登录的业务请求发送 `Authorization: Bearer <access_token>`。客户端可传 `X-Request-ID`，缺省时由服务生成。普通 JSON 接口通过 `RequestId` 和响应头返回追踪 ID。管理网页续签规则见[认证说明](authentication.md)。

```json
{
  "StatusCode": 0,
  "StatusMessage": "Success",
  "RequestId": "example-request",
  "Result": {"data": [], "total": 0, "page": 1, "size": 20}
}
```

分页响应使用 `Result.data`、`total`、`page` 和 `size`。请求参数按各接口定义传 `size` 或 `page_size`。收到非零业务码或 HTTP 错误时保留请求 ID，参考[错误码表](error_codes.md)。文件、图片、SSE、MCP 协议和健康检查有各自的响应类型。

## 重试与幂等

- OpenAPI 中列有 `X-Idempotency-Key` 的写接口支持幂等处理。给每次业务操作分配独立键，同一操作的网络重试复用该键。切换请求目标或参数时换新键。
- 服务按用户 ID 与键隔离，匿名请求按客户端 IP 与键隔离。锁时长 30 秒，默认结果缓存 10 分钟。命中缓存时返回 `X-Idempotency-Replayed: true`。锁冲突时客户端应等待原请求结果。
- 宽松模式允许缺少键的请求继续执行。缓存不可用时中间件可能跳过防重，重试高影响操作前先查询业务状态。实现见[幂等中间件](../internal/middleware/idempotency.go)。

## 组织管理示例

用户列表使用 `GET /api/v0/organizations/`，管理员使用 `GET /api/v0/admin/organizations`。两者均支持 `query`、`organization_type`、`affiliation`、`campus`、`page` 和 `page_size`。

```http
GET /api/v0/admin/organizations?campus=三江校区&page=1&page_size=10
Authorization: Bearer <access_token>
```

管理端创建时提交名称、类型、归属、校区、简介和联系方式。编辑使用 `PUT /api/v0/admin/organizations/{id}`，只发送要更新的字段。读写权限分别见 `organization.get` 和 `organization.manage`。
