<div align="center">

# GoJxust Server

**面向高校场景的开源自托管校园服务后端 ·「江理一起来学」核心引擎**

[![Go Version](https://img.shields.io/badge/Go-1.27.3+-00ADD8?style=flat-square&logo=go&logoColor=white)](./go.mod)
[![Gin](https://img.shields.io/badge/Gin-1.12-008ECF?style=flat-square&logo=go&logoColor=white)](https://github.com/gin-gonic/gin)
[![MySQL](https://img.shields.io/badge/MySQL-8.0+-4479A1?style=flat-square&logo=mysql&logoColor=white)](https://www.mysql.com/)
[![Redis](https://img.shields.io/badge/Redis-Session_%26_Cache-DC382D?style=flat-square&logo=redis&logoColor=white)](https://redis.io/)
[![MCP](https://img.shields.io/badge/MCP-Streamable_HTTP-6E56CF?style=flat-square)](https://modelcontextprotocol.io/)
[![Telemetry](https://img.shields.io/badge/Telemetry-Zero--PII-0F766E?style=flat-square)](#highlights)
[![License](https://img.shields.io/badge/License-MIT-22C55E?style=flat-square)](./LICENSE)

[核心特性](#highlights) · [系统架构](#architecture) · [功能全景](#features) · [快速开始](#quickstart) · [配置参考](#configuration) · [部署指南](#deployment) · [开发与测试](#development)

📦 **三端开源生态**：[**jxust-yqlx-server（服务端）**](https://github.com/TogetherForStudy/jxust-yqlx-server) · [**jxust-yqlx-admin（管理后台）**](https://github.com/TogetherForStudy/jxust-yqlx-admin) · [**jxust-yqlx-weapp（微信小程序）**](https://github.com/TogetherForStudy/jxust-yqlx-weapp)

</div>

---

## 📖 项目简介

**GoJxust**（`jxust-yqlx-server`）是为江西理工大学学子构建的开源自托管校园服务平台后端，驱动「江理一起来学」微信小程序、Web 运营管理后台以及外部 AI 客户端（MCP）。

项目围绕校园高频刚需（课表与教室检索、期末题库、资料共享、选课评价、校园就餐、学业工具等）设计，在单机低配部署环境下兼顾**高并发吞吐**、**默认安全会话**、**零隐私可观测性**与 **AI 原生接入能力**。

---

<a id="highlights"></a>

## ✨ 核心特性

- **🔐 Redis 不透明会话与浏览器安全认证**
  采用带用途前缀的 256-bit 随机不透明双凭据（Opaque Access / Refresh Token），Redis 仅存储 SHA-256 摘要，通过 Lua 脚本单次往返完成原子鉴权、一次性轮换续签、多设备会话管理与即时封禁（支持平滑兼容旧版 JWT 过渡）。管理端独立提供 `/api/v0/admin/auth/browser/*` 端点，使用 `HttpOnly` Cookie（跨站 HTTPS 自动启用 `Secure` + `SameSite=None` + `Partitioned`）配合 `ADMIN_ORIGINS` 与 `X-Requested-With` 双重校验抵御 XSS 窃取与 CSRF。
- **🎯 六级 RBAC + 功能开关白名单**
  内置 `guest` 至 `admin` 六级角色模型与细粒度权限标签快照缓存，叠加 `features` 表驱动的内测功能开关（支持按单用户白名单或按角色批量放行），启动期自动校验代码内引用的功能门控键。
- **⚡ 多级读缓存与异步批量写削峰**
  结合 Redis 分布式缓存（权限快照、题库版本号 + Lua 单次往返读取 + `singleflight` 防击穿）与进程内泛型只读快照 `readSnapshot`（热门资料、热搜词、首页通知、词典索引等并发回源合并），辅以基于 Redis 队列的异步 Worker 分批聚合落库刷题计数，显著降低两核环境的数据库连接开销。
- **🛡️ 分布式幂等性与全链路追踪**
  基于 Redis 分布式锁的幂等性中间件，支持严格（必传 `Idempotency-Key`）与宽松双模式及响应重放；全链路注入 `X-Request-ID`，结构化 Zap 日志可选同步上报腾讯云 CLS。
- **🤖 原生 MCP 协议与 AI 学习对话**
  原生实现 Model Context Protocol（Streamable HTTP），支持通过 `MCP_HOST` 独立域名隔离暴露 `/api/mcp`，内置永久 MCP Token 签发、脱敏列表与事务化轮转；同时集成 CloudWeGo Eino 驱动流式校园学习对话。
- **📡 零隐私匿名遥测（Zero-PII Telemetry）**
  端到端无身份关联设计：遥测接入层强制剥离 `client_ip`、`user_agent`、`user_id` 与动态路由参数，采用按日加盐短效哈希流控与严格枚举白名单校验，原子聚合至 `telemetry_daily_metrics` 日统计表，不落盘任何个人身份或用户输入原文。

---

<a id="architecture"></a>

## 🏗️ 系统架构

```mermaid
flowchart TB
    subgraph Clients["接入终端"]
        WeApp["微信小程序 · jxust-yqlx-weapp"]
        AdminWeb["管理后台 · jxust-yqlx-admin"]
        MCPClient["AI 客户端 · Claude / Cursor / IDE"]
    end

    subgraph Gateway["接入与中间件层 (Gin)"]
        HostGuard["RequestID · CORS / AdminOrigin · MCPHostGuard"]
        AuthMW["Redis Opaque Session · HttpOnly Cookie · MCP Token"]
        GuardMW["RBAC 权限快照 · Feature 白名单 · Redis 幂等锁"]
    end

    subgraph Core["业务与加速层"]
        HomeAgg["首页按需聚合 (/api/v0/home/overview)"]
        DomainSvc["校园领域服务 (课表 / 题库 / 资料 / 就餐 / 评价 / 积分)"]
        MCPAndAI["MCP Server 工具集 & CloudWeGo Eino 流式对话"]
        TelemetrySvc["零隐私遥测清洗与日聚合 · MCP 工具耗时观测"]
        ReadSnap["进程内只读快照 (readSnapshot + singleflight)"]
        AsyncWorker["异步批处理 Worker (刷题学习与练习计数聚合)"]
    end

    subgraph Infra["存储与基础设施"]
        MySQL[("MySQL 8.0+")]
        Redis[("Redis · 会话 / 缓存 / 队列 / 在线集")]
        Storage[("MinIO 对象存储 & 本地 _ims 签名图片")]
        CLS[("Zap 结构化日志 / 腾讯云 CLS")]
    end

    WeApp --> HostGuard
    AdminWeb --> HostGuard
    MCPClient --> HostGuard
    HostGuard --> AuthMW --> GuardMW
    GuardMW --> HomeAgg & DomainSvc & MCPAndAI & TelemetrySvc
    HomeAgg --> DomainSvc
    DomainSvc --> ReadSnap & AsyncWorker
    DomainSvc --> MySQL & Redis & Storage
    MCPAndAI --> DomainSvc
    TelemetrySvc --> MySQL & Redis & CLS
    AsyncWorker --> Redis & MySQL
```

---

<a id="features"></a>

## 🧩 功能全景

### 校园核心业务

| 业务域 | 核心能力说明 |
| :--- | :--- |
| **🏠 首页聚合** | `GET /api/v0/home/overview` 按 `sections` 按需聚合通知、学习清单、倒数日与当前餐次，单次共享权限快照，单卡片故障独立隔离 |
| **📅 课表与索引** | 个人课表增量版本同步、单格编辑与重置、班级绑定次数限制；全校课表内存/数据库索引支持**空教室**、**寻师（老师在哪）**与**旁听（蹭课）**检索 |
| **✍️ 期末刷题** | 题库项目与题目管理、题库版本化 Redis 缓存、背题与刷题记录通过 Redis 队列异步分批落库、项目级实时在线共学人数 |
| **📁 资料共享** | 基于 MinIO 的多级分类资料库、MD5 详情检索、评分与下载追踪、7 天 / 30 天热门榜单及热搜词进程内快照加速 |
| **🍱 今天吃什么** | 分校区菜品池、按北京时间餐次（午餐 / 晚餐 / 夜宵）防重抽签、夜宵供应池（`supper_available`）独立过滤、好差评投票与历史记录 |
| **📝 评价与挂科率** | 教师选课匿名评价、多校区标注与审核流；课程挂科率搜索（LIKE 安全转义、降序高榜 **Top 50** 窗口保护）与全表均匀随机抽样 |
| **📖 效率与学业** | 四六级词典随机抽词、番茄钟专注计时与排行榜、学习清单（待办/统计）、倒数日管理、GPA 云端备份与恢复 |
| **💎 社区与成长** | 每日活跃自动记账与近 100 天登录天数统计、积分发放/消费流水、用户投稿与审核激励、英雄榜、校园组织及动态系统配置 |
| **🖼️ 图片与存储** | 本地图片上传管理与 `_ims` HMAC 签名防盗链出图（支持 OpenResty 切流与进程内兜底），平滑兼容又拍云 `_upt` 签名与 MinIO 反向代理 |

### 平台治理、AI 与可观测性

| 模块 | 核心能力说明 |
| :--- | :--- |
| **🖥️ 后台管理 API** | 覆盖用户详情/封禁/踢下线、绑课超限重置、RBAC 角色权限动态分配、通知 Markdown 校验发布/置顶/转日程、菜品上下架与夜宵开关及全局运营统计 |
| **🤖 MCP 协议服务** | 基于 `mcp-go` 暴露校园业务与管理端工具集，支持功能白名单准入、用户自助管理永久凭证及服务端工具级权限二次校验 |
| **💬 AI 学习助手** | 基于 CloudWeGo Eino 编排 LLM 与 MCP 工具（含可选 RAGFlow 接入），支持多会话管理、历史导出与 SSE 流式响应 |
| **📊 在线与遥测分析** | Redis Sorted Set 实时统计系统在线与各题库在学人数；`GET /api/v0/admin/stats/telemetry` 输出近 1~30 天零隐私产品体验与异常指标 |
| **📄 OpenAPI 规范** | 内置 `scripts/generate_openapi` AST/路由生成器，一键产出最新 `docs/openapi/openapi.json` 接口规范 |

---

## 🛠️ 技术栈

| 类别 | 技术选型 | 说明 |
| :--- | :--- | :--- |
| **开发语言** | Go `1.27.3+` | 泛型快照缓存、标准库并发原语与 `golang.org/x/sync`（`singleflight`） |
| **Web 框架** | Gin `v1.12` | 高性能 HTTP 路由、中间件链与自定义 JSON 恢复处理 |
| **数据存储** | MySQL `8.0+` + GORM `v1.31` | 关系型持久化、`AutoMigrate` 表结构演进、确定性排序防死锁批量 Upsert |
| **缓存与状态** | Redis + `go-redis/v9` | 不透明会话状态机（Lua）、分布式幂等锁、版本化缓存、在线统计与异步任务队列 |
| **对象与文件存储** | MinIO (`minio-go/v7`) + 本地磁盘 | S3 兼容资料存储代理、本地图片持久化与 `_ims` 签名校验 |
| **AI 与协议** | CloudWeGo Eino `v0.8` + `mcp-go` `v0.52` | LLM 会话编排、OpenAI 兼容模型接入与 MCP Streamable HTTP 服务端 |
| **序列化与文本** | ByteDance Sonic + Goldmark | 高性能 JSON 编解码（支持 `-tags="sonic"`）、通知 Markdown 结构校验 |
| **日志与可观测** | Uber Zap + 腾讯云 CLS SDK | 上下文结构化日志、零隐私身份剥离过滤、云端日志投递 |

---

## 📂 目录结构

```text
goJxust/
├── cmd/apiserver/              # 应用主入口、Dockerfile 与 .env.example 模板
├── internal/
│   ├── bootstrap/              # 应用生命周期装配（DB、Redis、Worker、Scheduler、HTTP Server）
│   ├── config/                 # 配置加载（支持 yqlx-config.yaml 与环境变量，sync.OnceValue 单例）
│   ├── database/               # MySQL 连接池、AutoMigrate 迁移与内置菜品初始化（meals.csv）
│   ├── dto/                    # 请求参数校验（request）与响应视图模型（response）
│   ├── handlers/               # HTTP 控制器、浏览器会话 Cookie 处理、MCP 工具集与遥测接入
│   ├── middleware/             # RequestID、CORS/AdminBrowserAuth、认证、RBAC、幂等、脱敏日志
│   ├── models/                 # GORM 领域数据模型（含 telemetry_daily_metrics 等）
│   ├── perf/                   # 运行时性能参数调优
│   ├── pkg/                    # 内部基础设施（统一错误码 apperr、Redis 缓存封装、课表索引、MCP 上下文）
│   ├── router/                 # 路由树注册、功能开关自检与 MinIO 反向代理
│   ├── scheduler/              # Cron 定时调度任务
│   ├── services/               # 核心领域逻辑、Redis 会话脚本、只读快照 readSnapshot 与题库缓存
│   └── worker/                 # 异步队列抽象、分批拉取器与刷题计数同步处理器
├── pkg/
│   ├── constant/               # 错误码、权限点、缓存键、遥测枚举与路由模板白名单
│   ├── logger/                 # Zap 上下文日志与 CLS 异步上报封装
│   ├── minio/                  # MinIO 客户端封装
│   └── utils/                  # 随机凭据生成、分页、时区与通用工具
├── docs/                       # 架构设计文档、错误码手册、事后复盘（postmortem）与 OpenAPI 产物
├── scripts/                    # RBAC 初始化/增量 SQL、OpenAPI 生成器与 Python E2E 测试脚本
├── deployment/                 # Kubernetes 部署清单模板
├── docker-compose.yml          # 本地开发依赖编排（MySQL + Redis）
└── Makefile                    # 构建、OpenAPI 生成与测试指令集
```

---

<a id="quickstart"></a>

## 🚀 快速开始

### 1. 环境准备

- **Go** `1.27.3` 或更高版本
- **MySQL** `8.0+`
- **Redis** `6.2+`（会话认证、幂等锁、缓存与异步队列必需，需支持 Lua 脚本）
- **MinIO**（可选，用于资料文件对象存储）

### 2. 启动基础依赖

仓库内置了开发用 `docker-compose.yml`，可一键拉起本地 MySQL 与 Redis：

```bash
git clone https://github.com/TogetherForStudy/jxust-yqlx-server.git
cd jxust-yqlx-server

docker compose up -d
```

### 3. 配置环境变量

```bash
cp cmd/apiserver/.env.example .env
```

按本地环境编辑 `.env`（服务亦支持在工作目录放置 `yqlx-config.yaml`，存在时优先于环境变量解析）。

### 4. 数据库与权限初始化

- 服务启动时会自动执行 GORM `AutoMigrate` 建表，并在 `meals` 表为空时自动导入内置菜品池。
- **全新环境首次启动**：可临时设置 `INIT_RBAC=true` 自动写入默认六级角色与权限绑定，或手动执行 `scripts/init_rbac.sql`；初始化完成后请将 `INIT_RBAC` 改回 `false`。
- **存量环境升级**：保持 `INIT_RBAC=false`，按需执行 `scripts/add_*.sql` 增量权限脚本，避免覆盖既有角色授权。

### 5. 启动服务

```bash
go mod tidy
go run ./cmd/apiserver
```

看到监听日志后，访问健康检查端点确认状态：

```bash
curl http://localhost:8080/health
# {"message":"GoJxust API is running","status":"ok"}
```

---

<a id="configuration"></a>

## ⚙️ 配置参考

以下为核心环境变量说明（完整列表见 [`cmd/apiserver/.env.example`](./cmd/apiserver/.env.example)）：

| 变量名 | 默认值 / 示例 | 说明 |
| :--- | :--- | :--- |
| `GIN_MODE` | `debug` | 运行模式（`debug` / `test` / `release`，`release` 下禁用 mock 登录并强制校验图片签名密钥） |
| `SERVER_PORT` | `8085`（模板 `8080`） | HTTP 服务监听端口 |
| `TRUSTED_PROXIES` | 空 | 默认使用直连 IP。代理 IP 或 CIDR 用逗号分隔，自动去除两端空格并忽略空项。任一非空地址格式错误时整组回退为直连模式 |
| `DB_HOST` / `DB_PORT` / `DB_NAME` | `localhost` / `3306` / `gojxust` | MySQL 连接地址、端口与数据库名（配合 `DB_USERNAME`、`DB_PASSWORD`） |
| `DB_MAX_OPEN_CONNS` | `0`（不限） | 数据库连接池最大打开连接数，低配实例建议按需收紧 |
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
| `SYNC_WORKER_BATCH_SIZE` | `100` | 异步同步 Worker 单轮批处理大小；显式设为 `0` 时每轮连续消费至队列排空 |
| `INIT_RBAC` | `false` | 启动时是否执行默认 RBAC 种子初始化（正式环境务必保持 `false`） |
| `CLS_ENABLE` / `CLS_*` | `false` | 腾讯云 CLS 日志投递开关与密钥、Topic 配置 |
| `LLM_*` / `RAGFLOW_*` | — | AI 学习对话模型接口（`LLM_MODEL`、`LLM_API_KEY`、`LLM_BASE_URL`）与 RAGFlow MCP 地址 |

使用反向代理时，按 API 实际看到的代理地址设置 `TRUSTED_PROXIES`。例如同机 Nginx 通过回环地址转发时可填 `127.0.0.1,::1`，外层代理应按真实来源重写客户端 IP 转发头。否则同一代理后的用户可能共用遥测限额。Redis 限流不可用时，遥测接口返回成功并跳过该批写入。

使用 `yqlx-config.yaml` 时，在文件顶层以字符串列表配置 `trusted_proxies` 和 `admin_origins`。

---

<a id="deployment"></a>

## 🚢 部署指南

### Docker 容器构建

```bash
make docker-build
docker run --rm -d \
  --name gojxust-apiserver \
  --env-file .env \
  -p 8080:8080 \
  -v /opt/gojxust/images:/opt/gojxust/images \
  gojxust-app:nightly
```

### Linux 二进制交叉编译

构建默认启用 `-tags="sonic"` 与符号裁剪参数：

```bash
make build-apiserver
# 产物路径：./bin/apiserver
```

### Kubernetes

[`deployment/apiserver_test.yaml`](./deployment/apiserver_test.yaml) 提供了 K8s Deployment 与配置模板，上线前请按实际集群替换镜像标签、Secret 凭据及持久化卷配置。

---

<a id="development"></a>

## 🧪 开发与测试

### 常用 Makefile 指令

| 指令 | 说明 |
| :--- | :--- |
| `make build-apiserver` | 构建 `linux/amd64` 静态二进制至 `./bin/apiserver` |
| `make openapi` | 扫描路由与 DTO，更新 `docs/openapi/openapi.json` |
| `make test` | 运行全量单元测试（自动排除 `integration`） |
| `make test-coverage` | 开启 `-race` 竞态检测并生成 `coverage.out` 覆盖率报告 |
| `make docker-build` | 构建 `gojxust-app:nightly` 容器镜像 |
| `make clean` | 清理 `bin/`、`out/` 与测试覆盖率产物 |

### 端到端测试（E2E）

启动本地服务（需保持 `GIN_MODE` 非 `release` 以启用测试辅助登录）并初始化 RBAC 后，可运行 Python 端到端回归套件：

```bash
pip install httpx
python scripts/e2e_test.py
```

### 新增业务接口规范

1. **定义契约**：在 `internal/dto/request` 与 `internal/dto/response` 中声明结构体与 `binding` 校验标签。
2. **领域建模**：如需持久化表变更，在 `internal/models` 新增模型并注册至 `internal/database` 迁移列表。
3. **服务实现**：在 `internal/services` 编写业务逻辑（高频只读列表优先评估 `readSnapshot` 或版本化缓存）。
4. **控制器与路由**：在 `internal/handlers` 实现 Handler，并在 `internal/router/router.go` 挂载中间件（`RequirePermission`、`IdempotencyRecommended` 等）。
5. **权限与文档**：在 `pkg/constant` 与 `scripts/` 补充增量权限 SQL，如涉及客户端匿名遥测路由则同步登记 `pkg/constant/telemetry_routes.go`，最后执行 `make openapi` 与 `make test`。

> **代码规范**：全仓库通过 `.gitattributes` 强制统一使用 **LF** 换行符。

---

## 🤝 参与贡献

欢迎提交 Issue 与 Pull Request 共建江理校园开源生态：

1. Fork 本仓库并从 `main` 创建特性分支（如 `feat/your-feature` 或 `fix/issue-name`）。
2. 提交信息请遵循 [Conventional Commits](https://www.conventionalcommits.org/) 规范（如 `feat:`、`fix:`、`perf:`、`docs:`）。
3. 确保本地 `make test` 全部通过，且生成的 OpenAPI 文档（如有接口变更）已同步更新。
4. 创建 Pull Request（未就绪的改动请标记为 `Draft` 或在标题添加 `WIP` / 🚧）。

---

## 📄 开源许可

本项目基于 [MIT License](./LICENSE) 开源发布。
