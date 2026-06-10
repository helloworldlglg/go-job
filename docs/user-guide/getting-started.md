# 快速开始

## 环境要求

- Go 1.22+
- Node.js 20+
- npm 10+

## 一键启动

```bash
make dev
```

默认启动后可访问：

- Frontend：`http://127.0.0.1:5173`
- Admin API：`http://127.0.0.1:8080`
- Executor sample：`http://127.0.0.1:9999`

默认管理员：

- 用户名：`admin`
- 密码：`admin123`

该账号仅用于本地开发。生产环境必须覆盖环境变量并替换默认口令。

## 手动启动

```bash
# backend/admin
cd backend
GO_JOB_HTTP_ADDR=":8080" go run ./cmd/admin

如需启用周期调度，再显式追加：

```bash
GO_JOB_SCHEDULER_ENABLED="true" GO_JOB_HTTP_ADDR=":8080" go run ./cmd/admin
```
```

```bash
# executor sample
cd backend
GO_JOB_EXECUTOR_ADDR=":9999" \
GO_JOB_ADMIN_URL="http://127.0.0.1:8080" \
go run ./cmd/executor-sample
```

`GO_JOB_EXECUTOR_ADDR` 是执行器本地监听地址；`GO_JOB_EXECUTOR_REGISTRY_ADDRESS` 是注册给 Admin 后用于 `/run`、`/log`、`/kill` 的可访问地址。留空时 sample executor 会在监听成功后用本机非 loopback IP 和实际端口推导；容器或跨机器部署时应显式设置为 Admin 能访问到的地址，例如 `http://executor-sample:9999/`。

```bash
# frontend
cd frontend
npm install
npm run dev
```

## 关键环境变量

- `GO_JOB_DATABASE_DRIVER`
- `GO_JOB_DATABASE_DSN`
- `GO_JOB_JWT_SECRET`
- `GO_JOB_ADMIN_USER`
- `GO_JOB_ADMIN_PASSWORD`
- `GO_JOB_EXECUTOR_TOKEN`
- `GO_JOB_EXECUTOR_RUN_REQUEST_TIMEOUT_SECONDS`
- `GO_JOB_EXECUTOR_CONTROL_REQUEST_TIMEOUT_SECONDS`
- `GO_JOB_ADMIN_URL`

完整配置说明见 README 和 `backend/internal/config/config.go`。

## 启动后的最小管理验证

拿到登录返回的 `data.token` 与 `data.csrfToken` 后，当前建议至少手工确认这几条主链：

- `GET /api/jobs/{id}/glue`、`POST /api/jobs/{id}/glue`、`GET /api/jobs/{id}/glue/history`：确认在线脚本读取、保存和历史版本链可用
- `GET /api/logs/{id}/rolling`、`GET /api/logs/{id}/stream`、`POST /api/logs/{id}/kill`：确认滚动日志、SSE 日志流和远程终止链可用
- `GET /api/reports`：确认报表读取链和 `meta.summary/range/latest` 聚合可用
- `GET /api/system-config`：确认 runtime 配置已可读
- `POST /api/system-config`：确认 `executor.token`、`executor.controlRequestTimeoutSeconds`、`scheduler.enabled`、`alert.retryCount` 等配置可保存
- `GET /api/alerts`：确认告警历史读取链可用
- `POST /api/alerts/mock`：确认 mock 告警可写入 `alert_history`
- `POST /api/alerts/test`：确认 webhook / dingtalk / wecom 测试发送链可用

对应 `curl` 示例见 `docs/api/curl-examples.md`。
