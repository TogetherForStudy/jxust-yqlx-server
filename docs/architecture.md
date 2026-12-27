# 服务运行架构

[启动入口](../internal/bootstrap/app.go)依次初始化数据库、结构化日志、表结构、Redis、定时任务和 Worker，再通过 [Gin 路由](../internal/router/router.go)提供 HTTP 服务。业务请求经中间件进入 handler，由 service 组合 GORM、Redis 和外部服务。

## 请求与缓存

- **首页**　`GET /api/v0/home/overview` 接受 `sections=notifications,tasks,countdowns,meal` 的子集。同一请求只取所选卡片。调用方可通过 `Result.errors` 识别单项失败。响应包含个人数据，使用 `private, no-store`。
- **题库**　列表、详情和题目所属项目使用 Redis 版本化缓存。并发回源通过 `singleflight` 合并，学习次数按用户从数据库读取。
- **资料**　[资料服务](../internal/services/material_service.go)与定时任务共享只读快照。热词、总榜、周榜的有效期分别为 10、5、3 分钟。过期后一分钟内的访问可直接读取旧结果，同时触发一次后台刷新。超过宽限期的请求等待加载。主动清理会丢弃进行中的刷新结果。
- **搜索**　资料搜索缓存最多 64 个关键词，每个保留首页前 50 条，有效期一分钟。超出缓存范围的分页请求直接查询。公共缓存之外单独记录个人行为。

## 刷题写入与恢复

1. 服务端校验题目归属。Lua 脚本把学习、练习或题库使用事件写入 `sync:question:usage`，随后更新展示计数和在线状态。主队列达到 100,000 条时拒绝新任务。提交成功表示已入队。
2. [Worker](../internal/worker/worker.go)活跃时每 25 ms 轮询，空闲时逐步延长到 250 ms。本机入队可提前唤醒，其他实例入队由 Redis 轮询发现。`SYNC_WORKER_BATCH_SIZE` 默认 256，设为 0 时每轮连续分批消费。每个独立批次上限仍为 256。
3. [领取脚本](../internal/worker/queue_redis.go)优先恢复 `:pending`。新批次先将 ID 和任务写入待确认列表，再裁剪主队列。待确认列表首项是批次 ID。
4. [处理器](../internal/worker/processors/question_processor.go)在一个事务内锁定检查点，确认批次仍有效，按用户与题目、用户与题库的唯一索引累加计数，并记录批次 ID。提交后才确认 Redis 批次。确认中断时，最近已提交的批次可直接重放确认。
5. 事务超时为 10 秒。失败后保留原批次，按 1、2、4、8 秒退避，之后每 8 秒继续重试。检查点仅记录最近一批。恢复 Redis 历史快照时需结合数据库核对批次位置。

## 运维观测

应用通过 Zap 输出结构化日志，可选投递腾讯云 CLS。每分钟的 [runtime_stats](../internal/bootstrap/runtime_stats.go) 包含以下字段。

| 观察点 | 字段及解读 |
| --- | --- |
| 数据库连接池 | `db_max_open`、`db_open`、`db_in_use`、`db_idle` 为采样时的连接数。`db_wait_count` 和 `db_wait_us` 为周期内新增等待次数和总微秒数 |
| Worker | `tasks / batches` 为每个确认批次的平均任务数。`batch_total_us` 包含领取、处理与确认耗时，`batch_max_us` 为最慢批次 |
| 队列 | `empty_polls`、`batch_failures` 为周期计数。`queue_depth` 只统计主队列，排查卡住的批次还需检查 `:pending` 和 `batch_retry_waiting` |

MySQL 连接池默认最多 24 条连接，最多保留 10 条空闲连接，连接寿命一小时。多实例部署时按所有实例的连接上限合计预留数据库容量。Redis 承载会话和未提交任务，部署时为数据目录提供持久卷，按恢复目标配置 AOF 和备份。

## 文件与遥测

本地图片写入 `IMAGE_DIR`。客户端通过 `POST /api/v0/images/sign` 获取带 `_ims` 的地址，OpenResty 或应用的 `GET /images/*filepath` 负责校验与返回文件。MinIO 桶代理和历史 CDN 签名走各自的存储配置。

`POST /api/v0/telemetry/events` 接收匿名事件，每批 1 至 25 条、请求体最多 16 KiB。服务按事件白名单验证，按日聚合。代理地址配置影响限流，详见[配置参考](../README.md#configuration)。
