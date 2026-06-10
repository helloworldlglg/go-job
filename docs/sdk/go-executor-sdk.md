# Go Executor SDK

`backend/pkg/executor` 提供了一层面向 Go 执行器的轻量 SDK，复用本仓库已经实现的 XXL-JOB 兼容协议结构与 HTTP 客户端，目标是把 admin <-> executor 主链路收敛成可直接嵌入第三方 Go 执行器的接口。

## 能力范围

- `Registry`：向 admin 注册执行器地址。当前 Go SDK 默认调用与上游 AdminBizClient 对齐的 `/api/registry`，管理端仍保留 `/api/executor/registry` 作为 Go namespaced alias。
- `RegistryRemove`：向 admin 主动移除执行器地址注册。当前 Go SDK 默认调用与上游 AdminBizClient 对齐的 `/api/registryRemove`，管理端仍保留 `/api/executor/registryRemove` 作为 Go namespaced alias。
- `Register`：按 SDK 的地址归一化规则执行一次标准注册，适合启动时立即上报在线地址。
- `Unregister`：按 SDK 的地址归一化规则执行一次标准反注册，适合停机时主动下线当前地址。
- `StartRegistryLoop`：按固定周期自动注册 / 续约执行器地址，并在循环上下文取消后按上游 `ExecutorRegistryThread` 语义执行一次同地址 `registryRemove`。
- `ParamValue` / `SleepMillisDuration`：复用 sample executor 当前使用的 `executorParams` 解析规则，便于自定义执行器共享相同的参数读取语义。
- `IsGlueScript` / `GlueRuntimeSpec` / `CommandForGlueRuntime` / `CommandForGlueScriptFile` / `GlueScriptFilePath` / `WriteGlueScriptFile` / `GlueScriptParams`：复用 sample executor 当前使用的 GLUE runtime、脚本文件布局和命令构造规则，便于自定义执行器共享脚本运行时映射。
- `LogFilePathWithDate` / `AppendLogFileWithDate` / `ReadLogFileLinesWithDate` / `CleanExpiredLogDirs` / `StartLogFileCleaner`：复用 sample executor 当前使用的上游式 `yyyy-MM-dd/{logId}.log` 日志布局和日志文件保留清理语义；旧 `LogFilePath` / `AppendLogFile` / `ReadLogFileLines` 仍保留用于读取早期平铺日志。
- `LogWindowFromLines` / `MissingLogWindow`：复用 sample executor 当前使用的日志窗口计算规则。`LogWindowFromLines` 按上游 `XxlJobFileAppender.readLog` 保留传入的 `fromLineNum`；当传入值小于 1 时从首行开始读但响应仍返回原值，未读到任何行时 `toLineNum=0`，非空 `content/logContent` 会为每行追加换行。`MissingLogWindow` 同样保留传入的 `fromLineNum`。SDK `LogWindow` 会同时输出 Go 版 `content/end` 与上游 v3.4 `logContent/isEnd`，自定义执行器可直接复用同一窗口，再按需要包装成 `Response<LogResult>` 形状。
- `NewHandlerRegistry` / `HandlerRegistry.Register` / `HandlerRegistry.RegisterWithLifecycle` / `HandlerRegistry.RegisterOrReplace` / `HandlerRegistry.RegisterOrReplaceWithLifecycle` / `HandlerRegistry.Load`：复用 sample executor 当前使用的 BEAN handler 注册表，便于 Go 执行器按上游 `executorHandler` 名称查找业务处理函数，并在缺失时返回 `job handler [...] not found.`。默认 `Register` 会按上游 `@XxlJob` 扫描语义拒绝重复名称并返回 `xxl-job jobhandler[...] naming conflicts.`；确实需要旧版覆盖行为时使用 `RegisterOrReplace`。需要显式 init/destroy 的 handler 可通过 `HandlerLifecycle` 注册，server 启动时调用 `Init`，停机时按反序调用 `Destroy`。
- `NewServer` / `ServerConfig`：复用 sample executor 当前的执行器 HTTP runtime，直接暴露上游式 `/run`、`/kill`、`/log`、`/beat`、`/idleBeat`，默认 Fiber app 的请求体上限对齐上游 `EmbedServer` 的 5 MiB，并补齐上游 `EmbedServer` fallback：非 POST 返回 `invalid request, HttpMethod not support.`，未知 POST URI 在 token 校验后返回 `invalid request, uri-mapping(<uri>) not found.`，known endpoint 也按 raw URI 严格匹配，因此 `POST /run?x=1` 会按上游式未知 URI 处理；`/idleBeat|/run|/kill|/log` 像上游一样直接解析 raw JSON body，不依赖 `Content-Type`，解析失败返回 `request error:<parse error>`。它继续使用既有 `HandlerFunc` / `HandlerRegistry`。`Server.RegisterHandlerWithLifecycle` 和 `Server.RegisterOrReplaceHandlerWithLifecycle` 可直接注册带生命周期 hook 的 BEAN handler；`Listen` 会先成功 bind/listen，再启动 callback worker、注册续约和日志清理，避免端口不可用时提前向 Admin 注册不可达地址；`ServerConfig.Addr` 是本地 bind 地址，`ServerConfig.RegistryAddress` 是上报给 Admin 的可访问地址，显式配置优先，留空时会按上游 `XxlJobExecutor` 的 `address/ip/port` 分离语义，从成功监听的端口和本机非 loopback IP 推导 registry address，而不是把 `:9999` 固定注册成 `127.0.0.1`；执行结果先进入上游式无界 callback 队列，再由正常 callback worker drain 为批量 `/api/callback` 请求，`CallbackQueueCapacity` 仅作为旧 Go 调用方兼容字段保留、不再限制队列容量；多 Admin 回调会按上游逐个尝试并向执行日志记录每次 fail/error，首个成功时记录 finish；全部 Admin 回调失败时，server 会把整批 callback JSON 按 MD5 写入 `callbacklogs/xxl-job-callback-<md5>.log`，并由独立 retry worker 按 `CallbackRetryInterval`（默认 30 秒）扫描重试；`ShutdownGracePeriod` 默认 5 秒，对齐上游执行器 destroy 时先等待运行中 JobThread 自然结束、再用固定 stop reason 取消运行中/排队任务的收口语义。
- `LogStore` / `NewMemoryLogStore` / `NewDefaultLogStore`：为公共执行器 server 提供可替换日志存储；默认实现保留 sample executor 的内存日志 + `yyyy-MM-dd/{logId}.log` 文件 fallback 语义。
- `Callback`：向 admin 回写执行结果。当前 Go SDK 默认调用与上游 AdminBizClient 对齐的 `/api/callback`，管理端仍保留 `/api/executor/callback` 作为 Go namespaced alias。
- `Beat`：探测执行器健康。
- `IdleBeat`：探测指定任务或指定日志实例是否空闲。
- `Run`：按 `TriggerParam` 触发执行器任务。
- `Kill`：终止运行中任务。
- `Log`：按 `fromLineNum` 拉取日志窗口。
- `LogReturn`：按上游 v3.4 `Response<LogResult>` / 旧 `ReturnT<LogResult>` 形状拉取日志窗口；`Log` 保留为读取扁平化 `LogResult` 的兼容糖。
- `protocol.ExecutorAccessTokenHeader` / `protocol.ExecutorAccessTokenAltHeader`：共享执行器鉴权 header 名，分别对应 `XXL-JOB-ACCESS-TOKEN` 和兼容别名 `X-Executor-Token`。

