# 数据库兼容性

## 表结构范围

| 上游表 | Go 版表 | 字段映射 | 索引 | Migration | 状态 |
| --- | --- | --- | --- | --- | --- |
| `xxl_job_info` | `xxl_job_info` | 保留任务、调度、执行、Glue 当前源码/备注/更新时间、触发时间核心字段 | `idx_xxl_job_info_group` | `001_init` + `002_glue_current` | In Progress |
| `xxl_job_group` | `xxl_job_group` | `app_name`, `title`, `address_type`, `address_list` | primary key only；`app_name` 按上游 v3.4 保持非唯一 | `001_init` | In Progress |
| `xxl_job_log` | `xxl_job_log` | 触发 / 执行结果字段，含 `executor_sharding_param`、日志级 `executor_fail_retry_count` 和 `alarm_status` | `idx_xxl_job_log_job`, `idx_xxl_job_log_alarm`, `I_trigger_time`, `I_handle_code`, `I_jobgroup`, `I_jobid` | `001_init` + `003_log_retry_alarm` + `005_mysql_schema_compat` | In Progress |
| `xxl_job_log_report` | `xxl_job_log_report` | 日维度运行 / 成功 / 失败计数，`trigger_day` 按上游唯一日报口径约束；后台维护循环每分钟按最近 3 天 `xxl_job_log` 绝对计数覆盖 upsert，不由日志写入路径增量维护 | `idx_xxl_job_log_report_day`, `idx_xxl_job_log_report_day_unique` | `001_init` + `004_log_report_unique_day` | In Progress |
| `xxl_job_registry` | `xxl_job_registry` | 注册组、key、value、更新时间 | unique + key index | `001_init` | In Progress |
| `xxl_job_user` | `xxl_job_user` | 用户、密码哈希、上游 `token` 兼容列、角色、权限；`token` 保存 legacy `xxl_job_login_token` 中 per-login signature，不通过 JSON API 暴露 | username unique | `001_init` + `005_mysql_schema_compat`；MySQL 专用 `001_init` 已内置 `token` | In Progress |
| `xxl_job_lock` | `xxl_job_lock` | DB 锁名；初始迁移 seed 上游同名 `schedule_lock` 行，scheduler 在事务内锁定该持久行 | primary key | `001_init` | In Progress |
| `xxl_job_logglue` | `xxl_job_log_glue` + `xxl_job_logglue` 兼容 view | Glue 源码、类型、备注和保存时间；按任务保留历史版本，当前源码以 `xxl_job_info` 为准，旧数据可 fallback 最新历史版本 | `idx_xxl_job_log_glue_job` | `001_init` + `005_mysql_schema_compat` | In Progress |
| N/A | `job_system_config` | 系统配置 key/value、创建/更新时间 | primary key(`config_key`) | `001_init` | In Progress |
| N/A | `alert_history` | 告警通道、目标、任务/日志上下文、投递结果和时间 | `idx_alert_history_job_time` | `001_init` | In Progress |
| N/A | `audit_log` | 操作人、动作、目标、详情 | `idx_audit_log_actor_time` | `001_init` | In Progress |
| N/A | `migration_version` | 已应用版本 | primary key | runner 自动创建 | Tested |

## 初始化数据

迁移后由 `Repository.SeedAdmin` 创建默认管理员：

- 用户名：`admin`
- 默认密码：`admin123`
- 存储方式：现代 `/api/users`、`/api/profile/password` 和默认管理员 seed 写入 bcrypt 哈希；legacy `/user/insert|add|update`、`/auth/updatePwd` 和 `/user/updatePwd` 按上游 v3.4 写入 SHA-256 hex。登录和改密旧密码校验同时接受 bcrypt 与上游 SHA-256 哈希，便于直接迁移 `xxl_job_user`。
- Legacy SSO：`/auth/doLogin` 会把上游式 `xxl_job_login_token` cookie 的 signature 写入 `xxl_job_user.token`；旧 Admin 路径按 cookie 中 userId 回查 DB 并常量时间比较 signature；`/auth/logout` 将该字段清空为 `""`。

## 升级策略

- 仓储层查询统一使用 `sqlx` 参数占位与 `sqlx.In` 组装动态条件，避免字符串拼接 SQL。
- 所有 schema 变更进入 `backend/migrations`，按版本号递增。
- 当前 migration runner 入口为 `backend/cmd/migrate`，支持 `up` / `down`，并在执行前自动创建 `migration_version` 版本表；仓库根目录 `Makefile` 也已暴露 `make migrate` 与 `make migrate-down` 两个直接入口。
- migration runner 会优先读取 `backend/migrations/<driver>` 子目录；当前 `mysql` 驱动使用 `backend/migrations/mysql/001_init.*.sql`，SQLite 仍使用根目录增量迁移。
- SQL 执行器会跳过注释行和块注释，不再因为语句前置注释而漏执行后续 DDL。
- 新建库的 `xxl_job_group.app_name` 不再创建唯一约束，对齐上游 v3.4 `tables_xxl_job.sql` 只保留 `PRIMARY KEY(id)` 的口径；上游保存/更新执行器也只校验 AppName 必填、长度和非法字符，不做唯一性校验。旧版 Go schema 已创建的 SQLite autoindex 或 MySQL `i_app_name` 需要按实际数据手工移除：MySQL 可在确认无依赖后执行 `ALTER TABLE xxl_job_group DROP INDEX i_app_name`，SQLite 如需允许重复 AppName 则需重建表。当前 migration runner 没有条件 DDL/表重建能力，因此不在自动迁移中冒险修改既有库。
- 初始迁移会插入 `xxl_job_lock.lock_name='schedule_lock'`，对齐上游 `tables_xxl_job.sql` seed 行；运行时 scheduler 不再创建/删除临时锁行，而是在事务内锁定该持久行，MySQL 使用 `SELECT ... FOR UPDATE`，SQLite 使用 no-op `UPDATE` 写锁兜底。
- `up` 必须可重复执行；`down` 用于本地和测试回滚。
- MySQL 是部署目标；SQLite 用于快速单元测试适配。

## 已知风险

- 当前已补出 MySQL 专用初始化迁移和仓储层关键 upsert 方言分支；MySQL 运行时仍需后续专门联调，本轮未按用户约束运行集成测试。
- 上游 SQL 的完整字段默认值、索引长度和字符集需要继续逐项对照。
- `backend/config.example.yaml` 已提供 YAML 配置样例，但运行时主路径仍以 `GO_JOB_*` 环境变量加载为准。
- `job_system_config` 与 `alert_history` 是 Go 版扩展表，不对应上游同名表；它们分别承载运行时系统配置持久化与告警投递历史，需在后续 MySQL 对照中继续校验字段默认值与索引策略。
