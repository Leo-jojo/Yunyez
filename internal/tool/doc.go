// Package tool 负责工具注册、参数校验、超时与幂等。
//
// 工具分两类：server（在 harness 内执行）与 device（经 gateway 下发设备执行，如停录/标记地点）。
//
// 不负责：拼 prompt、决定何时调用（那是 agent 的事）。
package tool
