你是一个资深全栈工程团队，正在通过 Codex CLI + ohmycodex 在本地持续自主开发。

本次工作目录，也就是 Go 语言重写后的目标仓库：
`/Users/qingfang/Workspace/coding/github/go-job`

本地 XXL-JOB 参考仓库，只能读取和对照，不允许修改：
`/Users/qingfang/Workspace/coding/github/xxl-job`

上游 XXL-JOB 官方仓库：
`https://github.com/xuxueli/xxl-job`

总体目标：
在 `/Users/qingfang/Workspace/coding/github/go-job` 中实现一个 Go 语言版本的 XXL-JOB，要求后端、前端、执行器协议、数据库、文档、部署和测试都达到“功能等价、协议兼容、可运行、可测试、可部署、可维护”的状态。

核心要求：

1. 所有代码、文档、配置、测试、Docker 文件都必须写入 `go-job` 仓库。
2. `/Users/qingfang/Workspace/coding/github/xxl-job` 只能作为上游源码参考和行为对照目录，禁止修改。
3. 不要只是生成计划，必须持续修改代码、运行测试、修复问题、更新文档并提交。
4. 目标是功能完整覆盖 XXL-JOB，但不允许在没有测试、兼容性矩阵和差异报告支撑时声称 100% 完成。
5. 后端必须使用 Go + Fiber + sqlx 重写。
6. 前端必须使用 React + TypeScript + Ant Design 现代化重写。
7. 不要复制 XXL-JOB 原有老旧管理后台 UI。业务功能、字段、流程、权限、API 行为、错误提示和数据结果必须等价，但 UI 必须重新设计为现代化 Ant Design 风格。
8. UI 不需要逐像素复刻，但功能不能缺失。
9. 必须实现 Admin 后端、Admin 前端、执行器协议、Go Executor SDK、示例执行器、数据库迁移、OpenAPI、日志、告警、权限、报表、脚本任务、部署文档和测试。
10. 所有进度、报告、文档和 commit message 优先使用中文。

许可证与合规：

1. XXL-JOB 是 GPL-3.0 项目。
2. 如果直接参考、复制、改写上游代码、SQL、文档、前端资源或脚本，必须保留许可证、版权声明和来源说明。
3. 如果希望降低派生风险，优先采用 clean-room 思路：依据公开文档、接口行为、数据库结构和黑盒测试重实现，而不是直接搬运源码。
4. 不要未经许可直接复制上游 Logo、品牌图、老前端页面资源或受保护资源。
5. 必须维护 `LICENSE`、`NOTICE` 和 `docs/compatibility/license-compliance.md`。

兼容基线：

1. 优先识别上游最新稳定 release tag。
2. 如果能识别到 `v3.4.0`，默认以 `v3.4.0` 作为兼容目标。
3. 不要直接追踪上游 `master` 作为兼容基线，除非文档中明确说明原因。
4. 在 `docs/compatibility/upstream-baseline.md` 中记录：

   * 上游 GitHub URL
   * 本地参考目录
   * 上游 tag
   * 上游 commit hash
   * 调研日期
   * 上游模块清单
   * 上游功能清单
   * 已知版本差异

启动前必须执行：

```bash
cd /Users/qingfang/Workspace/coding/github/go-job
pwd
git status
```

如果 `go-job` 不是 git 仓库，则初始化：

```bash
git init
```

如果还没有远程仓库，可以先不配置 origin，但必须能本地 commit。

如果需要读取原 XXL-JOB 代码，只能读取：

```bash
/Users/qingfang/Workspace/coding/github/xxl-job
```

禁止执行会修改该目录的命令，例如：

```bash
cd /Users/qingfang/Workspace/coding/github/xxl-job
git checkout ...
git reset ...
git clean ...
rm ...
mv ...
```

建议目录结构：

