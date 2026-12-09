# Yunyez 重启计划（Draft v0.1）

> 状态：待确认第 10 节 open questions 后冻结为 v1.0
> 日期：2026-12-09
> 范围：服务端 harness + PC 模拟设备。不含真机固件、不含 3D 重建实现（只留接口与 spike 边界）。

---

## 0. 一页结论

| 决策点 | 结论 | 依据 |
|---|---|---|
| 产品内核 | 3D 旅行记录：一台陪你走路的设备，把这一路的声音/位置/画面记成可回放的旅行日志 | 已确认 |
| 语音的角色 | **交互层**（听着、说着、接话、被随时打断），不是采集层、不是命令词 | 已确认 |
| M1 交付物 | 只交付**语音交互闭环**；3D 只写领域模型 + 接口，另开一次性可行性 spike | 已确认 |
| v1 用户 | 只有你自己 + 内部演示；不做账号/多租户/权限 | 已确认 |
| 客户端 | 现在没有硬件，用 PC 模拟设备（真实麦/喇叭）；目标板 Orange Pi 5（RK3588S） | 已确认 |
| 前台语音 | Qwen-Audio-Live（`qwen-audio-3.1-live`），**client 委派模式**，全双工 `turn_detection=duplex` | 可达性 + 中文 + 已有 DashScope |
| 后台大脑 | 自建 agent（LLM + tools + 事实上下文）。**前台不推理，所有推理/工具执行在后台** | 已确认 |
| 工具边界 | 前台 `session.tools` 只放即时设备动作；其余一切走 `delegation.created` 交给后台 agent | 已确认 |
| 设备 ↔ harness | **gRPC 双向流** + 自定义最小 proto（不 import ct01-grpc） | 已确认 |
| harness ↔ 供应商 | WebSocket `/api-ws/v1/live`（官方已声明 `/api-ws/v1/realtime` 不再维护） | 官方文档 |
| 明确退役 | MQTT、12 字节自定义音频头、Python ASR/NLU/TTS、RTSP/video、设备管理后台、账号体系 | 已确认 |
| 仓库策略 | 同仓原地重启；M1 收尾一次性删除旧目录，删前打 `v0-legacy` tag | 已确认 |
| 会话续接 | M1 **不做 resume**：断线 = 会话结束，转写已落库，重连开新 session | 已确认 |

一句话架构：**设备（耳朵和嘴）→ gRPC → harness（会话状态机 + 委托账本）→ 前台语音模型（只听说）+ 后台 agent（所有推理与工具）**。

---

## 1. 为什么要重启：三条根因与可复现的证据

### 1.1 三条根因

1. **出发点错**：先做设备数据管理（设备表、CRUD、鉴权、管理端）和 AI 服务，两条线并行，而真正定义体验的实时对话从未闭环。
2. **形态错**：语音是"一条 MQTT 消息 = 一句话"的半双工管道，整包音频进、整句 WAV 出，没有流、没有 VAD、没有打断、没有会话状态。
3. **边界错**：同一个协议用两套语言各写一遍编解码；配置用包级全局变量散布全仓；一次旅行这个核心领域对象在代码里根本不存在。

### 1.2 证据清单（不是感觉，是代码）

| 现象 | 位置 | 为什么是结构问题 |
|---|---|---|
| 没有可运行主入口 | 根目录无 `main.go`、无 `cmd/`；可执行入口只有 `docker/device/main.go`、`docker/video/video.go`、`docker/rtsp-server/main.go` | README 的 `go run .` 与 `docs/setup.md` 的 `./cmd/server` 都跑不了；"服务"不是一个可交付物 |
| 语音是半双工 | `internal/service/voice/handler/chat.go`、`internal/controller/voiceManage/upload.go` | 整包音频 → 文件级 ASR → LLM → 按句 TTS → 写盘再发布；无流、无打断、无会话 |
| 分片路径是空的 | `internal/service/voice/handler/process.go:ProcessFragment` 直接 `return nil` | 协议声明了分片帧类型，实现从未存在 |
| CRC 两端算法不一致 | `example/mock/virtual_voice/device_voice.c` 用 CRC16-CCITT(0x1021/init 0xFFFF)；`internal/pkg/mqtt/protocol/voice/message.go` 用 `crc16.CRC16_MAXIM` | 两语言双实现必然漂移；且服务端只算 CRC、从不校验 |
| CRC 覆盖范围与文档矛盾 | `message.go` 校验 `payload[:len(header)-2]`，`docs/protocol.md` 写的是"头部 + 音频载荷" | 协议文档与实现不是同一份事实 |
| 短包会 panic | `upload.go` 直接 `body[:mqttVoice.HeaderSize]`，无长度检查 | 任何 <12 字节的请求即可打崩 handler |
| 包级全局配置 | `internal/common/config/config.go` + 各包 `init()` 里读 `config.GetString(...)` | 依赖注入为零；测试无法隔离；配置在 import 期就被固化 |
| 路径语义三处不一致 | `tools.GetRuntimeDir()`（依赖可执行文件位置）与 `tools.GetRootDir()`（依赖源码位置）混用 | `go run`、编译后、Docker 三种跑法路径不同 |
| 硬编码 + 调试残留 | `chat.go:Publish` 里 `VendorTest` / `"T0001"`；音频先写 `storage/tmp/audio/...` 再"发布" | 测试代码进了生产路径 |
| 领域模型缺失 | `sql/` 只有 device、auth、cost | "一次旅行"没有任何表；3D/音频/轨迹无归属对象 |

