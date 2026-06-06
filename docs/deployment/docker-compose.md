# Docker Compose 部署

1. 复制 `.env.example` 并调整密码、数据库 DSN、JWT secret、执行器 token。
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

当前部署文件已包含 MySQL、Admin、Frontend、Executor sample。生产部署前需要更换默认密钥和密码。