`Config.AdminURL` 与 `Config.ExecutorURL` 分别用于不同方向的协议调用：`Registry` / `RegistryRemove` / `Callback` / `Register` / `Unregister` / `StartRegistryLoop` 使用 `AdminURL`，`Run` / `Beat` / `IdleBeat` / `Kill` / `Log` 使用 `ExecutorURL`。为了兼容早期用法，只配置其中一个 URL 时，SDK 会把另一个方向回退到同一地址。

当前 SDK 默认走 native AdminBiz 路径，因此标准注册和反注册请求会显式发送 raw JSON body 与 `registryGroup=EXECUTOR`；管理端 native `/api/registry*` 不解 `data/content` envelope，对缺失组、key 或 value 会按上游返回 `code=500,msg=Illegal Argument.`，对 JSON 解析或类型错误返回 `code=500,msg=openapi invoke error: <parse error>`，对非 POST 请求返回 `code=500,msg=invalid request, HttpMethod not support.`。Go namespaced `/api/executor/registry*` alias 仍保留 `data/content` envelope 和省略 `registryGroup` 的早期兼容能力，但不再作为 SDK 默认路径。

`Config.AdminURL` 支持逗号分隔多个管理端地址，例如 `http://admin-1:8080,http://admin-2:8080`。所有 admin 方向请求会按配置顺序尝试：传输错误、空响应，以及多 admin 配置下的非成功 `ReturnT.Code` 会继续尝试下一个地址；全部收到非成功业务响应或 remoting 失败响应时返回最后一个 `ReturnT`，单个 AdminURL 的返回行为保持不变。`ExecutorURL` 仍表示单个执行器调用地址；如果未配置 `ExecutorURL` 且 `AdminURL` 是多地址，兼容回退会使用第一个 admin 地址。

