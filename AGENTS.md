# GoJxust 开发约定

## 运行与检查

- 在仓库根目录使用 Go 1.27.5。沿用环境的 Go 构建缓存。
- 按[开发指南](docs/development.md)启动 MySQL、Redis 和 `go run ./cmd/apiserver`。本地模板监听 8080，未设置 `SERVER_PORT` 时默认 8085。
- 开发阶段运行 `make test`。涉及并发或缓存时运行 `go test -race ./...`。使用隔离的测试库执行 [E2E](scripts/e2e_test.py)。
- `make build-apiserver` 构建 Linux amd64 的 `bin/apiserver`，`make docker-build` 构建镜像。
- 发布到现有 1Panel 生产环境时，使用 `./deployment/deploy.sh <SSH主机>` 完成构建、备份、临时接流、主实例更新和上线核验。数据库变更须兼容切换期间运行的旧代码，参考 [发布说明](README.md#开发与发布)。

## 修改业务

- 路由在 `internal/router/router.go`。Gin handler 从请求提取 `c.Request.Context()`，向服务、数据库和缓存传递 `ctx context.Context`。
- 参数与返回结构放在 `internal/dto`，表模型放在 `internal/models`。除 DTO 相关常量外，常量集中在 `pkg/constant`。
- 普通 JSON 响应用 `helper.SuccessResponse`、`helper.PageSuccessResponse`、`helper.HandleError` 或 `helper.HandleErrCode`。错误码和 HTTP 映射见 [error_code.go](pkg/constant/error_code.go)。
- 微信端使用 Redis 会话，管理网页使用内存访问令牌和 HttpOnly 续签 Cookie。路由按需挂载 RBAC、功能白名单及幂等中间件。详见[认证与授权](docs/authentication.md)。
- 新权限同时核对 Go 种子、`scripts/init_rbac.sql` 和存量环境的增量授权。新增遥测路由时核对 `pkg/constant/telemetry_routes.go`。
- 修改路由、DTO 或权限后同步 `scripts/generate_openapi/main.go`，执行 `make openapi` 和 `go test ./scripts/generate_openapi`。错误码变化时更新[错误码表](docs/error_codes.md)。
- 刷题统计的批次确认、重试与缓存失效约束见[运行架构](docs/architecture.md)。
