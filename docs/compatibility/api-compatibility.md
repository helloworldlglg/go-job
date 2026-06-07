# API 兼容性

## Admin API

| API | 方法 | Go 版路径 | 字段 | 状态 |
| --- | --- | --- | --- | --- |
| 登录 | POST | `/api/auth/login` | `username`, `password`; 响应 `token`, `csrfToken`, `user` | Tested |
| 登出 | POST | `/api/auth/logout` | Cookie / Token；前端退出入口会清理本地 session 并返回登录页 | Tested |
| 当前用户 | GET | `/api/me` | `username`, `role`, `permission`, `csrfToken`, `createdAt`, `updatedAt`；前端认证守卫遇到 401 会清理本地 session 并返回登录页，顶栏会展示角色、权限摘要、CSRF 就绪状态、可复制的 CSRF 摘要与执行器权限名称 + ID | In Progress |
| 用户详情 | GET | `/api/users/{id}` | `id`, `username`, `role`, `permission`, `createdAt`, `updatedAt`；用户编辑弹窗打开前会按 id 拉取最新详情，并展示当前账号概览、角色权限说明、执行器权限名称 + ID、权限摘要与时间信息 | In Progress |
| 用户列表 | GET | `/api/users` | `username`, `role`, `permission`, `createdAt`, `updatedAt`；用户权限页会在主表展示角色账号类型、权限摘要、执行器权限名称 + ID、可访问范围提示与创建/更新时间 | In Progress |
| 保存用户 | POST | `/api/users` | `id`, `username`, `password`, `role`, `permission`；用户权限页提供新增和编辑入口，写请求携带 CSRF；新增成功时 `data.id` 现已回填数据库主键 | In Progress |
| 删除用户 | DELETE | `/api/users/{id}` | `id`；不允许删除当前登录用户，用户权限页提供删除入口，写请求携带 CSRF | In Progress |
| 修改密码 | POST | `/api/profile/password` | `password`；个人信息页提供修改入口，写请求携带 CSRF，并展示当前角色、会话状态、执行器权限摘要、执行器权限名称 + ID、创建/更新时间、CSRF Token 以及顶部会话摘要里的时间/令牌缩略信息 | In Progress |
| 执行器详情 | GET | `/api/job-groups/{id}` | `id`, `appName`, `title`, `addressType`, `addressList`, `registryList`, `createdAt`, `updatedAt`；执行器编辑弹窗打开前会按 id 拉取最新详情，并展示当前节点概览与时间信息 | In Progress |
| 执行器列表 | GET | `/api/job-groups` | `appName`, `title`, `addressType`, `addressList`, `registryList`, `createdAt`, `updatedAt`；执行器管理页会在列表和编辑态都展示在线来源、节点摘要与创建/更新时间，其中主表的地址摘要会同时体现注册/手动地址数量与当前可用来源，编辑弹窗也会补充执行器名称、AppName 和来源统计摘要，创建/更新时间收敛为单列摘要，概览页的在线执行器统计也会按“自动注册优先、手动地址回退”语义区分来源 | In Progress |
| 保存执行器 | POST | `/api/job-groups` | 同上；新增成功时 `data.id` 现已回填数据库主键，便于前端立即进入编辑/详情链路 | In Progress |
| 任务详情 | GET | `/api/jobs/{id}` | XXL-JOB 任务核心字段，包含 `triggerLastTime`, `triggerNextTime`, `createdAt`, `updatedAt`；任务编辑与 GLUE 抽屉打开前都会按 id 拉取最新详情，任务编辑弹窗会展示当前任务概览、执行器名称 + ID、最近调度和下次调度时间 | In Progress |
| 任务列表 | GET | `/api/jobs` | `jobGroup`, `jobDesc`, `scheduleType`, `scheduleConf`, `misfireStrategy`, `executorRouteStrategy`, `executorBlockStrategy`, `executorTimeout`, `executorFailRetryCount`, `glueType`, `childJobId`, `alarmEmail`, `executorHandler`, `triggerLastTime`, `triggerNextTime`, `createdAt`, `updatedAt`；支持按 `jobGroup`, `triggerStatus`, `jobDesc`, `executorHandler`, `author` 搜索，任务列表、手动触发弹窗与 GLUE 抽屉会联动执行器列表把 `jobGroup` 显示为执行器名称 + ID，并在主表把负责人和创建/更新时间收敛为单列摘要，同时展示最近调度与下次调度时间 | In Progress |
| 保存任务 | POST | `/api/jobs` | XXL-JOB 任务核心字段；缺省时补齐 `CRON`、`DO_NOTHING`、`FIRST`、`SERIAL_EXECUTION`、`BEAN`，调度过期策略显式支持 `DO_NOTHING` 与 `FIRE_ONCE_NOW`；任务编辑弹窗与新增弹窗共用同一保存接口，字段覆盖 `executorParam`、`author`、`alarmEmail`、`childJobId`、`executorTimeout`、`executorFailRetryCount`、`scheduleType`、`scheduleConf`、`glueType`，前端高级配置区会直接编辑这些字段并回填到保存请求；新增成功时 `data.id` 现已回填数据库主键；当 `scheduleType=NONE` 时，不再强制要求 `scheduleConf` 非空，可直接保存为仅手动触发任务 | In Progress |
| 读取 GLUE 源码 | GET | `/api/jobs/{id}/glue` | `jobId`, `glueType`, `glueSource`, `glueRemark`, `addTime`, `updateTime`；GLUE 弹窗会展示当前版本时间和首个版本时间，并同步展示失败策略、重试/超时、告警邮箱和最近/下次调度摘要 | In Progress |
| 保存 GLUE 源码 | POST | `/api/jobs/{id}/glue` | `glueType`, `glueSource`, `glueRemark`；按任务保留历史版本 | In Progress |
| GLUE 历史版本 | GET | `/api/jobs/{id}/glue/history` | 最近 20 个 `glueType`, `glueSource`, `glueRemark`, `updateTime` | In Progress |
| 删除任务 | DELETE | `/api/jobs/{id}` | `id`；若当前任务仍被其他任务作为 `childJobId` 引用，则返回 400 并拒绝删除 | In Progress |
| 启动任务 | POST | `/api/jobs/{id}/start` | `id`；同时兼容旧 `/jobinfo/start`，前端列表行内提供确认后启用调度入口 | In Progress |
| 停止任务 | POST | `/api/jobs/{id}/stop` | `id`；同时兼容旧 `/jobinfo/stop`，前端列表行内提供确认后停用调度入口 | In Progress |
| 手动触发 | POST | `/api/jobs/{id}/trigger` | `id`; 可选 `executorParam`、`addressList` 覆盖本次手动触发参数和执行器地址；响应 `logId`, `logIds`, `childLogIds`, `status`, `summary`，其中 `status` 可能为 `triggered`、`handled`、`failed`、`no_executor`、`broadcast_handled`；广播场景会把各分片地址的处理结果摘要回写到相关日志 `handleMsg`，并通过 `summary` 返回给前端；成功后前端会联动刷新日志与运行报表查询，并在单主日志场景直接打开对应 Rolling Log，触发弹窗会展示执行器名称 + ID、路由/阻塞/失败策略、默认参数及当前可用地址来源摘要，支持单次覆盖任务参数与目标地址列表 | In Progress |
| 调度日志 | GET | `/api/logs` | `jobGroup`, `jobId`, `triggerCode`, `handleCode`；支持按 `jobGroup`, `jobId`, `logStatus`, `triggerCode`, `handleCode`, `executorHandler`, `filterTime` 筛选，其中 `logStatus` 兼容上游 `1=成功、2=失败、3=运行中`，`triggerCode` / `handleCode` 允许前端进一步按触发结果和执行结果精确筛选；日志页筛选器使用单个调度时间区间控件组装 `filterTime`，表格会联动执行器列表把 `jobGroup` 显示为执行器名称 + ID，并把触发/执行状态与触发/完成时间合并为扫描友好的摘要列 | In Progress |
| 日志详情 | GET | `/api/logs/{id}` | `id`, `jobGroup`, `jobId`, `executorAddress`, `executorHandler`, `triggerCode`, `handleCode`, `triggerMsg`, `handleMsg`；日志抽屉打开前会按 id 拉取最新详情，并在日志页、概览页、报表页展示执行器名称 + ID，上游调度备注 / 执行备注摘要在概览与报表列表中可直接查看 | In Progress |
| 终止日志 | POST | `/joblog/logKill` | `id` / `logId`；成功后前端会联动刷新日志与运行报表查询 | In Progress |
| 清理日志 | POST | `/joblog/clearLog` | `jobGroup`, `jobId`, `type`；成功后前端会联动刷新日志与运行报表查询，日志页会显式提示清理表单对当前执行器/任务筛选范围的继承语义 | In Progress |
| Rolling Log | GET | `/api/logs/{id}/rolling` | `content`, `fromLineNum`, `toLineNum`, `end`; 可选 `fromLineNum` query | In Progress |
| 运行报表 | GET | `/api/reports` | `data` 保留日报列表，新增 `meta.summary`（运行中/成功/失败/总量/覆盖天数）、`meta.range`（最新/最早报表日）、`meta.latest`（最新日报）；日志创建和执行回调会维护日维度统计，概览页和报表页顶部摘要及日报明细都会同时展示在线执行器总数及自动注册/手动回退来源摘要；报表页顶部 KPI 卡片会补充运行中/成功/失败占比、最新日报分布和最早日报覆盖天数；概览页顶部 KPI 也会补充今日分布占比、任务总数、在线执行器来源和报表覆盖天数摘要；报表页与概览中的日志列表会直接展示调度备注 / 执行备注摘要，并把触发/执行状态、触发/完成时间收敛为扫描友好的摘要列，报表明细中的总量列也会附带运行中/成功/失败分布摘要，Rolling Log 详情会联动执行器列表把 `jobGroup` 显示为执行器名称 + ID | In Progress |
| 系统配置 | GET / POST | `/api/system-config` | 管理员可读取当前 runtime 配置摘要，并将 `executor.token`、scheduler、告警等关键配置项以 `key/value` 形式持久化到数据库；列表中 runtime 项与 database 项现在都会稳定返回 `key/value/source/createdAt/updatedAt` 字段，runtime 项的时间字段为 `null`；保存成功后返回“重启服务后生效”摘要 | In Progress |
| 告警通知 | POST / SMTP | 配置的 `GO_JOB_ALERT_WEBHOOK_URL` / `GO_JOB_ALERT_SMTP_*` | 失败任务的 `jobId`, `jobDesc`, `logId`, `alarmEmails`, `handleCode`, `handleMsg`；邮件主题和 HTML 正文包含任务、日志和失败原因；`GO_JOB_ALERT_RETRY_COUNT` 控制失败重试次数 | In Progress |

