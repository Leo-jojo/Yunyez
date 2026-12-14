// Package engine 定义前台语音引擎的接口与领域类型。
//
// 接口只允许"对话语义"（Open / SendAudio / Interrupt / UpdateFacts / Close 与 Sink 事件），
// 禁止出现 Recognize / Synthesize / SendASRResult 等阶段方法——否则 S2S 引擎会被迫模拟级联，
// "可切换"就退化成两套代码互相迁就。
//
// 实现：fake（测试与 M1 骨架）、qwenlive（Qwen-Audio-Live）。
package engine
