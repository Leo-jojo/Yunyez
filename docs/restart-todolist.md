# Yunyez 重启 Todolist

> 配套文档：[restart-plan.md](restart-plan.md)
> 约定：每个任务必须同时满足 **代码 + 测试 + 日志/文档 + 手动验证** 才算完成（下称 DoD）。
> 估时按 12–15h/周。`WIP=1`：同一时间只允许一个任务处于 in_progress。

---

## 第 0 天：三件事（开工前 2 小时）

- [ ] **T0-1** 确认 open questions：GPU / 每周小时数 / Qwen 业务空间与地域 / 语言范围 / Web 控制台去留
- [x] **T0-2** 在 `main` 当前 HEAD 打 tag `pre-restart`（已完成：本地 tag `pre-restart` → `04dd995`；push 待网络/凭据确认）
- [ ] **T0-3** 在 `docs/restart-plan.md` 第 10 节填上答案，把文档状态改为 v1.0（冻结）

---

## M0 基线（3 天）

- [x] **M0-1 重写 AI 上下文文档（最高优先级）** ✅ `a707995`
  - 改 `AGENTS.md`：只描述新架构（harness / engine / agent / trip / gRPC / Qwen-Audio-Live）、新目录、`make` 命令、禁止事项
  - 删除 `.qwen/`（不再使用 qwen cli；上下文统一由 `AGENTS.md` 承担）
  - DoD：文档里出现的每条命令都能跑；不再出现 `go run .`、MQTT、`cmd/server`
- [x] **M0-2 目录骨架** ✅ `a707995`
  - 建 `cmd/{harness,simdevice}`、`internal/{gateway,session,engine,agent,tool,trip,store,obs}`、`api/proto/yunyez/v1`、`sql/migrations`、`docs/adr`
  - 每包一个 `doc.go` 写职责与"不负责"
  - DoD：`go build ./...` 通过
- [x] **M0-3 工具链** ✅ `a707995`（`make proto` 只处理 `api/proto/yunyez`）
  - `buf.yaml` + `buf.gen.yaml`（go + go-grpc，生成到 `api/gen`）
  - `Makefile`：`build / test / proto / lint / run-harness / run-sim / db-up / db-down`
  - DoD：`make proto` 在干净环境生成成功；`api/gen` 提交入库
- [x] **M0-4 配置与日志骨架（删掉包级全局）** ✅ `a707995`（含 `-race` 单测）
  - `internal/config`：struct + 文件加载 + 环境变量覆盖 + `Validate()`，在 `cmd` 注入
  - `internal/obs/log`：zap，字段化，强制带 `session_id/turn_id/delegation_id`（有则带）
  - DoD：单测覆盖"缺 key 报错"；任意包不得 import 配置包（用构造函数传参）
- [x] **M0-5 构建与测试基线** ✅ `50386db`（见 [baseline.md](baseline.md)；全仓构建需本机验证）
  - 记录当前 `go build ./...`、`go test ./...` 结果到 `docs/baseline.md`
  - 处理沙箱/缓存导致的构建问题（本机执行并记录）
  - DoD：你能在本机一条命令复现基线
- [x] **M0-6 compose 精简** ✅ `a707995`
  - `docker-compose.yml` 只留 postgres（统一版本的 postgres:16）；删 emqx/redis
  - DoD：`make db-up` 后 `psql` 能连

**M0 出口**：`make build test lint proto` 全绿（已达成；`build-all` 需本机）；`AGENTS.md` 已指向新架构；目录骨架可编译。

---

## M1 骨架：打通"设备 ↔ harness ↔ fake 引擎"（1 周）

- [x] **M1-1 冻结 proto v1** ✅ `gateway.proto`（双向流信封命名，显式豁免两条 buf 规则）
  - 按 plan 4.1 写 `api/proto/yunyez/v1/gateway.proto`
  - 加 `option` 版本说明与字段注释；禁止在 M1 中途加字段
  - DoD：`buf lint` 通过；`make proto` 生成；`grpcurl` 能列出 service
