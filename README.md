# GoJxust 后端服务

GoJxust 是专为江西理工大学学生设计的开源自托管校园服务平台，现本项目为江理一起来学小程序的后端服务。从学习与生活中的常见需求出发，提供一系列提高效率、降低信息差的服务，帮助大学生节约时间、提升自我。

## 功能亮点

### 核心架构

| 模块                 | 说明                                                                   |
| -------------------- | ---------------------------------------------------------------------- |
| 🔐 **幂等性保障**    | 基于 Redis 分布式锁的幂等性中间件，支持严格/宽松双模式，防止重复提交   |
| 🎯 **RBAC 权限系统** | 六级角色（guest → admin）+ 功能白名单 + 功能开关，灵活应对复杂权限场景 |
| ⚡ **智能缓存加速**  | Redis 分布式缓存：幂等性响应缓存、权限快照缓存、在线人数统计等         |
| 🔒 **双 Token 认证** | JWT Access + Refresh Token，微信小程序登录，请求 ID 全链路追踪         |
| 📊 **实时在线统计**  | Redis Sorted Set 实现系统级/项目级在线人数，管理端单接口聚合查询       |

### 校园服务

| 服务            | 说明                             |
| --------------- | -------------------------------- |
| 📅 **课程表**   | 个人课表、班级绑定次数限制与课表索引查询（空教室、老师在哪、蹭课） |
| 🍱 **今天吃什么** | 分校区菜品池、按餐次抽签、评分与历史记录 |
| 📝 **教师评价** | 选课评价、教师评分、文本评价     |
| 📉 **挂科率**   | 课程挂科率查询与统计分析         |
| 📖 **词汇学习** | 四六级等词汇学习与自测           |
| 🍅 **番茄钟**   | 专注计时 + 排行 + 学习统计       |
| 📋 **学习任务** | 待办事项管理与跟踪               |
| ⏳ **倒数日**   | 考试/活动倒计时提醒              |
| 📁 **资料共享** | MinIO 对象存储，文件上传下载     |
| 🖼️ **图片服务** | 本地图片上传与 `_ims` 签名访问   |
| ✍️ **刷题**     | 在线刷题 + 答题统计              |
| 🏫 **组织管理** | 班级/社团等组织成员管理          |
| 💎 **积分体系** | 每日签到奖励、积分消费、交易记录 |

### 管理与运维

| 功能                | 说明                                                  |
| ------------------- | ----------------------------------------------------- |
| 🖥️ **后台管理**     | Web 管理界面登录，课表、就餐、图片、内容与统计分析接口 |
| 📄 **OpenAPI 文档** | 自动生成 OpenAPI 规范文档                             |
| 💾 **GPA 备份**     | GPA 数据备份与恢复                                    |
| 🤖 **MCP 协议**     | Streamable HTTP 接入、功能白名单、永久凭证与事务化轮转 |

## 技术栈

| 类别     | 技术                  |
| -------- | --------------------- |
| 语言     | Go 1.27.3+            |
| Web 框架 | Gin                   |
| 数据库   | MySQL 8.0+            |
| 缓存     | Redis                 |
| ORM      | GORM                  |
| 对象存储 | MinIO（S3 兼容）      |
| 认证     | JWT（golang-jwt/jwt） |
| 日志     | Zap                   |
| 配置     | 环境变量 + YAML       |

## 项目结构

```
goJxust/
├── cmd/apiserver/          # 应用入口
│   ├── main.go             # 主程序
│   ├── .env.example        # 环境变量模板
│   └── Dockerfile
├── internal/
│   ├── bootstrap/          # 启动初始化
│   ├── config/             # 配置管理
│   ├── database/           # 数据库连接与迁移
│   ├── handlers/           # HTTP 处理器（Controller）
│   ├── services/           # 业务逻辑层
│   ├── models/             # 数据模型（GORM）
│   ├── dto/                # 请求/响应 DTO
│   ├── middleware/         # 中间件（认证、RBAC、幂等等）
│   ├── router/             # 路由注册
│   ├── scheduler/          # 定时任务
│   ├── worker/             # 异步任务
│   └── pkg/                # 内部公共包（课表索引、MCP 上下文、缓存等）
├── pkg/
│   ├── constant/           # 全局常量
│   ├── logger/             # 日志封装
│   ├── minio/              # MinIO 客户端
│   └── utils/              # 工具函数
├── docs/                   # 设计文档与 API 文档
├── scripts/                # SQL 初始化、E2E 测试等脚本
├── deployment/             # Kubernetes 部署配置
├── Makefile
└── docker-compose.yml
```

