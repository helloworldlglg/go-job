# 上游兼容基线

调研日期：2026-06-06

| 项目 | 内容 |
| --- | --- |
| 上游 GitHub URL | https://github.com/xuxueli/xxl-job |
| 本地只读参考目录 | `/Users/qingfang/Workspace/coding/github/xxl-job` |
| 兼容 tag | `v3.4.0` |
| commit hash | `555b48f2edf0e51cd77971565342d80c15c9f18d` |
| 许可证 | GPL-3.0 |

说明：本地参考仓库已存在 `v3.4.0` tag。上游官方文档 `doc/XXL-JOB官方文档.md` 的 “7.44 版本 v3.4.0 Release Notes[2026-04-05]” 与 GitHub Releases 的 `v3.4.0` 页面可相互印证该版本为当前稳定兼容基线；本仓库以该 tag 作为默认兼容目标，不直接追踪 `master`。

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
- 前端视觉不复刻上游模板，只对齐字段、流程和业务行为。
- 数据库迁移先覆盖核心表和字段，细节兼容性由 `db-compatibility.md` 持续收敛。
