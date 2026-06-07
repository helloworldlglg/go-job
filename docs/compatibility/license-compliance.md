# 许可证合规记录

## 基线

- XXL-JOB 使用 GPL-3.0。
- 本仓库按 GPL-3.0 兼容方式维护 `LICENSE` 和 `NOTICE`。
- 本仓库目标是行为兼容的 Go 重写，优先 clean-room：依据公开文档、协议行为、数据库结构和黑盒测试重实现。

## 已使用上游材料

| 类型 | 来源 | 使用方式 | 合规处理 |
| --- | --- | --- | --- |
| 模块 / 功能名称 | XXL-JOB 公开仓库与文档 | 作为兼容性盘点和命名参考 | `NOTICE` 标注来源 |
| 表名 / 字段名 | `doc/db/tables_xxl_job.sql` | 为兼容性重新建模 | 文档记录来源，后续直接复制 SQL 时需逐段标注 |
| 协议字段 | `xxl-job-core` 公开协议 | 重新定义 Go struct | 文档记录来源 |
| 调度 / 路由 / 阻塞语义 | 上游公开文档、控制台行为、协议字段 | 作为 Go 版 scheduler、trigger、executor 的行为对照 | 通过 compatibility 文档和 feature matrix 记录来源，不直接搬运 Java 实现 |
| 上游版本基线 | 本地只读参考仓库 `/Users/qingfang/Workspace/coding/github/xxl-job` | 用于 tag / commit / 模块盘点和差异追踪 | 以 `docs/compatibility/upstream-baseline.md` 和 `NOTICE` 记录当前本地证据基线 |

## 当前记录状态

- `NOTICE` 当前记录的本地证据基线为 `v3.2.0`。
- `docs/compatibility/upstream-baseline.md` 当前记录的本地只读参考仓库 commit 为 `cfcd29390179b2d6add8226a8c5b928b3167e5d8`。
- 若后续把本地只读参考目录更新到更高稳定 tag，必须同步更新 `NOTICE`、`docs/compatibility/upstream-baseline.md` 和相关兼容差异文档。

## 禁止事项

- 不复制上游 Logo、品牌图、旧前端静态资源。
- 不在缺少测试矩阵和差异报告时宣称 100% 兼容。
- 修改或复制上游代码片段时必须在本文件追加记录。
