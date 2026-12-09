package gateway

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	pb "yunyez/api/gen/yunyez/v1"
	"yunyez/internal/engine"
	"yunyez/internal/session"
)

// outMsg 是发往设备的出站消息；ack 非空时由 writer 在发送后关闭（用于 flush）。
type outMsg struct {
	ev  *pb.ServerEvent
	ack chan struct{}
}

// transport 把 session.Transport 适配到 gRPC 流。
//
// gRPC 的 Send 不能并发调用，所以所有出站事件进有界队列，由单个 writer 发送。
// 队列满时丢弃音频（可丢），其它事件记录告警（不应丢）。
type transport struct {
	stream pb.ConversationService_TalkServer
	log    *zap.Logger

	out  chan outMsg
	quit chan struct{}
	once sync.Once
	wg   sync.WaitGroup

	seq          atomic.Uint32
	droppedAudio atomic.Uint64
}

var _ session.Transport = (*transport)(nil)

func newTransport(stream pb.ConversationService_TalkServer, logger *zap.Logger) *transport {
	t := &transport{
		stream: stream,
		log:    logger,
		out:    make(chan outMsg, 64),
		quit:   make(chan struct{}),
	}
	t.wg.Add(1)
	go t.writer()
	return t
}

func (t *transport) writer() {
	defer t.wg.Done()
	for {
		select {
		case <-t.quit:
			return
		case m := <-t.out:
			if m.ev != nil {
				if err := t.stream.Send(m.ev); err != nil {
					t.log.Warn("send to device failed", zap.Error(err), zap.Uint64("dropped_audio", t.droppedAudio.Load()))
					if m.ack != nil {
						close(m.ack)
					}
					t.Close()
					return
				}
			}
			if m.ack != nil {
				close(m.ack)
			}
		}
	}
}

func (t *transport) push(ev *pb.ServerEvent) {
	select {
	case t.out <- outMsg{ev: ev}:
	case <-t.quit:
	default:
		if ev.GetAudio() != nil {
			t.droppedAudio.Add(1)
		} else {
			t.log.Warn("outbound queue full; event dropped")
		}
	}
}

// flush 等待队列中已有事件全部写完（用于 STOP/结束时避免丢尾包）。
func (t *transport) flush(ctx context.Context) {
	ack := make(chan struct{})
	select {
	case t.out <- outMsg{ack: ack}:
	case <-t.quit:
		return
	case <-ctx.Done():
		return
	}
	select {
	case <-ack:
	case <-t.quit:
	case <-ctx.Done():
	}
}

// Close 停止 writer，幂等。
func (t *transport) Close() {
	t.once.Do(func() { close(t.quit) })
}

// Wait 等待 writer 退出。
func (t *transport) Wait() { t.wg.Wait() }

// SendAudio 下发音频；seq 单调递增，设备据此丢帧与截断。
func (t *transport) SendAudio(pcm []byte, at time.Time) error {
	seq := t.seq.Add(1)
	t.push(&pb.ServerEvent{Body: &pb.ServerEvent_Audio{Audio: &pb.AudioFrame{
		Pcm:          pcm,
		Seq:          seq,
		CapturedAtMs: at.UnixMilli(),
	}}})
	return nil
}

// SendTranscript 下发转写。
func (t *transport) SendTranscript(et engine.Transcript) error {
	kind := pb.Transcript_KIND_ASSISTANT
	if et.Kind == engine.TranscriptUser {
		kind = pb.Transcript_KIND_USER
	}
	t.push(&pb.ServerEvent{Body: &pb.ServerEvent_Transcript{Transcript: &pb.Transcript{
		Kind:    kind,
		Text:    et.Text,
		Final:   et.Final,
		TurnId:  et.TurnID,
		AudioMs: et.AudioMS,
	}}})
	return nil
}

// SendStatus 下发状态。
func (t *transport) SendStatus(s session.State) error {
	t.push(&pb.ServerEvent{Body: &pb.ServerEvent_Status{Status: &pb.Status{State: toProtoState(s)}}})
	return nil
}

// SendUsage 下发累计用量快照。
func (t *transport) SendUsage(u engine.Usage) error {
	t.push(&pb.ServerEvent{Body: &pb.ServerEvent_Usage{Usage: &pb.Usage{
		SessionSeconds: u.SessionSeconds,
		BackendTokens:  u.BackendTokens,
	}}})
	return nil
}

// SendToolCall 下发设备工具调用。
func (t *transport) SendToolCall(call engine.ToolCall) error {
	t.push(&pb.ServerEvent{Body: &pb.ServerEvent_ToolCall{ToolCall: &pb.ToolCall{
		CallId:    call.CallID,
		Name:      call.Name,
		ArgsJson:  call.ArgsJSON,
		TimeoutMs: call.TimeoutMS,
	}}})
	return nil
}

// SendError 下发结构化错误。
func (t *transport) SendError(code, message string) error {
	t.push(&pb.ServerEvent{Body: &pb.ServerEvent_Error{Error: &pb.Error{
		Code:    code,
		Message: message,
	}}})
	return nil
}

func toProtoState(s session.State) pb.Status_State {
	switch s {
	case session.StateConnecting:
		return pb.Status_STATE_CONNECTING
	case session.StateListening:
		return pb.Status_STATE_LISTENING
	case session.StateThinking:
		return pb.Status_STATE_THINKING
	case session.StateSpeaking:
		return pb.Status_STATE_SPEAKING
	case session.StateIdle:
		return pb.Status_STATE_IDLE
	case session.StateClosed:
		return pb.Status_STATE_CLOSED
	default:
		return pb.Status_STATE_UNSPECIFIED
	}
}
