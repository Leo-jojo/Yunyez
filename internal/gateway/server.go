package gateway

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "yunyez/api/gen/yunyez/v1"
	"yunyez/internal/engine"
	"yunyez/internal/session"
)

// Config 是 gRPC 服务配置。
type Config struct {
	DeviceToken string
	EngineName  string
}

// Server 实现 ConversationService。
type Server struct {
	pb.UnimplementedConversationServiceServer

	cfg Config
	mgr *Manager
	log *zap.Logger
}

// NewServer 创建 gRPC 服务。
func NewServer(cfg Config, mgr *Manager, logger *zap.Logger) *Server {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Server{cfg: cfg, mgr: mgr, log: logger}
}

// Talk 处理一条设备会话流。
//
// 首帧必须是 SessionStart；之后音频/控制帧持续进入，直到 STOP 或断线。
func (s *Server) Talk(stream pb.ConversationService_TalkServer) error {
	first, err := stream.Recv()
	if err != nil {
		return status.Errorf(codes.InvalidArgument, "读取首帧失败: %v", err)
	}
	start := first.GetStart()
	if start == nil {
		return status.Error(codes.InvalidArgument, "首帧必须是 SessionStart")
	}
	if subtle.ConstantTimeCompare([]byte(start.GetToken()), []byte(s.cfg.DeviceToken)) != 1 {
		return status.Error(codes.Unauthenticated, "设备令牌无效")
	}
	if start.GetSessionId() == "" {
		return status.Error(codes.InvalidArgument, "session_id 不能为空")
	}

	log := s.log.With(zap.String("session_id", start.GetSessionId()))
	tr := newTransport(stream, log)
	defer func() {
		tr.Close()
		tr.Wait()
	}()

	in := start.GetInputAudio()
	if in.GetSampleRate() <= 0 {
		in = &pb.AudioSpec{SampleRate: 16000, Channels: 1, BitDepth: 16}
	}
	out := &pb.AudioSpec{SampleRate: 24000, Channels: 1, BitDepth: 16}

	// Ready 必须先于任何状态事件；引擎名取自当前运行时配置（可能回退 fake）。
	engineName := s.cfg.EngineName
	if engineName == "" {
		engineName = s.mgr.EngineName()
	}
	tr.push(&pb.ServerEvent{Body: &pb.ServerEvent_Ready{Ready: &pb.SessionReady{
		SessionId:   start.GetSessionId(),
		OutputAudio: out,
		Engine:      engineName,
	}}})

	rt, err := s.mgr.Open(stream.Context(), session.Config{
		SessionID: start.GetSessionId(),
		DeviceID:  start.GetDeviceId(),
		Input: engine.AudioSpec{
			SampleRate: int(in.GetSampleRate()),
			Channels:   int(in.GetChannels()),
			BitDepth:   int(in.GetBitDepth()),
		},
		Output: engine.AudioSpec{
			SampleRate: int(out.GetSampleRate()),
			Channels:   int(out.GetChannels()),
			BitDepth:   int(out.GetBitDepth()),
		},
		Locale: start.GetLocale(),
	}, tr)
	if err != nil {
		code := "SESSION_REJECTED"
		switch {
		case errors.Is(err, ErrDuplicateSession):
			tr.SendError(code, "会话已存在")
			s.flush(tr)
			return status.Error(codes.AlreadyExists, "会话已存在")
		case errors.Is(err, session.ErrInvalid):
			tr.SendError(code, err.Error())
			s.flush(tr)
			return status.Error(codes.InvalidArgument, err.Error())
		default:
			log.Error("open session failed", zap.Error(err))
			tr.SendError("ENGINE_ERROR", err.Error())
			s.flush(tr)
			return status.Error(codes.Internal, err.Error())
		}
	}

	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.mgr.Close(ctx, start.GetSessionId()); err != nil {
			log.Warn("close session failed", zap.Error(err))
		}
		tr.flush(ctx)
	}()

	for {
		ev, err := stream.Recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return nil
		}

		switch body := ev.GetBody().(type) {
		case *pb.DeviceEvent_Audio:
			at := time.Now()
			if body.Audio.GetCapturedAtMs() > 0 {
				at = time.UnixMilli(body.Audio.GetCapturedAtMs())
			}
			if err := rt.SendAudio(stream.Context(), body.Audio.GetPcm(), at, body.Audio.GetTurnId()); err != nil {
				if errors.Is(err, session.ErrClosed) {
					return nil
				}
				log.Warn("send audio failed", zap.Error(err))
			}
			continue
		case *pb.DeviceEvent_Control:
			switch body.Control.GetCommand() {
			case pb.Control_COMMAND_END_OF_INPUT:
				if err := rt.EndOfInput(stream.Context(), body.Control.GetTurnId()); err != nil {
					if errors.Is(err, session.ErrClosed) {
						return nil
					}
					log.Warn("end of input failed", zap.Error(err))
				}
			case pb.Control_COMMAND_INTERRUPT:
				if err := rt.Interrupt(stream.Context()); err != nil && !errors.Is(err, session.ErrClosed) {
					log.Warn("interrupt failed", zap.Error(err))
				}
			case pb.Control_COMMAND_STOP:
				return nil
			}
		case *pb.DeviceEvent_ToolResult:
			rt.HandleToolResult(body.ToolResult.GetCallId(), body.ToolResult.GetOk(), body.ToolResult.GetResultJson())
		case *pb.DeviceEvent_Start:
			log.Warn("duplicate SessionStart ignored")
		}
	}
}

func (s *Server) flush(tr *transport) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	tr.flush(ctx)
}
