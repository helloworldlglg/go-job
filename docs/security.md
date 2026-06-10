# 安全说明

## 当前鉴权边界

- 现代 Admin API 使用 JWT Bearer 和 `go_job_token` HttpOnly Cookie；旧 Admin 路径兼容上游 `xxl_job_login_token` HttpOnly Cookie，并通过 `xxl_job_user.token` 中保存的 signature 做数据库校验。
- Admin 写请求要求 `X-CSRF-Token`。
- 执行器协议要求 `XXL-JOB-ACCESS-TOKEN`，兼容 `X-Executor-Token`。
- 普通用户按执行器权限范围过滤可见数据和可执行操作。
- 密码哈希按入口区分：现代 `/api/*` 用户密码写入 bcrypt；legacy `/user/*` 和 `/auth/updatePwd` 写入上游兼容 SHA-256 hex；校验路径同时接受 bcrypt 与 SHA-256。

## 当前风险边界

- GLUE / 脚本任务已经支持 Shell、Python、Node.js、PHP、PowerShell 等解释器，但当前仍是协议兼容优先实现，不是生产级沙箱。
- 生产环境必须使用强随机 `GO_JOB_JWT_SECRET`、独立的执行器 token，并把 `xxl_job_user.token` 视为会话签名字段保护。
- 默认管理员密码只适用于本地开发，生产环境必须立即覆盖。
- 当前 Docker、生产部署和完整 golden 验证还未收口，不能把当前仓库直接视作生产就绪交付件。

## 生产前最低要求

1. 覆盖默认管理员账号和 JWT 密钥。
2. 为执行器 token 建立独立轮换策略。
3. 限制 GLUE 任务的可用解释器和运行主机权限。
4. 配置日志目录、数据库备份和告警出口。
5. 基于 `docs/compatibility/xxl-job-feature-matrix.md` 做一轮针对本业务的兼容验收。