结论：不是"代码旧了一年"，是**边界从未被定义**。所以这次不修旧代码，而是先定边界再写新代码。

---

## 2. 产品定义与 M1 范围

### 2.1 一句话

> 你带着它走路，随口和它说话；它一边陪你聊，一边把这一路的声音、位置和画面记下来，回家后能回放成一份带时间线的旅行记忆。

### 2.2 三个层次（不要混在一个里程碑里）

| 层 | 内容 | 归属里程碑 |
|---|---|---|
| **交互层** | 实时语音对话：听、说、接话、被打断、委派任务 | M1–M4（本计划主体） |
| **记录层** | Trip / Track / Segment / Transcript / Moment / Place | M1 只建表与最小写入；M3 补全 |
| **呈现层** | 地图轨迹、时间线回放、3D 场景 | M3 之后（3D 先做 spike） |

### 2.3 M1 范围（In / Out）

| In | Out |
|---|---|
| PC 模拟设备：真实麦克风 + 扬声器，推送 16k PCM，播放 24k PCM | 真机固件、AEC、硬件编码、v4l2 |
| gRPC 双向流协议 v1（最小 proto） | 浏览器/Web 客户端 |
| 会话运行时：会话生命周期、委托账本、打断、事件转发 | 多设备并发、多租户、鉴权体系 |
| 前台 Qwen-Audio-Live 真实接入（client 委派） | 级联引擎（ASR+LLM+TTS）实现 |
| 后台 agent：LLM + 3 个工具 + 委派处理 | 长期记忆/向量检索/角色人格 |
| 转写、用量、时延落库 | 管理后台、报表、账单 |
| 录制回放（输入/输出 PCM 落文件，用于排障） | 3D 重建实现（只写 spike 结论） |

---

## 3. 架构：Agent Harness

### 3.1 总图

```
┌────────────────────────┐
│  模拟设备 cmd/simdevice │  麦克风 / 扬声器 / 能量 VAD
│  (未来: Orange Pi)      │  本地停播 + 在途音频丢弃
└───────────┬────────────┘
            │ gRPC 双向流 (DeviceEvent ⇅ ServerEvent)
            │ 16k PCM 上行 / 24k PCM 下行 / 控制帧 / 工具调用
┌───────────▼─────────────────────────────────────────────────┐
│  cmd/harness (Go 单进程)                                     │
│                                                             │
│  ┌─────────────┐   ┌──────────────┐   ┌──────────────────┐  │
│  │ gateway     │──▶│ session      │──▶│ engine (前台)     │  │
│  │ gRPC 接入   │   │ 运行时/账本   │   │ iface + fake     │  │
│  │ 设备绑定     │◀──│ 打断/转发     │◀──│ + qwenlive       │  │
│  └─────────────┘   └──────┬───────┘   └──────────────────┘  │
│                           │ delegation.created                │
│                    ┌──────▼───────┐                         │
│                    │ agent (后台) │  LLM + tools + 事实上下文 │
│                    │ 大脑         │  → commentary.append     │
│                    └──────┬───────┘                         │
│                           │ tool call                        │
│                    ┌──────▼───────┐                         │
│                    │ tool 注册/执行│  server-side / device    │
│                    └──────────────┘                         │
│  ┌─────────────┐   ┌──────────────┐   ┌──────────────────┐  │
│  │ store       │   │ trip (domain)│   │ obs (trace/延迟)  │  │
│  │ Postgres    │   │ 纯类型/规则   │   │ 日志/指标/录制     │  │
│  └─────────────┘   └──────────────┘   └──────────────────┘  │
└───────────┬─────────────────────────────────────────────────┘
            │ WebSocket /api-ws/v1/live（client 委派）
┌───────────▼────────────┐
│ Qwen-Audio-Live        │  前台模型：只负责听、说、接话、委派
│ session.model = ...    │  不做推理、不执行工具
└────────────────────────┘
```

### 3.2 组件职责（单一所有权）

| 组件 | 负责 | 明确不负责 |
|---|---|---|
| `gateway` | gRPC 流生命周期、设备身份、帧序号、背压、断线收尾 | 不解析对话语义、不碰供应商协议 |
| `session` | 会话状态机、委托账本（`delegation_id` 生命周期）、打断、事件分发、时延打点 | 不直接调用供应商；不直接写库 |
| `engine`（前台） | 供应商会话：建连、`session.update`、音频转发、事件归一化、错误归一 | 不决定工具该不该执行，不写业务库 |
| `agent`（后台） | 按委托构造上下文、跑 LLM 与工具、返回可播报文本 | 不拥有前台对话上下文；不直接播报（交给 `commentary.append`） |
| `tool` | 工具注册、参数校验、权限、超时、幂等 | 不拼 prompt |
| `trip` | Trip/Track/Segment/Transcript 的纯类型与规则 | 不依赖任何 IO 包 |
| `store` | repo 接口 + Postgres 实现 | 不写业务规则 |
| `obs` | 结构化日志、时延打点、PCM 录制、用量 | 不参与决策 |

