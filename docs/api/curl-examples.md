# API curl 示例

本文给出当前管理端与执行器主链路的最小 `curl` 调用示例，便于手工验证接口行为和联调外部系统。

默认假设：

- Admin 地址：`http://127.0.0.1:8080`
- 执行器 access token：`default_token`
- 本地管理员：`admin / admin123`

说明：

- Admin 侧所有不安全方法（`POST`、`PUT`、`PATCH`、`DELETE`）都需要同时携带 Bearer token 和对应登录会话返回的 `X-CSRF-Token`。
- 执行器侧协议接口不使用 CSRF，只要求执行器 token。

## 1. 登录获取 Bearer Token

```bash
curl -sS -X POST 'http://127.0.0.1:8080/api/auth/login' \
  -H 'Content-Type: application/json' \
  -d '{
    "username": "admin",
    "password": "admin123"
  }'
```

返回体中的 `data.token` 可直接作为后续 Bearer Token 使用；所有 Admin 写请求还需要同时带上同次登录返回的 `data.csrfToken`。

## 2. 查询当前用户

```bash
TOKEN='<replace-with-data.token>'
CSRF_TOKEN='<replace-with-data.csrfToken>'

curl -sS 'http://127.0.0.1:8080/api/me' \
  -H "Authorization: Bearer ${TOKEN}"
```

## 3. 查询任务列表

```bash
curl -sS 'http://127.0.0.1:8080/api/jobs?jobDesc=demo&triggerStatus=1' \
  -H "Authorization: Bearer ${TOKEN}"
```

## 4. 立即触发任务

```bash
JOB_ID=1

curl -sS -X POST "http://127.0.0.1:8080/api/jobs/${JOB_ID}/trigger" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "X-CSRF-Token: ${CSRF_TOKEN}" \
  -H 'Content-Type: application/json' \
  -d '{
    "executorParam": "manual-run",
    "addressList": ""
  }'
```

## 5. 启停任务调度

```bash
curl -sS -X POST "http://127.0.0.1:8080/api/jobs/${JOB_ID}/start" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "X-CSRF-Token: ${CSRF_TOKEN}"

curl -sS -X POST "http://127.0.0.1:8080/api/jobs/${JOB_ID}/stop" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "X-CSRF-Token: ${CSRF_TOKEN}"
```

## 6. 查询调度日志列表

```bash
curl -sS 'http://127.0.0.1:8080/api/logs?jobId=1&logStatus=1' \
  -H "Authorization: Bearer ${TOKEN}"
```

## 7. 拉取滚动日志

```bash
LOG_ID=1001

curl -sS "http://127.0.0.1:8080/api/logs/${LOG_ID}/rolling?fromLineNum=1" \
  -H "Authorization: Bearer ${TOKEN}"
```

## 8. 订阅 SSE 日志流

```bash
curl -N "http://127.0.0.1:8080/api/logs/${LOG_ID}/stream?fromLineNum=1" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H 'Accept: text/event-stream'
```

## 9. 查询报表

```bash
curl -sS 'http://127.0.0.1:8080/api/reports' \
  -H "Authorization: Bearer ${TOKEN}"
```

## 10. 执行器注册

```bash
curl -sS -X POST 'http://127.0.0.1:8080/api/registry' \
  -H 'Content-Type: application/json' \
  -H 'XXL-JOB-ACCESS-TOKEN: default_token' \
  -d '{
    "registryGroup": "EXECUTOR",
    "registryKey": "sample-executor",
    "registryValue": "http://127.0.0.1:9999"
  }'
```

兼容头 `X-Executor-Token` 也可用于同一组执行器接口。Go 版早期 namespaced 路径 `/api/executor/registry` 仍保留给已有客户端使用。

## 11. 执行器反注册

```bash
curl -sS -X POST 'http://127.0.0.1:8080/api/registryRemove' \
  -H 'Content-Type: application/json' \
  -H 'XXL-JOB-ACCESS-TOKEN: default_token' \
  -d '{
    "registryGroup": "EXECUTOR",
    "registryKey": "sample-executor",
    "registryValue": "http://127.0.0.1:9999"
  }'
```

## 12. 执行器回调

```bash
curl -sS -X POST 'http://127.0.0.1:8080/api/callback' \
  -H 'Content-Type: application/json' \
  -H 'XXL-JOB-ACCESS-TOKEN: default_token' \
  -d '[
    {
      "logId": 1001,
      "logDateTime": 1710000000000,
      "handleCode": 200,
      "handleMsg": "success"
    }
]'
```

## 13. 执行器心跳

```bash
curl -sS -X POST 'http://127.0.0.1:8080/api/executor/beat' \
  -H 'Content-Type: application/json' \
  -H 'XXL-JOB-ACCESS-TOKEN: default_token' \
  -d '{}'
```

