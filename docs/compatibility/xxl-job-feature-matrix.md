# XXL-JOB 功能兼容矩阵

| 功能域 | 上游功能 | 上游位置 | Go 版实现状态 | 后端代码位置 | 前端页面位置 | 测试文件 | 验证命令 | 差异说明 | 风险等级 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 基础设施 | 健康检查 | `xxl-job-admin` | Tested | `backend/internal/router` | N/A | `backend/test/integration/admin_test.go` | `make backend-test` | Go 版新增 `/healthz`、`/readyz` | 低 |
| 认证 | 登录 | admin controller | Tested | `backend/internal/router`、`backend/internal/auth` | `frontend/src/pages/LoginPage.tsx` | `backend/test/integration/admin_test.go`、`frontend/tests/LoginPage.test.tsx` | `make test` | JWT + HttpOnly Cookie，已为认证写请求增加 `X-CSRF-Token` 等效写保护 | 中 |
| 用户权限 | 管理员 / 普通用户 | admin | In Progress | `backend/internal/model`、`backend/internal/router` | `frontend/src/pages/UsersPage.tsx`、`frontend/src/pages/ProfilePage.tsx`、`frontend/src/components/RequireAuth.tsx` | `backend/test/integration/admin_test.go`、`backend/internal/service/repository_test.go`、`frontend/tests/LoginPage.test.tsx`、`frontend/tests/e2e/admin.spec.ts` | `make test` | 用户列表、新增、改密、登录态校验、管理员菜单隔离、用户管理 403、执行器/任务列表按 permission 过滤、任务写操作按执行器权限校验和 CSRF 已有骨架，E2E 已覆盖管理员登录和核心写请求冒烟 | 中 |
| 执行器管理 | AppName、地址、注册 | admin/core | In Progress | `backend/internal/service`、`backend/internal/router` | `frontend/src/pages/JobGroupsPage.tsx` | `backend/internal/service/repository_test.go` | `make backend-test` | 新增、编辑、删除和自动注册接口已有骨架，过期清理待补 | 高 |
| 任务管理 | CRUD、启停、触发 | admin | In Progress | `backend/internal/router`、`backend/internal/service`、`backend/pkg/client` | `frontend/src/pages/JobsPage.tsx` | `backend/test/integration/admin_test.go`、`frontend/tests/e2e/admin.spec.ts` | `make test` | 新增、编辑、删除、启停、手动触发已有 API 和页面操作；手动触发会调用执行器 `/run` 并写回日志，周期 scheduler 仍待补 | 高 |
| 执行器协议 | beat、run、kill、log | core | In Progress | `backend/internal/executor`、`backend/pkg/protocol` | N/A | 待补充 | `make backend-test` | 示例执行器返回兼容结构，细节需 golden 测试 | 高 |
| 数据库 | 核心表 | `doc/db/tables_xxl_job.sql` | In Progress | `backend/migrations` | N/A | `backend/internal/service/repository_test.go` | `make backend-test` | 字段尽量兼容，MySQL/SQLite 方言需继续校验 | 高 |
| 前端 | 现代 Admin | templates/static | In Progress | N/A | `frontend/src/pages` | `frontend/tests/LoginPage.test.tsx`、`frontend/tests/e2e/admin.spec.ts` | `make test` | 不复制旧 UI，按 Ant Design 重建；Playwright 覆盖登录、执行器新增、任务新增和 CSRF header 冒烟 | 中 |
| 日志和报表 | 日志查询、Rolling Log、报表统计 | admin | In Progress | `backend/internal/router`、`backend/internal/service`、`backend/pkg/client` | `frontend/src/pages/LogsPage.tsx`、`frontend/src/pages/ReportsPage.tsx` | `backend/test/integration/admin_test.go`、`frontend/tests/LoginPage.test.tsx` | `make test` | 日志查询、Rolling Log 抽屉、执行器远程 `/log` 拉取、报表查询和趋势图已有骨架，统计口径和完整 E2E 仍待补 | 中 |
| 部署 | Docker Compose | doc/docker | In Progress | `docker/` | N/A | Docker build | `make docker-build` | 运行联调待补 | 中 |
