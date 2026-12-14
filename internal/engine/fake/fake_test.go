package fake

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"yunyez/internal/engine"
)

type recorder struct {
	mu          sync.Mutex
	audio       [][]byte
	transcripts []engine.Transcript
	delegations []engine.Delegation
	usages      []engine.Usage
	errs        []error
}

func (r *recorder) OnAudio(pcm []byte, at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := make([]byte, len(pcm))
	copy(cp, pcm)
	r.audio = append(r.audio, cp)
}

func (r *recorder) OnTranscript(t engine.Transcript) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.transcripts = append(r.transcripts, t)
}

func (r *recorder) OnDelegation(d engine.Delegation) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.delegations = append(r.delegations, d)
}

func (r *recorder) OnUsage(u engine.Usage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.usages = append(r.usages, u)
}

func (r *recorder) OnError(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errs = append(r.errs, err)
}

func (r *recorder) snapshot() (audio int, transcripts []engine.Transcript) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.audio), append([]engine.Transcript(nil), r.transcripts...)
}

func open(t *testing.T) (*session, *recorder) {
	t.Helper()
	rec := &recorder{}
	s, err := New().Open(context.Background(), engine.SessionSpec{
		SessionID: "s-1",
		DeviceID:  "dev-1",
		Input:     engine.AudioSpec{SampleRate: 16000, Channels: 1, BitDepth: 16},
		Output:    engine.AudioSpec{SampleRate: 24000, Channels: 1, BitDepth: 16},
	}, rec)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return s.(*session), rec
}

func TestEchoRoundTrip(t *testing.T) {
	s, rec := open(t)
	ctx := context.Background()

	// 0.1s + 0.1s = 6400 字节 → 200ms
	for i := 0; i < 2; i++ {
		if err := s.SendAudio(ctx, make([]byte, 3200), time.Now()); err != nil {
			t.Fatalf("SendAudio: %v", err)
		}
	}
	if err := s.CommitInput(ctx, "turn-1"); err != nil {
		t.Fatalf("CommitInput: %v", err)
	}

	audioCount, transcripts := rec.snapshot()
	if audioCount != 1 {
		t.Errorf("应收到 1 段音频，实际 %d", audioCount)
	}
	if len(transcripts) != 2 {
		t.Fatalf("应收到 2 条转写，实际 %d", len(transcripts))
	}
	if transcripts[0].Kind != engine.TranscriptUser || !transcripts[0].Final {
		t.Errorf("第一条应为用户定稿转写：%+v", transcripts[0])
	}
	if transcripts[0].AudioMS != 200 {
		t.Errorf("用户音频时长 = %dms，want 200ms", transcripts[0].AudioMS)
	}
	if transcripts[1].Kind != engine.TranscriptAssistant {
		t.Errorf("第二条应为助手转写：%+v", transcripts[1])
	}

	usage, err := s.Close(ctx)
	if err != nil {
		t.Fatalf("Close: %v", err)
	}
	if usage.SessionSeconds < 0 {
		t.Errorf("usage.SessionSeconds = %d，不应为负", usage.SessionSeconds)
	}
}

func TestClosedSessionRejects(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	if _, err := s.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := s.SendAudio(ctx, []byte{1, 2}, time.Now()); !errors.Is(err, engine.ErrClosed) {
		t.Errorf("SendAudio err = %v，want ErrClosed", err)
	}
	if err := s.CommitInput(ctx, "turn-1"); !errors.Is(err, engine.ErrClosed) {
		t.Errorf("CommitInput err = %v，want ErrClosed", err)
	}
	if err := s.Interrupt(ctx); !errors.Is(err, engine.ErrClosed) {
		t.Errorf("Interrupt err = %v，want ErrClosed", err)
	}
	if err := s.UpdateFacts(ctx, engine.Facts{TripID: "t"}); !errors.Is(err, engine.ErrClosed) {
		t.Errorf("UpdateFacts err = %v，want ErrClosed", err)
	}
	if _, err := s.Close(ctx); err != nil {
		t.Errorf("重复 Close 应幂等，实际 %v", err)
	}
}

func TestInterruptDropsTurn(t *testing.T) {
	s, rec := open(t)
	ctx := context.Background()

	if err := s.SendAudio(ctx, make([]byte, 3200), time.Now()); err != nil {
		t.Fatalf("SendAudio: %v", err)
	}
	if err := s.Interrupt(ctx); err != nil {
		t.Fatalf("Interrupt: %v", err)
	}
	if err := s.CommitInput(ctx, "turn-1"); err != nil {
		t.Fatalf("CommitInput: %v", err)
	}
	if n := len(rec.transcripts); n != 0 {
		t.Fatalf("打断后本轮不应产生转写，实际 %d 条", n)
	}

	// 打断后重新开口，应正常产生新一轮。
	if err := s.SendAudio(ctx, make([]byte, 3200), time.Now()); err != nil {
		t.Fatalf("SendAudio after interrupt: %v", err)
	}
	if err := s.CommitInput(ctx, "turn-2"); err != nil {
		t.Fatalf("CommitInput turn-2: %v", err)
	}
	if n := len(rec.transcripts); n != 2 {
		t.Fatalf("新轮应产生 2 条转写，实际 %d 条", n)
	}
}

func TestOpenValidation(t *testing.T) {
	if _, err := New().Open(context.Background(), engine.SessionSpec{SessionID: "s"}, nil); err == nil {
		t.Error("nil sink 应报错")
	}
	if _, err := New().Open(context.Background(), engine.SessionSpec{}, &recorder{}); err == nil {
		t.Error("空 session_id 应报错")
	}
}

func TestSendAudioConcurrent(t *testing.T) {
	s, rec := open(t)
	ctx := context.Background()

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = s.SendAudio(ctx, make([]byte, 160), time.Now())
		}()
	}
	wg.Wait()

	if err := s.CommitInput(ctx, "turn-1"); err != nil {
		t.Fatalf("CommitInput: %v", err)
	}
	// 20 × 160 = 3200 字节 → 100ms
	if len(rec.transcripts) == 0 {
		t.Fatal("应产生转写")
	}
	if got := rec.transcripts[0].AudioMS; got != 100 {
		t.Errorf("用户音频时长 = %dms，want 100ms", got)
	}
}

func TestToneNotSilent(t *testing.T) {
	pcm := tone(24000, 440, 300)
	wantLen := 24000 * 300 / 1000 * 2
	if len(pcm) != wantLen {
		t.Fatalf("tone 长度 = %d，want %d", len(pcm), wantLen)
	}
	for i := 0; i < len(pcm); i += 2 {
		if pcm[i] != 0 || pcm[i+1] != 0 {
			return // 找到非零样本即可
		}
	}
	t.Fatal("tone 不应全为零")
}
