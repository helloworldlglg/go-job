# Golden Test Report

## 基线

- 上游只读参考目录：`/Users/qingfang/Workspace/coding/github/xxl-job`
- 本地可验证 tag：`v3.2.0`
- 本地可验证 commit：`cfcd29390179b2d6add8226a8c5b928b3167e5d8`
- Go 版仓库：`/Users/qingfang/Workspace/coding/github/go-job`

## 当前状态

本文件当前只作为 golden 对比报告骨架存在，记录对比范围和未完成项。

当前阶段尚未完成以下强证据动作：

1. 启动上游 XXL-JOB 对照实例。
2. 启动 Go 版实现并与上游并行运行。
3. 对同一批 API 请求做逐项实测对比。
4. 对同一批调度场景做逐项实测对比。
5. 对同一批前端流程做逐项实测对比。

因此，本文件目前不能给出已验证通过的 golden 结论，也不能支撑兼容性百分比结论。

## 已完成的 Go 版实测样本

实测时间：2026-06-07

运行中的 Go 版实例：

- Admin: `http://127.0.0.1:8080`
- Executor sample: `http://127.0.0.1:9999`

已完成的 Go 版接口样本验证：

1. `GET /healthz`
   - 返回 HTTP 200
   - 响应：`{"code":200,"data":"ok"}`
2. `GET /readyz`
   - 返回 HTTP 200
   - 响应：`{"code":200,"data":"ready"}`
3. `POST /api/auth/login`
   - 返回 HTTP 200
   - 响应包含 `token`、`csrfToken`、`user`
4. `GET /api/me`
   - 使用 Bearer token 返回 HTTP 200
   - 响应包含 `username`、`role`、`permission`、`csrfToken`
5. `GET /api/job-groups`
   - 使用 Bearer token 返回 HTTP 200
   - 当前空库响应为 `{"code":200,"data":null}`
6. `GET /api/jobs`
   - 使用 Bearer token 返回 HTTP 200
   - 当前空库响应为 `{"code":200,"data":null}`
7. `GET /api/logs`
   - 使用 Bearer token 返回 HTTP 200
   - 当前空库响应为 `{"code":200,"data":null}`
8. `GET /api/reports`
   - 使用 Bearer token 返回 HTTP 200
   - 当前空库响应包含 `meta.summary`、`meta.range`、`meta.latest`

这些样本可证明 Go 版运行实例已经具备基础认证、健康检查和空数据只读接口行为。

## 已完成的 Go 版调度链路样本

实测时间：2026-06-07

运行命令：

```bash
GO_JOB_HTTP_ADDR=:8080 GO_JOB_DATABASE_DSN='file:go-job-runtime?mode=memory&cache=shared' GO_JOB_ADMIN_USER=admin GO_JOB_ADMIN_PASSWORD=admin123 GO_JOB_EXECUTOR_TOKEN=default_token go run ./cmd/admin

GO_JOB_EXECUTOR_ADDR=:9999 GO_JOB_ADMIN_URL='http://127.0.0.1:8080' GO_JOB_EXECUTOR_TOKEN=default_token GO_JOB_EXECUTOR_APP_NAME=go-job-executor-sample GO_JOB_EXECUTOR_REGISTRY_INTERVAL=5s go run ./cmd/executor-sample
```

实测步骤与结果：

1. 创建执行器组
   - `appName=go-job-executor-sample`
   - 查询 `GET /api/job-groups` 返回 `registryList=http://127.0.0.1:9999`
2. 创建任务
   - `jobDesc=runtime scenario success job`
   - `scheduleType=CRON`
   - `scheduleConf=0/30 * * * * ?`
   - `executorHandler=demoJobHandler`
   - `executorParam=from-runtime-check-success`
3. 手动触发
   - `POST /api/jobs/1/trigger`
   - 返回 `code=200`
   - 返回 `logId=1`
   - 返回 `status=handled`
4. 查询日志详情
   - `GET /api/logs/1`
   - `executorAddress=http://127.0.0.1:9999`
   - `triggerCode=200`
   - `handleCode=200`
   - `handleMsg=第1次执行成功: sample handler executed`
5. 查询 Rolling Log
   - `GET /api/logs/1/rolling?fromLineNum=1`
   - 返回两行日志：
     - `sample handler start`
     - `sample handler executed`
6. 查询报表
   - `GET /api/reports`
   - 当日报表 `sucCount=1`
   - `failCount=0`
   - `runningCount=0`

该样本目前已经直接证明以下后端主链行为存在且可运行：

1. 执行器自动注册会被 Admin 读取并映射到执行器组在线地址。
2. Admin 手动触发会把请求路由到可用执行器地址。
3. 触发日志会写入 `xxl_job_log` 并在完成后更新 `handleCode/handleMsg`。
4. Rolling Log 会从执行器读取实际输出内容。
5. 日报统计会按成功结果累计。

## 当前调度场景对比结论

基于 2026-06-07 本地 Go 版实测，当前已拿到以下强证据：

- 触发时间：手动触发会立即创建日志并写入 `triggerTime`
- 执行器选择：自动注册地址 `http://127.0.0.1:9999` 可被选择并回写到日志 `executorAddress`
- 日志状态：成功链路下 `triggerCode=200`、`handleCode=200`
- 失败链路：在无可用执行器地址时会返回 `status=no_executor`，并写入 `handleCode=500`

当前仍未完成强证据对照的项目：

- 失败重试行为
- 阻塞策略差异
- 分片广播参数
- 与上游 XXL-JOB 对同一场景的逐项并排对照

因此，当前可以确认 Go 版后端基础调度链路已经跑通，但还不能宣称全部高级调度策略已经完成 golden 对比。

## 当前前端流程结果对比结论