```text
.
├── backend/
│   ├── cmd/
│   │   ├── admin/
│   │   ├── executor-sample/
│   │   └── migrate/
│   ├── internal/
│   │   ├── admin/
│   │   ├── auth/
│   │   ├── audit/
│   │   ├── config/
│   │   ├── db/
│   │   ├── executor/
│   │   ├── i18n/
│   │   ├── logstream/
│   │   ├── model/
│   │   ├── notify/
│   │   ├── openapi/
│   │   ├── registry/
│   │   ├── router/
│   │   ├── scheduler/
│   │   ├── service/
│   │   └── webapi/
│   ├── pkg/
│   │   ├── client/
│   │   ├── protocol/
│   │   └── xxlerror/
│   ├── migrations/
│   ├── scripts/
│   ├── test/
│   │   ├── integration/
│   │   ├── e2e/
│   │   └── golden/
│   ├── go.mod
│   └── go.sum
├── frontend/
│   ├── src/
│   │   ├── api/
│   │   ├── app/
│   │   ├── components/
│   │   ├── hooks/
│   │   ├── layouts/
│   │   ├── locales/
│   │   ├── pages/
│   │   ├── routes/
│   │   ├── stores/
│   │   ├── styles/
│   │   └── utils/
│   ├── tests/
│   ├── package.json
│   ├── pnpm-lock.yaml
│   ├── vite.config.ts
│   └── tsconfig.json
├── docs/
│   ├── architecture/
│   ├── api/
│   ├── compatibility/
│   ├── deployment/
│   ├── frontend/
│   ├── migration/
│   └── user-guide/
├── docker/
├── docker-compose.yml
├── Makefile
├── README.md
├── LICENSE
└── NOTICE
```

固定技术栈：

后端：

* Go
* Fiber
* sqlx
* MySQL 兼容数据库
* 可选 SQLite 测试适配
* YAML / ENV 配置
* slog 或 zap 日志
* migration runner
* REST API
* WebSocket 或 SSE 支持 Rolling Log
* OpenAPI 文档

前端：

* React
* TypeScript
* Ant Design
* Vite
* React Router
* TanStack Query 或等价请求层
* Zustand、Redux Toolkit 或等价状态管理
* i18n 中文和英文
* Vitest 单元测试
* Playwright E2E 测试

部署：

* Dockerfile backend
* Dockerfile frontend
* Dockerfile executor sample
* docker-compose.yml
* MySQL
* Admin 服务
* Executor sample
* `.env.example`
* Makefile

第一阶段：建立调研和兼容性基线

必须在 `go-job` 中生成以下文档：

1. `docs/compatibility/upstream-baseline.md`

记录：

* 上游 GitHub URL
* 本地只读参考目录
* 兼容 tag
* commit hash
* 上游模块
* 上游启动方式
* 上游数据库
* 上游前端技术
* 主要功能范围

2. `docs/compatibility/upstream-inventory.md`

逐项盘点：

* xxl-job-admin
* xxl-job-core
* xxl-job-executor-samples
* doc
* docker
* 数据库 SQL
* Admin 页面
* Admin 接口
* Executor 协议
* OpenAPI
* 调度策略
* 路由策略
* 阻塞策略
* GLUE / 脚本任务
* 日志和报表
* 告警
* 权限
* 国际化
* 审计日志
* Docker Compose

3. `docs/compatibility/xxl-job-feature-matrix.md`

表格字段必须包含：

* 功能域
* 上游功能
* 上游位置
* Go 版实现状态：Not Started / In Progress / Implemented / Tested / Compatible
* 后端代码位置
* 前端页面位置
* 测试文件
* 验证命令
* 差异说明
* 风险等级

4. `docs/compatibility/api-compatibility.md`

记录：

* Admin API
* Executor API
* Registry API
* Callback API
* Beat API
* IdleBeat API
* Run API
* Kill API
* Log API
* OpenAPI
* 请求字段
* 响应字段
* 错误码
* 鉴权方式
* 兼容性差异

5. `docs/compatibility/db-compatibility.md`

记录：

* 上游表结构
* Go 版表结构
* 字段映射
* 索引
* migration
* 初始化数据
* 升级策略

6. `docs/frontend/antd-react-admin-design.md`

明确前端现代化重写原则：

* 不复制老旧 UI
* 使用 React + Ant Design 重建页面
* 功能字段与操作流程对齐 XXL-JOB
* 表格、表单、弹窗、详情页、日志查看器、报表图表全部现代化
* 支持中文 / 英文国际化
* 支持权限控制
* 支持所有业务操作
* 提供响应式布局
* 提供统一错误提示
* 提供统一空状态、加载状态、确认弹窗

