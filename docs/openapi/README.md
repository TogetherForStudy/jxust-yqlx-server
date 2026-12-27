# 三端共用接口规范

[openapi.json](openapi.json) 使用 OpenAPI 3.0.3。管理端和微信小程序共用此文件。服务运行时的路径以 [Gin 注册代码](../../internal/router/router.go) 为准。

[生成器](../../scripts/generate_openapi/main.go) 在 `buildOperations` 中显式登记方法、路径、权限、请求和响应，再通过反射读取 DTO 的 `json`、`form` 与 `binding` 标签。新增路由时同步登记。Gin 的 `:id` 和 `*filepath` 写作 `{id}` 和 `{filepath}`，保留尾部斜杠。MCP 和 MinIO 的 `Any` 入口各用一个代表方法及 `x-router-method: ANY` 表示。

在后端仓库根目录生成规范并检查路由覆盖。

```sh
make openapi
go test ./scripts/generate_openapi
```

测试从 Go 语法树读取路由分组及注册语句，检查遗漏、多余、重复的接口定义和幂等标记，并对比已提交的 JSON 与重新生成的内容。新增动态路径或改变注册方式时同步调整[覆盖测试](../../scripts/generate_openapi/main_test.go)。

参见[请求与响应](../api-conventions.md)、[认证](../authentication.md)、[错误码](../error_codes.md)和[对话流](../ai.md)。
