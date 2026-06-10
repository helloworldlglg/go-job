# 已知差异

本文记录当前 Go 版实现与本地可验证上游基线 `v3.4.0` 之间已经明确存在、且暂未完全收口的差异。

## 基线差异

- 当前本地只读参考仓库可解析 `v3.4.0` tag，官方远端 tag 列表当前也显示 `v3.4.0` 为最高稳定 tag。
- 本仓库当前基于 `v3.4.0` tag commit `555b48f2edf0e51cd77971565342d80c15c9f18d` 维护兼容基线，不直接追踪上游 `master`，也不以本地 dirty HEAD 作为基线。

## 前端差异

- 前端不复刻上游 JSP / 模板后台样式，统一改为 React + TypeScript + Ant Design 信息架构。
- 页面布局、交互组织、表格列收口、弹窗结构与上游不同，但字段、权限、操作主链和错误提示目标保持等价。
- 当前已提供中英文 locale 骨架，但文案级翻译覆盖仍未全部收口。

## API 差异

- Go 版以现代 `/api/*` REST 路径为主，同时补充第一批上游旧 Admin 路径别名。
- 部分旧路径已补齐 `data` / `content` / `msg` 摘要契约，但更完整的上游 envelope golden 对照仍未完成。
- 错误消息当前优先中文表达，尚未逐项映射上游 i18n key。

## 调度与执行器差异

- 当前 scheduler 已覆盖 `FIX_RATE`、`FIX_DELAY` 和上游 Quartz 风格 6/7 字段 CRON 语义，包括 `22-2`、`NOV-FEB`、`FRI-MON` 这类溢出范围；AdminBiz registry/remove 与 callback 已按上游式后台队列收口；触发侧已补充 fast/slow pool 语义，fast/slow 最小并发按上游夹到 200/100，队列容量分别为 2000/5000，队列满时按上游拒绝策略记录错误并停止继续堆积触发；同一任务 1 分钟内触发耗时超过 500ms 超过 10 次后进入 slow lane。正式并发压测和上游 golden 对照仍待补。
- 当前已支持 `FIRST/LAST/ROUND/RANDOM/CONSISTENT_HASH/FAILOVER/BUSYOVER/SHARDING_BROADCAST` 等主要路由策略；其中 `FAILOVER`、`BUSYOVER` 与广播分片均已有真实运行证据。2026-06-07 继续排查确认，本地 SQLite runtime 的主要干扰项是 scheduler 持续扫库/清理注册表带来的锁竞争；当时通过 `WAL + synchronous=NORMAL + busy_timeout` 缓和锁竞争，并曾临时关闭默认周期扫描。2026-06-09 为贴近上游 Admin 默认启动 `JobScheduleHelper` 的行为，Go 版恢复默认启用 scheduler；需要本地排障或禁用周期扫描时可显式设置 `GO_JOB_SCHEDULER_ENABLED=false`。
- 示例执行器已支持 `SERIAL_EXECUTION`、`DISCARD_LATER`、`COVER_EARLY`，但生产级执行器治理和多语言环境矩阵仍未收口。

## GLUE / 脚本任务差异

- 当前已打通 GLUE 在线编辑、历史版本、触发下发、脚本执行和滚动日志链路。
- 生产级脚本沙箱、解释器依赖探测、完整语言环境矩阵与更严格安全边界仍未完成。

## 日志 / 报表差异

- 当前已支持 Rolling Log、本地 fallback、SSE 增量推送、日志终止和清理。
- 报表统计与日志主链已经打通，Admin 后台维护循环会按上游 `JobLogReportHelper` 口径每分钟重算近 3 天日报，并按 `GO_JOB_LOG_RETENTION_DAYS` 每天清理过期日志；统计口径与上游 golden 对照文档仍未完成。

## 数据库与部署差异

- 当前迁移优先保证核心表名、关键字段和主要索引兼容；MySQL 已补专用初始化迁移与关键 upsert 方言分支，但完整运行时联调仍后置。
- Docker / Compose 相关工作按当前阶段约束后置，尚未作为本轮推进重点。

## 测试策略差异

- 当前线程按用户要求优先推进主干功能复制，不新增也不运行单元测试、集成测试、E2E 测试。
- 因此所有“需由测试证明的兼容性结论”当前只能记录为未完成，不宣称 100% 兼容。
