# 从 XXL-JOB 迁移

当前 Go 版尚处于兼容实现阶段，迁移流程必须先在测试库验证：

1. 锁定当前仓库记录的兼容基线：`v3.4.0`，对应 `555b48f2edf0e51cd77971565342d80c15c9f18d`。
2. 对照 `docs/compatibility/db-compatibility.md` 检查表字段。
3. 使用只读方式导出上游数据。
4. 在 Go 版测试库运行迁移脚本。
5. 依据 `docs/compatibility/api-compatibility.md`、`docs/compatibility/db-compatibility.md`、`docs/compatibility/xxl-job-feature-matrix.md` 做逐项验收。
6. 仅当目标功能域在 `docs/compatibility/xxl-job-feature-matrix.md` 中已经具备与你业务范围匹配的实现状态与验证证据时，才允许进入生产迁移；当前矩阵以 `Tested`、`In Progress` 等状态追踪进度，并没有单独的 `Compatible` 状态。

## 建议迁移顺序

1. 先迁移配置和账号：
   - 管理员账号
   - 上游 `xxl_job_user.password` 的 SHA-256 哈希可直接导入；登录和改密旧密码校验会兼容 SHA-256。现代 `/api/*` 用户密码写入仍用 bcrypt，legacy `/user/*` 与 `/auth/updatePwd` 写入 SHA-256 hex 以对齐上游旧后台。
   - 上游 `xxl_job_user.token` 可导入但不是长期迁移凭证；Go 版 legacy 登录会在 `/auth/doLogin` 后重新写入 per-login signature，legacy 登出会清空该字段。
   - 执行器 token
   - 调度器与告警配置
2. 再迁移核心静态数据：
   - `xxl_job_group`
   - `xxl_job_user`
   - `xxl_job_info`
3. 最后迁移运行期数据：
   - `xxl_job_log`
   - `xxl_job_log_report`
   - `xxl_job_log_glue`
   - `xxl_job_registry`

## 当前已知限制

- 当前仓库没有完成生产部署与 Docker 交付闭环，这部分需要单独验收。
- 当前仓库保留现代化前端信息架构，不逐像素复刻上游页面。
- 当前仓库已经具备 Go executor SDK 和 sample executor，但 Java 执行器仍以协议兼容为主，不提供 Spring 侧源码适配层。