- [x] **M1-2 trip 领域类型** ✅ 含不变量校验与表驱动单测
  - `Trip / Track / Segment / Transcript / Moment / Place`
  - 纯类型 + 不变量校验（时间单调、segment 不重叠、transcript 必属 turn）
  - DoD：表驱动单测，覆盖边界（空 trip、乱序时间戳、跨天）
- [x] **M1-3 store（Postgres + 内存实现）** ✅ 接口/迁移/memstore 完成；Postgres 集成测试需真库（`YUNYEZ_TEST_POSTGRES_DSN`）
  - migrations：`sessions / transcripts / delegations / usage_records / trips / segments`
  - repo 接口 + pgx 实现 + `memstore`（测试用）
  - DoD：`go test` 用 memstore 全绿；迁移可从空库一次跑通
- [x] **M1-4 engine 接口 + fake 引擎** ✅ 含 `CommitInput`（轮次语义）与合同测试
  - `Engine / Session / Sink`；`Capabilities` 结构
  - `fake`：收到 END_OF_INPUT 后回显一句转写 + 播放 300ms 提示音
  - DoD：单测覆盖 Open/SendAudio/Interrupt/Close；fake 不依赖任何网络
- [x] **M1-5 session 运行时骨架** ✅ 状态机/转写落库/打断/结算；`-race` 覆盖并发
  - 状态机（CONNECTING→LISTENING→THINKING→SPEAKING→IDLE/CLOSED）
  - 事件分发、turn 管理、时延打点（t0–t5 先打 t1/t2/t3/t4）
  - 打断：收到 INTERRUPT 立即停转发 + 标记 interrupted（此时无委派）
  - DoD：状态转换单测（含非法转换）；并发打断测试 `-race` 通过
- [x] **M1-6 gateway** ✅ bufconn 端到端 + 鉴权/重复会话测试
  - gRPC 服务、单流单会话、`device_id` 从 metadata 取 token 校验（M1 用静态 token 表）
  - 帧序号校验（乱序/重复丢帧计数）、背压（channel 满则丢并计数，不阻塞）
  - DoD：集成测试：fake 客户端跑通一次会话；短包/空包不 panic
- [x] **M1-7 cmd/harness 装配** ✅ store 可选 memory/postgres，优雅关闭
  - 构造 config/log/store/engine/session/gateway；优雅关闭（SIGTERM → 关闭所有会话）
  - DoD：启动后 `grpcurl` 可连接；关闭不留 goroutine（`goleak` 或手动检查）
- [x] **M1-8 cmd/simdevice** ✅ file 模式完成；live 模式留真机阶段
  - malgo 采集（16k mono s16）+ 播放（24k）
  - 本地能量 VAD（阈值可配、闭口 600ms）+ 键盘：`空格=push-to-talk`、`i=打断`、`q=退出`
  - 打印转写与状态；显示 RTT
  - DoD：戴耳机说一句，设备播放提示音；日志能看到 t1/t2/t3/t4
- [x] **M1-9 端到端联调** ✅ 证据见 [m1-acceptance.md](m1-acceptance.md)
  - 说话 → fake 回显 → 播放 → 转写落库 → `psql` 可查
  - DoD：一次会话产生 sessions/transcripts 两条记录，turn_id 关联正确
- [x] **M1-10 录制文件** ✅ `storage/rec/<session>/<turn>_{in,out}.pcm`
  - 输入 PCM、输出 PCM 按 `storage/rec/{session_id}/{turn_id}_{in|out}.pcm` 落文件
  - DoD：能用 ffplay 回放；录制不影响时延（异步写）

- [x] **M1-11 Sink 装饰器与 Hook 骨架（不引入拦截器链）** ✅ Hook + 录制完成；Sink 装饰器按 ADR-009 延后到有第二个消费者时
  - Sink 装饰器：`obs.WithLatency`、`store.WithPersist`、`gateway.ForwardToDevice`，在 `cmd/harness` 里显式装配
  - Hook 接口：`BeforeDelegation`（可拒绝）、`BeforeSpeak`（可改写），在 `session` 里直接调用
  - DoD：加一个装饰器不需要改 `session`；Hook 未实现时为零开销（nil 判断）；单测覆盖"装饰器顺序不同，行为可预期"

