# Yunyez 项目上下文（AGENTS.md）

> 本文是给 AI 编码助手与未来自己的**唯一上下文入口**。
> 如果本文与代码冲突，以 [docs/restart-plan.md](docs/restart-plan.md) 为准，并修正本文。
> 不要再新增 `QWEN.md`、`CLAUDE.md` 等平行副本；其他工具如需兼容，用一行引用本文，不复制内容。
> 最后一次重写：2026-12-09（重启 M5 完成）。

## 一句话

Yunyez 是一台"旅途同伴"设备的服务端：用户边走边和它说话，它一边陪聊，一边把这一路的声音、位置和画面记成可回放的旅行日志。

- **交互层**：实时语音对话
- **记录层**：Trip / Track / Segment / Transcript / Moment
- **呈现层**：地图时间线与 3D 场景（尚未开始，先做可行性 spike 再立项）

## 目标架构：Agent Harness

```
模拟设备/真机 ──gRPC 双向流──▶ harness
                              ├── gateway   接入与会话管理
                              ├── session   状态机 + 委派账本 + 打断 + 工具往返
                              ├── engine    前台语音引擎（fake / qwenlive）
                              ├── agent     后台大脑（LLM + tools）
                              ├── tool      工具注册与执行（server / device）
                              ├── trip      领域模型（纯类型）
                              ├── store     memory / postgres（含迁移）
                              └── obs       日志 / PCM 录制
                                   │
                                   └──WebSocket──▶ Qwen-Audio-Live
```

核心事实，别再问第二次：

1. **前台语音模型不推理**。它只负责听、说、接话、被插话，以及把任务"委派"出去。
2. **所有推理与工具执行在后台 agent**。委派事件是 `session.delegation.created`；结果通过 `engine.Delivery` 回注：`Text` → `commentary.append`（播报）、`Instruction` → `instruction.append`（追问）、`Progress` → `thinking.append`（不播报）。
3. **两份上下文不合并**：前台对话归供应商会话；事实与转写归 harness。产品历史只认 `store`。
4. **工具边界**：`engine` 的前台工具只放立即执行、参数确定的设备动作；其余一律走委派。
5. **设备链路是 gRPC 双向流**，一条流 = 一场会话，断线即结束，**不做 resume**。
6. **trip 生命周期与会话绑定**：Manager 在会话开始时创建 active trip，结束时置为 ended。

## 当前状态（2026-12-09）

| 里程碑 | 状态 |
|---|---|
| M0 基线 | ✅ |
| M1 骨架闭环（fake 引擎 + 文件模式模拟设备） | ✅ |
| M2 Qwen-Audio-Live 适配器 | ✅ 代码 + mock WS 测试；**真实账号未验证** |
| M3 后台 agent + 工具 + 设备工具往返 | ✅ 代码 + 集成测试；**真实 LLM 未验证** |
| M4 验收（真实连接/时延/打断/10 轮） | ⏳ 等真实账号，由维护者 code review 时执行 |
| M5 删除 v0 遗留代码 | ✅ tag `v0-legacy` 保留历史 |

旧 v0 目录（`ai/`、`internal/pkg/**`、`internal/service/**`、`internal/video/**`、`fronted/`、`docker/`、`sql/` 等）**已删除**，不要重新引入。

## 目录职责

| 目录 | 职责 | 不负责 |
|---|---|---|
| `cmd/harness` | 服务端装配与生命周期 | 业务逻辑 |
| `cmd/simdevice` | PC 模拟设备（file 模式；live 待真机） | 服务端逻辑 |
| `cmd/ctl` | 运行时配置写入与查看（唯一写入口） | 业务逻辑 |
| `internal/gateway` | gRPC 接入、会话管理、出站队列、trip 生命周期 | 对话语义、供应商协议 |
| `internal/session` | 状态机、转写落库、委派账本、打断、设备工具往返 | 直接调供应商、拼 prompt |
| `internal/engine` | 前台引擎接口 + `Provider`；`fake`、`qwenlive` | 决定工具是否执行 |
| `internal/agent` | 委派上下文、LLM ↔ 工具循环、OpenAI 兼容客户端 | 拥有前台对话上下文 |
| `internal/tool` | 工具注册、内置工具（mark_moment/stop_capture/get_trip_status） | 拼 prompt、决定调用时机 |
| `internal/trip` | 领域类型与不变量 | 任何 IO |
| `internal/store` | repo 接口、memstore、Postgres + 内嵌迁移 | 业务规则 |
| `internal/config` | 引导配置加载（仅基础设施，不含模型/密钥） | 运行时配置、业务行为 |
| `internal/settings` | 运行时配置：加密、快照、热更新 | 决定业务行为 |
| `internal/obs` | 日志、PCM 录制 | 参与决策 |