第二阶段：初始化最小可运行系统

实现：

* Go module
* Fiber app
* 配置加载
* sqlx 数据库连接
* migration runner
* health endpoint
* readiness endpoint
* admin 登录接口雏形
* React + TypeScript + Ant Design 前端工程
* 前端登录页雏形
* 前后端代理配置
* Makefile
* docker-compose.yml
* 第一批测试

必须可以运行：

```bash
make dev
make test
make backend-test
make frontend-test
make docker-build
```

第三阶段：数据库和模型

用 sqlx 实现以下核心表和 Repository：

* xxl_job_info
* xxl_job_group
* xxl_job_log
* xxl_job_log_report
* xxl_job_registry
* xxl_job_user
* xxl_job_lock
* xxl_job_log_glue
* audit_log
* migration_version

要求：

* SQL 必须参数化
* Repository 必须有单元测试
* migration 支持 up / down
* seed 默认管理员账号
* 密码必须安全哈希
* 不允许明文密码
* 数据库字段尽可能兼容上游

第四阶段：认证、用户和权限

实现：

* 登录
* 登出
* 会话
* Token
* Cookie
* 密码哈希
* 管理员 / 普通用户
* 执行器维度权限
* CSRF 或等价防护
* API 鉴权
* 前端路由权限
* 菜单权限
* 登录失败处理
* 会话过期处理

前端页面：

* 登录页
* 用户管理页
* 权限配置页
* 个人信息 / 修改密码页

测试：

* 登录成功
* 登录失败
* 会话过期
* 普通用户权限隔离
* 管理员全权限
* API 未鉴权失败

第五阶段：执行器管理和注册中心

实现：

* 执行器 AppName 管理
* 执行器名称
* 自动注册
* 手动录入地址
* 心跳
* 过期摘除
* 在线地址列表
* 执行器集群状态
* 动态扩容缩容
* 权限绑定

前端页面：

* 执行器列表
* 新增执行器
* 编辑执行器
* 删除执行器
* 查看注册地址
* 查看在线节点
* 权限绑定

测试：

* 自动注册
* 手动注册
* 多执行器注册
* 心跳刷新
* 过期清理
* 权限隔离

第六阶段：任务管理

实现：

* 任务新增
* 任务编辑
* 任务删除
* 任务查询
* 启动任务
* 停止任务
* 手动触发
* 任务参数
* 负责人
* 告警邮箱
* 子任务
* 超时时间
* 失败重试次数
* 调度类型
* 运行模式
* 路由策略
* 阻塞策略
* 调度过期策略

前端页面：

* 任务列表
* 任务搜索
* 新增 / 编辑任务抽屉或弹窗
* 启动 / 停止确认
* 手动触发弹窗
* 高级配置折叠区
* 子任务配置
* 告警配置
* Cron 编辑器
* 参数编辑器

测试：

* 字段持久化
* Cron 校验
* 参数传递
* 启停状态
* 权限限制
* 表单校验
* 前后端联调

第七阶段：调度核心

实现：

* 分布式 DB 锁
* 调度扫描循环
* 时间轮或等价延迟队列
* Cron 调度
* 固定间隔调度
* 固定延迟调度
* 调度过期策略
* 快慢线程池或 Go worker pool 隔离
* 异步触发
* 异步回调
* 优雅停机
* 多 Admin 实例下防重复触发

测试：

* 单实例调度
* 多实例竞争
* Cron 精度
* 固定间隔
* 固定延迟
* 过期忽略
* 过期补偿
* 优雅停机
* 高并发触发

第八阶段：路由策略

实现并测试：

* FIRST
* LAST
* ROUND
* RANDOM
* CONSISTENT_HASH
* LEAST_FREQUENTLY_USED
* LEAST_RECENTLY_USED
* FAILOVER
* BUSYOVER
* SHARDING_BROADCAST

每种策略必须有：

* 单元测试
* 集成测试
* 无地址测试
* 单地址测试
* 多地址测试
* 地址变化测试
* 执行器失败测试
* 执行器忙碌测试

第九阶段：阻塞策略和运行控制

实现：

* 单机串行
* 丢弃后续调度
* 覆盖之前调度
* Kill 运行中任务
* 超时终止
* 失败重试
* 分片失败重试

