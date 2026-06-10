# Java / 其他语言执行器兼容说明

`go-job` 的管理端协议目标是与 XXL-JOB Admin / Executor 主链路保持兼容，因此除 Go SDK 外，也支持 Java 或其他语言执行器通过 HTTP 协议直接接入。

## 协议入口

管理端提供以下执行器相关接口：

- `POST /api/registry`
- `POST /api/registryRemove`
- `POST /api/callback`
- `POST /api/executor/registry`
- `POST /api/executor/registryRemove`
- `POST /api/executor/callback`
- `POST /api/executor/beat`

`/api/registry`、`/api/registryRemove`、`/api/callback` 是与上游 XXL-JOB AdminBizClient 对齐的原生入口，也是当前 Go SDK 的默认 admin 调用路径。native AdminBiz 只解析 raw JSON body，不解 `data/content` envelope；成功响应收窄为上游 `ReturnT` 的 `code/msg` 形状，registry / registryRemove 和 callback 都是在请求线程校验后进入后台队列再执行实际写回。registry/remove pool 按上游 `JobRegistryHelper` 使用 core=2、max=10、queue=2000、额外 worker 30 秒 keepalive，饱和且无法扩 worker 时由请求 goroutine inline fallback；callback pool 仍按上游完成线程池使用 core=2、max=20、queue=3000。非 POST 请求返回 HTTP 200 + `code=500,msg=invalid request, HttpMethod not support.`，空请求体返回 `code=500,msg=invalid request, requestBody empty.`，JSON 解析或类型错误返回 `code=500,msg=openapi invoke error: <parse error>`，`registryGroup`、`registryKey` 或 `registryValue` 缺失时返回 HTTP 200 + `code=500,msg=Illegal Argument.`。未知 `/api/{uri}` 在未命中现代 API 入口时也按上游 `OpenApiController` 返回 `invalid request, uri-mapping(<uri>) not found.`。标准执行器会发送 `registryGroup=EXECUTOR`，native AdminBiz 只要求该字段非空。`/api/executor/*` 是 Go 版早期 namespaced 入口，继续保留给已有联调脚本和旧 SDK 使用；这组 alias 仍兼容 `data/content` envelope 和省略 `registryGroup`，其中 registry / registryRemove 仍同步写库并返回带 `data/content/msg` 的扩展 ack。Go 底层 `backend/pkg/client.AdminClient` 只承载这些 AdminBiz 调用；`backend/pkg/client.ExecutorClient` 承载执行器方向的 `/run`、`/beat`、`/idleBeat`、`/kill`、`/log`，并保留旧 admin 方法 alias 以兼容早期调用方。`/api/executor/beat` 是 Go 管理端保留的 executor-token 心跳入口，不属于上游 `AdminBizClient` 三件套，也不是当前 `AdminClient` 方法。

执行器需要提供以下入口供管理端回调：

- `POST /run`
- `POST /kill`
- `POST /log`
- `POST /idleBeat`
- `POST /beat`

字段结构以 `docs/api/openapi.yaml` 和 `backend/pkg/protocol` 为准。对于非 Go 执行器，建议直接按 OpenAPI 或上游 XXL-JOB 协议结构生成请求/响应模型。执行器侧还应保留上游 `EmbedServer` fallback：非 POST 请求返回 HTTP 200 + `code=500,msg=invalid request, HttpMethod not support.`；未知 POST URI 在 token 校验后返回 `code=500,msg=invalid request, uri-mapping(<uri>) not found.`；`/idleBeat|/run|/kill|/log` 直接解析 raw JSON body，不依赖 `Content-Type`，解析失败返回 `code=500,msg=request error:<parse error>`。

## 认证约束

- 管理端调用执行器时会携带 `XXL-JOB-ACCESS-TOKEN` header。
- 执行器回调管理端时，也必须带同一 token。
- token 默认来源于 `GO_JOB_EXECUTOR_TOKEN`。
- token 错误时，管理端 AdminBiz 入口和 sample executor 都按上游 remoting 风格返回 HTTP 200 + `code=500,msg=The access token is wrong.`，而不是普通后台登录态的 HTTP 401。
- 执行器侧 fallback 与上游顺序一致：非 POST 先返回 method-not-support；未知 POST URI 才先校验 token，token 通过后返回 uri-mapping not found。

如果你接入的是 Java XXL-JOB 执行器，通常只需要把 Admin 地址改为当前 `go-job` 管理端，并对齐 access token。

## 注册与续约

执行器需要定期向管理端注册：

1. 启动时调用 `/api/registry`
2. 周期性续约，周期建议小于 `GO_JOB_EXECUTOR_REGISTRY_TTL_SECONDS`
3. 停机前停止续约循环；Go SDK 的 `StartRegistryLoop` 会在循环上下文取消后自动调用 `/api/registryRemove` 主动移除当前地址注册，`Server.Shutdown` 仍会同步反注册作为兜底，并等待当前任务收口

