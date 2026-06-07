# 数据库兼容性

## 表结构范围

| 上游表 | Go 版表 | 字段映射 | 索引 | Migration | 状态 |
| --- | --- | --- | --- | --- | --- |
| `xxl_job_info` | `xxl_job_info` | 保留任务、调度、执行、Glue、触发时间核心字段 | `idx_xxl_job_info_group` | `001_init` | In Progress |
| `xxl_job_group` | `xxl_job_group` | `app_name`, `title`, `address_type`, `address_list` | app_name unique | `001_init` | In Progress |
| `xxl_job_log` | `xxl_job_log` | 触发 / 执行结果字段 | `idx_xxl_job_log_job` | `001_init` | In Progress |
| `xxl_job_log_report` | `xxl_job_log_report` | 日维度运行 / 成功 / 失败计数 | `idx_xxl_job_log_report_day` | `001_init` | In Progress |
| `xxl_job_registry` | `xxl_job_registry` | 注册组、key、value、更新时间 | unique + key index | `001_init` | In Progress |
| `xxl_job_user` | `xxl_job_user` | 用户、密码哈希、角色、权限 | username unique | `001_init` | In Progress |
| `xxl_job_lock` | `xxl_job_lock` | DB 锁名 | primary key | `001_init` | In Progress |
| `xxl_job_log_glue` | `xxl_job_log_glue` | Glue 源码、类型、备注和保存时间；按任务保留历史版本，触发时读取最新版本 | `idx_xxl_job_log_glue_job` | `001_init` | In Progress |
| N/A | `job_system_config` | 系统配置 key/value、创建/更新时间 | primary key(`config_key`) | `001_init` | In Progress |
| N/A | `alert_history` | 告警通道、目标、任务/日志上下文、投递结果和时间 | `idx_alert_history_job_time` | `001_init` | In Progress |
| N/A | `audit_log` | 操作人、动作、目标、详情 | `idx_audit_log_actor_time` | `001_init` | In Progress |
| N/A | `migration_version` | 已应用版本 | primary key | runner 自动创建 | Tested |

## 初始化数据

迁移后由 `Repository.SeedAdmin` 创建默认管理员：

- 用户名：`admin`
- 默认密码：`admin123`
- 存储方式：bcrypt 哈希，禁止明文密码入库。

## 升级策略

- 仓储层查询统一使用 `sqlx` 参数占位与 `sqlx.In` 组装动态条件，避免字符串拼接 SQL。
- 所有 schema 变更进入 `backend/migrations`，按版本号递增。
- 当前 migration runner 入口为 `backend/cmd/migrate`，支持 `up` / `down`，并在执行前自动创建 `migration_version` 版本表。
- `up` 必须可重复执行；`down` 用于本地和测试回滚。
- MySQL 是部署目标；SQLite 用于快速单元测试适配。

## 已知风险

- 当前迁移优先验证 SQLite 测试路径，MySQL 运行时方言仍需专门集成测试。
- 上游 SQL 的完整字段默认值、索引长度和字符集需要继续逐项对照。
- `backend/config.example.yaml` 已提供 YAML 配置样例，但运行时主路径仍以 `GO_JOB_*` 环境变量加载为准。
- `job_system_config` 与 `alert_history` 是 Go 版扩展表，不对应上游同名表；它们分别承载运行时系统配置持久化与告警投递历史，需在后续 MySQL 对照中继续校验字段默认值与索引策略。