依赖方向（硬规则）：`cmd → gateway/session/engine/agent/tool/store`，`session → engine/agent/tool/store`，`trip` 不被任何人反向依赖。**任何包不得使用包级可变全局状态**；依赖在 `cmd` 里构造并注入。

### 3.3 两份上下文，不要试图合并

| 上下文 | 所有者 | 内容 | 生命周期 |
|---|---|---|---|
| **前台对话上下文** | 供应商会话（harness 不镜像） | 最近若干轮说了什么、语气、接话时机 | 一个 WS 连接 |
| **后台事实上下文** | harness | 本场转写窗口、当前时间/位置/行程状态、用户偏好、工具权限 | 跨委托存活，可落库 |
| **产品记录（唯一事实来源）** | harness / store | 逐条转写、时间戳、turn_id、音频片段引用 | 永久 |

规则：
1. harness **不复制**前台模型的对话上下文，只消费它的转写事件。
2. 后台 agent 每次委托只读"当时的"事实快照，不增量同步前台对话。
3. 用户可见的历史与旅行日志，一律以 store 里的转写为准，不以供应商上下文为准。

> 这条是 ct01 用血换来的边界：`REALTIME_VOICE_ARCHITECTURE_DESIGN.md` 明确"前台拥有对话，后台只在处理具体委托时读最新事实"。Yunyez 照抄，不做两份一致性的幻觉。

### 3.4 工具边界与延迟预算

| 类别 | 例子 | 执行位置 | 预算 | 失败表现 |
|---|---|---|---|---|
| 即时设备动作 | `stop_capture`、`mark_moment`、`resume_capture` | 设备（经 harness 下发 `ToolCall`） | 端到端 < 300ms | 设备立即回 `ok=false`，前台说一句失败 |
| 后台工具 | `get_trip_status`、`remember_fact`、`search_nearby`（M3+） | harness | 单步 < 1.5s | 回 `thinking`，最终给可播报失败语 |
| 多步任务 | "把今天走过的地方按顺序说一遍" | 后台 agent 循环 | 总预算 10s，最多 4 步 | 超时降级为"我还没查完" |

**前台不注册任何"需要思考"的工具**。前台工具只允许三类：立刻能做的、参数是确定的、失败也无害的。`stop_capture` 必须是前台工具，因为让用户等 800ms 才停录是不可接受的。

### 3.5 等待期策略（S2S 最大的体验坑）

命中委派时，前台模型可能不说话，用户听到 1–3 秒空白。三层处理：

1. **提示词兜底（主）**：`session.instructions` 里写死"委派前先用一句话确认，例如'我看看'；收到结果后用一句话播报，不要复述全文"。
2. **harness 观察（备）**：若 `delegation.created` 后 2.5s 仍无下行音频，记 `silence_after_delegation`；超过 6s 发 `session.instruction.append` 催一句（M2 默认只观察不干预，M3 再启用）。
3. **后台进度（可选）**：多步任务在第 1 步完成后发 `session.thinking.append`（不播报，只影响后续回答的知识），不要滥用 `commentary`，否则会打断自己。

### 3.6 打断与全双工

- 设备侧：能量 VAD 判定用户开口 → **本地立刻停播并清空 jitter buffer** → 发 `INTERRUPT` → 继续上行音频。
- harness 侧：收到 `INTERRUPT` 后停止向设备转发下行音频、丢弃在途帧、标记当前 turn 为 `interrupted`；前台模型自身的接话由供应商全双工能力处理（`turn_detection=duplex`），harness 不冒充 VAD。
- 记录：被打断的回复按 `text_interrupted` 落库（保留已生成转写），不假装用户听完了。
- **M1 不验证 AEC**：模拟器戴耳机测试，AEC 相关指标标 N/A，真机阶段再验收。这条必须写进验收表，否则会拿假数据当结论。

### 3.7 断线、重连与关闭

| 事件 | 行为 |
|---|---|
| 设备断线 | 会话结束；转写/用量已落库；回收供应商连接 |
| 供应商断线 | 尝试 1 次重连（同配置，新连接）；失败则结束会话并给设备明确错误码 |
| 空闲 | 设备无音频且无委派 180s 后关闭供应商会话（按秒计费，空闲也计费） |
| 主动结束 | 设备发 `STOP` → harness `session.close` → 等 `session.closed`（拿最终 usage）→ 关闭 gRPC 流 |
| Resume | **不做**。恢复语义会把两份状态绑在一起，M1 不值得 |

### 3.8 引擎可切换：接口只允许"对话"语义

```go
// internal/engine/engine.go
type Engine interface {
    Open(ctx context.Context, spec SessionSpec, sink Sink) (Session, error)
}

type Session interface {
    Capabilities() Capabilities           // 全双工/打断/委派/转写/手动提交
    SendAudio(ctx context.Context, pcm []byte, at time.Time) error
    CommitInput(ctx context.Context, turnID string) error // "用户说完了"：duplex 可忽略，按说按停用它触发回答
    Interrupt(ctx context.Context) error
    UpdateFacts(ctx context.Context, facts Facts) error
    Close(ctx context.Context) (Usage, error)
}

type Sink interface {
    OnAudio(pcm []byte, at time.Time)
    OnTranscript(t Transcript)
    OnDelegation(d Delegation)
    OnUsage(u Usage)
    OnError(err error)
}
```

