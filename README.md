# go-job

Go 版 XXL-JOB 兼容重写项目。当前实现以 Go + Fiber + sqlx 后端和 React + TypeScript + Ant Design 前端为主，目标是完整复制 XXL-JOB Admin、执行器协议和核心调度链路，并在保持兼容的前提下重建现代化实现。

## 兼容基线

- 上游仓库：<https://github.com/xuxueli/xxl-job>
- 本地参考目录：`/Users/qingfang/Workspace/coding/github/xxl-job`
- 基线 Tag：`v3.4.0`
- 基线 Commit：`555b48f2edf0e51cd77971565342d80c15c9f18d`

当前仓库已经打通管理端、执行器示例、任务调度、滚动日志、报表、GLUE、权限、OpenAPI、curl 示例和 Postman 集合等主干能力，但仍处于持续补齐兼容细节的阶段，不能直接宣称 100% 行为等价。

## 当前能力范围

- Admin 后端：认证、用户、执行器、任务、日志、报表、系统配置、OpenAPI、executor registry/registryRemove/callback/beat
- Scheduler：Quartz 风格 6/7 字段 CRON（含溢出范围）、`FIX_RATE`、`FIX_DELAY`、失败重试、子任务、单节点与广播路由
- Executor sample：`beat`、`idleBeat`、`run`、`kill`、`log`、自动注册/主动反注册、GLUE、日志落盘/保留清理、优雅停机
- Frontend：运行概览、执行器管理、任务管理、调度日志、运行报表、用户权限、个人信息、403/404
- 文档：OpenAPI、curl 示例、Postman 集合、Go SDK、兼容矩阵、迁移和部署文档

## 目录

- `backend/`：Admin、执行器 sample、协议、SDK、migration
- `frontend/`：React + Ant Design 管理端
- `docs/api/`：OpenAPI、curl 示例、Postman 集合
- `docs/sdk/`：Go SDK 与多语言执行器接入说明
- `docs/user-guide/`：快速开始与本地开发
- `docs/compatibility/`：上游基线、API/DB/功能矩阵
- `docs/deployment/`：部署相关文档

## 快速开始

1. 准备环境

- Go 1.22+
- Node.js 20+
- npm 10+

2. 启动本地开发

```bash
make dev
```

默认会启动：

- Admin API：`http://127.0.0.1:8080`
- Frontend：`http://127.0.0.1:5173`
- Executor sample：`http://127.0.0.1:9999`

默认管理员账号：

- 用户名：`admin`
- 密码：`admin123`

仅用于本地开发验证。生产环境必须覆盖：

- `GO_JOB_ADMIN_USER`
- `GO_JOB_ADMIN_PASSWORD`
- `GO_JOB_JWT_SECRET`
- `GO_JOB_EXECUTOR_TOKEN`

## 本地开发

后端默认使用 SQLite 内存 DSN：

```bash
GO_JOB_DATABASE_DSN="file:go-job?mode=memory&cache=shared"
```

如需手动分别启动：

```bash
# backend
cd backend
GO_JOB_HTTP_ADDR=":8080" go run ./cmd/admin

# executor sample
cd backend
GO_JOB_EXECUTOR_ADDR=":9999" \
GO_JOB_ADMIN_URL="http://127.0.0.1:8080" \
go run ./cmd/executor-sample

# frontend
cd frontend
npm install
npm run dev
```

数据库初始化 SQL 位于：

- `backend/migrations/001_init.up.sql`

迁移 runner 也可直接使用：

```bash
make migrate
make migrate-down
```

等价命令：

```bash
cd backend && go run ./cmd/migrate up
cd backend && go run ./cmd/migrate down
```

## 配置说明

当前主配置路径为环境变量，核心项包括：