公共 Go executor server 现在区分本地监听地址和上报地址：`ServerConfig.Addr` 仅用于 bind，`ServerConfig.RegistryAddress` / sample 的 `GO_JOB_EXECUTOR_REGISTRY_ADDRESS` 用于注册给 Admin。显式上报地址为空时，server 会在监听成功后按上游 `XxlJobExecutor` 的 `address/ip/port` 语义，用本机非 loopback IP 和实际监听端口生成 `http://<ip>:<port>/`，避免 `:9999` 默认注册成只能在本机自连的 `127.0.0.1`。

native `/api/registry*` 请求必须带非空 `registryGroup`；标准值是 `EXECUTOR`。只有 Go namespaced `/api/executor/registry*` alias 会为了旧调用方继续容忍省略该字段。

`go-job` 当前在线节点判断依赖注册表与 TTL；`registryRemove` 是主动下线通道，异常退出时仍依赖 TTL 兜底。如果没有自动注册，也可以在执行器管理页维护手动地址列表作为回退。

## 运行时能力要求

为了完整兼容当前调度链路，执行器至少需要支持：

- `beat`：健康检查
- `idleBeat`：空闲检查，供 `BUSYOVER` 路由使用
- `run`：接收 `TriggerParam` 并把任务提交到执行线程或队列；管理端下发的 `logDateTime` 来自触发日志 `trigger_time`，用于与上游日志日期目录保持一致
- `kill`：终止运行中的任务
- `log`：按 `fromLineNum` 返回滚动日志窗口；sample executor 输出已收窄到 v3.4 `Response<LogResult>` 的 `code/msg/data`，其中 `data` 只含 `fromLineNum/toLineNum/logContent/isEnd`；直接 executor `/log` 保留提交的 `fromLineNum`，未读到行时 `toLineNum=0`，非空 `logContent` 每行尾随换行；Go SDK client 仍兼容读取旧 `content` 与根层别名
- `callback`：任务最终执行完成后，调用管理端 `/api/callback` 回写 `handleCode/handleMsg`

其中：

- `FAILOVER` 路由依赖 `beat`
- `BUSYOVER` 路由依赖 `idleBeat`
- 管理端 Rolling Log 抽屉依赖 `/log`
- 广播触发依赖 `broadcastIndex` / `broadcastTotal`
- `/run` 的 `code=200,msg=Success` 表示执行器已接收或入队任务，不代表业务执行已经最终成功；最终结果应通过 callback 回写。
- `/run` 不应在执行器侧把缺失或为 0 的 `logDateTime` 改成当前时间；上游由 Admin 创建触发日志后下发该字段，执行器日志路径按收到的时间计算。

与上游执行器语义对齐时，还需要注意两个边界：

- `idleBeat` 发现目标 Job 正在运行或仍有触发队列时，应通过 JSON `code=500` 返回 `job thread is running or has trigger queue.`，管理端会据此在 `BUSYOVER` 下继续寻找空闲节点。
- 重复 `logId` 的拒绝范围只限触发仍在队列中。上游 `JobThread` 在入队时记录 `logId`，当任务被 worker 取出准备执行时立即移除该记录；因此同一个 `logId` 在前一次触发已经开始执行后再次提交，可以再次入队。
- `kill` 应按上游 `KillParam(jobId)` 做 job 级取消，清理该 Job 的运行中和排队状态；`logId` 可作为 Go 兼容字段接收，但不应把 kill 范围缩小到单个日志实例。自然执行完成后的短期 idle JobThread 保留窗口内，重复 `/kill` 仍命中上游式 jobThread 并返回普通 `code=200,msg=Success`；idle 标记过期或从未创建过 JobThread 时，重复终止返回 `code=200,msg=Success,data=job thread already killed.` 且不再镜像旧 `content`，不要把重复终止视为业务失败。

## 与上游 Java 执行器的对齐边界

当前已对齐的关键兼容点：

