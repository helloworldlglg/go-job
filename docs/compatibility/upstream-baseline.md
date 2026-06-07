# 上游兼容基线

调研日期：2026-06-06

| 项目 | 内容 |
| --- | --- |
| 上游 GitHub URL | https://github.com/xuxueli/xxl-job |
| 本地只读参考目录 | `/Users/qingfang/Workspace/coding/github/xxl-job` |
| 兼容 tag | `v3.2.0` |
| commit hash | `cfcd29390179b2d6add8226a8c5b928b3167e5d8` |
| 许可证 | GPL-3.0 |

说明：当前工作区可读取到的本地只读参考仓库 HEAD 为 `cfcd29390179b2d6add8226a8c5b928b3167e5d8`，最近可解析 tag 为 `v3.2.0`。在尚未把本地参考目录更新到更高稳定 tag 之前，本仓库的本地证据基线按该 tag/commit 记录；后续若切换到更高上游稳定版本，需要同步更新本文件以及相关兼容差异说明。本仓库不直接追踪 `master`。

## 版本基线决策

- 当前可由本地只读参考仓库直接解析出的稳定 tag 是 `v3.2.0`。
- 当前仓库没有本地证据证明 `v3.4.0` 已经被同步到该只读参考目录，因此不能把 `v3.4.0` 写成当前兼容基线。
- 当前做法是优先使用“本地可验证 tag + commit”作为兼容基线，而不是使用不可复核的口头目标版本。
- 若后续把本地只读参考目录更新到 `v3.4.0` 或更高稳定版本，必须同步更新：
  - `NOTICE`
  - `docs/compatibility/upstream-baseline.md`
  - `docs/compatibility/license-compliance.md`
  - `docs/compatibility/known-differences.md`

## 上游模块清单

- `xxl-job-admin`：Spring Boot 管理端、调度中心、页面模板、Mapper、配置。
- `xxl-job-core`：执行器核心协议、路由、回调、日志、Glue 支持。
- `xxl-job-executor-samples`：Spring Boot、frameless、AI 示例执行器。
- `doc`：中文 / 英文文档、架构图、数据库 SQL。
- `docker` / Dockerfile：管理端容器构建。

## 上游启动方式

上游以 Maven 多模块工程启动，核心路径为 `xxl-job-admin`。管理端读取 `application.properties`，依赖 MySQL 初始化表结构后启动。

## 上游数据库

上游数据库基于 MySQL，初始化 SQL 位于 `doc/db/tables_xxl_job.sql`。Go 版保留核心表名与关键字段命名，迁移文件位于 `backend/migrations`。

## 上游前端技术

上游管理端是服务端模板页面，路径位于 `xxl-job-admin/src/main/resources/templates` 和静态资源目录。Go 版不复制旧 UI，使用 React + TypeScript + Ant Design 重建。

## 主要功能范围

- 认证、用户、执行器权限。
- 执行器管理与自动注册。
- 任务管理、任务启停、手动触发。
- 调度、路由、阻塞、失败重试。
- 执行器协议：registry、callback、beat、idleBeat、run、kill、log。
- 日志、报表、告警、Glue / 脚本任务。
- Docker 部署、数据库迁移、兼容性测试。

## 已知版本差异

- 当前 Go 版为第一批可运行骨架，不能声明 100% 兼容。
- 当前文档基线来自本地只读参考目录而非在线最新 release；若后续需要切换到更新稳定 tag，应先更新参考目录并重写本基线记录。
- 前端视觉不复刻上游模板，只对齐字段、流程和业务行为。
- 数据库迁移先覆盖核心表和字段，细节兼容性由 `db-compatibility.md` 持续收敛。