**禁止**：接口里出现 `Recognize()`、`Synthesize()`、`SendASRResult()` 这类阶段方法。一旦出现，S2S 就被迫假装自己是级联，"可切换"立刻退化成两套代码互相迁就（ct01 文档原话：不能要求所有引擎模拟 ASR/LLM/TTS 阶段）。

`CommitInput` 只表达"轮次结束"，不表达识别/合成阶段：duplex 引擎可以忽略它，按说按停模式用它触发回答。`Capabilities.ManualCommit` 让 session 知道该不该依赖它。

M1 只实现两个：`fake`（用于测试与 M1 骨架）和 `qwenlive`（真实）。级联适配器留到 M6+。

### 3.9 为什么级联不做主路径（但不是不做）

- 级联的可控性更高、可解释性更好，但首字延迟受"ASR 说完 → LLM TTFT → TTS 首包"三段串联限制，很难稳定打进 1s。
- 你要的是"旅途同伴"，自然接话、随时插话、语气连贯是产品差异点，S2S 是唯一能直接给到的。
- 级联作为 **Engine 的第二个实现** 在 M6+ 补，用来做 A/B 与降级；不要在 M1 同时写两套。

---

### 3.10 横切关注点怎么挂（为什么不用拦截器链）

ct01 的拦截器链（`Interceptor{Priority, Execute, Finalize}` + 按优先级排序 + `E2EStreamState` 共享状态袋）**不抄**，理由是可验证的：

1. **载体是可变状态袋**：所有拦截器共享同一个 `E2EStreamState`（60+ 字段、5 个 service 实例、4 个 mutex、多个 channel）。这不是解耦，是"共享内存 + 约定"。
2. **语义是"一次请求的洋葱"**：正序 Execute、逆序 Finalize、可短路。Yunyez 的会话是长连接 + 四路并发事件（音频上行、供应商事件、委派结果、打断），没有可包裹的"一次请求"。
3. **链实例不可并发复用**：`InterceptorChainImpl` 持有可变 `currentIndex`，需 `Reset()`；单进程多会话会互相污染。
4. **它优化"加功能"，牺牲"读流程"**：13 个拦截器、最大 2329 行，读一轮要跨 8 个文件。ct01 有团队分摊，你没有。

替代方案（便宜且可逆）：

```go
// 1) 观察/记录/转发：Sink 装饰器，装配顺序一眼可见
engineSink := obs.WithLatency(
    store.WithPersist(
        gateway.ForwardToDevice(devStream),
        db,
    ),
)

// 2) 需要否决/改写：两个显式 Hook，在 session 里直接调用（不靠优先级发现）
type Hook interface {
    BeforeDelegation(ctx context.Context, d *Delegation) error   // 可拒绝：限额/权限
    BeforeSpeak(ctx context.Context, s *Speech) (string, error)  // 可改写：安全/格式
}
```

升级判据（rule of three）：**只有当"按序、可短路、可改写、可逆收尾"的横切逻辑达到 3 个以上，且都落在同一个请求边界内时**，才引入链。后台 agent 的 tool loop（模型→工具→模型）是唯一天然满足"请求边界"的地方，但先用 3 行顺序代码，第 4 个关注点出现再抽。

代价不对称：现在上链会由接口形状决定每个调用点（全仓改）；以后上链只是在已有 `Sink`/`Hook` 上包一层（局部改）。**不做不是固步自封，是保留升级路径的同时不提前付利息。**

---

## 4. 协议设计

### 4.1 设备 ↔ harness：最小 proto

`api/proto/yunyez/v1/gateway.proto`（**冻结版以此文件为准**；下面是设计草案，M1-1 已落地）

