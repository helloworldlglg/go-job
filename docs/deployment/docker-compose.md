# Docker Compose 部署

1. 复制 `.env.example` 并调整数据库 DSN、JWT secret、管理员账号密码、执行器 token。
2. 构建镜像：

```bash
make docker-build
```

3. 启动：

```bash
docker compose up -d
```

4. 访问：

- 前端：http://localhost:3000
- Admin API：http://localhost:8080
- 示例执行器：http://localhost:9999

当前部署文件已包含 MySQL、Admin、Frontend、Executor sample。`admin` 启动时会用 `GO_JOB_ADMIN_USER` / `GO_JOB_ADMIN_PASSWORD` 初始化默认管理员；`executor-sample` 启动后会按 `GO_JOB_EXECUTOR_REGISTRY_INTERVAL` 定时向 `GO_JOB_ADMIN_URL/api/executor/registry` 自动注册和续约自己的地址。生产部署前必须替换默认管理员、JWT secret 与执行器 token。
