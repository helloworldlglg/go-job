# 上游盘点

盘点原则：

- 只把当前本地只读参考目录中可直接读取和复核的上游内容作为基线证据。
- 不直接追踪 `master` 作为兼容基线。
- 当前兼容基线为本地可解析且官方远端 tag 交叉确认的 `v3.4.0`，commit `555b48f2edf0e51cd77971565342d80c15c9f18d`；盘点和兼容文档不直接追踪 `master` 或本地 dirty HEAD。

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
| 配置体系 | `xxl-job-admin` properties | `backend/internal/config`、`backend/config.example.yaml` | In Progress |
| 迁移执行器 | 上游 SQL / 启动初始化 | `backend/cmd/migrate`、`backend/internal/db` | In Progress |
| 日志体系 | slf4j/logback | `backend/cmd/admin`、`backend/cmd/migrate`、`backend/cmd/executor-sample`、`backend/internal/scheduler` | In Progress |
| 调度策略 | admin/core | `backend/internal/scheduler` 已支持 `FIX_RATE`、`FIX_DELAY` 和常见 6/7 字段 CRON 解析，后台触发已拆为 fast/slow lane，并按上游 5 秒预读窗口处理近期到期任务 | In Progress |
| 路由策略 | core route | `backend/internal/trigger` 已支持手动地址/注册地址选路、`FIRST/LAST/ROUND/RANDOM/CONSISTENT_HASH/FAILOVER/BUSYOVER/SHARDING_BROADCAST`；当前已有 `FAILOVER` 与广播分片真实运行证据，`BUSYOVER` 强证据仍待补 | In Progress |
| 阻塞策略 | core/admin | 任务触发与示例执行器已实现 `SERIAL_EXECUTION`、`DISCARD_LATER`、`COVER_EARLY` | In Progress |
| GLUE / 脚本任务 | admin/core | 后端已保存 GLUE 源码历史并触发下发最新源码；前端已提供编辑、历史回填和版本摘要；生产级沙箱与完整语言环境矩阵待补 | In Progress |
| 日志和报表 | admin | 已实现日志查询、Rolling Log、本地 fallback、终止/清理、概览最近日志和日报统计页面；后台维护会按上游近 3 天重算和日志保留清理口径运行，golden 对照待补 | In Progress |
| Rolling Log 推送 | `xxl-job-admin` log tail | `/api/logs/{id}/stream` SSE、`backend/internal/router` | In Progress |
| 告警 | admin | 已支持 webhook 与 SMTP 失败告警、HTML 邮件正文和失败重试；上游邮件 golden 对照待补 | In Progress |
| 权限 | admin | 已实现 JWT + CSRF、管理员/普通用户隔离、执行器维度 permission 过滤与任务写操作权限校验 | In Progress |
| 国际化 | resources/i18n | `frontend/src/locales` | In Progress |
| 审计日志 | 上游有限 | `audit_log` | In Progress |
| 迁移版本记录 | N/A | `migration_version` | In Progress |
| 执行器注册表 | `xxl_job_registry` | `xxl_job_registry` | In Progress |
| GLUE 历史表 | `xxl_job_logglue` | `xxl_job_log_glue` + `xxl_job_logglue` 兼容 view | In Progress |
| 调度锁表 | `xxl_job_lock` | `xxl_job_lock` | In Progress |
| 日报统计表 | `xxl_job_log_report` | `xxl_job_log_report` | In Progress |
| 用户表 | `xxl_job_user` | `xxl_job_user` | In Progress |
| Docker Compose | doc/deploy | `docker-compose.yml` | In Progress |