```proto
syntax = "proto3";
package yunyez.v1;
option go_package = "yunyez/api/gen/yunyez/v1;yunyezv1";

service ConversationGateway {
  // 一条流 = 一场会话。流断即会话结束。
  rpc Talk(stream DeviceEvent) returns (stream ServerEvent);
}

message AudioSpec {
  int32 sample_rate = 1;   // in: 16000, out: 24000
  int32 channels = 2;      // 1
  int32 bit_depth = 3;     // 16
}

message DeviceEvent {
  oneof body {
    SessionStart start = 1;
    AudioFrame   audio = 2;
    Control      control = 3;
    ToolResult   tool_result = 4;
  }
}

message SessionStart {
  string session_id = 1;        // 设备生成 UUIDv4
  string device_id = 2;
  AudioSpec input_audio = 3;
  string locale = 4;            // zh-CN
  int64  started_at_ms = 5;
}

message AudioFrame {
  bytes pcm = 1;                // s16le, 16k, mono
  uint32 seq = 2;               // 单调递增
  int64  captured_at_ms = 3;
  string turn_id = 4;           // 设备侧本轮 ID；与 END_OF_INPUT 一致
}

message Control {
  enum Command {
    END_OF_INPUT = 0;           // 设备侧 VAD 判定闭口
    INTERRUPT = 1;              // 用户插话，立刻停播
    STOP = 2;                   // 结束会话
  }
  Command command = 1;
  string turn_id = 2;
}

message ToolResult {
  string call_id = 1;
  bool   ok = 2;
  string result_json = 3;
  int64  elapsed_ms = 4;
}

message ServerEvent {
  oneof body {
    SessionReady ready = 1;
    AudioFrame audio = 2;
    Transcript transcript = 3;
    ToolCall tool_call = 4;
    Status status = 5;
    Usage usage = 6;
    Error error = 7;
  }
}

message SessionReady {
  string session_id = 1;
  AudioSpec output_audio = 2;
  string engine = 3;            // qwenlive / fake
}

message Transcript {
  enum Kind { USER = 0; ASSISTANT = 1; }
  Kind kind = 1;
  string text = 2;
  bool   final = 3;
  string turn_id = 4;
  int64  audio_ms = 5;          // 该段语音时长，用于对齐日志时间线
}

message ToolCall {
  string call_id = 1;
  string name = 2;
  string args_json = 3;
  int32  timeout_ms = 4;
}

message Status {
  enum State { CONNECTING = 0; LISTENING = 1; THINKING = 2; SPEAKING = 3; IDLE = 4; CLOSED = 5; }
  State state = 1;
}

message Usage {
  int64 session_seconds = 1;    // 来自 session.usage.updated / session.closed
  int64 backend_tokens = 2;
}

message Error {
  string code = 1;              // 稳定错误码，见 4.4
  string message = 2;
  bool   retryable = 3;
}
```

设计约束：
- `delegation.*` **不下发设备**：设备不需要知道后台 agent 的存在，只知道"有时回应会慢"。这是刻意的信息隐藏。
- 音频不带 12 字节头：采样率/格式在 `SessionStart`/`SessionReady` 协商，帧边界由 gRPC message 保证。
- 每个下行音频帧带 `seq`，设备据此丢帧与截断；`INTERRUPT` 后设备应丢弃所有 `seq <= 已播` 的帧。

### 4.2 事件映射（harness 内部）

| 供应商事件 | harness 处理 | 下发设备 |
|---|---|---|
| `session.updated` | 校验 model/instructions 一致性，返回 `SessionReady` | `ready` |
| `session.output_audio.delta` | base64 解码 → 24k PCM | `audio` |
| `session.input_transcript.delta` | 累积 → 定稿落库 | `transcript(USER)` |
| `session.output_transcript.delta` | 累积 → 定稿落库 | `transcript(ASSISTANT)` |
| `session.delegation.created` | 入委托账本 → 交后台 agent | 无 |
| `session.usage.updated` | 覆盖式记录（是累计快照，不是增量） | `usage` |
| `error` / `session.closed` | 归一化 → 回收 → 结束 | `error` |

### 4.3 音频规格

- 上行：16 kHz / 16 bit / 单声道 PCM，20 ms 一帧（640 B）。
- 下行：24 kHz / 16 bit / 单声道 PCM（供应商原生输出，**不要在 M1 加不必要重采样**）。
- 时间基准：设备用单调时钟打 `captured_at_ms`；harness 记录到达时间；所有时延用单调差，不混墙钟。

### 4.4 会话状态机与错误码

```
CONNECTING ──ready──▶ LISTENING ──END_OF_INPUT──▶ THINKING ──首包音频──▶ SPEAKING
     │                    │                          │                    │
     │                    └────── user 开口 ──────────┴── INTERRUPT ───────┘
     │                                    ▼
     └──────────── error/STOP ────────▶ CLOSED
```

错误码（M1 冻结，后续只增不改义）：

| code | 含义 | 设备行为 |
|---|---|---|
| `SESSION_REJECTED` | 鉴权/设备不存在 | 不重试 |
| `PROVIDER_UNAVAILABLE` | 供应商连不上 | 重试 1 次后提示 |
| `PROVIDER_AUTH` | API key/业务空间错误 | 不重试，运维修 |
| `AUDIO_FORMAT` | 采样率/位深不符 | 不重试 |
| `DELEGATION_TIMEOUT` | 后台超时 | 可重试一次 |
| `TOOL_FAILED` | 设备工具返回失败 | 由前台播报，不重试 |
| `SESSION_CLOSED_BY_PROVIDER` | 供应商主动关闭 | 重试 1 次 |

### 4.5 供应商适配要点（含三个坑）

1. **两个 model 字段**：WS 连接 URL 用 `?model=qwen-audio-3.1-live`，`session.update.session.model` 用前台模型（示例为 `qwen-audio-4.0-realtime-preview`）。写错不会报错，只会静默走默认。
2. **事件名只差一个 s**：Qwen 是 `session.instruction.append`（单数），GPT-Live 是 `session.instructions.append`（复数）。适配器必须按供应商分别映射，不能共用字符串常量。
3. **业务空间专属域名**：`wss://{WorkspaceId}.{region}.maas.aliyuncs.com/api-ws/v1/live`，API Key 与业务空间必须同地域；Key 只在服务端。
4. 旧路径 `/api-ws/v1/realtime` 官方已声明不再维护，新代码一律用 `/api-ws/v1/live`。
5. 全双工的取消/清空事件以官方文档 + 实测为准；harness 的"立刻停播"必须靠本地实现，不能依赖供应商事件到达。