## 上游旧路径别名

Go 版保留现代 `/api/*` 作为前端主路径，同时补齐第一批上游 Admin 旧路径别名，便于旧脚本或迁移验证直接命中现有处理器：

| 上游旧路径 | Go 版处理 |
| --- | --- |
| `POST /auth/doLogin` | 登录，兼容表单字段 `userName` / `password` |
| `POST /auth/logout` | 登出 |
| `GET/POST /jobgroup/pageList` | 执行器列表；支持 `start`, `length`, `appname` / `appName`, `title`，并返回上游 DataTables 风格 `recordsTotal`, `recordsFiltered`, `data` |
| `GET/POST /jobgroup/loadById` | 按 `id` 读取执行器；响应同时包含 `data` 和上游风格 `content` |
| `POST /jobgroup/save`、`POST /jobgroup/update`、`POST /jobgroup/remove` | 执行器保存、更新、删除；若该执行器下仍有关联任务，则删除返回 400 |
| `GET/POST /jobinfo/pageList` | 任务列表；支持 `start`, `length`, `jobGroup`, `triggerStatus`, `jobDesc`, `executorHandler`, `author` 筛选，并返回上游 DataTables 风格 `recordsTotal`, `recordsFiltered`, `data` |
| `POST /jobinfo/add`、`POST /jobinfo/update`、`POST /jobinfo/remove` | 任务新增、更新、删除；若该任务仍被其他任务作为子任务引用，则删除返回 400 |
| `POST /jobinfo/start`、`POST /jobinfo/stop`、`POST /jobinfo/trigger` | 任务启停和手动触发；`id` 可来自 JSON、form 或 query |
| `GET/POST /jobinfo/nextTriggerTime` | 按 `scheduleType` / `scheduleConf` 返回后续 5 个调度时间；响应同时包含 `data` 和上游风格 `content` |
| `GET/POST /joblog/pageList`、`GET/POST /joblog/logDetailCat` | 调度日志列表和 Rolling Log；`pageList` 支持 `start`, `length`, `jobGroup`, `jobId`, `logStatus`, `triggerCode`, `handleCode`, `executorHandler`, `filterTime`，并返回上游 DataTables 风格 `recordsTotal`, `recordsFiltered`, `data`；`logId` 可来自 JSON、form 或 query |
| `POST /joblog/logKill`、`POST /joblog/clearLog` | 终止执行器任务并清理日志；`clearLog` 支持上游 `type=1..9` 清理类型，无效类型和按任务清理边界已集成测试 |
| `GET/POST /chartInfo` | 运行报表 |
| `GET/POST /user/pageList`、`POST /user/add`、`POST /user/update`、`POST /user/remove` | 用户列表、新增、更新、删除；`pageList` 支持 `start`, `length`, `username`, `role`，并返回上游 DataTables 风格 `recordsTotal`, `recordsFiltered`, `data` |
| `POST /jobcode/save` | GLUE 源码保存；`id` / `jobId` 可来自 JSON、form 或 query |