## 14. 示例执行器 run / kill / log / idleBeat

默认示例执行器监听 `http://127.0.0.1:9999`。

```bash
curl -sS -X POST 'http://127.0.0.1:9999/run' \
  -H 'Content-Type: application/json' \
  -H 'XXL-JOB-ACCESS-TOKEN: default_token' \
  -d '{
    "jobId": 1,
    "executorHandler": "demoHandler",
    "executorParams": "hello",
    "logId": 2001,
    "logDateTime": 1710000000000,
    "glueType": "BEAN"
  }'

curl -sS -X POST 'http://127.0.0.1:9999/kill' \
  -H 'Content-Type: application/json' \
  -H 'XXL-JOB-ACCESS-TOKEN: default_token' \
  -d '{
    "jobId": 1,
    "logId": 2001
  }'

curl -sS -X POST 'http://127.0.0.1:9999/log' \
  -H 'Content-Type: application/json' \
  -H 'XXL-JOB-ACCESS-TOKEN: default_token' \
  -d '{
    "logDateTim": 1710000000000,
    "logId": 2001,
    "fromLineNum": 1
  }'

curl -sS -X POST 'http://127.0.0.1:9999/idleBeat' \
  -H 'Content-Type: application/json' \
  -H 'XXL-JOB-ACCESS-TOKEN: default_token' \
  -d '{
    "jobId": 1
  }'
```

## 15. 关联文档

- OpenAPI: `docs/api/openapi.yaml`
- Go 执行器 SDK: `docs/sdk/go-executor-sdk.md`

## 16. 查询系统配置

```bash
curl -sS 'http://127.0.0.1:8080/api/system-config' \
  -H "Authorization: Bearer ${TOKEN}"
```

## 17. 保存系统配置

```bash
curl -sS -X POST 'http://127.0.0.1:8080/api/system-config' \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "X-CSRF-Token: ${CSRF_TOKEN}" \
  -H 'Content-Type: application/json' \
  -d '{
    "key": "alert.retryCount",
    "value": "2"
  }'
```

## 18. 查询告警历史

```bash
curl -sS 'http://127.0.0.1:8080/api/alerts' \
  -H "Authorization: Bearer ${TOKEN}"
```

## 19. 写入 mock 告警记录

```bash
curl -sS -X POST 'http://127.0.0.1:8080/api/alerts/mock' \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "X-CSRF-Token: ${CSRF_TOKEN}" \
  -H 'Content-Type: application/json' \
  -d '{
    "channel": "mock",
    "target": "ops@example.com",
    "jobId": 7,
    "jobDesc": "mock alert",
    "logId": 70
  }'
```

## 20. 发送测试告警

```bash
curl -sS -X POST 'http://127.0.0.1:8080/api/alerts/test' \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "X-CSRF-Token: ${CSRF_TOKEN}" \
  -H 'Content-Type: application/json' \
  -d '{
    "channel": "webhook",
    "target": "https://example.com/hook"
  }'
```

## 21. 读取 GLUE 源码

```bash
JOB_ID=1

curl -sS "http://127.0.0.1:8080/api/jobs/${JOB_ID}/glue" \
  -H "Authorization: Bearer ${TOKEN}"
```

## 22. 读取 legacy GLUE 编辑数据

```bash
curl -sS "http://127.0.0.1:8080/jobcode?jobId=${JOB_ID}" \
  -H "Authorization: Bearer ${TOKEN}"
```

## 23. 保存 GLUE 源码

```bash
curl -sS -X POST "http://127.0.0.1:8080/api/jobs/${JOB_ID}/glue" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "X-CSRF-Token: ${CSRF_TOKEN}" \
  -H 'Content-Type: application/json' \
  -d '{
    "glueType": "GLUE_SHELL",
    "glueSource": "echo hello from glue",
    "glueRemark": "manual save"
  }'
```

## 24. 查询 GLUE 历史版本

```bash
curl -sS "http://127.0.0.1:8080/api/jobs/${JOB_ID}/glue/history" \
  -H "Authorization: Bearer ${TOKEN}"
```

## 25. 远程终止运行中日志

```bash
curl -sS -X POST "http://127.0.0.1:8080/api/logs/${LOG_ID}/kill" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "X-CSRF-Token: ${CSRF_TOKEN}"
```

## 26. 查询 legacy 图表报表

```bash
curl -sS 'http://127.0.0.1:8080/chartInfo?startDate=2026-06-01%2000:00:00&endDate=2026-06-08%2023:59:59' \
  -H "Authorization: Bearer ${TOKEN}"
```

## 27. 查询 legacy 日志详情页数据

```bash
curl -sS "http://127.0.0.1:8080/joblog/logDetailPage?id=${LOG_ID}" \
  -H "Authorization: Bearer ${TOKEN}"
```