`Config.TimeoutSeconds` 对齐上游 `AdminBizClient` / `ExecutorBizClient` 构造器语义，合法范围为 1-10 秒；未设置或超出范围时默认 3 秒。若直接传入 `Config.HTTPClient`，SDK 使用调用方提供的 client，不再覆盖 timeout。直接使用底层 `client.ExecutorClient` / `client.AdminClient` 时，`Timeout` 是原始 `time.Duration`，不会按 1-10 秒夹取；未配置 `Client` 和 `Timeout` 时使用 3 秒默认 timeout，避免裸 `http.DefaultClient` 无限等待。

底层 HTTP client 会按上游 `XxlJobRemotingUtil.postBody` 的规则发送 `application/json;charset=UTF-8`、`XXL-JOB-ACCESS-TOKEN` 和 Keep-Alive 请求头，并对非 200 HTTP 状态、空响应或坏 JSON 生成上游同款 remoting 错误文本。`Run` / `Beat` / `Registry` / `RegistryRemove` / `Callback` / `IdleBeat` / `Kill` 会把这类 remoting 失败封装为 `ReturnT{code=500,msg=...}`；`LogReturn` 会封装为 `LogReturnT{code=500,msg=...}`。Go `error` 只保留给请求构造、序列化或调用方自定义 client 返回的不可恢复错误。

`backend/pkg/client` 现在也按上游角色显式拆分底层调用面：

- `client.AdminClient`：对应上游 `AdminBizClient`，只负责 `/api/registry`、`/api/registryRemove` 和 `/api/callback`。
- `client.ExecutorClient`：对应上游 `ExecutorBizClient`，负责 `/run`、`/beat`、`/idleBeat`、`/kill` 和 `/log`。为兼容旧版 Go 调用方，`ExecutorClient.Registry` / `RegistryRemove` / `Callback` 仍保留为委托到 `AdminClient` 的 alias。

`backend/pkg/executor.SDK` 内部已经使用 `AdminClient` 承担 admin 方向多地址 failover，使用 `ExecutorClient` 承担 executor 方向单地址调用；公共 SDK 方法名保持不变。

`protocol.ReturnT` 和 `protocol.LogReturnT` 都会兼容 v3.4 `Response.data` 与旧 `ReturnT.content` 包装：只返回 `data` 的上游响应会回填到 `Content`，只返回 `content` 的旧响应会回填到 `Data`。`protocol.LogResult` 会自动归一化 `content.logContent/content.isEnd`、`data.logContent/data.isEnd` 和 Go 版扁平 `content/end` 形状，调用方读取 `Content`、`FromLineNum`、`ToLineNum`、`End` 即可。

