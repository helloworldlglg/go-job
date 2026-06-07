# go-job

Go 版 XXL-JOB 兼容重写项目。当前实现以 Go + Fiber + sqlx 后端和 React + TypeScript + Ant Design 前端为主，目标是完整复制 XXL-JOB Admin、执行器协议和核心调度链路，并在保持兼容的前提下重建现代化实现。

## 兼容基线

- 上游仓库：<https://github.com/xuxueli/xxl-job>
- 本地参考目录：`/Users/qingfang/Workspace/coding/github/xxl-job`
- 基线 Tag：`v3.2.0`
- 基线 Commit：`cfcd29390179b2d6add8226a8c5b928b3167e5d8`

当前仓库已经打通管理端、执行器示例、任务调度、滚动日志、报表、GLUE、权限、OpenAPI、curl 示例和 Postman 集合等主干能力，但仍处于持续补齐兼容细节的阶段，不能直接宣称 100% 行为等价。

## 当前能力范围

- Admin 后端：认证、用户、执行器、任务、日志、报表、系统配置、OpenAPI、executor registry/callback/beat
- Scheduler：常见 CRON、`FIX_RATE`、`FIX_DELAY`、失败重试、子任务、单节点与广播路由
- Executor sample：`beat`、`idleBeat`、`run`、`kill`、`log`、自动注册、GLUE、日志落盘、优雅停机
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

## 配置说明

当前主配置路径为环境变量，核心项包括：

- `GO_JOB_HTTP_ADDR`：Admin 监听地址
- `GO_JOB_DATABASE_DRIVER` / `GO_JOB_DATABASE_DSN`：数据库驱动与连接串
- `GO_JOB_JWT_SECRET`：JWT 签名密钥
- `GO_JOB_ADMIN_USER` / `GO_JOB_ADMIN_PASSWORD`：默认管理员
- `GO_JOB_EXECUTOR_TOKEN`：Admin 与执行器共享 token
- `GO_JOB_EXECUTOR_REGISTRY_TTL_SECONDS`：在线注册 TTL
- `GO_JOB_EXECUTOR_RUN_REQUEST_TIMEOUT_SECONDS`：Admin 调用执行器 `/run` 的请求超时上限，默认 30 秒
- `GO_JOB_SCHEDULER_ENABLED`：是否启用后台调度，默认关闭；需要周期调度时显式设为 `true`
- `GO_JOB_SCHEDULER_MAX_CONCURRENT_TRIGGERS`：后台最大并发触发数
- `GO_JOB_ALERT_WEBHOOK_URL`：失败 webhook 告警
- `GO_JOB_ALERT_SMTP_HOST` / `GO_JOB_ALERT_SMTP_PORT` / `GO_JOB_ALERT_SMTP_USERNAME` / `GO_JOB_ALERT_SMTP_PASSWORD` / `GO_JOB_ALERT_SMTP_FROM`：SMTP 告警
- `GO_JOB_ALERT_RETRY_COUNT`：告警失败重试次数
- `GO_JOB_ADMIN_URL`：执行器 sample 回连 Admin 的地址
- `GO_JOB_EXECUTOR_ADDR` / `GO_JOB_EXECUTOR_APP_NAME` / `GO_JOB_EXECUTOR_LOG_DIR` / `GO_JOB_EXECUTOR_REGISTRY_INTERVAL`：执行器 sample 运行参数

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
- `xxl_job_log_report`
- `xxl_job_registry`
- `xxl_job_user`
- `xxl_job_lock`
- `job_system_config`

## 执行器接入

接入入口：

- Go SDK：`docs/sdk/go-executor-sdk.md`
- Java / 其他语言兼容说明：`docs/sdk/executor-compatibility.md`
- 手工联调示例：`docs/api/curl-examples.md`
- OpenAPI：`docs/api/openapi.yaml`

当前管理端提供：

- `/api/executor/registry`
- `/api/executor/callback`
- `/api/executor/beat`

当前执行器需要提供：

- `/run`
- `/kill`
- `/log`
- `/idleBeat`
- `/beat`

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
