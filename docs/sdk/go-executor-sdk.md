# Go Executor SDK

`backend/pkg/executor` 提供了一层面向 Go 执行器的轻量 SDK，复用本仓库已经实现的 XXL-JOB 兼容协议结构与 HTTP 客户端，目标是把 admin <-> executor 主链路收敛成可直接嵌入第三方 Go 执行器的接口。

## 能力范围

- `Registry`：向 admin `/api/executor/registry` 注册执行器地址。
- `Callback`：向 admin `/api/executor/callback` 回写执行结果。
- `Beat`：探测执行器健康。
- `IdleBeat`：探测指定任务或指定日志实例是否空闲。
- `Run`：按 `TriggerParam` 触发执行器任务。
- `Kill`：终止运行中任务。
- `Log`：按 `fromLineNum` 拉取日志窗口。

## 代码位置

- SDK 入口：`backend/pkg/executor`
- 底层 HTTP client：`backend/pkg/client`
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
		AdminURL: "http://127.0.0.1:8080",
		Token:    "default_token",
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

## 当前边界

- 当前 SDK 主要封装协议调用，不包含 worker 池、任务注册表、业务 Handler 生命周期管理。
- `backend/cmd/executor-sample` 仍是现阶段最完整的运行参考，已覆盖阻塞策略、GLUE 脚本、日志采集、自动注册和优雅停机。
- OpenAPI 已同步声明 admin executor 入口与 sample executor `/run` `/kill` `/log` `/idleBeat`。
