# 认证与授权

## 微信和 API 客户端

`POST /api/v0/auth/wechat-login` 接收微信登录 `code`。客户端使用 `Result.token` 作为 Bearer 访问凭据，把 `Result.refresh_token` 用于 `POST /api/v0/auth/refresh`。默认有效期分别为 2 小时、720 小时。续签成功后同时替换两项凭据，同一账号的并发请求应共享一次续签结果。

新凭据采用 `a_` 和 `r_` 前缀的随机字符串。服务在 Redis 中校验摘要、会话和封禁状态。`JWT_SECRET` 与 `REFRESH_TOKEN_SECRET` 用于兼容迁移前签发的 JWT。参见[会话实现](../internal/services/auth_session.go)。

| 目标 | 接口 |
| --- | --- |
| 当前用户设备列表 | `GET /api/v0/auth/sessions`，读取 `Result.sessions[].sid` 和 `is_current` |
| 退出当前设备或全部设备 | `POST /api/v0/auth/logout` 或 `POST /api/v0/auth/logout-all` |
| 注销某个设备 | `POST /api/v0/auth/sessions/{sid}/logout` |
| 管理员注销指定用户的设备 | `POST /api/v0/admin/users/{id}/sessions/{sid}/logout`，需要 `user.manage` |

## 浏览器管理端

`POST /api/v0/admin/auth/login` 与 `POST /api/v0/admin/auth/browser/login` 共享 Redis 限流。每个来源 IP 每分钟最多 30 次请求，账号在 10 分钟窗口内连续失败 5 次后冷却 10 分钟。登录成功清除账号此前的失败记录。限流响应为 HTTP 429、业务码 `11026`，`Retry-After` 给出等待秒数。异常样本可检索 `auth_admin_login_limited`，原因区分 IP 与账号。

在 `ADMIN_ORIGINS` 配置允许的完整来源。管理网页对 `/api/v0/admin/auth/browser/` 下的 `login`、`refresh`、`logout` 发起 POST，启用 Cookie，带上 `X-Requested-With: XMLHttpRequest`。浏览器提供 `Origin`，退出时另带当前 Bearer 凭据。

登录提交 `phone` 和 `password`，访问凭据存入内存。服务通过 `jxust_admin_refresh` 这个 HttpOnly Cookie 保存续签凭据，作用路径为 `/api/v0/admin/auth/browser`。HTTPS 来源下启用 Secure、SameSite=None 和 Partitioned。管理端通过跨标签页协调串行续签。

## 角色权限和功能白名单

角色决定可调用的业务操作。默认种子为 `user_basic`、`user_active`、`user_verified`、`operator` 和 `admin`。初始化步骤见[开发指南](development.md)。管理接口的 `x-permission` 可在 [OpenAPI](openapi/openapi.json) 查看。

功能白名单由 `feature.manage` 管理。以 `feature.mcp` 为例，先创建或启用功能，再按用户或角色授权。当前 [RequireFeature](../internal/middleware/feature.go) 对未启用、缺失或未授权的功能返回拒绝。

| 操作 | 相对 `/api/v0/admin/features/{key}` 的请求 |
| --- | --- |
| 查看授权用户 | `GET /whitelist`，当前一次返回全部用户 |
| 按用户授权 | `POST /whitelist`，单个传 `{"user_id":12}`，批量传 `{"user_ids":[12,23]}` |
| 撤销用户授权 | `DELETE /whitelist/{uid}` |
| 按角色授权 | `POST /roles`，单个传 `{"role_id":2}`，批量传 `{"role_ids":[2,3]}` |
| 撤销角色授权 | `DELETE /roles/{rid}` |

两个授权 POST 都支持 `X-Idempotency-Key`。直接授权和角色授权可同时生效。排查权限时同时查看 `GET /api/v0/user/features` 与用户角色。MCP 还需要[独立凭据](ai.md)。
