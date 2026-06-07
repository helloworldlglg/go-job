# Java / 其他语言执行器兼容说明

`go-job` 的管理端协议目标是与 XXL-JOB Admin / Executor 主链路保持兼容，因此除 Go SDK 外，也支持 Java 或其他语言执行器通过 HTTP 协议直接接入。

## 协议入口

管理端提供以下执行器相关接口：

- `POST /api/executor/registry`
- `POST /api/executor/registryRemove`
- `POST /api/executor/callback`
- `POST /api/executor/beat`

执行器需要提供以下入口供管理端回调：

- `POST /run`
- `POST /kill`
- `POST /log`
- `POST /idleBeat`
- `POST /beat`

字段结构以 `docs/api/openapi.yaml` 和 `backend/pkg/protocol` 为准。对于非 Go 执行器，建议直接按 OpenAPI 或上游 XXL-JOB 协议结构生成请求/响应模型。

## 认证约束

- 管理端调用执行器时会携带 `XXL-JOB-ACCESS-TOKEN` header。
- 执行器回调管理端时，也必须带同一 token。
- token 默认来源于 `GO_JOB_EXECUTOR_TOKEN`。

如果你接入的是 Java XXL-JOB 执行器，通常只需要把 Admin 地址改为当前 `go-job` 管理端，并对齐 access token。

## 注册与续约

执行器需要定期向管理端注册：

1. 启动时调用 `/api/executor/registry`
2. 周期性续约，周期建议小于 `GO_JOB_EXECUTOR_REGISTRY_TTL_SECONDS`
3. 停机前调用 `/api/executor/registryRemove`

`go-job` 当前在线节点判断依赖注册表与 TTL；如果没有自动注册，也可以在执行器管理页维护手动地址列表作为回退。

## 运行时能力要求

为了完整兼容当前调度链路，执行器至少需要支持：

- `beat`：健康检查
- `idleBeat`：空闲检查，供 `BUSYOVER` 路由使用
- `run`：执行任务，接收 `TriggerParam`
- `kill`：终止运行中的任务
- `log`：按 `fromLineNum` 返回滚动日志窗口

其中：

- `FAILOVER` 路由依赖 `beat`
- `BUSYOVER` 路由依赖 `idleBeat`
- 管理端 Rolling Log 抽屉依赖 `/log`
- 广播触发依赖 `broadcastIndex` / `broadcastTotal`

## 与上游 Java 执行器的对齐边界

当前已对齐的关键兼容点：

- 注册、摘除、回调、健康检查主协议
- `run` / `kill` / `log` / `idleBeat` 主协议
- `glueType`、`glueSource`、`executorTimeout`、`executorBlockStrategy`、分片参数等核心调度字段
- 管理端路由策略：`FIRST`、`LAST`、`ROUND`、`RANDOM`、`CONSISTENT_HASH`、`LEAST_FREQUENTLY_USED`、`LEAST_RECENTLY_USED`、`FAILOVER`、`BUSYOVER`、`SHARDING_BROADCAST`

当前未承诺完全等价的部分：

- Java 特定的 classpath / Spring Bean 生命周期
- 上游全部 GLUE 运行时细节
- 生产级脚本沙箱与线程池治理

因此，Java / 其他语言执行器接入时，应优先验证自己的 `run`、`kill`、`log`、`idleBeat` 语义是否满足当前管理端预期。

## 接入建议

1. 先用 `docs/api/curl-examples.md` 手工验证 registry / callback / beat。
2. 再接入最小执行器，只实现 `beat`、`run`、`log`。
3. 补 `idleBeat` 和 `kill`，再验证 `FAILOVER` / `BUSYOVER` / Rolling Log。
4. 最后验证广播、失败重试、子任务和告警链路。

如果是 Go 执行器，优先使用 `docs/sdk/go-executor-sdk.md` 和 `backend/pkg/executor`。