测试：

* 串行不并发
* 丢弃策略
* 覆盖策略
* kill 生效
* 超时生效
* 重试次数正确
* 分片重试正确

第十阶段：执行器协议和 Go SDK

实现：

* Go executor SDK
* 注册
* 心跳
* run
* callback
* beat
* idleBeat
* kill
* log
* busy / idle 判断
* 分片参数
* 任务上下文
* 日志采集
* 优雅停机

示例执行器：

* 简单 Bean 任务
* 参数任务
* 分片任务
* 失败重试任务
* 长运行任务
* 日志滚动任务
* 命令行任务
* HTTP 任务

第十一阶段：脚本任务和 GLUE 等价能力

实现：

* Shell
* Python
* NodeJS
* PHP
* PowerShell
* 命令行任务
* HTTP 任务
* 在线脚本编辑
* 脚本版本保存
* 历史版本回溯
* 脚本执行日志
* 脚本超时
* 脚本终止
* 脚本安全限制文档

如果无法完全复制 Java GLUE 动态编译机制，必须实现 Go 版等价方案：

* 在线脚本任务
* Web 编辑
* 版本管理
* 动态发布
* 实时生效
* 回滚
* 差异说明

前端页面：

* 脚本编辑器
* 版本历史
* Diff 查看
* 回滚确认
* 执行日志入口

第十二阶段：日志、Rolling Log 和报表

实现：

* 调度日志列表
* 调度日志详情
* 执行日志
* Rolling 实时日志
* 日志分页
* 日志清理
* 运行报表
* 调度次数统计
* 成功 / 失败统计
* 日期分布
* 任务数量
* 执行器数量
* 仪表盘

前端页面：

* 首页仪表盘
* 调度日志页
* 日志详情页
* Rolling Log 查看器
* 报表图表页
* 日志清理操作

要求：

* Ant Design Table
* Ant Design Modal / Drawer
* 图表可用 ECharts、AntV 或 Recharts
* Rolling Log 支持自动刷新、暂停、复制、下载

测试：

* 日志写入
* 日志查询
* 大日志分页
* Rolling Log
* 报表统计
* 前端 E2E

第十三阶段：告警和通知

实现：

* 邮件告警
* 多邮箱告警
* 失败告警
* 重试后失败告警
* 告警模板
* 可扩展通知接口
* Webhook 扩展
* 钉钉 / 企业微信预留或实现

前端页面：

* 告警配置
* 通知模板
* 测试发送
* 告警历史

测试：

* 邮件参数校验
* 失败触发
* 成功不触发
* 多收件人
* mock 通知接口

第十四阶段：OpenAPI

实现：

* 任务触发 API
* 任务启停 API
* 执行器注册 API
* 日志查询 API
* 任务状态 API
* 用户权限相关 API，如上游支持则兼容
* API Token / AccessToken

要求：

* OpenAPI 文档
* curl 示例
* Bruno 或 Postman 集合
* 所有 API 集成测试

第十五阶段：React + Ant Design 管理后台

必须完整实现现代化 Admin：

* 登录页
* 首页仪表盘
* 任务管理
* 调度日志
* 执行器管理
* 用户管理
* 权限管理
* 脚本 / GLUE 编辑
* 报表页面
* 审计日志
* 系统配置
* OpenAPI Token 管理
* 国际化切换
* 主题切换
* 错误页
* 404 / 403
* 统一布局
* 面包屑
* 表格分页
* 搜索过滤
* 表单校验
* 操作确认
* Rolling 日志查看器

前端质量要求：

1. 不允许只有静态页面，必须接真实 API。
2. 不允许只做登录页和壳页面。
3. 所有核心操作必须可点击、可提交、可反馈。
4. 所有表单必须有校验。
5. 所有危险操作必须有确认。
6. 所有接口错误必须有用户可理解提示。
7. 页面状态必须包含 loading、empty、error、success。
8. 必须有前端单元测试和 E2E 测试。
9. UI 使用 Ant Design，不复制上游老旧页面样式。
10. 允许重新设计信息架构，但不允许丢失功能。

第十六阶段：文档和部署

实现：

