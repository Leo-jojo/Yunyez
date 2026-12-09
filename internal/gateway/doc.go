// Package gateway 负责设备接入：gRPC 双向流、设备身份、音频帧序号、背压与流生命周期。
//
// 约定：一条流 = 一场会话；流断即会话结束（M1 不做 resume）。
//
// 不负责：对话语义、供应商协议、工具执行。
package gateway