基于 2026-06-07 当前仓库前端路由、页面实现和同机 Admin/Executor 运行时接口结果，可确认以下流程主链已经具备对等功能结果：

1. 登录
   - 页面：`frontend/src/pages/LoginPage.tsx`
   - 路由：`/login`
   - 实测后端：`POST /api/auth/login` 返回 token，`GET /api/me` 返回当前用户与 csrfToken
2. 创建任务
   - 页面：`frontend/src/pages/JobsPage.tsx`
   - 实测后端：`POST /api/jobs` 返回 `任务已创建`
3. 启停任务
   - 页面：`frontend/src/pages/JobsPage.tsx`
   - 实测后端：
     - `POST /api/jobs/2/start` 返回 `任务已启动`
     - `POST /api/jobs/2/stop` 返回 `任务已停止`
4. 手动触发
   - 页面：`frontend/src/pages/JobsPage.tsx`
   - 实测后端：`POST /api/jobs/2/trigger` 返回 `status=handled`，并产生日志 `logId=2`
5. 查看日志
   - 页面：`frontend/src/pages/LogsPage.tsx`
   - 实测后端：
     - `GET /api/logs/2` 返回 `handleCode=200`
     - `executorAddress=http://127.0.0.1:9999`
     - `handleMsg=第1次执行成功: sample handler executed`
6. 查看报表
   - 页面：`frontend/src/pages/ReportsPage.tsx`
   - 实测后端：`GET /api/reports` 返回当日 `sucCount=2`
7. 管理执行器
   - 页面：`frontend/src/pages/JobGroupsPage.tsx`
   - 实测后端：`GET /api/job-groups` 返回执行器组及 `registryList=http://127.0.0.1:9999`
8. 管理用户权限
   - 页面：`frontend/src/pages/UsersPage.tsx`
   - 路由守卫：`frontend/src/components/RequireAuth.tsx` 逻辑位于 `RequireAuth.tsx`
   - 实测后端：`GET /api/users` 返回管理员用户列表

当前前端路由覆盖如下：

- `/login`
- `/`
- `/job-groups`
- `/jobs`
- `/logs`
- `/reports`
- `/profile`
- `/users`

对应入口定义位于 `frontend/src/main.tsx`，并通过 `RequireAuth` / `RequireAdmin` 保护受限页面。

结论：

- 当前 Go 版前端已覆盖目标清单中的登录、创建任务、启停任务、手动触发、查看日志、查看报表、管理执行器、管理用户权限 8 条主流程。
- 本轮证据证明的是“功能结果链路存在且前后端已对接”，不是逐像素 UI 对照，也不是完整 E2E 自动化结论。

## 当前命令级实测结论

基于 2026-06-07 本地运行实例，已直接执行并确认以下命令通过：

1. Admin 健康检查
   - `curl -s http://127.0.0.1:8080/healthz`
   - 返回：`{"code":200,"data":"ok"}`
2. Admin 就绪检查
   - `curl -s http://127.0.0.1:8080/readyz`
   - 返回：`{"code":200,"data":"ready"}`
3. 示例执行器心跳
   - `curl -s -X POST http://127.0.0.1:9999/beat -H 'XXL-JOB-ACCESS-TOKEN: default_token' -H 'Content-Type: application/json' -d '{}'`
   - 返回：`{"code":200,"msg":"success"}`
4. Admin 登录与会话读取
   - `POST /api/auth/login`
   - `GET /api/me`
   - 已返回 token、csrfToken、当前管理员信息
5. Admin 主读取链路
   - `GET /api/job-groups`
   - `GET /api/jobs`
   - `GET /api/logs`
   - `GET /api/reports`
   - 均返回 `code=200`
6. 示例执行器运行命令
   - `POST http://127.0.0.1:9999/run`
   - 返回：`{"code":200,"msg":"sample handler executed"}`
7. 示例执行器日志读取
   - `POST http://127.0.0.1:9999/log`
   - 返回两行实际输出：
     - `sample handler start`
     - `sample handler executed`
8. 示例执行器空闲探测
   - `POST http://127.0.0.1:9999/idleBeat`
   - 返回：`{"code":200,"msg":"success"}`

因此，当前可以确认与主链相关的最小运行命令已经具备直接通过证据，包括：

- Admin 启动后的健康 / 就绪命令
- 登录与核心只读 API 命令
- 示例执行器协议命令 `beat` / `run` / `log` / `idleBeat`

## 已有间接证据

- API 字段与旧路径兼容说明：`docs/compatibility/api-compatibility.md`
- 数据库结构兼容说明：`docs/compatibility/db-compatibility.md`
- 功能矩阵：`docs/compatibility/xxl-job-feature-matrix.md`
- 已知差异：`docs/compatibility/known-differences.md`
- 上游基线：`docs/compatibility/upstream-baseline.md`

## 计划对比范围

### API

- 登录 / 登出 / 当前用户
- 执行器 CRUD
- 任务 CRUD
- 调度时间预览
- 手动触发
- GLUE 读取 / 保存 / 历史
- 日志列表 / 明细 / Rolling Log / 终止 / 清理
- 报表
- 执行器协议：registry / callback / beat / idleBeat / run / kill / log

### 调度场景

- 单机串行
- 丢弃后续调度
- 覆盖之前调度
- 超时终止
- 失败重试
- 分片广播
- FAILOVER
- BUSYOVER

### 前端流程

- 登录
- 创建任务
- 启停任务
- 手动触发
- 查看日志
- 查看报表
- 管理执行器
- 管理用户权限

## 未完成项

- 真实运行日志与命令输出尚未补入。
- 真实 golden 差异结论尚未补入。
- 通过 / 未通过 / 部分通过结论尚未补入。