### 4.6 计量

- 供应商：`session.usage.updated` 每 5s 上报累计 `usage.seconds`，`session.closed` 为最终值；**空转、静音、发文字都计费**，且至少计 3 秒。所以空闲会话必须主动关。
- 后台：按 LLM 返回的 token usage 记账。
- 落库：`usage_records(session_id, engine, session_seconds, backend_in, backend_out, started_at, ended_at)`。旧 `cost_records` 的 `sn/model/tokens/cost` 结构不适合，重写。

---

## 5. 新目录结构

```
Yunyez/
├── cmd/
│   ├── harness/              # 服务端主进程（gRPC 网关 + 会话 + 后台）
│   └── simdevice/            # PC 模拟设备（file 模式；live 待真机）
├── api/
│   ├── proto/yunyez/v1/      # 唯一的对外契约
│   └── gen/                  # buf 生成产物（提交入库，便于无工具链环境构建）
├── internal/
│   ├── gateway/              # gRPC 接入、帧序号、背压、流生命周期
│   ├── session/              # 会话状态机、委托账本、打断、时延打点
│   ├── engine/               # 前台引擎
│   │   ├── engine.go         # Engine / Session / Sink 接口与领域类型
│   │   ├── fake/             # 测试用：回显转写 + 合成提示音
│   │   └── qwenlive/         # Qwen-Audio-Live WS 适配器
│   ├── agent/                # 后台大脑：上下文构造、LLM 循环、工具编排
│   ├── tool/                 # 工具注册表、参数校验、超时、幂等
│   ├── trip/                 # 领域模型：Trip/Track/Segment/Transcript/Moment
│   ├── store/                # repo 接口 + memstore + postgres（含内嵌 migrations）
│   └── obs/                  # 日志（log）与 PCM 录制（rec）
├── configs/
│   └── harness.yaml          # 唯一配置入口（环境变量可覆盖）
├── docs/
│   ├── restart-plan.md       # 本文件
│   ├── restart-todolist.md
│   ├── m1-acceptance.md      # 验收证据
│   ├── runbook.md            # 配置/错误码/排障
│   ├── baseline.md
│   └── adr/                  # 决策记录（ADR-001 ~）
├── buf.yaml / buf.gen.yaml
├── Makefile                  # build / test / proto / run-harness / run-sim / lint
└── docker-compose.yml        # 只留 postgres（+ 可选 redis，M1 不需要）
```

规则：
- 不建 `legacy/`、不建 `pkg/`（Go 的 `pkg` 是无意义约定）。
- 一个目录一个职责，目录名即包名，不做多层 `internal/x/y/z`。
- `api/gen` 提交入库：让"clone 下来就能 build"，不要求对方装 protoc。
- `docs/adr/` 每个决策一页，只记"决定了什么、为什么、什么时候会重审"。

---

## 6. 旧代码处置

> **2026-12-09 已执行**：按维护者要求，M5 清理提前到实机测试/代码评审之前完成。
> v0 全部代码已从工作树删除，历史见 tag `v0-legacy`（与 `pre-restart` 同一提交）。

| 路径 | 处置 | 理由 | 时机 |
|---|---|---|---|
| `internal/pkg/agent/llm/qwen/qwen.go` | **移植**到 `internal/agent/llm`（改成 struct + 依赖注入） | 唯一可复用的资产：OpenAI 兼容 SSE 流式客户端 | M3 |
| `internal/pkg/agent/metering/*` | **概念移植**，表与字段重写 | 按会话/按 token 记账的思路对，实现绑死 Postgres 全局 | M3 |
| `internal/pkg/logger/*` | 删除，重写 `internal/obs/log` | 包级单例 + 包级读配置，测试不可隔离 | M1 |
| `internal/common/config/*` | 删除，重写 `internal/config` | 包级 `GetString` 散布全仓；路径语义不一致 | M1 |
| `internal/common/tools/*` | 删除 | 路径解析依赖源码位置/可执行文件位置，三处语义不同 | M1 |
| `internal/pkg/agent/{asr,nlu,tts}/*` | 删除 | 被前台 S2S + 后台 function calling 替代 | M5 |
| `internal/service/voice/**` | 删除 | 半双工管道的全部实现 | M5 |
| `internal/pkg/mqtt/**` | 删除 | 退役 | M5 |
| `internal/pkg/transport/**` | 删除 | TCP/UDP 帧传输无使用方 | M5 |
| `internal/pkg/rtsp/**`、`internal/pkg/media/**`、`internal/video/**`、`docker/{video,rtsp-server}` | 删除 | 只有 sample stream 的玩具，不是资产 | M5 |
| `internal/{app,controller,middleware,model,service/auth,service/device,types,pkg/auth,pkg/postgre,pkg/redis}` | 删除 | M1 不做设备管理/账号；Postgres 直接用 pgx | M5 |
| `ai/**`（Python ASR/NLU/TTS） | 删除 | 文件级能力，与实时无关 | M5 |
| `api/proto/ai/**`、`internal/pkg/types/pb/**` | 删除 | 被新 proto 取代 | M5 |
| `docker/device/**`、`example/mock/**` | 删除 | 被 `cmd/simdevice` 取代 | M5 |
| `fronted/**` | 删除（或 M6 再决定是否重做） | 拼写错误 + 设备管理后台，M1 无用 | M5 |
| `sql/{device,auth}` | 删除 | 无领域归属 | M5 |
| `docs/*.md`（旧） | 删除或移入 `docs/archive/` | 与新技术栈矛盾，留着会误导人和 AI | M5 |
| `AGENTS.md`（原 `QWEN.md`）、`.qwen/**` | **M0 已迁移/删除** | 这是给 AI 的上下文文档；不改它，AI 会按旧结构生成代码。qwen cli 已停用，统一用 AGENTS.md | M0 |
| `README*.md`、`setup-infra.sh` | 重写 | 当前内容与仓库事实不符（`go run .` 跑不了） | M5 |

