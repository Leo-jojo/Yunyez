# Yunyez 项目上下文（AGENTS.md）

> 本文是给 AI 编码助手与未来自己的**唯一上下文入口**。
> 如果本文与代码冲突，以 [docs/restart-plan.md](docs/restart-plan.md) 为准，并修正本文。
> 不要再新增 `QWEN.md`、`CLAUDE.md` 等平行副本；其他工具如需兼容，用一行引用本文，不复制内容。
> 最后一次重写：2026-12-09（重启 M0，迁移为 AGENTS.md）

## 一句话

Yunyez 是一台"旅途同伴"设备的服务端：用户边走边和它说话，它一边陪聊，一边把这一路的声音、位置和画面记成可回放的旅行日志。

- **交互层**：实时语音对话（本项目当前主体）
- **记录层**：Trip / Track / Segment / Transcript / Moment
- **呈现层**：地图时间线与 3D 场景（M3 之后，先做可行性 spike）

## 当前状态：重启中（M0 已完成，M1 进行中）

仓库里同时存在两套东西：

| 状态 | 内容 | 规则 |
|---|---|---|
| **新架构** | `cmd/`、`internal/{gateway,session,engine,agent,tool,trip,store,obs}`、`api/` | 只往这里写代码 |
| **v0 遗留** | `internal/pkg/**`、`internal/service/**`、`internal/video/**`、`ai/**`、`docker/**`、`fronted/**` | **禁止 import、禁止修改**；M5 一次性删除 |

判断标准：任何 `import "yunyez/internal/pkg/..."`、`yunyez/internal/service/...`、`yunyez/internal/common/...` 都是错误的，应改为新包。

## 目标架构：Agent Harness

```
模拟设备/真机 ──gRPC 双向流──▶ harness
                              ├── gateway   接入与帧
                              ├── session   会话状态机 + 委托账本 + 打断
                              ├── engine    前台语音引擎（接口；qwenlive / fake）
                              ├── agent     后台大脑（LLM + tools）
                              ├── tool      工具注册与执行（server / device）
                              ├── trip      领域模型（纯类型）
                              ├── store     持久化
                              └── obs       日志/时延/录制
                                   │
                                   └──WebSocket──▶ Qwen-Audio-Live
```

核心事实，别再问第二次：

1. **前台语音模型不推理**。它只负责听、说、接话、被插话，以及把任务"委派"出去。
2. **所有推理与工具执行在后台 agent**。委派事件是 `session.delegation.created`，结果用 `session.commentary.append` 让前台播报（Qwen 的追问事件是 `session.instruction.append`，单数 s；GPT-Live 是 `session.instructions.append`）。
3. **两份上下文不合并**：前台对话归供应商会话；事实与转写归 harness。产品历史只认 `store`。
4. **工具边界**：`session.tools` 只放立即执行、参数确定的设备动作；其余一律走委派。
5. **设备链路是 gRPC 双向流**，一条流 = 一场会话，断线即结束，**不做 resume**。

## 目录职责（新架构）

| 目录 | 职责 | 不负责 |
|---|---|---|
| `cmd/harness` | 服务端装配与生命周期 | 业务逻辑 |
| `cmd/simdevice` | PC 模拟设备（麦/喇叭/VAD/gRPC 客户端） | 服务端逻辑 |
| `internal/gateway` | gRPC 接入、帧序号、背压、流生命周期 | 对话语义、供应商协议 |
| `internal/session` | 状态机、委托账本、打断、事件分发、时延打点 | 直接调供应商、直接写库 |
| `internal/engine` | 前台引擎接口与适配器 | 决定工具是否执行 |
| `internal/agent` | 委托上下文、LLM 循环、工具编排 | 拥有前台对话上下文 |
| `internal/tool` | 注册、校验、超时、幂等 | 拼 prompt |
| `internal/trip` | 领域类型与不变量 | 任何 IO |
| `internal/store` | repo 接口 + Postgres 实现 | 业务规则 |
| `internal/obs` | 日志、时延、PCM 录制、用量 | 参与决策 |

依赖方向：`cmd → gateway/session/engine/agent/tool/store`；`session → engine/agent/tool/store`；`trip` 不依赖任何包。**任何包不得有包级可变全局状态**，依赖在 `cmd` 构造并注入。

## 命令

```bash
make build        # 构建新架构（过渡期不含 v0 遗留；M5 后改为 ./...）
make build-all    # 构建全仓（仅用于记录旧基线）
make test         # 新架构单测（-race）
make test-all     # 全仓单测（旧代码，仅供参考）
make proto        # buf generate（只处理 api/proto/yunyez）
make lint         # go vet 新包 + buf lint
make run-harness  # 起服务端
make run-sim      # 起模拟设备
make db-up        # docker compose up -d postgres
make db-down
```

> M0 阶段 `cmd/*` 还是空壳，`run-*` 只会打印占位信息。以 [docs/restart-todolist.md](docs/restart-todolist.md) 的实际进度为准。

## 编码约定

1. **依赖注入**：配置、日志、DB、客户端一律在 `cmd` 构造后传入；禁止 `init()` 里读配置。
2. **错误**：`fmt.Errorf("doing X: %w", err)`；对外错误用 plan 第 4.4 节的稳定错误码。
3. **日志**：结构化字段；有则必带 `session_id` / `turn_id` / `delegation_id`；禁止打印密钥与完整音频。
4. **契约**：设备契约只存在于 `api/proto/yunyez/v1`；改契约先改 proto 再改实现。
5. **测试**：表驱动；外部依赖用 fake（`engine/fake`、`store` 的内存实现）；禁止 `if testing` 分支。
6. **并发**：`session` 内共享状态必须显式加锁或用 channel 所有权；任何跨 goroutine 的可变状态要有注释说明所有权。
7. **时间**：时延一律用单调时钟；墙钟只用于落库展示。

## 全局禁止

- 不用 MQTT、不恢复 12 字节自定义音频头。
- 不写 NLU 意图分类器（用 function calling 替代）。
- 不在 `Engine` 接口里加 `Recognize`/`Synthesize` 之类阶段方法。
- 不引入拦截器链/优先级洋葱；横切逻辑用 Sink 装饰器或显式 Hook（ADR-009）。
- 不 import `ct01-grpc` 或任何 ct01 仓库代码。
- M1–M5 不写 3D 实现代码。
- 不把密钥写进仓库；本地用 `.env` 或环境变量 `YUNYEZ_*`。

## 文档索引

- 重启计划（架构/协议/目录/验收）：[docs/restart-plan.md](docs/restart-plan.md)
- 实施清单（M0–M5，含 DoD）：[docs/restart-todolist.md](docs/restart-todolist.md)
- 决策记录：`docs/adr/`
- 时延基线：`docs/baseline.md`、`docs/baseline-m2.md`

## 外部参考（只读，不复制代码）

- Qwen-Audio-Live：https://help.aliyun.com/zh/model-studio/qwen-audio-live
- GPT-Live 委派：https://developers.openai.com/zh-Hans/api/docs/guides/live-delegation
- ct01 三引擎设计（只借边界思想，不抄实现）：`/home/neoh/work/sybran/clt01_embed_backend/docs/conversation/REALTIME_VOICE_ARCHITECTURE_DESIGN.md`
