package gateway

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	pb "yunyez/api/gen/yunyez/v1"
	"yunyez/internal/engine"
	"yunyez/internal/engine/fake"
	"yunyez/internal/session"
	"yunyez/internal/store"
	"yunyez/internal/store/memstore"
)

func newTestClient(t *testing.T) (pb.ConversationServiceClient, *memstore.Store) {
	t.Helper()

	st := memstore.New()
	mgr := NewManager(ManagerOptions{EngineProvider: engine.Static{Eng: fake.New(), Name: "fake"}, Store: st, Logger: zap.NewNop()})

	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	pb.RegisterConversationServiceServer(srv, NewServer(
		Config{DeviceToken: "dev-token", EngineName: "fake"}, mgr, zap.NewNop()))
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		_ = lis.Close()
	})

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return pb.NewConversationServiceClient(conn), st
}

func startStream(t *testing.T, ctx context.Context, client pb.ConversationServiceClient, sessionID, token string) pb.ConversationService_TalkClient {
	t.Helper()
	stream, err := client.Talk(ctx)
	if err != nil {
		t.Fatalf("Talk: %v", err)
	}
	if err := stream.Send(&pb.DeviceEvent{Body: &pb.DeviceEvent_Start{Start: &pb.SessionStart{
		SessionId:  sessionID,
		DeviceId:   "dev-1",
		Token:      token,
		Locale:     "zh-CN",
		InputAudio: &pb.AudioSpec{SampleRate: 16000, Channels: 1, BitDepth: 16},
	}}}); err != nil {
		t.Fatalf("send start: %v", err)
	}
	return stream
}

func TestTalkEndToEnd(t *testing.T) {
	client, st := newTestClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stream := startStream(t, ctx, client, "s-e2e", "dev-token")

	msg, err := stream.Recv()
	if err != nil {
		t.Fatalf("recv ready: %v", err)
	}
	if msg.GetReady() == nil {
		t.Fatalf("首帧应为 ready，实际 %T", msg.GetBody())
	}
	if got := msg.GetReady().GetOutputAudio().GetSampleRate(); got != 24000 {
		t.Errorf("下行采样率 = %d，want 24000", got)
	}
	if got := msg.GetReady().GetEngine(); got != "fake" {
		t.Errorf("engine = %q，want fake", got)
	}

	for i := 0; i < 2; i++ {
		if err := stream.Send(&pb.DeviceEvent{Body: &pb.DeviceEvent_Audio{Audio: &pb.AudioFrame{
			Pcm:    make([]byte, 3200),
			TurnId: "turn-1",
		}}}); err != nil {
			t.Fatalf("send audio: %v", err)
		}
	}
	if err := stream.Send(&pb.DeviceEvent{Body: &pb.DeviceEvent_Control{Control: &pb.Control{
		Command: pb.Control_COMMAND_END_OF_INPUT,
		TurnId:  "turn-1",
	}}}); err != nil {
		t.Fatalf("send end_of_input: %v", err)
	}

	var audioFrames int
	var assistantFinal bool
	for !assistantFinal || audioFrames == 0 {
		msg, err := stream.Recv()
		if err != nil {
			t.Fatalf("recv events: %v", err)
		}
		switch body := msg.GetBody().(type) {
		case *pb.ServerEvent_Audio:
			audioFrames++
		case *pb.ServerEvent_Transcript:
			if body.Transcript.GetKind() == pb.Transcript_KIND_ASSISTANT && body.Transcript.GetFinal() {
				assistantFinal = true
			}
		}
	}

	if err := stream.Send(&pb.DeviceEvent{Body: &pb.DeviceEvent_Control{Control: &pb.Control{
		Command: pb.Control_COMMAND_STOP,
	}}}); err != nil {
		t.Fatalf("send stop: %v", err)
	}
	for {
		_, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("期望 EOF，实际 %v", err)
		}
	}

	list, err := st.Transcripts().ListBySession(context.Background(), "s-e2e")
	if err != nil {
		t.Fatalf("ListBySession: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("持久化转写 = %d，want 2", len(list))
	}
	sess, err := st.Sessions().Get(context.Background(), "s-e2e")
	if err != nil {
		t.Fatalf("Get session: %v", err)
	}
	if sess.EndedAt == nil {
		t.Error("会话结束后应写入 ended_at")
	}
	if _, err := st.Usages().Get(context.Background(), "s-e2e"); err != nil {
		t.Errorf("会话结束后应写入用量：%v", err)
	}
}

func TestTalkRejectsBadToken(t *testing.T) {
	client, _ := newTestClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stream := startStream(t, ctx, client, "s-auth", "wrong-token")
	_, err := stream.Recv()
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("期望 Unauthenticated，实际 %v（%v）", status.Code(err), err)
	}
}

func TestTalkRejectsDuplicateSession(t *testing.T) {
	client, _ := newTestClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	first := startStream(t, ctx, client, "s-dup", "dev-token")
	if _, err := first.Recv(); err != nil {
		t.Fatalf("first ready: %v", err)
	}

	second := startStream(t, ctx, client, "s-dup", "dev-token")
	var got error
	for {
		_, err := second.Recv()
		if err != nil {
			got = err
			break
		}
	}
	if status.Code(got) != codes.AlreadyExists {
		t.Fatalf("期望 AlreadyExists，实际 %v（%v）", status.Code(got), got)
	}

	_ = first.Send(&pb.DeviceEvent{Body: &pb.DeviceEvent_Control{Control: &pb.Control{
		Command: pb.Control_COMMAND_STOP,
	}}})
	for {
		if _, err := first.Recv(); err != nil {
			break
		}
	}
}

