// Package obs 提供可观测性基础设施：结构化日志、时延打点、PCM 录制与用量记录。
//
// 它通过装饰 engine.Sink 挂接到链路上（见 ADR-009），必须保持透明转发。
//
// 不负责：参与任何业务决策。
package obs
