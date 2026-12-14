# M4 评审验收清单（真实账号）

> 用途：重构已完成、旧代码已删除。本清单供维护者在 code review 时用真实账号验证 M4。
> 未通过的项不要改成"通过"；记录现象即可，后续按 issue 修。

## 0. 前置

- [ ] `make build`、`make lint`、`make test` 全绿
- [ ] 有 Qwen-Audio-Live 业务空间（WorkspaceId + 同地域 API Key）
- [ ] 有 DashScope 兼容接口的 Key（后台 agent 用）
- [ ] 一段 16kHz / 16bit / 单声道 WAV（可用 `ffmpeg` 转）
- [ ] 可选：云 Postgres DSN（不配则用内存存储，进程退出即丢）

## 1. 基线回归（无密钥）

```bash
./bin/harness &
./bin/simdevice --wav storage/test/yunyez-test.wav --out storage/test/out.pcm --realtime=false
```

- [ ] 看到 `ready → listening → thinking → 两条转写 → speaking → closed`
- [ ] `out.pcm` = 14400 字节（fake 固定 300ms/24k）
- [ ] `storage/rec/<session>/turn-1_{in,out}.pcm` 存在

## 2. 真实前台模型（qwenlive）

真实引擎只能通过运行时配置启用：需要 Postgres + 主密钥，并用 `ctl` 写入渠道（见 runbook）。

```bash
export YUNYEZ_SECRETS_MASTER_KEY='<base64 32B 或 64 位 hex>'
export YUNYEZ_STORE_DRIVER=postgres
export YUNYEZ_STORE_POSTGRES_DSN='postgres://...'

./bin/ctl -cmd set-live \
  -workspace-id <workspace> -region cn-beijing \
  -api-key <key> -model qwen-audio-4.0-realtime-preview -voice yunshu \
  -instructions "你是一位随身旅伴，用简短中文口语回应。"

./bin/harness &
./bin/simdevice --wav <你的.wav> --realtime=true
```

- [ ] `[ready] engine=qwenlive`
- [ ] 有下行音频，`out.pcm` 非空
- [ ] 有 user / assistant 转写（每轮至少各一条 final）
- [ ] 连续 10 轮（换不同 WAV 或重复）不崩、不串话
- [ ] 中途发 `INTERRUPT`（simdevice 暂未暴露按键；可临时改代码或跳过，记录为未验）
- [ ] 记录首音：harness 日志 `first_audio_out since_end_of_input_ms=...`

## 3. 后台 agent 与工具

```bash
./bin/ctl -cmd set-agent \
  -base-url https://dashscope.aliyuncs.com/compatible-mode/v1 \
  -api-key <key> -model qwen-plus
```

委派账本需要 Postgres 才能查（上一节的 Postgres 配置保持即可）：

```bash
export YUNYEZ_STORE_DRIVER=postgres
export YUNYEZ_STORE_POSTGRES_DSN='postgres://...'
```

- [ ] 说"标记一下这里" → simdevice 打印 `[tool_call] mark_moment ...` 并回 `ToolResult`
- [ ] 前台播报一句确认（`commentary.append` 生效）
- [ ] `SELECT id,status,result,elapsed_ms FROM delegations;` 有 resolved 记录
- [ ] 说"先别录了" → `stop_capture` 生效
- [ ] 说"我今天走了多久" → `get_trip_status` 返回行程时长/片段数
- [ ] 缺参数时不猜执行（例如只说"标记"没有备注）
- [ ] 工具失败时前台播报失败话术，不静默

## 4. 故障注入

- [ ] 错误 API Key → 明确错误（`PROVIDER_AUTH` 或 `UNAUTHENTICATED`），不无限重试
- [ ] 错误 WorkspaceId/地域 → 握手失败或鉴权失败，有清晰日志
- [ ] 设备 token 错误 → `UNAUTHENTICATED`
- [ ] 同一 `session_id` 重复连接 → `AlreadyExists`
- [ ] 采样率不对的 WAV → simdevice 直接拒绝
- [ ] 断网 5 秒 → 会话结束、进程不 hang、日志有原因

## 5. 记录表（填完再评审）

| 项 | 实测 | 备注 |
|---|---|---|
| 首音（t2→t3）P50/P95 | | 服务端日志 |
| 设备侧首音（t0→t4） | | 需要真机或音频设备；WSL 无声卡则为 N/A |
| 10 轮成功率 | | |
| 委派成功率 | | |
| 工具成功率 | | |
| 失败/异常 | | |

## 已知限制（评审时按事实确认，不要当 bug 误报）

1. **无 AEC**：文件模式没有麦克风/扬声器，回声相关无法验；真机阶段验收。
2. **无空闲自动关闭**：M2-5 只接了用量，180s 空闲关闭未实现。
3. **无断线重连**：断线即会话结束（M1 决策）。
4. **打断**：设备侧停播 + 供应商 duplex 自行接话；未接供应商取消事件。
5. **模拟设备只有 file 模式**：live 模式（真实麦/喇叭）留到真机阶段。
6. **提示词调优**：需真实模型反馈后再迭代，当前是首版。

## 回退

- 旧代码：`git checkout v0-legacy`
- 重启前基线：`git checkout pre-restart`
- 本次完成点：`git checkout v1.0-restart`