## 代码位置

- SDK 入口：`backend/pkg/executor`
- 底层 HTTP client：`backend/pkg/client`，其中 `AdminClient` 对应 AdminBiz，`ExecutorClient` 对应 ExecutorBiz
- 共享协议结构：`backend/pkg/protocol`
- 可运行示例：`backend/internal/executor/sample.go`、`backend/cmd/executor-sample`

## 示例

```go
package main

import (
	"log"

	sdk "github.com/qingfang/go-job/backend/pkg/executor"
	"github.com/qingfang/go-job/backend/pkg/protocol"
)

func main() {
	client := sdk.New(sdk.Config{
		AdminURL:    "http://127.0.0.1:8080,http://127.0.0.1:8081",
		ExecutorURL: "http://127.0.0.1:9999",
		Token:       "default_token",
	})

	if _, err := client.Registry(protocol.RegistryParam{
		RegistryGroup: "EXECUTOR",
		RegistryKey:   "demo-executor",
		RegistryValue: "http://127.0.0.1:9999",
	}); err != nil {
		log.Fatal(err)
	}

	if _, err := client.Callback([]protocol.HandleCallbackParam{{
		LogID:      1001,
		HandleCode: 200,
		HandleMsg:  "success",
	}}); err != nil {
		log.Fatal(err)
	}
}
```

## 推荐接入步骤

1. 初始化 SDK client，并配置：
   - `AdminURL`：执行器注册、反注册和 callback 回写的管理端地址；多个地址用英文逗号分隔
   - `ExecutorURL`：本地或远端执行器 `/run`、`/beat`、`/kill`、`/log` 调用地址
   - `Token`
2. 启动时调用 `Register` 或 `Registry`
   - 如果需要长期在线注册，可直接复用 `StartRegistryLoop`
3. 本地暴露 `/run`、`/kill`、`/log`、`/idleBeat`、`/beat`
   - 推荐直接使用 `NewServer(ServerConfig{...})`，传入自己的 `HandlerRegistry` 和可选 `LogStore`
4. 任务执行完成后调用 `Callback`
5. 进程退出前停止续约循环；`StartRegistryLoop` 会在上下文取消后自动反注册当前地址，必要时也可调用 `Unregister` 做显式兜底；管理端仍会依赖注册 TTL 自然摘除异常退出节点

如果只想先完成最小接入，建议优先跑通：

- `Registry`
- `RegistryRemove`
- `Register`
- `Unregister`
- `StartRegistryLoop`
- `Beat`
- `Run`
- `Callback`

再逐步补：

- `Kill`
- `IdleBeat`
- `Log`

## 与 sample executor 的关系

`backend/cmd/executor-sample` 是当前最完整的 Go 接入参考，已经覆盖：

- 自动注册与续约
- 任务执行与回调
- Rolling Log
- 并发阻塞策略
- GLUE 脚本执行
- 优雅停机

### sample executor 当前真实 GLUE / runtime 语义

当前示例执行器会把 `glueType` 视为运行时选择器。脚本型 GLUE 会先把 `TriggerParam.glueSource` 写入 `GO_JOB_EXECUTOR_LOG_DIR/gluesource/{jobId}_{glueUpdatetime}.{suffix}`，清理同一 job 的旧脚本文件，再把脚本文件路径和上游同形参数 `executorParams`、`broadcastIndex`、`broadcastTotal` 传给解释器。`GLUE_GROOVY` 不再当作脚本型 runtime，而是走专门的 Groovy handler runner：通过外部 `groovy` 加载上游默认 Java GLUE 形态的 `IJobHandler` 源码，并提供 `XxlJobHelper` / `XxlJobContext` 兼容桩来执行 `execute()`。