## Executor / Registry / Callback API

| API | 方法 | Go 版路径 | 请求字段 | 响应字段 | 状态 |
| --- | --- | --- | --- | --- | --- |
| Registry | POST | `/api/executor/registry` | `registryGroup?`, `registryKey`, `registryValue`；若传 `registryGroup` 必须为 `EXECUTOR` | `code`, `msg`，并补 `data.success/data.summary` 与 `content` 摘要；管理端执行器列表聚合在线地址 | In Progress |
| Callback | POST | `/api/executor/callback` | JSON 数组：`logId`, `handleCode`, `handleMsg`，兼容 `logDateTim` / `logDateTime` | `code`, `msg`，并补 `data.success/data.summary/data.count` 与 `content` 摘要；写回 `xxl_job_log.handle_code/handle_msg` | In Progress |
| Beat | POST | `/api/executor/beat` | 无 | `code`, `msg`，并补 `data.success/data.summary` 与 `content` 摘要；示例执行器返回 `success`，管理端 `FAILOVER` 路由据此探测健康节点 | In Progress |
| IdleBeat | POST | sample `/idleBeat` | `jobId`，可选 `logId` 精确定位当前触发实例 | `code`, `msg`；空闲返回 `200/success`，运行中返回 `500/job is running`，供 `BUSYOVER` 路由探测空闲节点 | In Progress |
| Run | POST | sample `/run` | `TriggerParam` | `code`, `msg` | In Progress |
| Kill | POST | sample `/kill` | `jobId`，可选 `logId` 精确定位当前触发实例 | `code`, `msg`；运行中 Job 会被取消，空闲 Job 返回失败 | In Progress |
| Log | POST | sample `/log` | `logId`, `fromLineNum`，兼容 `logDateTim` / `logDateTime` | `code`, `content`, `fromLineNum`, `toLineNum`, `end` | In Progress |

