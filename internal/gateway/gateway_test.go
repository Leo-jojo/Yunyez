package gateway

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	pb "yunyez/api/gen/yunyez/v1"
	"yunyez/internal/engine/fake"
	"yunyez/internal/store/memstore"
)

func newTestClient(t *testing.T) (pb.ConversationServiceClient, *memstore.Store) {
	t.Helper()

	st := memstore.New()
	mgr := NewManager(fake.New(), st, "fake", nil, zap.NewNop())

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
