// Command simdevice 是 PC 模拟设备。
//
// M1 提供文件模式：把一段 16k/16bit/单声道 WAV 按 20ms 帧推给 harness，
// 把下行 PCM 写入文件，并打印转写与状态。live 模式（真实麦克风/扬声器）
// 留到真机阶段接入。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "yunyez/api/gen/yunyez/v1"
)

const frameBytes = 640 // 20ms @ 16kHz/16bit/mono

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "simdevice: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		addr      = flag.String("addr", "127.0.0.1:9090", "harness gRPC 地址")
		token     = flag.String("token", "dev-token", "设备令牌")
		wavPath   = flag.String("wav", "", "输入 WAV（16kHz/16bit/单声道）")
		outPath   = flag.String("out", "simdevice-out.pcm", "下行 PCM 输出文件")
		deviceID  = flag.String("device-id", "sim-1", "设备 ID")
		sessionID = flag.String("session-id", "", "会话 ID（默认自动生成）")
		turnID    = flag.String("turn-id", "turn-1", "本轮 ID")
		realtime  = flag.Bool("realtime", true, "按 20ms 实时节奏发送")
		timeout   = flag.Duration("timeout", 20*time.Second, "等待助手回复的超时")
		live      = flag.Bool("live", false, "真实麦克风/扬声器（M6 接入）")
	)
	flag.Parse()

	if *live {
		return fmt.Errorf("live 模式尚未接入（当前环境无音频设备）；请用 --wav 文件模式")
	}
	if *wavPath == "" {
		return fmt.Errorf("必须指定 --wav")
	}

	wav, err := readWAV(*wavPath)
	if err != nil {
		return err
	}
	if *sessionID == "" {
		*sessionID = fmt.Sprintf("sim-%d", time.Now().UnixNano())
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout+10*time.Second)
	defer cancel()

	conn, err := grpc.NewClient(*addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("dial %s: %w", *addr, err)
	}
	defer func() { _ = conn.Close() }()

	client := pb.NewConversationServiceClient(conn)
	stream, err := client.Talk(ctx)
	if err != nil {
		return fmt.Errorf("open stream: %w", err)
	}

	var sendMu sync.Mutex
	send := func(ev *pb.DeviceEvent) error {
		sendMu.Lock()
		defer sendMu.Unlock()
		return stream.Send(ev)
	}

	if err := send(&pb.DeviceEvent{Body: &pb.DeviceEvent_Start{Start: &pb.SessionStart{
		SessionId:  *sessionID,
		DeviceId:   *deviceID,
		Token:      *token,
		Locale:     "zh-CN",
		InputAudio: &pb.AudioSpec{SampleRate: int32(wav.SampleRate), Channels: int32(wav.Channels), BitDepth: int32(wav.BitDepth)},
	}}}); err != nil {
		return fmt.Errorf("send start: %w", err)
	}

	out, err := os.Create(*outPath)
	if err != nil {
		return fmt.Errorf("create %s: %w", *outPath, err)
	}
	defer func() { _ = out.Close() }()

	var (
		mu             sync.Mutex
		audioFrames    int
		audioBytes     int
		transcriptSeen int
		assistantFinal = make(chan struct{})
		finalOnce      sync.Once
		recvDone       = make(chan error, 1)
	)

	go func() {
		for {
			msg, err := stream.Recv()
			if err != nil {
				recvDone <- err
				return
			}
			switch body := msg.GetBody().(type) {
			case *pb.ServerEvent_Ready:
				fmt.Printf("[ready] session=%s engine=%s out=%dHz\n",
					body.Ready.GetSessionId(), body.Ready.GetEngine(), body.Ready.GetOutputAudio().GetSampleRate())
			case *pb.ServerEvent_Status:
				fmt.Printf("[status] %s\n", body.Status.GetState())
			case *pb.ServerEvent_Transcript:
				t := body.Transcript
				who := "user"
				if t.GetKind() == pb.Transcript_KIND_ASSISTANT {
					who = "assistant"
				}
				mu.Lock()
				transcriptSeen++
				mu.Unlock()
				if t.GetFinal() {
					fmt.Printf("[transcript:%s:final] %s\n", who, t.GetText())
				} else {
					fmt.Printf("[transcript:%s] %s\n", who, t.GetText())
				}
				if who == "assistant" && t.GetFinal() {
					finalOnce.Do(func() { close(assistantFinal) })
				}
			case *pb.ServerEvent_Audio:
				pcm := body.Audio.GetPcm()
				mu.Lock()
				audioFrames++
				audioBytes += len(pcm)
				mu.Unlock()
				if _, err := out.Write(pcm); err != nil {
					recvDone <- err
					return
				}
			case *pb.ServerEvent_Usage:
				fmt.Printf("[usage] seconds=%d tokens=%d\n",
					body.Usage.GetSessionSeconds(), body.Usage.GetBackendTokens())
			case *pb.ServerEvent_Error:
				fmt.Printf("[error] %s: %s\n", body.Error.GetCode(), body.Error.GetMessage())
			case *pb.ServerEvent_ToolCall:
				call := body.ToolCall
				fmt.Printf("[tool_call] %s %s\n", call.GetName(), call.GetArgsJson())
				ok, resultJSON := executeTool(call)
				if err := send(&pb.DeviceEvent{Body: &pb.DeviceEvent_ToolResult{ToolResult: &pb.ToolResult{
					CallId:     call.GetCallId(),
					Ok:         ok,
					ResultJson: resultJSON,
				}}}); err != nil {
					recvDone <- err
					return
				}
			}
		}
	}()

	for i := 0; i*frameBytes < len(wav.PCM); i++ {
		end := (i + 1) * frameBytes
		if end > len(wav.PCM) {
			end = len(wav.PCM)
		}
		frame := wav.PCM[i*frameBytes : end]
		if err := send(&pb.DeviceEvent{Body: &pb.DeviceEvent_Audio{Audio: &pb.AudioFrame{
			Pcm:          frame,
			Seq:          uint32(i + 1),
			CapturedAtMs: time.Now().UnixMilli(),
			TurnId:       *turnID,
		}}}); err != nil {
			return fmt.Errorf("send audio: %w", err)
		}
		if *realtime {
			time.Sleep(20 * time.Millisecond)
		}
	}

	if err := send(&pb.DeviceEvent{Body: &pb.DeviceEvent_Control{Control: &pb.Control{
		Command: pb.Control_COMMAND_END_OF_INPUT,
		TurnId:  *turnID,
	}}}); err != nil {
		return fmt.Errorf("send end_of_input: %w", err)
	}

	select {
	case <-assistantFinal:
	case <-time.After(*timeout):
		fmt.Println("[warn] 等待助手回复超时")
	case err := <-recvDone:
		return fmt.Errorf("recv: %w", err)
	}

	// 给尾部音频一点时间；随后 STOP 并等待服务端收尾。
	time.Sleep(300 * time.Millisecond)
	_ = send(&pb.DeviceEvent{Body: &pb.DeviceEvent_Control{Control: &pb.Control{
		Command: pb.Control_COMMAND_STOP,
	}}})
	_ = stream.CloseSend()

	select {
	case <-recvDone:
	case <-time.After(2 * time.Second):
	}

	mu.Lock()
	defer mu.Unlock()
	fmt.Printf("[done] session=%s transcripts=%d audio_frames=%d audio_bytes=%d out=%s\n",
		*sessionID, transcriptSeen, audioFrames, audioBytes, *outPath)
	if audioBytes == 0 {
		return fmt.Errorf("没有收到下行音频")
	}
	return nil
}

// executeTool 模拟设备执行即时动作。
func executeTool(call *pb.ToolCall) (bool, string) {
	switch call.GetName() {
	case "mark_moment":
		var args struct {
			Note string `json:"note"`
		}
		_ = json.Unmarshal([]byte(call.GetArgsJson()), &args)
		out, _ := json.Marshal(map[string]any{
			"moment_id": "sim-" + call.GetCallId(),
			"note":      args.Note,
			"at":        time.Now().Format(time.RFC3339),
		})
		return true, string(out)
	case "stop_capture":
		return true, `{"stopped":true}`
	default:
		out, _ := json.Marshal(map[string]any{"error": "unsupported tool: " + call.GetName()})
		return false, string(out)
	}
}