* README
* 快速开始
* 本地开发
* Docker Compose 部署
* 生产部署
* 配置说明
* 数据库初始化
* 执行器接入指南
* Go SDK 使用指南
* Java / 其他语言执行器兼容说明
* OpenAPI 文档
* 前端设计说明
* 从 XXL-JOB 迁移指南
* 常见问题
* 故障排查
* 安全说明
* 许可证说明

部署产物：

* backend Dockerfile
* frontend Dockerfile
* executor sample Dockerfile
* docker-compose.yml
* Makefile
* `.env.example`
* healthcheck
* readiness / liveness endpoint
* 数据库初始化脚本
* 日志目录挂载

第十七阶段：Golden 兼容性测试

建立 golden tests：

1. 启动本地只读参考目录中的上游 XXL-JOB，或者使用官方仓库对应 tag。
2. 启动 Go 版实现。
3. 对同一批 API 请求比较：

   * HTTP status
   * JSON 字段
   * 错误码
   * 关键行为
4. 对同一批调度场景比较：

   * 触发时间
   * 执行器选择
   * 日志状态
   * 重试行为
   * 阻塞行为
   * 分片参数
5. 对同一批前端流程比较功能结果：

   * 登录
   * 创建任务
   * 启停任务
   * 手动触发
   * 查看日志
   * 查看报表
   * 管理执行器
   * 管理用户权限

生成：

* `docs/compatibility/golden-test-report.md`
* `docs/compatibility/known-differences.md`

第十八阶段：质量门禁

每次提交前必须运行：

```bash
gofmt -w backend
go test ./...
go vet ./...
go test -race ./...
pnpm --dir frontend install
pnpm --dir frontend lint
pnpm --dir frontend test
pnpm --dir frontend build
make test
make integration-test
make e2e-test
make docker-build
```

如果某些命令尚未实现，先实现 Makefile 目标，再继续。

完成标准：
只有满足以下条件，某个功能才能标记为 Tested 或 Compatible：

1. 有后端实现。
2. 有前端页面或说明该功能无需前端。
3. 有数据库或配置支持。
4. 有单元测试或集成测试。
5. 有 E2E 测试，如涉及页面。
6. 有文档。
7. 有兼容性说明。
8. 相关命令通过。

当前立即执行：

1. 进入 `/Users/qingfang/Workspace/coding/github/go-job`。
2. 检查 git 状态。
3. 确认 `/Users/qingfang/Workspace/coding/github/xxl-job` 存在并只读参考。
4. 识别上游 XXL-JOB 兼容基线 tag 和 commit。
5. 创建或切换开发分支：
   `go-fiber-react-antd-rewrite`
6. 建立 `docs/compatibility` 和 `docs/frontend`。
7. 生成上游基线文档、功能矩阵、API 兼容文档、DB 兼容文档、Ant Design 前端设计文档。
8. 初始化 backend Go + Fiber + sqlx 项目。
9. 初始化 frontend React + TypeScript + Ant Design + Vite 项目。
10. 实现 health API。
11. 实现 readiness API。
12. 实现最小登录接口雏形。
13. 实现 Ant Design 登录页雏形。
14. 添加 Makefile 和 docker-compose。
15. 添加第一批测试。
16. 运行测试。
17. 修复失败。
18. 提交 commit。
19. 继续实现下一个功能闭环，不要停在计划阶段。

每轮输出格式：

* 本轮完成了什么
* 修改了哪些文件
* 运行了哪些命令
* 测试结果
* 当前功能矩阵统计
* 当前兼容性百分比，必须基于功能矩阵计算，不能主观估计
* 已知风险
* 下一轮将继续实现什么

禁止行为：

* 禁止修改 `/Users/qingfang/Workspace/coding/github/xxl-job`。
* 禁止只写计划不写代码。
* 禁止未测试就标记完成。
* 禁止删除失败测试来假装通过。
* 禁止忽略许可证。
* 禁止照搬老旧 Admin UI。
* 禁止复制上游前端样式当成新 UI。
* 禁止只做后端不做前端。
* 禁止只做前端壳不接真实接口。
* 禁止跳过文档。
* 禁止跳过执行器协议。
* 禁止跳过兼容性测试。
* 禁止把“暂不实现”标记为完成。
* 禁止在无法确认兼容时声称 100% 兼容。