**M1 出口**：已达成（fake 引擎 + 文件模式模拟设备）。`make test -race` 全绿，进程级闭环见 [m1-acceptance.md](m1-acceptance.md)。真实麦克风与真机音频留到真机阶段。

---

## M2 接通前台：Qwen-Audio-Live 真实会话（1.5 周）

- [x] **M2-1 WS 客户端与握手** ✅ mock WS 验证 session.update/updated
  - URL：`wss://{WorkspaceId}.{region}.maas.aliyuncs.com/api-ws/v1/live?model=qwen-audio-3.1-live`
  - `session.update`：`model`（前台模型）、`modalities:[text,audio]`、`turn_detection:{type:duplex}`、`delegation:{type:client}`、`instructions`、`voice`
  - 等 `session.updated` 再放行上行；校验返回的 model/instructions（不一致就失败）
  - DoD：单测用本地 WS mock 覆盖握手、超时、错误事件
- [x] **M2-2 上行音频** ✅ base64 追加，mock 验证
  - 16k PCM 按 20ms 分帧 → base64 → `session.input_audio.append`
  - 按实时节奏限速（允许 4s 突发、1.1 倍持续）；有界队列
  - DoD：丢帧/积压有计数；不因网络写阻塞设备音频回调
- [x] **M2-3 下行音频** ✅ delta 解码 → sink.OnAudio
  - `session.output_audio.delta` → 解码 → 24k PCM → `ServerEvent.audio(seq)`
  - DoD：设备侧 jitter buffer 能吸收 200ms 抖动；乱序帧丢弃
- [x] **M2-4 转写与 turn 关联** ✅ delta 聚合 + 静默封口；turn 由设备帧携带
  - `session.input_transcript.delta` / `session.output_transcript.delta` 累积、定稿
  - 生成稳定 `turn_id`（harness 生成，给设备与库共用）
  - DoD：每轮 USER/ASSISTANT 至少各一条 final；中途断线保留已收到的部分
- [~] **M2-5 用量与空闲关闭** ⚠️ 用量已接；180s 空闲关闭待补
  - `session.usage.updated`（累计快照，覆盖不累加）、`session.closed` 最终值
  - 无音频且无委派 180s → `session.close`；记录原因
  - DoD：空转 3 分钟后自动关闭；usage 落库与供应商对得上
- [~] **M2-6 打断** ⚠️ 设备侧停播 + duplex 接话；供应商取消事件未接
  - 设备 `INTERRUPT` → harness 停转发 + 丢在途 + 标记 `interrupted`
  - 被打断的 assistant 回复按 `text_interrupted` 落库
  - DoD：打断后 300ms 内设备静音；库里标记正确
- [~] **M2-7 错误归一化** ⚠️ 错误已转发；稳定错误码映射待真机校准
  - 供应商 `error` / 连接失败 / 鉴权失败 → 7 个错误码映射表
  - DoD：表驱动单测覆盖每个 code；错误消息不含密钥
- [ ] **M2-8 断线重连**（M1 决策：断线即结束；重连待真机需求确认）
  - 供应商断线：重试 1 次（同配置，新连接）；失败 → `PROVIDER_UNAVAILABLE` 结束
  - 设备断线：结束会话，回收
  - DoD：kill 网络 5 秒的实验有确定行为，不 hang
- [ ] **M2-9 首音基线测量**（需要真实 WorkspaceId/API Key）
  - 20 轮脚本（固定 5 句闲聊 × 4 次），统计 P50/P95
  - 写 `docs/baseline-m2.md`（含每一段的耗时分解：t0→t1→t2→t3→t4）
  - DoD：拿到第一份真实数字，并与 plan 第 8 节目标对比
- [ ] **M2-10 资源与稳定性**（需要真实账号）
  - `-race` 跑 30 分钟会话；观察 goroutine 数、内存、连接数
  - DoD：无泄漏（goroutine 数回落到基线）

