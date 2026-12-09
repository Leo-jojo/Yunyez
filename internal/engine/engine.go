// Package engine 定义前台语音引擎的接口与领域类型。
//
// 接口只允许"对话语义"。禁止加入 Recognize / Synthesize / SendASRResult 等阶段方法：
// 一旦出现，S2S 引擎就被迫模拟级联，"可切换"会退化成两套代码互相迁就（ADR-001）。
package engine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"yunyez/internal/trip"
)

var (
	// ErrClosed 表示会话已关闭。
	ErrClosed = errors.New("engine: session closed")
	// ErrUnsupported 表示当前引擎不支持该操作。
	ErrUnsupported = errors.New("engine: operation unsupported")
)

// AudioSpec 描述一端的音频格式。
type AudioSpec struct {
	SampleRate int // 上行 16000，下行 24000
	Channels   int // 1
	BitDepth   int // 16
}

// Capabilities 描述引擎实际支持的能力（由适配器和实测决定，不按模型名猜测）。
type Capabilities struct {
	FullDuplex   bool // 边说边听
	Interrupt    bool // 可被用户打断
	Delegation   bool // 会发起后台委派
	Transcript   bool // 提供转写事件
	ManualCommit bool // 需要显式 CommitInput（按说按停）
}

// Facts 是注入给前台模型的事实（不是对话上下文）。
type Facts struct {
	TripID   string
	Locale   string
	Timezone string
	Location *trip.Location
	Notes    []string
}

// SessionSpec 是开启一场会话的输入。
type SessionSpec struct {
	SessionID string
	DeviceID  string
	Input     AudioSpec
	Output    AudioSpec
	Facts     Facts
}

// TranscriptKind 是转写的说话方。
type TranscriptKind string

const (
	TranscriptUser      TranscriptKind = "user"
	TranscriptAssistant TranscriptKind = "assistant"
)

// Transcript 是一段转写。
type Transcript struct {
	Kind    TranscriptKind
	Text    string
	Final   bool
	TurnID  string
	AudioMS int64
	At      time.Time
}

// Delegation 是前台模型交给后台 agent 的任务。
type Delegation struct {
	ID      string
	Summary string
	Context string
	At      time.Time
}

// ToolCall 是要求设备执行的即时动作。
type ToolCall struct {
	CallID    string
	Name      string
	ArgsJSON  string
	TimeoutMS int32
}

// Delivery 是后台结果回到前台的三种语义。
type Delivery struct {
	DelegationID string
	Progress     string // 只影响模型知识，不播报
	Instruction  string // 让前台追问用户
	Text         string // 让前台播报的结果
}

// Usage 是累计用量快照（不是增量）。
type Usage struct {
	SessionSeconds int64
	BackendTokens  int64
}

// Sink 接收引擎产生的事件。
//
// 约定：事件可能来自引擎内部 goroutine，实现必须并发安全；
// 且必须保持透明转发（obs 装饰器只观察，不修改事件）。
type Sink interface {
	OnAudio(pcm []byte, at time.Time)
	OnTranscript(t Transcript)
	OnDelegation(d Delegation)
	OnUsage(u Usage)
	OnError(err error)
}

// Engine 是前台语音引擎。
type Engine interface {
	Open(ctx context.Context, spec SessionSpec, sink Sink) (Session, error)
}

// Provider 按"当前"运行时配置产出引擎：每场会话调用一次。
//
// 这样改配置只影响下一场会话，不会把进行中的对话切到另一个模型/音色上。
type Provider interface {
	Engine() (Engine, string, error)
}

// Static 是固定引擎（测试与兜底用）。
type Static struct {
	Eng  Engine
	Name string
}

// Engine 实现 Provider。
func (s Static) Engine() (Engine, string, error) {
	if s.Eng == nil {
		return nil, "", fmt.Errorf("engine: Static 未提供引擎")
	}
	name := s.Name
	if name == "" {
		name = "static"
	}
	return s.Eng, name, nil
}

// Session 是一场上游语音会话。
//
// CommitInput 的语义是"用户本轮大概说完了"：duplex 引擎可以忽略它，
// 按说按停模式用它触发回答。它只表达轮次，不表达 ASR/TTS 阶段。
type Session interface {
	Capabilities() Capabilities
	SendAudio(ctx context.Context, pcm []byte, at time.Time) error
	CommitInput(ctx context.Context, turnID string) error
	Interrupt(ctx context.Context) error
	UpdateFacts(ctx context.Context, facts Facts) error
	Deliver(ctx context.Context, d Delivery) error
	Close(ctx context.Context) (Usage, error)
}