依赖方向：`cmd → gateway/session/engine/agent/tool/store/settings`；`session → engine/agent/tool/store`；`gateway → engine`（只用 `Provider` 接口）；`trip` 不依赖任何包。**任何包不得有包级可变全局状态**，依赖在 `cmd` 构造并注入。

## 命令

```bash
make build        # 构建全仓
make test         # go test ./... -race
make proto        # buf generate（api/gen 提交入库）
make lint         # go vet + buf lint
make run-harness  # 起服务端
make run-sim      # 起模拟设备（需 --wav）
make db-up        # docker compose up -d postgres
YUNYEZ_TEST_POSTGRES_DSN='<dsn>' go test ./internal/store/postgres/... -v
```

## 配置（ADR-010）

分两层，不可互相替代：

| 层 | 内容 | 位置 | 变更方式 |
|---|---|---|---|
| 引导 | 监听地址、日志、store 驱动/DSN、设备令牌、**主密钥** | `configs/harness.yaml` + `YUNYEZ_*` 环境变量 | 改文件 + 重启 |
| 运行时 | 渠道 `base_url`/`workspace_id`/`region`/`api_key`/`model`/`voice`/`instructions`、工具开关 | 数据库 `runtime_settings`（加密） | `cmd/ctl` 写入，harness 轮询热加载 |

优先级：**数据库 > 禁用**。模型渠道没有 YAML 兜底：数据库不可用或该段未配置时，前台回退 `fake`、后台 agent 不可用。

硬规则：

- 新增渠道/模型/密钥类配置，**一律走 `internal/settings` + `runtime_settings`**，不要再往 YAML 加。
- YAML 只允许放"连上数据库之前就必须知道"或"数据库挂了还得能跑"的值；**模型/密钥不在此列**。
- 密钥加密入库（AES-256-GCM，AAD 绑定 section），主密钥来自 `YUNYEZ_SECRETS_MASTER_KEY`，**绝不入库、绝不写日志**。
- 运行时配置的生效粒度是**会话**：`engine.Provider` 在 `Open` 时取快照，不得在会话中途切换渠道。
- 写入入口只有 `cmd/ctl`，禁止手写 SQL 塞明文。

## 编码约定

1. **依赖注入**：配置、日志、DB、客户端一律在 `cmd` 构造后传入；禁止 `init()` 里读配置。
2. **错误**：`fmt.Errorf("doing X: %w", err)`；对外错误用 `docs/runbook.md` 的稳定错误码。
3. **日志**：结构化字段；有则必带 `session_id` / `turn_id` / `delegation_id`；禁止打印密钥与完整音频。
4. **契约**：设备契约只存在于 `api/proto/yunyez/v1`；改契约先改 proto 再改实现。
5. **测试**：表驱动；外部依赖用 fake（`engine/fake`、`store/memstore`、mock WS/LLM）；禁止 `if testing` 分支。
6. **并发**：`session` 内共享状态必须显式加锁；跨 goroutine 的可变状态要注释所有权。
7. **时间**：时延一律用单调时钟；墙钟只用于落库展示。

## 全局禁止

- 不用 MQTT、不恢复 12 字节自定义音频头。
- 不写 NLU 意图分类器（用 function calling 替代）。
- 不在 `Engine` 接口里加 `Recognize`/`Synthesize` 等阶段方法。
- 不引入拦截器链/优先级洋葱；横切逻辑用 Sink 装饰器或显式 Hook（ADR-009）。
- 不让前台模型直连设备或直接持有 API Key；密钥只在服务端。
- 不 import `ct01-grpc` 或任何 ct01 仓库代码。
- 不在未做 spike 前写 3D 重建实现。
- 不把密钥写进仓库。

## 文档索引

- 重启计划（架构/协议/验收）：[docs/restart-plan.md](docs/restart-plan.md)
- 实施清单：[docs/restart-todolist.md](docs/restart-todolist.md)
- M1 验收证据：[docs/m1-acceptance.md](docs/m1-acceptance.md)
- 运行手册（配置/错误码/排障）：[docs/runbook.md](docs/runbook.md)
- 基线记录：[docs/baseline.md](docs/baseline.md)
- 决策记录：`docs/adr/`（待随新决策补充）

## 外部参考（只读，不复制代码）

- Qwen-Audio-Live：https://help.aliyun.com/zh/model-studio/qwen-audio-live
- GPT-Live 委派：https://developers.openai.com/zh-Hans/api/docs/guides/live-delegation
- ct01 三引擎设计（只借边界思想，不抄实现）：`/home/neoh/work/sybran/clt01_embed_backend/docs/conversation/REALTIME_VOICE_ARCHITECTURE_DESIGN.md`