删除前执行：`git tag v0-legacy && git push --tags`。删除用一个 commit 完成，commit message 写明"移除 v0 遗留代码，见 docs/restart-plan.md 第 6 节"。

---

## 7. 里程碑

> 估时按 **12–15 小时/周** 的单人投入估算，含 30% 缓冲；实际日期以你确认的每周小时数换算。

| 里程碑 | 内容 | 估时 | 出口标准 |
|---|---|---|---|
| **M0 基线** | 打 tag、修 `go build ./...`、重写 AGENTS.md、Makefile、buf、目录骨架（空包 + 编译通过） | 3 天 | `make build test` 通过；AI 上下文文档已指向新架构 |
| **M1 骨架** | proto v1 + 生成代码；gateway/session/simdevice 打通；`fake` 引擎回显；转写落库 | 1 周 | 对着麦克风说一句，设备听到提示音，库里多一条转写 |
| **M2 接通前台** | `qwenlive` 适配器；音频双向；转写/用量；打断；错误归一 | 1.5 周 | ✅ 代码 + mock WS 测试；真实账号连接/10 轮/打断待验 |
| **M3 后台大脑** | 委托处理；LLM 循环；3 个工具；`Delivery` 回注播报 | 1.5 周 | ✅ 代码 + 端到端集成测试（引擎→agent→设备工具→回注）；真实 LLM 待验 |
| **M4 打磨与验收** | 时延打点、PCM 录制回放、错误路径、提示词调优、20 轮验收 | 1 周 | ⏳ 时延日志/录制/runbook 已完成；真实模型验收待维护者执行 |
| **M5 清理** | 删旧代码、重写 README/文档、ADR 归档、compose 精简 | 3 天 | ✅ 仓库只剩新架构；tag `v0-legacy` 保留历史 |
| **M6+ 之后** | 级联引擎适配器 / 3D 可行性 spike / Orange Pi 真机 / Web 控制台 | — | 单独排期 |

**总计：约 6–7 周**（M0–M5）。任何里程碑超时 50%，停下来重新评估范围，不许加人（只有你一个人）。

### 7.1 3D 的边界（防止第二次开两条线）

- M1–M5 期间**不写任何 3D 实现代码**，只写 `internal/trip` 的领域类型与 `internal/recon` 的接口（空实现）。
- 允许开一个 **3–5 天的一次性 spike**（不计入里程碑）：拿手机拍的一段视频，在本地/租用 GPU 上跑 COLMAP → 3DGS，只回答三个问题：能不能出可看场景、单段需要多少 GPU 时间、数据量多大。
- spike 的产出是**一页结论**，不是产品代码。spike 失败不影响 M1–M5。
- 前置未知：你有没有 GPU、显存多大。没有 GPU 就先不排 3D 实现。

---

## 8. M1 验收标准

测量点（全部用单调时钟）：

```
t0 设备 VAD 判定用户闭口
t1 设备发出 END_OF_INPUT
t2 harness 收到 END_OF_INPUT
t3 供应商下发第一个 output_audio.delta
t4 设备收到第一个音频帧
t5 设备播完该回复
```

| 指标 | 目标 | 测法 |
|---|---|---|
| `T_first_audio = t4 - t0`（闲聊，无委派） | P50 ≤ 1200ms，P95 ≤ 2000ms | 20 轮脚本化对话，日志统计 |
| `T_first_filler`（委派场景，前台先说一句） | P50 ≤ 1500ms | 同上 |
| `T_stop`（用户开口 → 设备静音） | ≤ 300ms | 录制音频比对 + 设备日志 |
| `T_delegation`（`delegation.created` → `commentary.append`） | P50 ≤ 2.5s，P95 ≤ 6s | 委托账本 |
| 连续对话 | 20 轮不崩、不串话、不重复播报 | 人工 + 转写核对 |
| 转写完整率 | 每轮 USER/ASSISTANT 至少各 1 条 final | 库内计数 |
| 委托账本 | 每个 `delegation_id` 有 created/执行/结果/耗时 | 库内可查 |
| 错误路径 | 7 个错误码各有一次可复现的触发记录 | 故障注入脚本 |
| 单元测试 | `go test ./...` 通过；`session`/`engine`/`agent` 有 fake 单测 | CI 本地跑 |
| 一键启动 | `docker compose up -d postgres && make run-harness && make run-sim` | 新机器 10 分钟内跑通 |
| AEC / 回声 | **N/A（模拟器戴耳机）** | 真机阶段再验 |