## 错误码与鉴权

- 成功响应：`code=200`。
- 未认证：HTTP 401，业务 `code=401`。
- 请求错误：HTTP 400，业务 `code=400`。
- Admin 鉴权：JWT Bearer、`go_job_token` HttpOnly Cookie，或 SSE 等受限场景下的 `?token=` query 参数。
- Admin 写保护：登录后不安全方法 `POST`、`PUT`、`PATCH`、`DELETE` 必须携带与 JWT claim 匹配的 `X-CSRF-Token`；登录和 `/api/me` 响应提供当前 token 对应的 CSRF token。
- 系统配置：`GET /api/system-config` 会同时回显 runtime 生效值与数据库中保存的配置项；当前 runtime 项与 database 项都会稳定返回 `key/value/source/createdAt/updatedAt`，其中 runtime 项时间字段为 `null`。当同一个 key 已被保存到数据库时，列表会并存两条记录：一条 `source=runtime` 表示当前运行参数，一条 `source=database` 表示保存值，因此“保存成功，重启后生效”的语义会直接反映在列表上。`POST /api/system-config` 当前支持 `executor.token`、`executor.registryTTLSeconds`、scheduler、alert 相关 key，数据库保存项作为管理端配置资产留存，需重启服务才会真正生效到 runtime。
- Admin 授权：`role=1` 为管理员；普通用户访问 `/api/users` 和执行器写操作返回 403；普通用户的执行器和任务列表按 JWT `permission` 中的执行器 ID 过滤；任务写操作和触发操作按任务所属执行器校验。
- 前端权限收口：`RequireAuth` 会在无 token 或 `/api/me` 返回错误时清空本地会话并跳回 `/login`；`RequireAdmin` 会拦截非管理员路由；布局菜单仅管理员显示“用户权限”，并展示当前角色、执行器权限范围和 CSRF 状态。
- Executor 鉴权：`XXL-JOB-ACCESS-TOKEN`，兼容 `X-Executor-Token`。
- 创建返回值：`POST /api/users`、`POST /api/job-groups` 与 `POST /api/jobs` 在新增成功时，当前都会把数据库实际主键回填到 `data.id`，避免新增后必须依赖列表回查主键。
- 手动任务保存：`POST /api/jobs` 在 `scheduleType=NONE` 时不再强制要求 `scheduleConf` 非空，因此可以直接创建仅手动触发、不参与周期调度的任务。
- 执行器注册：`/api/executor/registry` 会写入 `xxl_job_registry`，执行器列表按 `GO_JOB_EXECUTOR_REGISTRY_TTL_SECONDS` 返回在线地址，默认 90 秒；scheduler tick 会按同一 TTL 清理过期注册项。示例执行器现已支持读取 `GO_JOB_ADMIN_URL` 并按 `GO_JOB_EXECUTOR_REGISTRY_INTERVAL` 定时向该接口自动注册和续约地址。2026-06-07 本地继续联调时确认，SQLite runtime 下的主要阻塞来自 scheduler 默认开启后持续扫库/清理注册表造成的锁竞争；本轮已在 `backend/internal/db/db.go` 加入 `PRAGMA journal_mode=WAL` 与 `PRAGMA synchronous=NORMAL` 缓和锁竞争，并把 `GO_JOB_SCHEDULER_ENABLED` 默认值调整为关闭、需要时显式开启，随后 `/api/auth/login` 与 `/api/executor/registry` 在文件型 SQLite runtime 下恢复稳定可用。
- 执行器回调：`/api/executor/callback` 接收 XXL-JOB 执行器回调数组，按 `logId` 更新日志 `handleCode` / `handleMsg`，空数组和无效 `logId` 返回 400，缺少执行器 token 返回 401；管理端以 HTTP 回调批次异步收敛执行结果，不阻塞调度扫描主循环。
- 手动触发和初版周期触发：Go 版会选择执行器地址，写入 `xxl_job_log`，调用执行器 `/run`，并将返回码和消息写回 handle 结果；手动触发接口当前会先返回 `logId` 与运行中状态窗口，再在后台继续执行，便于后续 `kill` / Rolling Log / 报表链路观察运行中日志；`/run` 请求会传递 `executorBlockStrategy`、`executorTimeout`、`glueType` 等任务配置；`executorFailRetryCount` 会驱动失败重试，父任务最终成功后会按 `childJobId` 创建并触发子任务日志，并把“子任务触发结果”摘要回写到父日志 `handleMsg`；执行器地址支持手动地址列表和在线注册地址列表，当前在 `addressType=1` 的手动地址模式下会优先使用 `addressList`，不再被 `registryList` 覆盖；路由策略已覆盖 `FIRST`、`LAST`、`ROUND`、`RANDOM`、`CONSISTENT_HASH`、`LEAST_FREQUENTLY_USED`、`LEAST_RECENTLY_USED`、`FAILOVER`、`BUSYOVER` 和 `SHARDING_BROADCAST`，其中 `LEAST_FREQUENTLY_USED` 会优先选择当前任务历史触发次数最少的地址，`LEAST_RECENTLY_USED` 会优先选择当前任务最久未被触发的地址，`FAILOVER` 会调用 `/beat` 选择健康节点，`BUSYOVER` 会调用 `/idleBeat` 选择空闲节点，广播会生成多条日志并传递 `broadcastIndex` / `broadcastTotal`；在广播场景下，手动地址列表中的重复地址当前不会再被去重，能够保留期望的分片数量；示例执行器已按 `SERIAL_EXECUTION`、`DISCARD_LATER`、`COVER_EARLY` 处理同一 Job 的并发 `/run`，`idleBeat` 现在也会按“节点上存在任意运行中任务即返回 busy”的语义报告忙碌状态，因此 `BUSYOVER` 在真实链路中已能跳过被占用节点；为验证管理端失败重试主链，sample executor 还支持仅用于样例环境的 `executorParams=failOnceKey=<key>` 语义，同一 key 第一次执行失败、后续恢复成功；管理端调用执行器 `/run` 时的 HTTP 请求超时当前由 `GO_JOB_EXECUTOR_RUN_REQUEST_TIMEOUT_SECONDS` 控制，默认 30 秒；若任务自身 `executorTimeout` 更大，请求超时会至少覆盖该任务超时时间并额外预留 2 秒收口；管理端 scheduler 在 `backend/internal/admin/app.go` 启动时按配置自动启用，使用 1 秒 tick 扫描到期任务、回收过期注册项，并以 goroutine 异步触发任务；当前扫描前会通过 `xxl_job_lock` 上的 `schedule_scan` 行锁实现单实例 DB 锁竞争，未获取到锁的实例仅消费本地延迟队列；调度命中的任务会先进入内存最小堆维护的延迟队列，再由 dispatcher 按到期时间和并发槽位异步派发；这套锁竞争使多 Admin 实例场景下只有一个实例执行调度扫描，避免重复触发，同时在单实例场景下仍保持唯一调度者语义；scheduler 对调度过期策略显式支持 `DO_NOTHING` 跳过补触发，以及 `FIRE_ONCE_NOW` 立即补一次触发；当前 scheduler 覆盖 `FIX_RATE`、`FIX_DELAY` 秒级间隔，以及 6/7 字段 CRON 中的 `*`、`?`、列表、范围、步长、月/星期英文别名、日字段月末 `L`、最近工作日 `W`、第 N 个星期几 `#`、月末工作日 `LW`、星期字段最后一个星期几 `xL`，并在未配置 Quartz Calendar 时将 `C` 降级为对应基准日/星期/月值；定时触发通过 `GO_JOB_SCHEDULER_MAX_CONCURRENT_TRIGGERS` 限制后台并发，默认 8，达到上限时保留未派发的到期任务等待后续 tick，这一有界并发通道构成当前 Go worker pool 隔离，也为高并发触发提供背压。
- GLUE 源码：`/api/jobs/{id}/glue` 会保存 `xxl_job_log_glue` 历史版本并读取最新版本，`/api/jobs/{id}/glue/history` 返回最近版本；触发任务时会把最新 `glueSource` 和 `glueUpdatetime` 下发给执行器。前端任务页已提供 GLUE 源码保存和历史回填入口；示例执行器已按 GLUE 类型执行脚本源码并采集输出，当前脚本运行时已覆盖 `GLUE_GROOVY`、`GLUE_SHELL`、`GLUE_PYTHON`、`GLUE_PYTHON2`、`GLUE_NODEJS`、`GLUE_PHP`、`GLUE_POWERSHELL`，执行前会校验解释器可用，并用 `executorTimeout` 约束脚本执行上下文。生产级脚本运行沙箱、完整依赖探测、全语言环境矩阵和上游 golden 行为对照仍待补。
- 在线脚本与执行日志链路：当前后端已经打通 GLUE 在线编辑、历史版本读取、最新版本触发下发、执行器脚本输出采集、`/api/logs/{id}` 日志详情、`/api/logs/{id}/rolling` 增量日志窗口、`/api/logs/{id}/stream` SSE 持续拉取、`/joblog/logKill` 远程终止和 `xxl_job_log` 列表/筛选查询。脚本运行超时由 `executorTimeout` 驱动 `context.WithTimeout`，脚本终止通过执行器 `/kill` 和进程组取消收口；历史版本回填、版本列表、日志入口与滚动日志主链均已具备后端承载能力，当前剩余缺口主要在前端细节和更严格的生产级脚本安全边界。
- Go executor SDK：`backend/pkg/executor` 已把 `registry`、`callback`、`beat`、`idleBeat`、`run`、`kill`、`log` 收敛为可复用的 Go SDK 入口；底层 HTTP 实现位于 `backend/pkg/client`，协议结构位于 `backend/pkg/protocol`，可直接复用到第三方 Go 执行器或 sidecar 中。
- Rolling Log：如果日志存在 `executor_address`，优先调用执行器 `/log` 拉取远程日志并传递 `logId`、`fromLineNum`，同时兼容 `logDateTim` / `logDateTime`；示例执行器会按 `fromLineNum` 返回稳定行号窗口和 `end`，并可通过 `GO_JOB_EXECUTOR_LOG_DIR` 把日志按 `logId.log` 落盘后在重启后继续读取；执行器不可用或本地无执行器地址时会回退到 trigger/handle 文本组成的本地行窗口，并保持同样的 `fromLineNum` / `toLineNum` / `end` 语义。
- 运行报表：创建触发日志时增加当日 `running_count`，执行器返回或 callback 更新 `handleCode` 后会把该日志从 running 移入成功或失败计数，重复回调会按旧状态修正统计。
- 告警通知：任务配置了 `alarmEmail` 且服务端配置 `GO_JOB_ALERT_WEBHOOK_URL` 时，手动或调度触发失败会向 webhook 投递 JSON 告警；配置 `GO_JOB_ALERT_SMTP_HOST` 和 `GO_JOB_ALERT_SMTP_FROM` 时会按告警邮箱发送 HTML 失败邮件，正文包含任务、日志、执行器地址和失败原因。`GO_JOB_ALERT_RETRY_COUNT` 可配置 webhook 非 2xx / 发送错误和 SMTP 发送错误后的重试次数；`POST /api/alerts/test` 当前也会沿用正式 webhook/dingtalk/wecom 发送逻辑，并把结果写入 `alert_history`，因此可直接通过 `GET /api/alerts` 回读测试告警历史；上游邮件 golden 行为对照仍待补。
- 优雅停机：`backend/cmd/admin/main.go` 与 `backend/cmd/executor-sample/main.go` 已监听 `SIGINT` / `SIGTERM`，通过 `app.Shutdown()` 与 `srv.Shutdown()` 触发 Fiber 停机；管理端停机时会同步停止 scheduler tick，示例执行器停机时会停止注册续约循环。

