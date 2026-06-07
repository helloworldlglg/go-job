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
- `GO_JOB_ADMIN_URL`

完整配置说明见 README 和 `backend/internal/config/config.go`。
