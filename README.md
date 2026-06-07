# go-job

Go 版 XXL-JOB 兼容重写项目，目标是在 Go + Fiber + sqlx 后端和 React + TypeScript + Ant Design 前端上逐步实现 XXL-JOB 的管理端、执行器协议、调度、数据库、部署和测试能力。

当前兼容基线：

- 上游：<https://github.com/xuxueli/xxl-job>
- 本地只读参考目录：`/Users/qingfang/Workspace/coding/github/xxl-job`
- Tag：`v3.2.0`
- Commit：`cfcd29390179b2d6add8226a8c5b928b3167e5d8`
- 状态：第一批可运行骨架，不能声明 100% 兼容。

## 快速验证

```bash
make dev
make test
make backend-test
make frontend-test
make docker-build
```

如果本机未安装 Docker，`make docker-build` 会提示并跳过镜像构建；安装 Docker 后会构建 Admin、Frontend 和 Executor sample 镜像。

## 目录

- `backend/`：Go Admin、执行器示例、协议 SDK、migration、测试。
- `frontend/`：React + Ant Design 管理端。
- `docs/compatibility/`：上游基线、功能矩阵、API/DB/许可证兼容记录。
- `docs/api/`：OpenAPI、curl 示例、Postman 集合。
- `docs/sdk/`：对外 SDK 与集成说明。
- `docker/`：后端、前端、示例执行器 Dockerfile。

默认本地管理员账号来自 `GO_JOB_ADMIN_USER` / `GO_JOB_ADMIN_PASSWORD`，未配置时回落为 `admin` / `admin123`，仅用于开发验证。

## 后端主链路现状

- Admin 后端已覆盖认证、用户、执行器、任务、日志、报表、调度、OpenAPI 和 executor registry/callback/beat 入口。
- 示例执行器已覆盖 `beat`、`idleBeat`、`run`、`kill`、`log`、自动注册、GLUE 脚本、日志落盘和优雅停机。
- Go executor SDK 入口位于 `backend/pkg/executor`，协议结构位于 `backend/pkg/protocol`，对接说明见 `docs/sdk/go-executor-sdk.md`。
- 手工联调示例见 `docs/api/curl-examples.md`，可导入集合见 `docs/api/go-job.postman_collection.json`。