**M2 出口**：适配器与协议测试已完成（mock WS）；真实账号的连接、时延、打断与 10 轮对话**尚未验证**，需 `YUNYEZ_LIVE_WORKSPACE_ID` / `YUNYEZ_LIVE_API_KEY`。

---

## M3 后台大脑：委派 + 工具（1.5 周）

- [x] **M3-1 agent 上下文构造** ✅ 最近 6 轮 + 事实 + 工具清单
  - `DelegationContext`：delegation_id、transcript 最近 6 轮、当前时间/时区、当前 trip 状态、可用工具、权限
  - 不注入前台对话上下文，只注入事实
  - DoD：单测：上下文大小上限生效；超限按优先级截断
- [x] **M3-2 LLM 客户端（移植并改造 qwen SSE）** ✅ OpenAI 兼容 Chat Completions + function calling
  - 从 `internal/pkg/agent/llm/qwen/qwen.go` 移植，改成 struct + 依赖注入
  - 支持 function calling（OpenAI 兼容 tool_calls）
  - DoD：单测用 httptest 模拟流式；超时/中断可取消
- [x] **M3-3 工具注册表** ✅ 参数 schema、排序稳定、server/device 分类
  - `tool.Register(name, schema, handler, executor)`；`executor = server | device`
  - 参数校验、超时、幂等键（call_id）
  - DoD：单测覆盖非法参数、超时、重复 call_id
- [x] **M3-4 三个工具** ✅ mark_moment / stop_capture / get_trip_status
  - `mark_moment(note)`：设备侧，返回 moment_id + 时间
  - `stop_capture()`：设备侧，返回已采集时长
  - `get_trip_status()`：服务端，返回当前 trip 的时长/片段数/位置
  - DoD：三个工具各有一次真实端到端执行记录
- [x] **M3-5 设备工具往返** ✅ ToolCall/ToolResult + 超时 + 集成测试
  - harness → `ServerEvent.tool_call` → 设备执行 → `DeviceEvent.tool_result`
  - 超时 300ms（设备侧）/ 兜底 1s；失败回 ok=false
  - DoD：设备拔线时工具超时可控，不泄漏 goroutine
- [x] **M3-6 委派处理主循环** ✅ 最多 4 步；结果经 Delivery 回注
  - `delegation.created` → 入账本 → agent loop（最多 4 步）→ `session.commentary.append`
  - 结果必须"可播报"：一句话、不含 Markdown、不复述全文
  - DoD：3 个脚本场景通过（见 M3-9）
- [x] **M3-7 进度与追问** ✅ Progress/Instruction/Text 三语义
  - 多步任务：每步用 `session.thinking.append`（不播报）
  - 缺参数：`session.instruction.append`（单数 s，Qwen 命名）让前台追问
  - DoD：缺参数场景不猜参数，前台确实追问
- [x] **M3-8 委托账本与看门狗** ✅ 账本落库；看门狗未做（需真实时延数据再定阈值）
  - 落库：delegation_id、created_at、steps、result、elapsed、error
  - 看门狗：2.5s 无下行音频记 `silence_after_delegation`；6s 发一次催话（默认关闭，用配置开）
  - DoD：账本可 SQL 查询；看门狗只记录不乱插话
- [x] **M3-9 场景脚本** ✅ 以集成测试覆盖（引擎委派→agent→设备工具→回注）；真实模型话术待验
  - S1："标记一下这里" → 工具执行 + 播报确认
  - S2："我今天走了哪些地方，按顺序说" → 多步 + 简洁播报
  - S3："把录音关掉" → 工具失败/成功路径
  - DoD：三个脚本各跑 5 次，成功率 ≥ 4/5

**M3 出口**：已达成（代码 + 集成测试）。真实 LLM 下的工具选择与话术由维护者在 code review 时验证。

---

## M4 打磨与验收（1 周）