- `GO_JOB_HTTP_ADDR`：Admin 监听地址
- `GO_JOB_DATABASE_DRIVER` / `GO_JOB_DATABASE_DSN`：数据库驱动与连接串
- `GO_JOB_JWT_SECRET`：JWT 签名密钥
- `GO_JOB_ADMIN_USER` / `GO_JOB_ADMIN_PASSWORD`：默认管理员
- `GO_JOB_EXECUTOR_TOKEN`：Admin 与执行器共享 token
- `GO_JOB_EXECUTOR_REGISTRY_TTL_SECONDS`：在线注册 TTL
- `GO_JOB_EXECUTOR_RUN_REQUEST_TIMEOUT_SECONDS`：Admin 调用执行器 `/run` 以及 FAILOVER/BUSYOVER 路由探测的请求超时上限，默认 30 秒
- `GO_JOB_EXECUTOR_CONTROL_REQUEST_TIMEOUT_SECONDS`：Admin 调用执行器控制面 `/kill`、`/log` 的请求超时上限，默认 3 秒，对齐上游 `xxl.job.timeout=3`
- `GO_JOB_SCHEDULER_ENABLED`：是否启用后台调度，默认启用以贴近上游 Admin 启动行为；需要本地排障或禁用周期扫描时显式设为 `false`
- `GO_JOB_SCHEDULER_MAX_CONCURRENT_TRIGGERS`：旧兼容项，未单独设置 fast/slow pool 时作为共享触发 dispatcher 的 fast lane 并发基准；运行时按上游下限夹到 200
- `GO_JOB_SCHEDULER_TRIGGER_POOL_FAST_MAX` / `GO_JOB_SCHEDULER_TRIGGER_POOL_SLOW_MAX`：共享触发 dispatcher 的 fast/slow lane 并发，默认/下限分别为 200 和 100；fast 队列容量 2000，slow 队列容量 5000，队列满时按上游拒绝策略记录错误并不再继续堆积触发；手动、Cron、失败重试和父子任务触发共用，同一任务 1 分钟内触发耗时超过 500ms 超过 10 次后会进入 slow lane
- `GO_JOB_LOG_RETENTION_DAYS`：Admin 后台维护循环每天清理早于保留天数的日志；小于 3 时关闭自动清理，默认 30
- `GO_JOB_ALERT_WEBHOOK_URL`：失败 webhook 告警
- `GO_JOB_ALERT_SMTP_HOST` / `GO_JOB_ALERT_SMTP_PORT` / `GO_JOB_ALERT_SMTP_USERNAME` / `GO_JOB_ALERT_SMTP_PASSWORD` / `GO_JOB_ALERT_SMTP_FROM`：SMTP 告警
- `GO_JOB_ALERT_RETRY_COUNT`：告警失败重试次数
- `GO_JOB_ADMIN_URL`：执行器 sample 回连 Admin 的地址
- `GO_JOB_EXECUTOR_ADDR` / `GO_JOB_EXECUTOR_REGISTRY_ADDRESS` / `GO_JOB_EXECUTOR_APP_NAME` / `GO_JOB_EXECUTOR_LOG_DIR` / `GO_JOB_EXECUTOR_LOG_RETENTION_DAYS` / `GO_JOB_EXECUTOR_REGISTRY_INTERVAL` / `GO_JOB_EXECUTOR_CALLBACK_RETRY_INTERVAL` / `GO_JOB_EXECUTOR_SHUTDOWN_GRACE_PERIOD`：执行器 sample 运行参数；`GO_JOB_EXECUTOR_ADDR` 是本地监听地址，`GO_JOB_EXECUTOR_REGISTRY_ADDRESS` 是上报给 Admin 的可访问地址，留空时会在监听成功后按上游方式由本机非 loopback IP 和实际端口推导；执行器日志保留默认 30 天，小于 3 时关闭清理，callback 队列按上游 `TriggerCallbackThread` 使用无界语义，失败 callback 文件重试默认 30 秒，停机优雅等待默认 5 秒

具体加载逻辑见 `backend/internal/config/config.go`。

## 数据库初始化

首次初始化可直接执行：

```bash
sqlite3 go-job.db < backend/migrations/001_init.up.sql
```

当前初始化脚本已经包含：

- `xxl_job_group`
- `xxl_job_info`
- `xxl_job_log`
- `xxl_job_log_glue`
- `xxl_job_logglue`（上游表名兼容 view）
- `xxl_job_log_report`
- `xxl_job_registry`
- `xxl_job_user`
- `xxl_job_lock`
- `job_system_config`

Go 版默认 SQLite 迁移继续使用 `backend/migrations` 根目录；MySQL 驱动会优先使用 `backend/migrations/mysql` 下的专用初始化 DDL，保留上游主要字段、索引和 `xxl_job_logglue` 表名兼容 view。

## 执行器接入

接入入口：

- Go SDK：`docs/sdk/go-executor-sdk.md`
- Java / 其他语言兼容说明：`docs/sdk/executor-compatibility.md`
- 手工联调示例：`docs/api/curl-examples.md`
- OpenAPI：`docs/api/openapi.yaml`

当前管理端提供：

- `/api/registry`（上游兼容入口）
- `/api/registryRemove`（上游兼容入口）
- `/api/callback`（上游兼容入口）
- `/api/executor/registry`
- `/api/executor/registryRemove`
- `/api/executor/callback`
- `/api/executor/beat`

当前执行器需要提供：

- `/run`
- `/kill`
- `/log`
- `/idleBeat`
- `/beat`