## 快速开始

### 环境要求

- Go 1.27.3+
- MySQL 8.0+
- Redis（幂等性、缓存等功能依赖）
- MinIO（文件存储，可选）

### 1. 克隆项目

```bash
git clone https://github.com/TogetherForStudy/jxust-yqlx-server.git
cd jxust-yqlx-server
```

### 2. 环境配置

```bash
cp cmd/apiserver/.env.example .env
vim .env    # 填写数据库、Redis、微信小程序等配置
```

主要配置项：

| 变量 | 说明 |
| --- | --- |
| `DB_*` / `REDIS_*` | MySQL 与 Redis 连接配置 |
| `SERVER_PORT` | API 监听端口，环境变量模板使用 `8080` |
| `JWT_SECRET` / `REFRESH_TOKEN_SECRET` | Access Token 与 Refresh Token 签名密钥 |
| `IMAGE_DIR` / `IMAGE_BASE_URL` | 本地图片存储目录与对外访问地址 |
| `IMAGE_SIGN_SECRET` | 本地图片签名密钥，release 模式为空时会拒绝出图 |
| `HOST` / `SCHEME` | 业务服务对外域名与协议 |
| `MCP_HOST` / `MCP_SCHEME` | MCP 独立域名与协议；配置后 `/api/mcp` 仅在对应 Host 提供 |
| `INIT_RBAC` | 是否在启动时初始化 RBAC，已有正式环境应保持 `false` |

### 3. 安装依赖

```bash
go mod tidy
```

### 4. 启动服务

```bash
go run cmd/apiserver/main.go
```

应用监听 `SERVER_PORT`，可通过 `GET /health` 检查服务状态。

## 数据库与权限初始化

- 服务启动时通过 GORM `AutoMigrate` 创建或更新数据表。
- `meals` 为空时自动导入内置菜品数据，已有菜品不会被覆盖。
- 新环境可临时设置 `INIT_RBAC=true` 完成首次角色与权限初始化，完成后改回 `false`。
- 已有环境保持 `INIT_RBAC=false`，按本次变更执行 `scripts/add_*.sql` 中对应的增量权限脚本，避免重建已有角色权限绑定。
- MCP 内测开关由 `features` 表中的 `feature.mcp` 记录控制，可通过管理后台配置白名单。

## 部署

### Docker

```bash
make docker-build
docker run --env-file .env -p 8080:8080 gojxust-app:nightly
```

### Docker Compose

```bash
docker compose up -d
```

仓库中的 Compose 配置用于启动 MySQL 与 Redis 开发依赖，应用本身通过本机 Go 进程运行。

### Kubernetes

`deployment/apiserver_test.yaml` 提供测试环境部署模板，使用前需替换镜像与数据库、对象存储等配置。

## 开发指南

### 常用命令

```bash
make build-apiserver    # 构建 Linux 二进制
make test               # 运行单元测试
make test-coverage      # 测试 + 覆盖率
make clean              # 清理构建产物
```

### E2E 测试

```bash
# 初始化 RBAC 数据（首次）
mysql -u user -p database < scripts/init_rbac.sql

# 安装依赖
pip install httpx

# 运行（需先启动服务，且 GIN_MODE 非 release）
python scripts/e2e_test.py
```

### 添加新接口

1. `internal/dto/` — 定义请求/响应结构体
2. `internal/models/` — 添加数据模型（如需）
3. `internal/services/` — 实现业务逻辑
4. `internal/handlers/` — 编写 Handler
5. `internal/router/router.go` — 注册路由与中间件
6. 按需在 RBAC 中配置权限标签

### 换行符规范

项目统一使用 **LF** 换行符，已通过 `.gitattributes` 强制配置。

## 贡献指南

1. Fork 本仓库
2. 基于 `main` 创建特性分支
3. 遵循 [Conventional Commits](https://www.conventionalcommits.org/) 提交
4. 推送分支并创建 Pull Request

   a. 管理员会随时审核您的代码,除非你的PR设置为`draft`状态或标题内包含`WIP`/`Work In Progress`/🚧字样，当然，你也可以手动at管理员/召唤gemini来review你的代码

## 许可证

MIT License
