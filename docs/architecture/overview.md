# 架构概览

Go 版 XXL-JOB 由四部分组成：

- Admin 后端：Go + Fiber + sqlx，负责认证、执行器管理、任务管理、调度、日志、报表和 OpenAPI。
- Admin 前端：React + TypeScript + Ant Design，使用现代管理后台交互重建业务页面。
- Executor 协议与调用客户端：`backend/pkg/protocol` 定义 admin/executor 之间的共享协议结构，`backend/pkg/client` 提供底层 HTTP 调用，`backend/pkg/executor` 提供更稳定的 Go executor SDK 入口。
- 示例执行器：`backend/cmd/executor-sample` 提供 beat、idleBeat、run、kill、log 接口。

数据库以 MySQL 为部署目标，SQLite 用于单元测试。所有变更通过 migration runner 进入 `backend/migrations`。
