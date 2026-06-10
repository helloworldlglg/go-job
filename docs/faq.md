# 常见问题

## 默认管理员账号是什么

本地开发默认账号为：

- 用户名：`admin`
- 密码：`admin123`

生产环境必须通过 `GO_JOB_ADMIN_USER` 和 `GO_JOB_ADMIN_PASSWORD` 覆盖。

## 当前支持哪些数据库

部署目标是 MySQL。SQLite 主要用于本地开发和快速验证。

详见 `docs/compatibility/db-compatibility.md`。

## 为什么前端界面和 XXL-JOB 不一样

本项目目标是对齐功能、字段、权限、协议和行为，不复制上游老旧 UI。前端采用 React + Ant Design 重新构建。

## 当前执行器必须实现哪些接口

至少需要提供：

- `/run`
- `/kill`
- `/log`
- `/idleBeat`
- `/beat`

管理端会调用：

- `/api/registry`
- `/api/registryRemove`
- `/api/callback`
- `/api/executor/registry`
- `/api/executor/callback`
- `/api/executor/beat`

详见 `docs/sdk/go-executor-sdk.md` 和 `docs/sdk/executor-compatibility.md`。

## 当前是否已经 100% 兼容 XXL-JOB

没有。当前仓库已经完成主干功能复制，但仍在持续补齐兼容细节、生产部署文档和完整验证证据。

## 为什么有些 goal 还没标记 complete

因为 goal 的完成必须以代码、文档、兼容矩阵或验证证据为依据。当前阶段明确后置了 Docker 和测试相关目标，所以这部分不会提前标记完成。