- 注册、反注册、回调、健康检查主协议
- `run` / `kill` / `log` / `idleBeat` 主协议
- `/run` 的重复 `logId` 检查收口到 queued-only 语义，`logDateTime` 由 Admin 下发并用于日志日期目录，不在执行器侧默认成当前时间
- 执行器 HTTP fallback：未知 URI、非 POST 方法和 token 错误都返回上游式 HTTP 200 JSON 业务失败体
- `glueType`、`glueSource`、`executorTimeout`、`executorBlockStrategy`、分片参数等核心调度字段
- Go `HandlerLifecycle` 显式 init/destroy hook，可把业务资源绑定到 `Server.Listen` / `Shutdown` 生命周期
- 执行器侧 callback worker：任务完成后先进入本地队列，正常 callback worker drain 当前队列并批量调用管理端 `/api/callback`；队列未启动或已满时同步 fallback，停机时会 drain 剩余 callback；全部 Admin 回调失败时按上游 `TriggerCallbackThread` 语义写入 `callbacklogs/xxl-job-callback-<md5>.log`，独立 retry worker 默认每 30 秒扫描、删除并重试失败文件
- 执行器 `Shutdown` 默认使用 5 秒优雅停机窗口；运行中任务未自然结束时，会按上游 `"web container destroy and kill the job."` reason 取消 active/queued 状态，并等待回调收口
- 管理端路由策略：`FIRST`、`LAST`、`ROUND`、`RANDOM`、`CONSISTENT_HASH`、`LEAST_FREQUENTLY_USED`、`LEAST_RECENTLY_USED`、`FAILOVER`、`BUSYOVER`、`SHARDING_BROADCAST`；其中一致性 Hash 使用上游式 MD5 32-bit ring、每地址 100 个虚拟节点、任务 ID 作为 key，`ROUND` / LFU / LRU 使用任务维度的进程内状态和 24 小时缓存窗口

当前未承诺完全等价的部分：

- Java 特定的 classpath / Spring Bean 注解扫描和反射生命周期；Go 侧使用显式注册 API
- 上游全部 GLUE 运行时细节
- 生产级脚本沙箱与线程池治理

## 当前示例执行器的脚本任务对齐范围

仓库内置的 `backend/cmd/executor-sample` / `backend/internal/executor/sample.go` 已经把脚本任务链跑通到可验证状态，当前支持这些 `glueType`：

- `GLUE_GROOVY`
- `GLUE_SHELL`
- `GLUE_PYTHON`
- `GLUE_PYTHON2`
- `GLUE_NODEJS`
- `GLUE_PHP`
- `GLUE_POWERSHELL`

当前 sample executor 的真实语义是：