- `GLUE_GROOVY` -> `groovy <runner>.groovy <source>.groovy`，源码需实现上游 `com.xxl.job.core.handler.IJobHandler`
- `GLUE_SHELL` -> `bash <script>.sh <executorParams> <broadcastIndex> <broadcastTotal>`
- `GLUE_PYTHON` -> `python3`
- `GLUE_PYTHON2` -> `python`
- `GLUE_NODEJS` -> `node`
- `GLUE_PHP` -> `php`
- `GLUE_POWERSHELL` -> `powershell`

当前行为边界：

- 如果 `GLUE_GROOVY` 的 `glueSource` 为空，示例执行器会在 `/run` 入队前按上游 `GlueFactory.loadNewInstance` 语义返回业务失败 `>>>>>>>>>>> xxl-glue, loadNewInstance error, instance is null`
- `GLUE_GROOVY` runner 会把触发日志的 `logId`、`logDateTime` 和上游式物理日志文件名传入 `XxlJobContext`，并通过 `XxlJobHelper.getLogId()`、`getLogDateTime()`、`getLogFileName()` 暴露；本地兼容别名 `getJobLogFileName()` 仍保留。`XxlJobContext` 使用 `InheritableThreadLocal`，因此 Groovy handler 内部创建的子线程可继承同一任务上下文。执行前的 `glue.version` banner 也通过 `XxlJobHelper.log(...)` 输出，便于 GLUE 日志路径和 helper 行为贴近上游 v3.4。
- 其他脚本型 GLUE 不再由执行器提前拒绝空源码；它会像上游 `ScriptJobHandler` 一样写出脚本文件并交给解释器执行
- 如果脚本运行时命令不存在，示例执行器会在日志中记录 `<GLUE_TYPE> runtime unavailable: <错误详情>`，callback 使用上游式 `handleCode=500,handleMsg=script exit value(-1) is failed`
- 如果脚本执行失败，callback 使用上游式 `script exit value(<n>) is failed`；脚本 stdout/stderr 会在进程运行期间持续写入 rolling log
- 如果脚本执行成功，callback 使用 `handleCode=200` 且不额外填充 `<GLUE_TYPE> executed` 这类 Go 侧消息
- 如果配置了 `GO_JOB_EXECUTOR_LOG_DIR`，sample executor 会按上游 `yyyy-MM-dd/{logId}.log` 保存执行日志；`/log` 读取时会优先按上游字段 `logDateTim` 查找日期目录，只有它缺失或为 0 时才使用 Go 兼容别名 `logDateTime`，并兼容读取早期 `logId.log` 平铺日志和最新日期目录 fallback；`GO_JOB_EXECUTOR_LOG_RETENTION_DAYS` 默认 30 天，小于 3 天时关闭清理，每天按上游 `JobLogFileCleanThread` 语义删除过期日期目录
- 管理端触发 `/run` 时会把 `xxl_job_log.trigger_time` 派生为 `TriggerParam.logDateTime`，因此同一条触发日志的执行和后续 `/log` 读取会落在同一上游式日期目录；执行器侧不再为外部调用方省略或传 0 的 `logDateTime` 填当前时间，日期目录会直接按请求值计算
- `/run` 入队并真正开始执行后，公共 server 会向执行日志写入上游 `JobThread` 生命周期 banner：`xxl-job job execute start` + `Param`、超时时的 `xxl-job job execute timeout`、取消时的 `JobThread toStop, stopReason:<reason>`，以及结束时的 `xxl-job job execute end(finish)` + `Result: handleCode=..., handleMsg = ...`
- BEAN handler 或执行器内部执行路径发生 panic 时，公共 server 会按上游 `JobThread` 异常分支 recover，写入 `JobThread Exception:<stack>` 与 `xxl-job job execute end(error)` 日志，并通过 callback 返回失败结果，而不是让执行器进程因 goroutine panic 退出
- 已存在的日志文件会按上游 `readLog` 语义返回 `data.isEnd=false`，因为文件仍可能增长；窗口会保留请求里的 `fromLineNum`，`fromLineNum<1` 时从首行开始读取但响应仍返回原值，未读到任何行时 `data.toLineNum=0`，非空 `data.logContent` 会在每行后带换行；如果请求的日志文件和内存日志都不存在，sample executor `/log` 会返回上游式缺失窗口：`data.logContent=readLog fail, logFile not exists`、`data.toLineNum=0`、`data.isEnd=true`
- 如果 `executorTimeout` 超时，示例执行器会主动杀掉脚本进程组，执行日志写入上游 timeout banner，并通过 callback 返回上游式 `handleCode=502,handleMsg=job execute timeout `
- 如果 BEAN handler 返回的 `handleCode <= 0`，公共 server 会按上游 `JobThread` 语义归一化为 `handleCode=500,handleMsg=job handle result lost.`；`handleMsg` 超过 50000 字符时会截断并追加 `...`

