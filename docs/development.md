# 开发与测试

## 本地启动

准备 Go 1.27.5、Docker Compose 和 Python 3.10+。从仓库根目录执行以下命令。已有本地配置时直接核对连接参数。

```sh
docker compose -f docker-compose.yml up -d
cp -n cmd/apiserver/.env.example .env
```

[Compose](../docker-compose.yml) 启动 MySQL 8.4 和 Redis 7.4。核对 `DB_*`、`REDIS_*`，使用宿主机端口 3306 和 6379。按模板启动应用时端口为 8080。若工作目录有 `yqlx-config.yaml`，应用优先从该文件加载配置。

首次启动空库可临时启用初始化。应用先由 GORM 建表，再写入默认角色及权限。

```sh
INIT_RBAC=true go run ./cmd/apiserver
```

后续启动使用 `go run ./cmd/apiserver`。另开终端执行 `curl -fsS http://localhost:8080/health`，成功时返回 `status=ok`。管理网页联调时在 `ADMIN_ORIGINS` 中配置浏览器实际来源。微信正式登录需要配置对应的 AppID 和密钥。

## 权限脚本

- [init_rbac.sql](../scripts/init_rbac.sql) 适用于已建表的开发库。脚本重建基础、活跃、运营角色的权限绑定。手动运行 [CI](../.github/workflows/ci.yml) 时，E2E 使用 `INIT_RBAC=true` 初始化临时数据库。
- [init_dev_data.sql](../scripts/init_dev_data.sql) 提供开发数据。模拟登录支持 `basic`、`active`、`verified`、`operator`、`admin`，其路由仅在非 release 模式注册。
- 存量环境根据缺失权限选择 [migrations](../scripts/migrations/) 下的图片、课表或 MCP 增量脚本。使用 `utf8mb4` 导入，核对实际角色绑定和权限缓存。

```sh
mysql --default-character-set=utf8mb4 -h 127.0.0.1 -u root -p gojxust < scripts/init_rbac.sql
```

## 测试

```sh
make test
go test -race ./...
make openapi
go test ./scripts/generate_openapi
```

集成测试读取 `GOJXUST_TEST_REDIS_ADDR`（如 `127.0.0.1:6379`）和 `GOJXUST_TEST_MYSQL_DSN`（已迁移的独立测试库，带 `parseTime=true`）。未配置时，对应用例自动跳过。

E2E 会写入测试数据、变更会话和权限。指向独立开发实例，启动服务并完成 RBAC 初始化后执行以下命令。

```sh
python3 -m venv .venv
.venv/bin/python -m pip install httpx
.venv/bin/python scripts/e2e_test.py --base-url http://127.0.0.1:8080
```

也可在支持 HTTP 文件的编辑器中打开 [api_test.http](../test/api_test.http)，使用本地模拟登录返回的 `Result.token` 验证接口。
