# GoJxust Server

[![License: MITNC-1.0](https://img.shields.io/badge/License-MITNC--1.0-0F766E?style=flat-square)](./LICENSE)

「江理一起来学」的 Go 服务端，为微信小程序、管理网页和 MCP 客户端提供校园服务。项目使用 Go 1.27.5、Gin、GORM、MySQL 和 Redis。

[服务端](https://github.com/TogetherForStudy/jxust-yqlx-server) · [管理后台](https://github.com/TogetherForStudy/jxust-yqlx-admin) · [微信小程序](https://github.com/TogetherForStudy/jxust-yqlx-weapp)

## 本地启动

在空白开发环境中先启动依赖，复制配置模板并核对数据库与 Redis 连接参数。

```sh
docker compose -f docker-compose.yml up -d
cp -n cmd/apiserver/.env.example .env
```

首次启动时执行 `INIT_RBAC=true go run ./cmd/apiserver`，完成表迁移和默认权限初始化。后续使用 `go run ./cmd/apiserver`。模板端口为 8080，在另一终端运行 `curl -fsS http://localhost:8080/health` 即可确认服务状态。

## 业务与文档

| 入口 | 内容 |
| --- | --- |
| [运行架构](docs/architecture.md) | 首页聚合、题库、资料缓存、刷题异步写入、图片签名、遥测与连接池指标 |
| [认证与授权](docs/authentication.md) | 微信登录、浏览器 Cookie、多设备会话、RBAC、用户与角色白名单 |
| [接口约定](docs/api-conventions.md) · [错误码](docs/error_codes.md) | 响应格式、分页、幂等重试和组织管理示例 |
| [OpenAPI](docs/openapi/openapi.json) · [维护方式](docs/openapi/README.md) | 三端共用的路由、参数、权限与响应结构 |
| [学习对话与 MCP](docs/ai.md) | 流式对话、工具调用、中断恢复和独立凭据 |
| [开发与测试](docs/development.md) | 初始化、存量权限升级、集成测试与 E2E |
| [MySQL 连接耗尽复盘](docs/postmortem/2026-06-29-mysql-too-many-connections.md) | 事故经过、排查过程和历史修复措施 |

业务接口集中在 [router.go](internal/router/router.go)。课表支持班级绑定、个人编辑及空教室、教师和旁听检索。学习功能包含题库、资料、评价、挂科率、词典、GPA、番茄钟、清单与倒数日。校园服务包括通知、组织、投稿、积分和分校区餐品抽取。后台管理接口覆盖这些数据的维护、审核及统计。

<a id="configuration"></a>

## 配置参考

[环境变量模板](cmd/apiserver/.env.example)可直接作为本地配置起点。工作目录中存在 `yqlx-config.yaml` 时，应用优先读取该文件。字段与默认值见 [config.go](internal/config/config.go)。

| 变量名 | 默认值 / 示例 | 说明 |
| :--- | :--- | :--- |
| `ENV_RUNNING_LEVEL` | `info`（本地模板 `debug`） | `debug`、`test`、`release` 同时决定运行模式和日志级别。`debug` 输出调试日志，`test` 和 `release` 输出 info 及以上日志。`release` 禁用模拟登录，要求图片签名 |
| `SERVER_PORT` | `8085`（模板 `8080`） | HTTP 服务监听端口 |
| `TRUSTED_PROXIES` | 空 | 默认使用直连 IP。代理 IP 或 CIDR 用逗号分隔，自动去除两端空格并忽略空项。任一非空地址格式错误时整组回退为直连模式 |
| `DB_HOST` / `DB_PORT` / `DB_NAME` | `localhost` / `3306` / `gojxust` | MySQL 连接地址、端口与数据库名（配合 `DB_USERNAME`、`DB_PASSWORD`） |
| `DB_MAX_OPEN_CONNS` | `24` | 数据库连接池最大打开连接数，设为非正数时使用默认值 |
| `REDIS_HOST` / `REDIS_PORT` / `REDIS_DB` | `localhost` / `6379` / `0` | Redis 连接配置（配合 `REDIS_PASSWORD`） |
| `ACCESS_TOKEN_TTL` / `REFRESH_TOKEN_TTL` | `2h` / `720h` | Redis 不透明访问凭据与续签凭据有效期 |
| `ADMIN_ORIGINS` | 默认空，示例 `https://wx.benins.cn` | 管理网页的完整 HTTPS Origin，多个用逗号分隔。自动去除两端空格及尾斜杠，精确匹配。release 模式缺少有效来源时启动告警并拒绝浏览器认证 |
| `JWT_SECRET` / `REFRESH_TOKEN_SECRET` | 空 | **仅迁移期可选**：用于兼容校验升级前签发的旧版 JWT，新会话无需配置 |
| `WECHAT_APP_ID` / `WECHAT_APP_SECRET` | — | 微信小程序登录凭证校验配置 |
| `IMAGE_DIR` / `IMAGE_BASE_URL` | `/opt/gojxust/images` | 本地图片落盘目录与对外基础 URL（留空时回退至 `SCHEME://HOST/images`） |
| `IMAGE_SIGN_SECRET` | — | 本地图片 `_ims` 签名密钥，`release` 模式必填 |
| `MINIO_ENDPOINT` / `BUCKET_NAME` | `localhost:9000` / `yqlx` | MinIO 节点与存储桶配置（配合 `MINIO_ACCESS_KEY`、`MINIO_SECRET_KEY`、`MINIO_USE_SSL`） |
| `HOST` / `SCHEME` | `localhost:8085` / `http` | 业务服务对外主机名与协议（用于 MinIO 代理签名与默认图片地址拼接） |
| `MCP_HOST` / `MCP_SCHEME` | 空 / `https` | MCP 独立对外域名；配置后 `/api/mcp` **仅**在该 Host 响应，与业务 API 隔离 |
| `SYNC_WORKER_BATCH_SIZE` | `256` | 每轮消费上限，设为 `0` 时连续分批消费至队列排空。每批最多 256 条，空闲轮询从 25 ms 退避至 250 ms，本机入队可提前唤醒 |
| `INIT_RBAC` | `false` | 启动时是否执行默认 RBAC 种子初始化（正式环境务必保持 `false`） |
| `LOG_DIR` | release 下 `./log` | 分钟指标、异常样本、操作轨迹和恢复日志的持久目录，YAML 顶层字段为 `log_dir`。其他模式留空时只输出控制台 |
| `LLM_*` / `RAGFLOW_*` | — | AI 学习对话模型接口（`LLM_MODEL`、`LLM_API_KEY`、`LLM_BASE_URL`）与 RAGFlow MCP 地址 |

使用反向代理时，按 API 实际看到的代理地址设置 `TRUSTED_PROXIES`。例如同机 Nginx 通过回环地址转发时可填 `127.0.0.1,::1`，外层代理应按真实来源重写客户端 IP 转发头。否则同一代理后的用户可能共用遥测限额。Redis 限流不可用时，遥测接口返回成功并跳过该批写入。

使用 `yqlx-config.yaml` 时，在文件顶层设置 `running_level`，并以字符串列表配置 `trusted_proxies` 和 `admin_origins`。

从 `GIN_MODE`（YAML 的 `gin_mode`）迁移时，将运行模式写入 `ENV_RUNNING_LEVEL`（`running_level`），再移除旧配置。迁移期间任一项为 `release` 都会启用生产限制，避免旧部署因单独开启调试日志而意外开放模拟登录。原有日志值 `info`、`warning`、`error`、`fatal` 仍控制日志阈值；使用这些值时沿用旧模式，未设置旧模式则为 `debug`。

## 日志与期末导出

生产版将请求和刷题事件写入本机恢复日志，在内存汇总后按北京时间每分钟归档。Go 进程异常退出后自动重放已写入的事件。主实例与临时接流实例合计使用最多 4 GiB 归档与恢复空间，5 GB 总预算的余量用于容器日志和报表。升级后可移除旧的 `CLS_*` 配置。持久化整个日志目录及其中的 `.participants.key`，供跨重启去重与轨迹检索。[存储与统计口径](docs/architecture.md#运维观测)

管理端在「仪表盘」下方提供「日志管理」。具有后台统计管理权限（`statistic.manage`）的账号可以查看趋势、接口耗时、异常样本和归档占用，按日期下载精简或完整 ZIP 报表。服务端需要 Python 3.9+ 和可读写的日志目录，开发模式需显式设置 `LOG_DIR`。报表脚本随 Go 程序发布。

同时具备用户管理权限（`user.manage`）的账号可在「操作轨迹」输入用户 ID，倒序查看已归档的鉴权请求，最长可查 30 天。个人操作明细仅在该页面按需查询。

也可在电脑的仓库根目录通过 SSH 导出。将 `my-server` 换成 1Panel 主机名，日期按北京时间计算，包含首尾两天。

```sh
python3 scripts/export_metrics.py --host my-server --summary 2026-12-30 2027-01-20
```

`--summary` 生成总览、每日和分小时三张表，保存到 `temp/metrics-2026-12-30-2027-01-20-summary/`。去掉 `--summary` 可导出全部十张表，目录名去掉 `-summary`。重复导出可用 `--out` 指定新目录。

- `summary.csv`、`daily.csv`、`hourly.csv` 查看周期、每日和分小时指标。
- `questions.csv`、`projects.csv`、`telemetry.csv` 查看题目热度、题库使用和客户端上报。
- `routes.csv`、`codes.csv`、`runtime.csv`、`issues.csv` 查看接口耗时、错误分布、资源使用和异常样本。

电脑通过 SSH 将脚本交给 `gojxust` 容器临时执行。服务器读取本地归档和数据库，直接压缩回传报表，电脑校验数据后写入 Excel 可打开的 CSV。两端使用 Python 3.9+ 标准库，容器还需 `flock`、`nice`、`ionice` 和 `grep`。已有离线 tar 快照可用 `--archive 文件路径` 代替 `--host my-server`。

## 开发与发布

| 命令 | 作用 |
| --- | --- |
| `make test` | 运行 Go 测试，包括接口覆盖与文档一致性检查 |
| `go test -race ./...` | 检查并发访问 |
| `make openapi` | 从生成器登记的接口与 Go DTO 更新规范 |
| `make build-apiserver` | 使用 Sonic、`-trimpath` 和 `-ldflags="-w -s"` 交叉编译 Linux amd64 程序到 `bin/apiserver` |
| `make docker-build` | 构建 `gojxust-app:nightly` 镜像 |
| `./deployment/deploy.sh <SSH主机>` | 构建并发布到现有 1Panel 主机，由 OpenResty 在发布期间切换流量 |

默认构建使用 `GOAMD64=v1` 和 Go 的 `-pgo=auto`，后者会查找 `cmd/apiserver/default.pgo`。目标 CPU 支持 v3 时，可用 `make build-apiserver GOAMD64=v3 PGO=temp/pgo/cpu.pprof` 试用本地采样文件。使用 `PGO=off` 构建对照版本。

发布时配置 `ENV_RUNNING_LEVEL=release`、`IMAGE_SIGN_SECRET` 和允许的管理端来源。二进制从工作目录加载配置，容器运行时通过环境变量传入配置，并挂载 `IMAGE_DIR` 对应的持久目录。容器需要可访问 MySQL 与 Redis 的地址。

### 1Panel 不停机发布

[发布脚本](deployment/release.py)复用主容器的镜像、网络和 `/opt/gojxust` 工作目录，临时实例监听宿主机 `127.0.0.1:18089`。脚本为临时实例设置 `GOJXUST_HTTP_ONLY=true`，由主容器独占迁移、定时任务和刷题消费。主容器重启期间，刷题写入在 Redis 排队，恢复后继续处理。

脚本通过 `/health?ready=true` 检查 MySQL 和 Redis，切换微信 API、聊天流和 MCP 的上游，等待旧 OpenResty 进程处理完已有连接。新版启动或鉴权检查失败时自动恢复原程序。首次发布用支持临时模式的新程序接流，后续用当前线上版本接流。涉及表结构调整时先扩展兼容字段，等旧代码退出后再清理废弃字段。回滚范围为程序和代理配置，数据库迁移单独管理。

备份和 `release.log` 位于远端 `/opt/gojxust-backups/<发布目录>/`。若连接超过 5 分钟仍未排空，脚本会保留服务中的实例。确认主容器健康、原发布已退出且临时容器仍在运行后，在该次发布目录运行 `python3 release.py --finish` 恢复原代理配置并清理临时容器。

面向 `main` 的相关 PR 在创建、重新打开或转为待评审时触发 [CI](.github/workflows/ci.yml)，执行 `go vet`、Go 测试和 Linux 构建。追加提交后可在 Actions 中手动运行 CI，手动运行还会构建 Docker 镜像并执行 MySQL、Redis 端到端测试。

存量环境升级参考 [SQL 增量脚本](scripts/migrations/)。发布版本可在 [GitHub Releases](https://github.com/TogetherForStudy/jxust-yqlx-server/releases) 创建，历史记录见 [CHANGELOGS](CHANGELOGS/)。

## 许可

项目自有且有权按本协议授权的内容采用 [MIT + NO CLAUDE 1.0](./LICENSE)（`LicenseRef-MITNC-1.0`）。这是带使用主体限制的源码可用许可。第三方内容与原有 MIT 版本按各自授权使用。
