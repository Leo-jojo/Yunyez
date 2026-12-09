# Yunyez 运行手册

> 适用版本：重启后（v1）。旧 v0 代码已删除，历史见 tag `v0-legacy`。

## 依赖

- Go 1.25+
- `make`、`buf`、`protoc-gen-go`、`protoc-gen-go-grpc`
- 可选：Postgres（本地 Docker 或云上免费实例）；默认用内存存储，不需要数据库

## 快速开始（fake 引擎，无需任何密钥）

```bash
make build

# 终端 1
./bin/harness

# 终端 2：喂一段 16kHz/16bit/单声道 WAV
./bin/simdevice --wav storage/test/yunyez-test.wav --out storage/test/out.pcm
```

预期：simdevice 打印 `ready → listening → thinking → 两条转写 → speaking → closed`，并写出 14400 字节下行 PCM。

## 切换引擎 / 存储（环境变量覆盖配置）

```bash
# 真实前台语音模型（需要业务空间额度）
export YUNYEZ_SESSION_ENGINE=qwenlive
export YUNYEZ_LIVE_WORKSPACE_ID=<业务空间ID>
export YUNYEZ_LIVE_REGION=cn-beijing
export YUNYEZ_LIVE_API_KEY=<API Key>
export YUNYEZ_LIVE_FRONTEND_MODEL=qwen-audio-4.0-realtime-preview
export YUNYEZ_LIVE_VOICE=yunshu

# 后台 agent（委派与工具；不配则委派保持 pending）
export YUNYEZ_AGENT_API_KEY=<DashScope Key>
export YUNYEZ_AGENT_BASE_URL=https://dashscope.aliyuncs.com/compatible-mode/v1
export YUNYEZ_AGENT_MODEL=qwen-plus

# Postgres（不配则 memory）
export YUNYEZ_STORE_DRIVER=postgres
export YUNYEZ_STORE_POSTGRES_DSN='postgres://user:pass@host:5432/yunyez?sslmode=require'
```

> 密钥只放环境变量或本地 `configs/harness.local.yaml`（已 gitignore）。

## 录制与回放

- 目录：`storage/rec/<session_id>/<turn_id>_{in,out}.pcm`
- 格式：裸 s16le；输入 16kHz/单声道，输出 24kHz/单声道
- 回放：`ffplay -f s16le -ar 24000 -ac 1 storage/rec/<session>/turn-1_out.pcm`

## 常用检查

```bash
make test            # 单测（-race）
make lint            # go vet + buf lint
YUNYEZ_TEST_POSTGRES_DSN='<dsn>' go test ./internal/store/postgres/... -v   # 真库迁移测试
```

## 错误码（设备会收到 code + message）

| code | 含义 | 处理 |
|---|---|---|
| `SESSION_REJECTED` | 鉴权失败 / 会话重复 / 参数非法 | 不重试，检查 token 与 session_id |
| `PROVIDER_UNAVAILABLE` | 供应商连接失败 | 重试一次；仍失败则提示用户 |
| `PROVIDER_AUTH` | API Key / 业务空间错误 | 不重试，修配置 |
| `AUDIO_FORMAT` | 采样率/位深不符 | 不重试，检查设备音频参数 |
| `DELEGATION_TIMEOUT` | 后台超时 | 可重试一次 |
| `TOOL_FAILED` | 设备工具失败 | 由前台播报，不自动重试 |
| `ENGINE_ERROR` | 引擎内部错误 | 看 harness 日志 |

## 排障

| 现象 | 先看什么 |
|---|---|
| 连不上 harness | `addr` 是否是 `127.0.0.1:9090`；容器/端口冲突 |
| 一直 `[status] LISTENING` 没有回复 | 引擎是不是 `fake`；WAV 是否为 16k/16bit/单声道 |
| `qwenlive: 等待 session.updated 超时` | WorkspaceId/地域/Key 是否同域；网络能否访问 `*.maas.aliyuncs.com` |
| `UNAUTHENTICATED` | 设备 `--token` 与 `server.device_token` 是否一致 |
| `AlreadyExists` | 同一 `session_id` 还在活跃；换 session-id 或等旧会话回收 |
| 委派一直 pending | 是否配置 `YUNYEZ_AGENT_API_KEY`；看日志 `agent 未配置` |
| 工具超时 | 设备是否处理了 `ToolCall`；看 simdevice 的 `[tool_call]` 输出 |

## 时延观测

harness 在首个下行音频时输出：

```
first_audio_out  turn_id=... since_end_of_input_ms=...
```

这是服务端从 `END_OF_INPUT` 到首包音频的时间（t2→t3）。设备端 t0（VAD 闭口）到 t4（实际出声）需要真机测量，不能拿这个数代替。
