# 故障排查

## 无法登录

检查：

1. `GO_JOB_ADMIN_USER` / `GO_JOB_ADMIN_PASSWORD` 是否与 seed 预期一致。
2. `GO_JOB_JWT_SECRET` 是否为空或在多实例间不一致。
3. 浏览器是否带上 `go_job_token` Cookie。
4. 写请求是否带上 `X-CSRF-Token`。

## 执行器不在线

检查：

1. `GO_JOB_ADMIN_URL` 是否指向可访问的 Admin 地址。
2. `GO_JOB_EXECUTOR_TOKEN` 是否与 Admin 一致。
3. 执行器是否按 `GO_JOB_EXECUTOR_REGISTRY_INTERVAL` 周期续约。
4. `GO_JOB_EXECUTOR_REGISTRY_TTL_SECONDS` 是否过短。

## 手动触发失败

检查：

1. 任务所属执行器是否存在在线地址或手动地址。
2. 路由策略是否需要 `beat` 或 `idleBeat`，而执行器端未正确实现。
3. `executorHandler`、`glueType`、`glueSource` 是否与执行器实现匹配。
4. `GO_JOB_EXECUTOR_TOKEN` 是否一致。

## Rolling Log 没有内容

检查：

1. 执行器是否实现 `/log`。
2. 执行器是否把日志写入内存或 `GO_JOB_EXECUTOR_LOG_DIR`。
3. 对应 `logId` 是否已经生成。
4. 任务是否在触发阶段就失败，导致只有本地 trigger/handle 文本。

## 告警未发送

检查：

1. 是否配置 `GO_JOB_ALERT_WEBHOOK_URL` 或 SMTP 参数。
2. 任务是否填写 `alarmEmail`。
3. 失败是否发生在 handle 阶段并被正确回写。
4. `GO_JOB_ALERT_RETRY_COUNT` 是否过低，导致瞬时失败未重试足够次数。