这意味着 sample executor 已经是一个可运行的脚本任务参考实现，但它仍不是生产级沙箱，也不会替代业务执行器自己的运行时治理。

如果要在业务项目中落地，通常做法是复用 `backend/pkg/executor.NewServer` 承担执行器 HTTP runtime，再通过 `HandlerRegistry` 注册业务 BEAN handler；需要自定义日志落地时传入自己的 `LogStore`。sample executor 现在只是公共 server 的薄包装，默认注册 `demoJobHandler`、`demoHandler` 和 `sampleHandler` 三个 BEAN handler 名称；未知 `executorHandler` 会在 `/run` 入队前返回 `code=500,msg=job handler [<name>] not found.`，贴近上游 `XxlJobExecutor.loadJobHandler` 语义；重复注册同名 handler 会返回上游式命名冲突错误，避免静默覆盖。Go 版不做 Java 注解反射扫描，但通过 `HandlerLifecycle` 提供显式 init/destroy hook，便于把连接池、客户端或本地资源绑定到执行器 server 生命周期。

当前 sample executor 已经改为直接复用 SDK 的 `StartRegistryLoop` 做自动注册和周期续约；`Register` 提供一次性的标准注册地址上报入口，`Unregister` 提供停机时主动移除注册地址的入口。`StartRegistryLoop` 在上下文取消时也会自动反注册一次，同上游 registry 线程退出后执行 `registryRemove` 的生命周期一致；`registryRemove` 为幂等接口，因此与显式 `Unregister` / `Server.Shutdown` 兜底重复调用不会破坏状态。sample executor 的 `GO_JOB_EXECUTOR_ADDR` 只控制本地监听，`GO_JOB_EXECUTOR_REGISTRY_ADDRESS` 可显式指定注册给 Admin 的地址；未指定时，公共 server 会在 bind 成功后推导上游式 `http://<本机可达IP>:<实际端口>/`。这些接口都不再只是文档约定，而是 Go SDK 当前真实的公共接入面。

当前 sample executor 也已经直接复用 SDK 的 `ParamValue`、`SleepMillisDuration`、`GlueScriptParams`、`IsGlueScript`、`IsGlueGroovy`、`GlueRuntimeSpec`、`CommandForGlueRuntime`、`CommandForGlueScriptFile`、`CommandForGlueGroovyHandler`、`WriteGlueScriptFile`、`LogFilePathWithDate`、`AppendLogFileWithDate`、`ReadLogFileLinesWithDate`、`CallbackLogDir`、`LogWindowFromLines`、`MissingLogWindow`、`HandlerRegistry`、`LogStore`、`NewServer` 和 `Callback`。这意味着示例里的参数解析、BEAN handler 查找、GLUE runtime 映射、上游式脚本/日志文件布局、rolling log 窗口计算规则、执行器 HTTP endpoint runtime 和执行结果回调，已经逐步从 sample 私有实现下沉为 `backend/pkg/executor` 的公共能力。公共 server 在 `Listen` 成功绑定监听地址后启动 executor callback worker、独立 retry worker、注册续约和日志清理，正常 worker drain 无界队列并批量调用管理端 `/api/callback`；直接使用 `App()` 或 worker 未启动时仍同步 fallback。多 Admin 回调失败会逐次写入执行日志，后续 Admin 成功时再写 finish；所有 Admin 回调失败时才会落盘到 `callbacklogs`，后续由独立 retry worker 周期重试。