- `run` 会入队后立即返回 `code=200,msg=Success`，后台执行结束后通过 SDK `Callback` 调用管理端 `/api/callback`
- `run` 会在入队前校验 BEAN `executorHandler` 是否存在；默认注册 `demoJobHandler`、`demoHandler` 和 `sampleHandler`，未知 handler 返回 `code=500,msg=job handler [<name>] not found.`
- 默认 Fiber app 的请求体上限为 5 MiB，对齐上游 `EmbedServer` 的 `HttpObjectAggregator(5 * 1024 * 1024)`；如果调用方传入自定义 `fiber.App`，需要自行设置等价 `BodyLimit`
- `/idleBeat`、`/run`、`/kill`、`/log` 请求体解析失败返回上游式 `code=500,msg=request error:<parse error>`；known endpoint 会按上游 raw URI 严格匹配，`POST /run?x=1` 在 token 通过后返回 `uri-mapping(/run?x=1) not found.`；`Server.Listen()` 会先 bind TCP listener，成功后才启动 callback worker、registry loop 和日志清理，监听退出时会取消续约循环并触发上游式 registryRemove
- `DISCARD_LATER` 与 `COVER_EARLY` 的阻塞策略反馈使用上游标题文案：`block strategy effect：Discard Later` / `block strategy effect：Cover Early`
- `HandlerRegistry.Register` 会按上游 `@XxlJob` 扫描语义拒绝同名 handler 并返回 `xxl-job jobhandler[...] naming conflicts.`；需要显式覆盖时使用 `RegisterOrReplace`
- `HandlerRegistry.RegisterWithLifecycle` / `Server.RegisterHandlerWithLifecycle` 可注册 `Init` / `Destroy` hook；server 启动时调用 `Init`，停机时调用 `Destroy`
- `run` 会在入队前校验 `GLUE_GROOVY` 空源码，按上游 `GlueFactory.loadNewInstance` 返回 `code=500,msg=>>>>>>>>>>> xxl-glue, loadNewInstance error, instance is null`
- `run` 入队成功且真正开始执行后，会向执行日志写入上游 `JobThread` 生命周期 banner：`xxl-job job execute start` + `Param`、超时时的 `xxl-job job execute timeout`、取消时的 `JobThread toStop, stopReason:<reason>`，以及结束时的 `xxl-job job execute end(finish)` + `Result: handleCode=..., handleMsg = ...`；BEAN handler 缺失、非法 `glueType` 或空 `GLUE_GROOVY` 源码等入队前失败不会写这些生命周期日志
- BEAN handler 或执行器内部执行路径发生 panic 时，公共 server 会按上游 `JobThread` 异常分支 recover，写入 `JobThread Exception:<stack>` 与 `xxl-job job execute end(error)` 日志，并通过 callback 返回失败结果，而不是让执行器进程因 goroutine panic 退出
- 同一个 job 的 BEAN handler、GLUE 类型或 `glueUpdatetime` 变化时，sample executor 会取消旧 active/queued 状态并重新提交新触发，避免把已失效的 handler/source 继续排队执行
- `GLUE_GROOVY` 不再走脚本 stdin 路径，而是通过外部 `groovy` 加载实现上游 `IJobHandler` 的源码，并提供 `XxlJobHelper` / `XxlJobContext` 兼容桩来调用 `execute()`；runner 会向上下文传入 `logId`、`logDateTime`、上游式 `logFileName` 和分片参数，暴露 `getLogId()`、`getLogDateTime()`、`getLogFileName()`，并保留本地 `getJobLogFileName()` 别名。`XxlJobContext` 使用 `InheritableThreadLocal`，handler 子线程可继承上下文；`glue.version` banner 通过 `XxlJobHelper.log(...)` 写入执行日志。Java classpath、Spring Bean 注入和注解扫描仍不承诺完全等价
- 脚本型 `run` 会把 `glueSource` 写入 `gluesource/{jobId}_{glueUpdatetime}.{suffix}`，再把脚本文件路径和 `executorParams`、`broadcastIndex`、`broadcastTotal` 传给解释器；非 Groovy 脚本的空源码不再由执行器提前拒绝，而是交给解释器决定结果
- `log` 会在脚本进程运行期间持续追加 stdout/stderr，并支持 rolling window；脚本成功 callback 不额外填充 Go 侧消息，失败 callback 使用上游式 `script exit value(<n>) is failed`
- `log` 成功响应会带 v3.4 `Response.ofSuccess(logResult)` 对应的 `data` 日志窗口和 `msg=Success`，不再镜像旧 `content` 或根层日志别名；已有日志文件按上游 `XxlJobFileAppender.readLog` 返回 `isEnd=false`，保留请求里的 `fromLineNum`，`fromLineNum<1` 时从首行开始读取但响应仍返回原值，未读到行时 `data.toLineNum=0`，非空 `data.logContent` 每行尾随换行；目标日志文件和内存日志都不存在时返回 `data.logContent=readLog fail, logFile not exists`、`data.toLineNum=0`、`data.isEnd=true`
- 如果配置了 `GO_JOB_EXECUTOR_LOG_DIR`，sample executor 会按上游 `yyyy-MM-dd/{logId}.log` 保存执行日志，并按 `GO_JOB_EXECUTOR_LOG_RETENTION_DAYS` 启动上游式日志目录清理；默认 30 天，小于 3 天时关闭，每天删除过期的日期目录
- `kill` 与 `executorTimeout` 都会尝试终止整个脚本进程组，而不是只终止父进程；运行中取消会写入 `JobThread toStop, stopReason:<reason>` 日志，`kill` 的 callback `handleMsg` 区分运行中被杀和队列中未执行被杀，`executorTimeout` 会写入上游 timeout banner 并返回上游式 `handleCode=502,handleMsg=job execute timeout `
- BEAN handler 返回 `handleCode <= 0` 时归一化为 `job handle result lost.`，`handleMsg` 超过 50000 字符时截断并追加 `...`
- 执行器 callback 成功、失败或异常会向对应执行日志追加 callback finish/fail/error 摘要；多 Admin 配置下，每个非成功或异常尝试都会先写 fail/error，首个成功再写 finish，全部失败才落 `callbacklogs` 失败文件，便于 rolling log 中观察回调收口
- 如果解释器缺失，执行器会返回 `runtime unavailable` 错误，而不是静默降级
- access token 错误时 sample executor 按上游 embed server 风格返回 HTTP 200 + `code=500,msg=The access token is wrong.`

因此，Java / 其他语言执行器若要对齐当前 `go-job` 的脚本任务链，至少需要明确自己的：

1. `glueType` -> runtime 映射
2. BEAN `executorHandler` 注册和不存在时的错误返回语义
3. stdout/stderr -> rolling log 收集方式
4. 超时与 kill 的进程终止边界
5. 运行时缺失时的错误返回语义

因此，Java / 其他语言执行器接入时，应优先验证自己的 `run`、`kill`、`log`、`idleBeat` 语义是否满足当前管理端预期。

## 接入建议

1. 先用 `docs/api/curl-examples.md` 手工验证 registry / registryRemove / callback / beat。
2. 再接入最小执行器，只实现 `beat`、`run`、`log`。
3. 补 `idleBeat` 和 `kill`，再验证 `FAILOVER` / `BUSYOVER` / Rolling Log。
4. 最后验证广播、失败重试、子任务和告警链路。

如果是 Go 执行器，优先使用 `docs/sdk/go-executor-sdk.md` 和 `backend/pkg/executor`。
