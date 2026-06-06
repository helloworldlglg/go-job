# 上游盘点

| 范围 | 上游位置 | Go 版落点 | 当前状态 |
| --- | --- | --- | --- |
| `xxl-job-admin` | `xxl-job-admin` | `backend/cmd/admin`、`backend/internal/admin` | In Progress |
| `xxl-job-core` | `xxl-job-core` | `backend/pkg/protocol`、`backend/pkg/client`、`backend/internal/executor` | In Progress |
| executor samples | `xxl-job-executor-samples` | `backend/cmd/executor-sample` | In Progress |
| doc | `doc` | `docs` | In Progress |
| docker | `xxl-job-admin/Dockerfile` | `docker/`、`docker-compose.yml` | In Progress |
| 数据库 SQL | `doc/db/tables_xxl_job.sql` | `backend/migrations` | In Progress |
| Admin 页面 | `xxl-job-admin/src/main/resources/templates` | `frontend/src/pages` | In Progress |
| Admin 接口 | `xxl-job-admin` Controller | `backend/internal/router` | In Progress |
| Executor 协议 | `xxl-job-core` | `backend/pkg/protocol` | In Progress |
| OpenAPI | 上游无完整现代 OpenAPI | `docs/api/openapi.yaml` | In Progress |
| 调度策略 | admin/core | `backend/internal/scheduler` 初版间隔触发 | In Progress |
| 路由策略 | core route | `backend/internal/trigger` 初版地址选择和分片广播 | In Progress |
| 阻塞策略 | core/admin | API 字段已预留 | In Progress |
| GLUE / 脚本任务 | admin/core | 后端已保存 GLUE 源码历史并触发下发最新源码；IDE、版本回溯和脚本执行待补 | In Progress |
| 日志和报表 | admin | 表结构和页面占位 | In Progress |
| 告警 | admin | 字段已预留 | In Progress |
| 权限 | admin | JWT + 权限字段雏形 | In Progress |
| 国际化 | resources/i18n | `frontend/src/locales` | In Progress |
| 审计日志 | 上游有限 | `audit_log` | In Progress |
| Docker Compose | doc/deploy | `docker-compose.yml` | In Progress |
