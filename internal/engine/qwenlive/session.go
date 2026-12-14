package qwenlive

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"yunyez/internal/engine"
)

// serverEvent 是服务端下行事件的子集。
type serverEvent struct {
	Type         string `json:"type"`
	Delta        string `json:"delta"`
	DelegationID string `json:"delegation_id"`
	Summary      string `json:"summary"`
	Context      string `json:"context"`
	Usage        *struct {
		Seconds int64 `json:"seconds"`
	} `json:"usage"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type session struct {
	cfg  Config
	spec engine.SessionSpec
	sink engine.Sink
	conn *websocket.Conn

	writeMu sync.Mutex

	mu        sync.Mutex
	closed    bool
	usage     engine.Usage
	facts     engine.Facts
	userBuf   strings.Builder
	asstBuf   strings.Builder
	userTimer *time.Timer
	asstTimer *time.Timer
	readyOnce sync.Once
	doneOnce  sync.Once
	closeOnce sync.Once
	ready     chan struct{}
	done      chan struct{}
}

var _ engine.Session = (*session)(nil)

func newSession(cfg Config, spec engine.SessionSpec, sink engine.Sink, conn *websocket.Conn) *session {
	return &session{
		cfg:   cfg,
		spec:  spec,
		sink:  sink,
		conn:  conn,
		ready: make(chan struct{}),
		done:  make(chan struct{}),
	}
}

// Capabilities：全双工、可打断（设备侧停播 + 模型自行接话）、有转写与委派。
// ManualCommit=false：duplex 由服务端分轮，不依赖显式提交。
func (s *session) Capabilities() engine.Capabilities {
	return engine.Capabilities{
		FullDuplex:   true,
		Interrupt:    true,
		Delegation:   true,
		Transcript:   true,
		ManualCommit: false,
	}
}

// SendAudio 以 base64 追加输入音频（16k PCM16）。
func (s *session) SendAudio(ctx context.Context, pcm []byte, at time.Time) error {
	if len(pcm) == 0 {
		return nil
	}
	return s.sendEvent("session.input_audio.append", map[string]any{
		"audio": base64.StdEncoding.EncodeToString(pcm),
	})
}

// CommitInput 对 duplex 引擎是 no-op：分轮由服务端 VAD 决定。
func (s *session) CommitInput(ctx context.Context, turnID string) error {
	return nil
}

// Interrupt：前台模型由服务端 duplex 处理接话；设备侧负责立即停播。
// 这里不向供应商发取消事件（协议未提供稳定的取消语义），只做本地空操作。
func (s *session) Interrupt(ctx context.Context) error {
	return nil
}

// UpdateFacts：M2 只在本地保存，下一次建连时随 session.update 下发。
func (s *session) UpdateFacts(ctx context.Context, facts engine.Facts) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return engine.ErrClosed
	}
	s.facts = facts
	return nil
}

// Deliver 把后台结果发回前台：进度 / 追问 / 播报分别对应三个事件。
func (s *session) Deliver(ctx context.Context, d engine.Delivery) error {
	if d.Progress != "" {
		if err := s.sendEvent("session.thinking.append", map[string]any{
			"delegation_id": d.DelegationID, "content": d.Progress,
		}); err != nil {
			return err
		}
	}
	if d.Instruction != "" {
		if err := s.sendEvent("session.instruction.append", map[string]any{
			"delegation_id": d.DelegationID, "content": d.Instruction,
		}); err != nil {
			return err
		}
	}
	if d.Text != "" {
		if err := s.sendEvent("session.commentary.append", map[string]any{
			"delegation_id": d.DelegationID, "content": d.Text,
		}); err != nil {
			return err
		}
	}
	return nil
}

// Close 发送 session.close，等待 session.closed 并返回最终用量。
func (s *session) Close(ctx context.Context) (engine.Usage, error) {
	s.mu.Lock()
	if s.closed {
		u := s.usage
		s.mu.Unlock()
		s.closeConn()
		return u, nil
	}
	s.mu.Unlock()

	// 先封口转写（flush 会因 closed 丢弃），再标记关闭。
	s.flushAll()

	s.mu.Lock()
	if s.closed {
		u := s.usage
		s.mu.Unlock()
		s.closeConn()
		return u, nil
	}
	s.closed = true
	s.mu.Unlock()

	_ = s.sendEventRaw("session.close", nil)

	select {
	case <-s.done:
	case <-time.After(s.cfg.CloseTimeout):
	case <-ctx.Done():
	}
	s.closeConn()

	s.mu.Lock()
	u := s.usage
	s.mu.Unlock()
	return u, nil
}

// closeConn 幂等关闭底层连接：供应商主动关闭时读循环退出但不会走 Close，
// 必须由 finish 关闭连接，否则 WS/TCP 会泄漏。
func (s *session) closeConn() {
	s.closeOnce.Do(func() { _ = s.conn.Close() })
}

func (s *session) sendSessionUpdate() error {
	sess := map[string]any{
		"model":          s.cfg.FrontendModel,
		"modalities":     []string{"text", "audio"},
		"turn_detection": map[string]any{"type": "duplex"},
		"delegation":     map[string]any{"type": "client"},
		"instructions":   s.cfg.Instructions,
	}
	if s.cfg.Voice != "" {
		sess["voice"] = s.cfg.Voice
	}
	return s.sendEvent("session.update", map[string]any{"session": sess})
}

func (s *session) sendEvent(typ string, fields map[string]any) error {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return engine.ErrClosed
	}
	return s.sendEventRaw(typ, fields)
}

// sendEventRaw 不检查 closed，供关闭流程自身使用。
func (s *session) sendEventRaw(typ string, fields map[string]any) error {
	ev := map[string]any{
		"type":     typ,
		"event_id": uuid.NewString(),
	}
	for k, v := range fields {
		ev[k] = v
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = s.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return s.conn.WriteJSON(ev)
}

func (s *session) readLoop() {
	for {
		_, data, err := s.conn.ReadMessage()
		if err != nil {
			s.finish(fmt.Errorf("read: %w", err))
			return
		}
		var ev serverEvent
		if err := json.Unmarshal(data, &ev); err != nil {
			continue
		}
		if s.handle(ev) {
			return
		}
	}
}

// handle 返回 true 表示会话结束。
func (s *session) handle(ev serverEvent) bool {
	switch ev.Type {
	case "session.updated":
		s.readyOnce.Do(func() { close(s.ready) })

	case "session.output_audio.delta":
		pcm, err := base64.StdEncoding.DecodeString(ev.Delta)
		if err != nil || len(pcm) == 0 {
			return false
		}
		s.sink.OnAudio(pcm, time.Now())

	case "session.input_transcript.delta":
		s.appendTranscript(engine.TranscriptUser, ev.Delta)

	case "session.output_transcript.delta":
		s.appendTranscript(engine.TranscriptAssistant, ev.Delta)

	case "session.delegation.created":
		s.sink.OnDelegation(engine.Delegation{
			ID:      ev.DelegationID,
			Summary: ev.Summary,
			Context: ev.Context,
			At:      time.Now(),
		})

	case "session.usage.updated":
		if ev.Usage != nil {
			s.mu.Lock()
			s.usage.SessionSeconds = ev.Usage.Seconds
			u := s.usage
			s.mu.Unlock()
			s.sink.OnUsage(u)
		}

	case "session.closed":
		s.flushAll()
		if ev.Usage != nil {
			s.mu.Lock()
			s.usage.SessionSeconds = ev.Usage.Seconds
			s.mu.Unlock()
		}
		s.mu.Lock()
		s.closed = true
		u := s.usage
		s.mu.Unlock()
		s.sink.OnUsage(u)
		s.finish(nil)
		return true

	case "error":
		msg := "provider error"
		if ev.Error != nil {
			msg = ev.Error.Code + ": " + ev.Error.Message
		}
		s.sink.OnError(fmt.Errorf("qwenlive: %s", msg))
	}
	return false
}

func (s *session) appendTranscript(kind engine.TranscriptKind, delta string) {
	if delta == "" {
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	var buf *strings.Builder
	var timer **time.Timer
	if kind == engine.TranscriptUser {
		buf, timer = &s.userBuf, &s.userTimer
	} else {
		buf, timer = &s.asstBuf, &s.asstTimer
	}
	buf.WriteString(delta)
	if *timer != nil {
		(*timer).Stop()
	}
	*timer = time.AfterFunc(s.cfg.TranscriptFlush, func() { s.flushTranscript(kind) })
	s.mu.Unlock()
}

func (s *session) flushTranscript(kind engine.TranscriptKind) {
	s.mu.Lock()
	var buf *strings.Builder
	var timer **time.Timer
	if kind == engine.TranscriptUser {
		buf, timer = &s.userBuf, &s.userTimer
	} else {
		buf, timer = &s.asstBuf, &s.asstTimer
	}
	if *timer != nil {
		(*timer).Stop()
		*timer = nil
	}
	text := strings.TrimSpace(buf.String())
	buf.Reset()
	closed := s.closed
	s.mu.Unlock()

	if text == "" || closed {
		return
	}
	s.sink.OnTranscript(engine.Transcript{
		Kind:  kind,
		Text:  text,
		Final: true,
		At:    time.Now(),
	})
}

func (s *session) flushAll() {
	s.flushTranscript(engine.TranscriptUser)
	s.flushTranscript(engine.TranscriptAssistant)
}

func (s *session) finish(err error) {
	s.flushAll()

	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if err != nil && !closed {
		s.sink.OnError(fmt.Errorf("qwenlive: %w", err))
	}
	// 会话已终结：无论哪条路径先退出读循环，都要关闭底层连接，避免泄漏。
	s.closeConn()
	s.doneOnce.Do(func() { close(s.done) })
}
