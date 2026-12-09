# Yunyez

> 行过山野，记入云间。

一台"旅途同伴"设备的服务端：用户边走边和它说话，它一边陪聊，一边把这一路的声音、位置和画面记成可回放的旅行日志。

## 架构

```
模拟设备/真机 ──gRPC 双向流──▶ harness
                              ├── gateway   接入与会话管理
                              ├── session   状态机 + 委派账本 + 打断
                              ├── engine    前台语音引擎（fake / qwenlive）
                              ├── agent     后台大脑（LLM + tools）
                              ├── tool      工具注册与执行（server / device）
                              ├── trip      领域模型
                              ├── store     memory / postgres
                              └── obs       日志 / 录制
                                   │
                                   └──WebSocket──▶ Qwen-Audio-Live
```

核心原则：

1. **前台语音模型不推理**，只负责听、说、接话与委派。
2. **所有推理与工具执行在后台 agent**，结果经 `Deliver` 回前台播报。
3. **两份上下文不合并**：前台对话归供应商，事实与转写归 harness。
4. 一条 gRPC 流 = 一场会话，断线即结束，不做 resume。

## 快速开始（无需任何密钥）

```bash
make build

# 终端 1
./bin/harness

# 终端 2：16kHz / 16bit / 单声道 WAV
./bin/simdevice --wav storage/test/yunyez-test.wav --out storage/test/out.pcm
```

预期：`ready → listening → thinking → 用户/助手转写 → speaking → closed`，并写出下行 PCM。

切换真实模型与后台 agent（渠道配置写在数据库，热更新；YAML 只做兜底）：

```bash
export YUNYEZ_SECRETS_MASTER_KEY=<base64 32 字节>
export YUNYEZ_STORE_DRIVER=postgres
export YUNYEZ_STORE_POSTGRES_DSN='postgres://...'

./bin/ctl -cmd set-live  -workspace-id <业务空间> -api-key <Key> -model qwen-audio-4.0-realtime-preview
./bin/ctl -cmd set-agent -base-url https://dashscope.aliyuncs.com/compatible-mode/v1 \
          -api-key <Key> -model qwen-plus
```

改完下一场会话即生效，不需要重启进程。

完整配置、错误码与排障见 [docs/runbook.md](docs/runbook.md)。

## 目录

| 路径 | 说明 |
|---|---|
| `cmd/harness` | 服务端入口 |
| `cmd/simdevice` | PC 模拟设备（文件模式） |
| `cmd/ctl` | 运行时配置写入与查看 |
| `internal/gateway` | gRPC 接入、会话管理 |
| `internal/session` | 会话运行时、委派、工具往返 |
| `internal/engine` | 前台引擎接口，`fake` 与 `qwenlive` |
| `internal/agent` | 后台 agent 与 OpenAI 兼容客户端 |
| `internal/tool` | 工具注册与内置工具 |
| `internal/trip` | Trip/Track/Segment/Transcript 等领域类型 |
| `internal/store` | 持久化接口、memstore、Postgres + 迁移 |
| `internal/settings` | 运行时配置：加密、快照、热更新 |
| `internal/obs` | 日志与 PCM 录制 |
| `api/proto/yunyez/v1` | 设备契约 |

## 测试

```bash
make test    # go test ./... -race
make lint    # go vet + buf lint
YUNYEZ_TEST_POSTGRES_DSN='<dsn>' go test ./internal/store/postgres/... -v
```

## 当前状态

- M0–M3、M5 已完成：新架构可运行，旧 v0 代码已删除（历史见 tag `v0-legacy`）。
- M4 验收（真实模型连接、时延、打断、10 轮对话）待用真实账号执行。
- 模拟设备目前是文件模式；真机（Orange Pi 5 / AEC / 硬编）在后续阶段接入。

## 文档

- [重启计划](docs/restart-plan.md)
- [实施清单](docs/restart-todolist.md)
- [M1 验收记录](docs/m1-acceptance.md)
- [运行手册](docs/runbook.md)
- [基线记录](docs/baseline.md)
- AI 上下文约束：[AGENTS.md](AGENTS.md)