当前 Go SDK 除了基础协议调用外，还已经提供注册 / 续约 / 反注册接入面：

- `Register`：按 SDK 的地址归一化规则执行一次标准注册
- `StartRegistryLoop`：按固定周期自动注册 / 续约地址，并在循环上下文取消后按上游 `ExecutorRegistryThread` 语义执行一次 `registryRemove`；公共 `Server` 会区分本地 bind 地址和上报给 Admin 的 registry address，显式 `RegistryAddress` / `GO_JOB_EXECUTOR_REGISTRY_ADDRESS` 优先，未配置时从成功监听的端口和本机可达 IP 推导
- `Unregister`：按同一地址归一化规则主动调用管理端反注册接口下线当前地址

SDK 配置中的 `AdminURL` 用于注册、反注册和 callback 回写，`ExecutorURL` 用于 `/run`、`/beat`、`/kill`、`/log` 等执行器侧调用；只配置其中一个 URL 时会回退到旧的单地址行为。

`backend/cmd/executor-sample` 当前已经直接复用 SDK 周期续约能力，而不是维护独立的 sample 私有注册循环；停机时会取消续约循环并主动调用 SDK 反注册入口，`registryRemove` 幂等处理重复下线请求，TTL 清理仍作为兜底。示例执行器当前使用的参数读取、GLUE runtime 映射、日志文件布局、rolling log 窗口计算规则和执行结果 callback，也已逐步下沉到 `backend/pkg/executor`。执行结果 callback 会先进入执行器侧无界队列，由后台 worker drain 为批量 `/api/callback` 请求；未启动 worker 时会同步 fallback，避免嵌入式调用场景丢失回调。多 Admin 回调会按上游逐个尝试并向执行日志记录每次 fail/error，首个成功时记录 finish；所有 Admin 回调失败时，执行器才会把整批 callback JSON 按 MD5 写入 `callbacklogs/xxl-job-callback-<md5>.log`，后台 worker 按 `GO_JOB_EXECUTOR_CALLBACK_RETRY_INTERVAL` 周期扫描并重试。

示例执行器 `/run` 现在更接近上游 JobThread 生命周期：请求入队后立即返回 `code=200,msg=Success`，后台执行结束后通过 `/api/callback` 回写最终 `handleCode/handleMsg`；重复 `logId` 只在仍处于触发队列时返回 `repeate trigger job, logId:<id>`，一旦前一次触发已出队开始执行，同一 `logId` 可按上游语义再次入队。执行器不会为缺失或为 0 的 `logDateTime` 填当前时间，日志文件日期目录始终按请求携带的 `logDateTime` 计算。示例执行器 `/log` 直接按上游 `readLog` 行窗口返回：保留提交的 `fromLineNum`，没读到行时 `toLineNum=0`，非空 `logContent` 每行尾随换行。

## 手工联调入口

当前仓库已经把这几条后端主链整理为可直接手工验证的入口，详情见 `docs/api/curl-examples.md`：

- 报表链：`GET /api/reports`
- 在线脚本链：`GET /api/jobs/{id}/glue`、`POST /api/jobs/{id}/glue`、`GET /api/jobs/{id}/glue/history`
- 日志链：`GET /api/logs/{id}/rolling`、`GET /api/logs/{id}/stream`、`POST /api/logs/{id}/kill`
- 系统配置链：`GET /api/system-config`、`POST /api/system-config`
- 告警链：`GET /api/alerts`、`POST /api/alerts/mock`、`POST /api/alerts/test`

如果只是本地启动后做最小验证，优先对照 `docs/user-guide/getting-started.md` 中的“启动后的最小管理验证”清单逐条确认。

## 文档索引

- README 延伸快速开始：`docs/user-guide/getting-started.md`
- Go SDK：`docs/sdk/go-executor-sdk.md`
- 多语言执行器兼容：`docs/sdk/executor-compatibility.md`
- 前端设计说明：`docs/frontend/antd-react-admin-design.md`
- 从 XXL-JOB 迁移：`docs/migration/from-xxl-job.md`
- 常见问题：`docs/faq.md`
- 故障排查：`docs/troubleshooting.md`
- 安全说明：`docs/security.md`
- 许可证说明：`docs/license.md`
- OpenAPI：`docs/api/openapi.yaml`
- curl 示例：`docs/api/curl-examples.md`
- Postman 集合：`docs/api/go-job.postman_collection.json`
- API 兼容记录：`docs/compatibility/api-compatibility.md`
- DB 兼容记录：`docs/compatibility/db-compatibility.md`
- 功能矩阵：`docs/compatibility/xxl-job-feature-matrix.md`