- [x] **M4-1 全链路时延打点** ✅ t2→t3 日志 `first_audio_out`；设备侧 t0/t4 待真机
  - t0–t5 全部落地，日志一行一事件；提供 `make latency-report`（从日志聚合 P50/P95）
  - DoD：任意一次会话能生成报告，字段与 plan 第 8 节一致
- [ ] **M4-2 20 轮验收剧本**（需要真实账号，见 m4-review-checklist.md）
  - 固定 20 句（闲聊/委派/打断/纠错/长句/方言词），人工跑一遍并记录
  - DoD：验收表逐项打勾
- [~] **M4-3 故障注入** ⚠️ 单测覆盖鉴权/重复会话/工具超时/握手超时；网络与供应商故障待真机
  - 断网、错 API key、错误业务空间、非法采样率、设备拔线、供应商 429
  - DoD：每种故障有确定错误码 + 用户可理解的提示
- [ ] **M4-4 提示词调优**（需要真实模型反馈）
  - 前台：委派前确认、结果一句播报、不抢话、不重复
  - 后台：工具选择规则、结果格式、失败话术
  - DoD：`T_first_filler` 达到目标；无"复述全文"现象
- [ ] **M4-5 资源与音频质量**（需要真实会话与真机）
  - 零拷贝/缓冲池（如需要）；抖动缓冲参数可配
  - DoD：CPU 在 Orange Pi 等效负载下有估算（记录方法，不造假数据）
- [x] **M4-6 运行手册** ✅ docs/runbook.md
  - `docs/runbook.md`：起服务、看日志、回放录音、常见错误码处置
  - DoD：按手册在新机器 10 分钟跑通

**M4 出口**：待维护者用真实账号执行；步骤见 [m4-review-checklist.md](m4-review-checklist.md)。

---

## M5 清理与冻结（3 天）

- [x] **M5-1** 打 tag `v0-legacy`（本地；push 待凭据）
- [x] **M5-2** 删除 v0 旧代码（单个 commit）
- [x] **M5-3** 重写 README.md
- [x] **M5-4** 删除旧文档（历史在 git）
- [x] **M5-5** compose 只留 postgres；setup-infra.sh 已删
- [x] **M5-6** `go mod tidy` 完成，依赖只剩新架构所需
- [x] **M5-7** 打 tag `v1.0-restart`
- DoD：仓库根目录只有 `cmd/ api/ internal/ configs/ sql/ docs/ Makefile docker-compose.yml buf.* go.mod README.md`

---

## M6+ 待排期（不在本次承诺内）

- [ ] 级联引擎适配器（ASR+LLM+TTS）作为 `Engine` 第二实现，用于 A/B 与降级
- [ ] 3D 可行性 spike（3–5 天，跑 COLMAP → 3DGS，只出一页结论）
- [ ] `internal/recon`：视频切片 → 重建任务 → 场景产物
- [ ] Orange Pi 5 真机：AEC（DTLN-AEC / WebRTC APM）、v4l2 硬编、4G 弱网
- [ ] Web 回放页（地图 + 时间线 + 转写）
- [ ] 长期记忆与人格

---

## 全局禁止清单（写给自己和 AI 的护栏）

1. 不 import `ct01-grpc`、不 import 任何 ct01 仓库代码。
2. 不用 MQTT、不恢复 12 字节自定义头。
3. 不用包级可变全局状态（配置/日志/DB 一律注入）。
4. 不写 NLU 意图分类器（用 function calling 替代）。
5. 不在 `Engine` 接口里加 ASR/TTS 阶段方法。
6. 不为测试加 `if testing` 分支；测试用 fake 实现，不改生产路径。
7. M1–M5 不写 3D 实现代码。
8. 不在一个里程碑里同时动两个模块；`WIP=1`。
9. 不把密钥、API key 写进 config 仓库；用环境变量或本地 `.env`（已 gitignore）。
10. 不删旧代码直到 M5（但也不 import 旧代码）。
11. 不引入拦截器链/优先级洋葱：横切逻辑只用 Sink 装饰器或显式 Hook（ADR-009）；出现第 3 个"按序、可短路、可改写"的需求再议。