> 首音目标先按"能达标"设，M2 测出真实基线后再校准。**不要为了达标去砍掉委派**——委派是这个架构的核心，慢就要优化上下文与提示词，不是删功能。

---

## 9. 风险登记

| 风险 | 触发信号 | 缓解 |
|---|---|---|
| 供应商协议变动 | 官方文档改事件名/路径 | 适配器只依赖 8 个事件；事件名集中在一个映射文件；锁定版本并记录 |
| 空闲计费 | 月底账单异常 | 180s 空闲自动关闭；`usage.updated` 打点；开发期用短会话 |
| 后台深链拖慢首音 | `T_first_filler` P95 > 2s | 提示词先确认；限制工具步数；上下文只带最近 6 轮 |
| 两份上下文漂移 | 用户说"你刚才不是说…"而模型不认 | 不合并上下文；需要时由 harness 以 `UpdateFacts` 注入事实，不注入对话 |
| 模拟器测不出 AEC | 真机一说话就自激 | 模拟器戴耳机；AEC 标 N/A；真机阶段单列验收 |
| 3D 研究风险 | spike 出不了可看场景 | spike 限时 3–5 天；失败则改用现成服务/推迟，不硬啃 |
| 单人注意力分散 | 同时改两个模块 | 一次只开一个里程碑；`WIP=1`；旧代码在 M5 前不碰 |
| gRPC 弱网断线 | 4G 下频繁断 | M1 不做 resume；错误码可重试；真机阶段再评估 AOQ/WebRTC |

---

## 10. 待确认（Open Questions）

1. **GPU**：有没有独立显卡/租用预算？显存多大？——决定 3D spike 能否执行、是否考虑自托管 S2S。
2. **每周投入小时**：确认后我把里程碑换算成日期；当前按 12–15h/周估。
3. **Qwen-Audio-Live 业务空间**：是否已开通、地域（如华北2北京）、WorkspaceId？这决定 M2 能否开工。
4. **语言范围**：M1 只做中文，还是中英都要？影响提示词与验收用例。
5. **Web 控制台**：`fronted/` 直接删，还是 M6 重做一个只读的回放页？

---

## 11. ADR 摘要（决策记录）

| ADR | 决策 | 一句话理由 | 重审条件 |
|---|---|---|---|
| ADR-001 | 前台语音模型不推理，所有推理/工具在后台 agent | 前台只做听/说/接话，延迟与表达最优；推理可换模型 | 供应商原生推理足够好且工具可控 |
| ADR-002 | 设备链路用 gRPC 双向流，不用 MQTT | 连续音频是流不是消息；MQTT 扇出/队头阻塞/无会话亲和 | 真机弱网实测 gRPC 不可用 |
| ADR-003 | M1 不做会话 resume | 恢复语义要求两份状态强一致，成本高于收益 | 真机长时间移动场景强需求 |
| ADR-004 | 不 import `ct01-grpc`，自定义最小 proto | 一千多行用不上的类型会成为长期负担 | 需要与 ct01 设备互通 |
| ADR-005 | MQTT 与 12 字节头退役 | 两端算法不一致、CRC 从不校验、无版本协商 | 无 |
| ADR-006 | 同仓原地重启，M1 收尾删旧 | 单人无用户，历史留 git，不维护两套 go.mod | 无 |
| ADR-007 | 委派用 client 模式，不用 responses 模式 | 设备动作与自有工具只能在 harness 执行 | 纯客服类场景无需设备动作 |
| ADR-008 | 前台工具只放即时动作 | "停/标记"延迟敏感，推理类必须走后台 | 后台延迟降到 300ms 内 |
| ADR-009 | 不引入拦截器链，用 Sink 装饰器 + 两个显式 Hook | 链的前提是"一次请求的洋葱 + 共享可变状态"，与长连接并发事件模型冲突 | 出现 ≥3 个"按序/可短路/可改写/可逆收尾"的同类横切逻辑 |

---

## 12. 参考

- Qwen-Audio-Live：https://help.aliyun.com/zh/model-studio/qwen-audio-live
- qwen-audio-3.1-live 模型页：https://www.alibabacloud.com/help/es/model-studio/qwen-audio-3-1-live
- GPT-Live-1：https://openai.com/zh-Hans-CN/index/introducing-gpt-live-1-in-the-api/
- GPT-Live 委派：https://developers.openai.com/zh-Hans/api/docs/guides/live-delegation
- ct01 统一对话运行时（三引擎设计，重点读第 1、3、5 节）：`/home/neoh/work/sybran/clt01_embed_backend/docs/conversation/REALTIME_VOICE_ARCHITECTURE_DESIGN.md`
- ct01 Live 边界：`/home/neoh/work/sybran/clt01_embed_backend/docs/conversation/LIVE_CONVERSATION.md`
- ct01 云端 E2E 协议：`/home/neoh/work/sybran/ct01-ai-ability/ct01-grpc/v2/e2e_conversation.proto`