## 兼容性差异

## 当前实测样本

基于 2026-06-07 本地运行中的 Go 版实例，已完成以下最小只读样本验证：

- `POST /api/auth/login`：返回 `token`、`csrfToken`、`user`
- `GET /api/me`：Bearer token 下返回 `username`、`role`、`permission`、`csrfToken`、`createdAt`、`updatedAt`
- `GET /api/job-groups`：空库返回 `code=200`，`data=[]`
- `GET /api/jobs`：空库返回 `code=200`，`data=[]`
- `GET /api/logs`：空库返回 `code=200`，`data=[]`
- `GET /api/alerts`：空库返回 `code=200`，`data=[]`
- `GET /api/reports`：空库返回 `code=200`，`data=[]`，并包含稳定的 `meta.summary` / `meta.range` / `meta.latest`；其中 `meta.latest=null`，`meta.range.latestTriggerDay=null`，`meta.range.earliestTriggerDay=null`

- 当前这批实测只证明 Go 版基础接口可运行，不构成与上游 XXL-JOB 的逐项 golden 对照结论。

- Go 版 API 目前使用 `/api/*` REST 命名，已补第一批上游 Admin 旧路径别名，并补充 `/jobinfo/nextTriggerTime` 调度预览、`/jobgroup/loadById` 执行器读取和日志列表筛选、终止、清理旧路径；旧 Admin 读取接口中的任务详情、GLUE 当前版本/历史、日志详情也开始回填 `content`，执行器协议成功响应与旧 Admin 写接口中的登出、GLUE 保存、启停任务、手动触发、日志终止/清理成功响应也统一补充 `msg` 与 `content` 摘要，便于旧页面脚本继续直接消费上游风格 envelope；上游响应 envelope golden 和更多页面级旧流程对照仍待补。
- 错误消息优先中文，需继续与上游 i18n key 对照。
- OpenAPI 现已覆盖现代 `/healthz`、`/readyz`、`/api/auth/*`、`/api/me`、`/api/users*`、`/api/profile/password`、`/api/job-groups*`、`/api/jobs*`、`/api/logs*`、`/api/reports`、`/api/system-config`、`/api/executor/{registry,callback,beat}` 以及 sample executor `/idleBeat`、`/run`、`/kill`、`/log`。旧 Admin 兼容别名仍以本节“上游旧路径别名”为准。
