# M1 验收记录（fake 引擎 + 文件模式模拟设备）

日期：2026-12-09
环境：WSL + Arch Linux；无本地 Postgres、无声卡
范围：M1 骨架闭环。**不含**真实 Qwen-Audio-Live（M2）。

## 复现步骤

```bash
make build
go build -o bin/harness ./cmd/harness
go build -o bin/simdevice ./cmd/simdevice

./bin/harness &
./bin/simdevice --wav storage/test/yunyez-test.wav \
                --out storage/test/sim-out.pcm --realtime=false
```

测试音频：1 秒 440Hz 正弦，16kHz / 16bit / 单声道（`storage/test/yunyez-test.wav`，已被 gitignore）。

## 实测输出

```
[ready] session=sim-1796811737993201231 engine=fake out=24000Hz
[status] STATE_LISTENING
[status] STATE_THINKING
[transcript:user:final] （fake）你好
[transcript:assistant:final] （fake）我听到了
[status] STATE_SPEAKING
[status] STATE_CLOSED
[done] session=sim-1796811737993201231 transcripts=2 audio_frames=1 audio_bytes=14400 out=storage/test/sim-out.pcm
```

录制产物：

```
storage/rec/<session>/turn-1_in.pcm   32000 字节  # 1s @16k/16bit/mono
storage/rec/<session>/turn-1_out.pcm  14400 字节  # 300ms @24k/16bit/mono
```

## 自动化覆盖（`make test`，含 `-race`）

| 包 | 覆盖 |
|---|---|
| `gateway` | bufconn 端到端：Ready → 音频 → END_OF_INPUT → 转写/音频 → STOP → EOF；错误令牌返回 Unauthenticated；重复 session 返回 AlreadyExists |
| `session` | 状态机、t2/t3 打点、转写落库、打断丢弃、Hook 拒绝委派/播报、录制写入 |
| `store/memstore` | 生命周期、深拷贝、排序稳定性（同刻按插入序）、委派账本、用量覆盖 |
| `engine/fake` | 回显、打断丢弃、关闭后拒绝、并发发送 |
| `trip` | 时间范围、经纬度、单调性、封口约束 |
| `obs/rec` | 追加写、路径收敛、关闭幂等 |
| `cmd/simdevice` | WAV 解析与格式拒绝 |

## 不得声称已验证的项

- **真实 Qwen-Audio-Live**：连接、时延、打断、委派均未验证（M2，需要业务空间 WorkspaceId 与 API Key）。
- **Postgres**：迁移与 repo 未在真库执行；集成测试由 `YUNYEZ_TEST_POSTGRES_DSN` 门控，默认跳过。
- **AEC / 回声**：模拟器文件模式无麦克风与扬声器，相关指标 N/A；真机阶段验收。
- **首音 P50/P95**：fake 引擎没有网络与模型耗时，测出的数字无意义，不作为结论。