当前 sample executor 的 `/run` 会先校验 `glueType` 和 BEAN handler，再按上游 JobThread 生命周期入队并立即返回 `code=200,msg=Success`；只有真正开始执行的任务会写入 JobThread start/end 日志，入队前失败不会写生命周期 banner。后台执行结束后，它会把最终 `handleCode/handleMsg` 推入执行器侧 callback 队列，worker 会 drain 当前队列并批量调用管理端 `/api/callback`；同一 `logId` 的重复拒绝只发生在触发仍处于队列期间，任务被 worker 取出开始执行后会释放重复标记，此后相同 `logId` 可再次入队。同一个 job 的 BEAN handler、GLUE 类型或 `glueUpdatetime` 发生变化时，示例执行器会按上游 `ExecutorBizImpl` 语义取消旧 active/queued 状态后重新提交，运行中被取消的旧任务会在执行日志中写入 `JobThread toStop, stopReason:<reason>`。`SERIAL_EXECUTION` 使用内存队列串行执行，`DISCARD_LATER` 在运行或已有队列时拒绝并返回 `block strategy effect：Discard Later`，`COVER_EARLY` 会以 `block strategy effect：Cover Early` 原因取消当前 Job 的 active/queued 状态后重新入队。`/kill` 按上游 `KillParam(jobId)` 做 job 级取消，传入兼容字段 `logId` 时也不会把 kill 范围缩小到单个日志实例；运行中回调 `scheduling center kill job. [job running, killed]`，排队未执行回调 `scheduling center kill job. [job not executed, in the job queue, killed.]`。自然完成后的短期 idle JobThread 保留窗口内，重复 kill 仍返回普通 `Success`；idle 标记过期或从未存在时才返回 v3.4 `data=job thread already killed.`，不再额外返回旧 `content`。`/log` 成功响应现在按 v3.4 `Response<LogResult>` 返回 `data` 和 `msg=Success`，不再输出旧 `content` 镜像或根层日志别名；Go SDK client 仍能读取这些旧形状。执行器 access token 错误时，sample executor 也按上游 embed server 风格返回 HTTP 200 + `code=500,msg=The access token is wrong.`；未知 URI 和非 POST 方法也会返回同一类 HTTP 200 JSON 业务失败体。

当前示例执行器的离线语义是：

- 停机时停止续约循环；续约循环退出会自动调用管理端反注册接口主动移除当前地址注册，`Server.Shutdown` 仍会同步调用一次反注册作为兜底
- 异常退出或网络失败时，已注册节点仍会在 `GO_JOB_EXECUTOR_REGISTRY_TTL_SECONDS` 窗口过后被管理端清理

`/api/registryRemove` 与 `/api/executor/registryRemove` 都是幂等接口，重复调用或目标行已经不存在时仍返回成功，并通过 `data.affected` 暴露实际删除行数。

## 当前边界

- 公共 `Server` 已覆盖执行器 HTTP endpoint、阻塞策略、异步 callback、GLUE 脚本、日志采集、自动注册和优雅停机；业务执行器仍需要自行治理 handler 内部的资源隔离、限流、凭据和运行时安全边界。
- `backend/cmd/executor-sample` 仍是最完整的可运行参考，但运行时主体已经下沉到 `backend/pkg/executor`。
- OpenAPI 已同步声明 admin executor 入口与 sample executor `/beat` `/run` `/kill` `/log` `/idleBeat`。