// delegatingEngine 在 CommitInput 时发出一次委派，并记录 Deliver 结果。
type delegatingEngine struct {
	deliveries chan engine.Delivery
}

func (e *delegatingEngine) Open(ctx context.Context, spec engine.SessionSpec, sink engine.Sink) (engine.Session, error) {
	return &delegatingSession{sink: sink, deliveries: e.deliveries}, nil
}

type delegatingSession struct {
	sink       engine.Sink
	deliveries chan engine.Delivery
	mu         sync.Mutex
	closed     bool
}

func (s *delegatingSession) Capabilities() engine.Capabilities {
	return engine.Capabilities{FullDuplex: true, Interrupt: true, Delegation: true, Transcript: true}
}
func (s *delegatingSession) SendAudio(ctx context.Context, pcm []byte, at time.Time) error {
	return nil
}
func (s *delegatingSession) CommitInput(ctx context.Context, turnID string) error {
	go s.sink.OnDelegation(engine.Delegation{ID: "d-1", Summary: "标记这里", Context: "用户说标记这里", At: time.Now()})
	return nil
}
func (s *delegatingSession) Interrupt(ctx context.Context) error                   { return nil }
func (s *delegatingSession) UpdateFacts(ctx context.Context, f engine.Facts) error { return nil }
func (s *delegatingSession) Deliver(ctx context.Context, d engine.Delivery) error {
	s.deliveries <- d
	return nil
}
func (s *delegatingSession) Close(ctx context.Context) (engine.Usage, error) {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	return engine.Usage{}, nil
}

// deviceDelegator 模拟后台 agent：通过 dispatcher 调设备工具，然后返回可播报文本。
type deviceDelegator struct{}

func (deviceDelegator) Handle(ctx context.Context, req session.DelegationRequest) (session.DelegationResult, error) {
	res, err := req.Dispatcher.Call(ctx, session.DeviceCall{
		CallID: "dev-call-1", Name: "mark_moment", ArgsJSON: `{"note":"看到海了"}`, Timeout: 2 * time.Second,
	})
	if err != nil {
		return session.DelegationResult{}, err
	}
	if !res.OK {
		return session.DelegationResult{}, fmt.Errorf("设备执行失败: %s", res.ResultJSON)
	}
	return session.DelegationResult{Text: "已经帮你标记好了"}, nil
}

func TestDelegationAndDeviceToolRoundTrip(t *testing.T) {
	st := memstore.New()
	eng := &delegatingEngine{deliveries: make(chan engine.Delivery, 4)}
	mgr := NewManager(ManagerOptions{
		EngineProvider: engine.Static{Eng: eng, Name: "delegating"},
		Store:          st,
		Delegator:      deviceDelegator{},
		BackendTimeout: 5 * time.Second,
		Logger:         zap.NewNop(),
	})

	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	pb.RegisterConversationServiceServer(srv, NewServer(
		Config{DeviceToken: "dev-token", EngineName: "delegating"}, mgr, zap.NewNop()))
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(func() { srv.Stop(); _ = lis.Close() })

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	client := pb.NewConversationServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stream := startStream(t, ctx, client, "s-tool", "dev-token")
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("ready: %v", err)
	}

	if err := stream.Send(&pb.DeviceEvent{Body: &pb.DeviceEvent_Control{Control: &pb.Control{
		Command: pb.Control_COMMAND_END_OF_INPUT, TurnId: "turn-1",
	}}}); err != nil {
		t.Fatalf("end_of_input: %v", err)
	}

	var toolCall *pb.ToolCall
	for toolCall == nil {
		msg, err := stream.Recv()
		if err != nil {
			t.Fatalf("recv tool call: %v", err)
		}
		if tc := msg.GetToolCall(); tc != nil {
			toolCall = tc
		}
	}
	if toolCall.GetName() != "mark_moment" {
		t.Fatalf("ToolCall = %+v", toolCall)
	}

	if err := stream.Send(&pb.DeviceEvent{Body: &pb.DeviceEvent_ToolResult{ToolResult: &pb.ToolResult{
		CallId: toolCall.GetCallId(), Ok: true, ResultJson: `{"moment_id":"m-1"}`,
	}}}); err != nil {
		t.Fatalf("tool_result: %v", err)
	}

	select {
	case d := <-eng.deliveries:
		if d.Text != "已经帮你标记好了" {
			t.Fatalf("Deliver = %+v", d)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("未收到 Deliver")
	}

	dg, err := st.Delegations().Get(context.Background(), "d-1")
	if err != nil {
		t.Fatalf("Get delegation: %v", err)
	}
	if dg.Status != store.DelegationResolved || dg.Result != "已经帮你标记好了" {
		t.Fatalf("委派账本 = %+v", dg)
	}

	_ = stream.Send(&pb.DeviceEvent{Body: &pb.DeviceEvent_Control{Control: &pb.Control{
		Command: pb.Control_COMMAND_STOP,
	}}})
}
