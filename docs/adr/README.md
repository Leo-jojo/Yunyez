# 架构决策记录

每个决策一页，只记"决定了什么、为什么、什么时候会重审"。

| ADR | 决策 | 状态 | 位置 |
|---|---|---|---|
| ADR-001 | 前台语音模型不推理，推理与工具在后台 agent | 已采纳 | [restart-plan §11](../restart-plan.md) |
| ADR-002 | 设备链路用 gRPC 双向流，不用 MQTT | 已采纳 | 同上 |
| ADR-003 | M1 不做会话 resume | 已采纳 | 同上 |
| ADR-004 | 不 import `ct01-grpc`，自定义最小 proto | 已采纳 | 同上 |
| ADR-005 | MQTT 与 12 字节自定义头退役 | 已采纳 | 同上 |
| ADR-006 | 同仓原地重启，收尾删旧 | 已采纳（已执行） | 同上 |
| ADR-007 | 委派用 client 模式，不用 responses 模式 | 已采纳 | 同上 |
| ADR-008 | 前台工具只放即时动作 | 已采纳 | 同上 |
| ADR-009 | 不引入拦截器链，用 Sink 装饰器 + 显式 Hook | 已采纳 | [restart-plan §3.10](../restart-plan.md) |
| [ADR-010](ADR-010-runtime-config.md) | 运行时配置放数据库、文件只做引导与兜底 | 已采纳 | 本目录 |

后续新增决策请直接在 `docs/adr/` 建文件，并在上表补一行。
