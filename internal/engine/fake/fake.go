// Package fake 是 engine 的测试实现：不联网、不依赖外部服务，行为确定。
//
// 它同时充当接口的合同测试：如果 fake 都需要阶段方法才能工作，说明接口设计错了。
package fake

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"sync"
	"time"

	"yunyez/internal/engine"
)

const (
	inputSampleRate  = 16000
	outputSampleRate = 24000
	toneFreqHz       = 440
	toneDurationMS   = 300
)

// Engine 是无状态工厂。
type Engine struct{}

// New 创建 fake 引擎。
func New() *Engine { return &Engine{} }

// Open 开启一场假会话。
func (e *Engine) Open(ctx context.Context, spec engine.SessionSpec, sink engine.Sink) (engine.Session, error) {
	if sink == nil {
		return nil, fmt.Errorf("fake: sink 不能为空")
	}
	if spec.SessionID == "" {
		return nil, fmt.Errorf("fake: session_id 不能为空")
	}
	return &session{
		spec:    spec,
		sink:    sink,
		started: time.Now(),
	}, nil
}

type session struct {
	mu      sync.Mutex
	spec    engine.SessionSpec
	sink    engine.Sink
	started time.Time

	inputBytes  int64
	closed      bool
	interrupted bool
	usage       engine.Usage
}

func (s *session) Capabilities() engine.Capabilities {
	return engine.Capabilities{
		FullDuplex:   true,
		Interrupt:    true,
		Delegation:   false,
		Transcript:   true,
		ManualCommit: true,
	}
}

func (s *session) SendAudio(ctx context.Context, pcm []byte, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return engine.ErrClosed
	}
	if s.interrupted {
		// 打断后丢弃在途音频，等到下一次 CommitInput 开始新轮。
		return nil
	}
	s.inputBytes += int64(len(pcm))
	return nil
}

func (s *session) CommitInput(ctx context.Context, turnID string) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return engine.ErrClosed
	}
	if turnID == "" {
		s.mu.Unlock()
		return fmt.Errorf("fake: turn_id 不能为空")
	}
	if s.interrupted {
		// 打断后用户重新开口：开启新轮，旧输入丢弃。
		s.interrupted = false
		s.inputBytes = 0
		s.mu.Unlock()
		return nil
	}
	bytes := s.inputBytes
	s.inputBytes = 0
	s.mu.Unlock()

	audioMS := int64(0)
	if bytes > 0 {
		audioMS = bytes * 1000 / (inputSampleRate * 2)
	}
	now := time.Now()

	s.sink.OnTranscript(engine.Transcript{
		Kind:    engine.TranscriptUser,
		Text:    "（fake）你好",
		Final:   true,
		TurnID:  turnID,
		AudioMS: audioMS,
		At:      now,
	})
	s.sink.OnTranscript(engine.Transcript{
		Kind:    engine.TranscriptAssistant,
		Text:    "（fake）我听到了",
		Final:   true,
		TurnID:  turnID,
		AudioMS: toneDurationMS,
		At:      now,
	})
	s.sink.OnAudio(tone(outputSampleRate, toneFreqHz, toneDurationMS), now)
	return nil
}

func (s *session) Interrupt(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return engine.ErrClosed
	}
	s.interrupted = true
	return nil
}

func (s *session) UpdateFacts(ctx context.Context, facts engine.Facts) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return engine.ErrClosed
	}
	s.spec.Facts = facts
	return nil
}

// Deliver 把后台结果当作助手定稿转写回注。
func (s *session) Deliver(ctx context.Context, d engine.Delivery) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return engine.ErrClosed
	}
	s.mu.Unlock()
	if d.Text == "" {
		return nil
	}
	s.sink.OnTranscript(engine.Transcript{
		Kind:  engine.TranscriptAssistant,
		Text:  d.Text,
		Final: true,
		At:    time.Now(),
	})
	return nil
}

func (s *session) Close(ctx context.Context) (engine.Usage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return s.usage, nil // 幂等
	}
	s.closed = true
	s.usage.SessionSeconds = int64(time.Since(s.started).Seconds())
	return s.usage, nil
}

// tone 生成一段带淡入淡出的正弦波 PCM（s16le、单声道）。
func tone(sampleRate, freqHz, durationMS int) []byte {
	n := sampleRate * durationMS / 1000
	out := make([]byte, n*2)
	fade := n / 20 // 5% 淡入淡出，避免爆音
	if fade == 0 {
		fade = 1
	}
	for i := 0; i < n; i++ {
		amp := 0.2
		if i < fade {
			amp *= float64(i) / float64(fade)
		}
		if i > n-fade {
			amp *= float64(n-i) / float64(fade)
		}
		v := int16(amp * 32767 * math.Sin(2*math.Pi*float64(freqHz)*float64(i)/float64(sampleRate)))
		binary.LittleEndian.PutUint16(out[i*2:], uint16(v))
	}
	return out
}
