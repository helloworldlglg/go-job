# 已知差异

本文记录当前 Go 版实现与本地可验证上游基线 `v3.2.0` 之间已经明确存在、且暂未完全收口的差异。

## 基线差异

- 当前本地只读参考仓库最近可解析稳定 tag 为 `v3.2.0`，不是 `v3.4.0`。
- 本仓库当前只基于本地可复核 tag + commit 维护兼容基线，不直接追踪上游 `master`。

## 前端差异

- 前端不复刻上游 JSP / 模板后台样式，统一改为 React + TypeScript + Ant Design 信息架构。
- 页面布局、交互组织、表格列收口、弹窗结构与上游不同，但字段、权限、操作主链和错误提示目标保持等价。
- 当前已提供中英文 locale 骨架，但文案级翻译覆盖仍未全部收口。

## API 差异

- Go 版以现代 `/api/*` REST 路径为主，同时补充第一批上游旧 Admin 路径别名。
- 部分旧路径已补齐 `data` / `content` / `msg` 摘要契约，但更完整的上游 envelope golden 对照仍未完成。
- 错误消息当前优先中文表达，尚未逐项映射上游 i18n key。

## 调度与执行器差异

- 当前 scheduler 已覆盖 `FIX_RATE`、`FIX_DELAY` 和常见 6/7 字段 CRON 语义，但更细粒度执行线程池治理仍待补。
- 当前已支持 `FIRST/LAST/ROUND/RANDOM/CONSISTENT_HASH/FAILOVER/BUSYOVER/SHARDING_BROADCAST` 等主要路由策略；其中 `FAILOVER`、`BUSYOVER` 与广播分片均已有真实运行证据。2026-06-07 继续排查确认，本地 SQLite runtime 的主要干扰项是 scheduler 默认开启后持续扫库/清理注册表带来的锁竞争；本轮已把 SQLite 连接调为 `WAL + synchronous=NORMAL + busy_timeout`，并将 scheduler 默认值收敛为显式开启，当前 registry/login/告警测试链路已恢复稳定。
- 示例执行器已支持 `SERIAL_EXECUTION`、`DISCARD_LATER`、`COVER_EARLY`，但生产级执行器治理和多语言环境矩阵仍未收口。

## GLUE / 脚本任务差异

- 当前已打通 GLUE 在线编辑、历史版本、触发下发、脚本执行和滚动日志链路。
- 生产级脚本沙箱、解释器依赖探测、完整语言环境矩阵与更严格安全边界仍未完成。

## 日志 / 报表差异

- 当前已支持 Rolling Log、本地 fallback、SSE 增量推送、日志终止和清理。
- 报表统计与日志主链已经打通，但统计口径与上游 golden 对照文档仍未完成。

## 数据库与部署差异

- 当前迁移优先保证核心表名、关键字段和主要索引兼容；MySQL 方言细节仍需继续逐项收口。
- Docker / Compose 相关工作按当前阶段约束后置，尚未作为本轮推进重点。

## 测试策略差异

- 当前线程按用户要求优先推进主干功能复制，不新增也不运行单元测试、集成测试、E2E 测试。
- 因此所有“需由测试证明的兼容性结论”当前只能记录为未完成，不宣称 100% 兼容。
