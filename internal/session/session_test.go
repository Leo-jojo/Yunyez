package session

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"yunyez/internal/engine"
	"yunyez/internal/engine/fake"
	"yunyez/internal/obs/rec"
	"yunyez/internal/store"
	"yunyez/internal/store/memstore"
	"yunyez/internal/trip"
)

type recorder struct {
	mu          sync.Mutex
	audio       [][]byte
	transcripts []engine.Transcript
	statuses    []State
	usages      []engine.Usage
	errors      []string
	toolCalls   []engine.ToolCall
}

func (r *recorder) SendAudio(pcm []byte, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := make([]byte, len(pcm))
	copy(cp, pcm)
	r.audio = append(r.audio, cp)
	return nil
}

func (r *recorder) SendTranscript(t engine.Transcript) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.transcripts = append(r.transcripts, t)
	return nil
}

func (r *recorder) SendStatus(s State) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.statuses = append(r.statuses, s)
	return nil
}

func (r *recorder) SendUsage(u engine.Usage) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.usages = append(r.usages, u)
	return nil
}

func (r *recorder) SendToolCall(call engine.ToolCall) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.toolCalls = append(r.toolCalls, call)
	return nil
}

func (r *recorder) SendError(code, message string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errors = append(r.errors, code+": "+message)
	return nil
}

func (r *recorder) audioCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.audio)
}

func (r *recorder) statusList() []State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]State(nil), r.statuses...)
}

func (r *recorder) transcriptCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.transcripts)
}

func newRuntime(t *testing.T) (*Runtime, *recorder, *memstore.Store) {
	return newRuntimeWith(t, nil)
}

func newRuntimeWith(t *testing.T, mutate func(*Config)) (*Runtime, *recorder, *memstore.Store) {
	t.Helper()
	st := memstore.New()
	rec := &recorder{}
	cfg := Config{
		SessionID:  "s-1",
		DeviceID:   "dev-1",
		EngineName: "fake",
	}
	if mutate != nil {
		mutate(&cfg)
	}
	r, err := New(context.Background(), cfg, fake.New(), rec, st, zap.NewNop())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return r, rec, st
}

func TestHappyPath(t *testing.T) {
	r, rec, st := newRuntime(t)
	ctx := context.Background()

	if got := r.Snapshot().State; got != StateListening {
		t.Fatalf("初始状态 = %q，want listening", got)
	}
	if _, err := st.Sessions().Get(ctx, "s-1"); err != nil {
		t.Fatalf("会话记录应已落库：%v", err)
	}

	for i := 0; i < 2; i++ {
		if err := r.SendAudio(ctx, make([]byte, 3200), time.Now(), "turn-1"); err != nil {
			t.Fatalf("SendAudio: %v", err)
		}
	}
	if err := r.EndOfInput(ctx, "turn-1"); err != nil {
		t.Fatalf("EndOfInput: %v", err)
	}

	snap := r.Snapshot()
	if snap.State != StateSpeaking {
		t.Errorf("说话中状态 = %q，want speaking", snap.State)
	}
	if snap.TurnID != "turn-1" {
		t.Errorf("turn_id = %q，want turn-1", snap.TurnID)
	}
	if snap.Timings.EndOfInputAt.IsZero() {
		t.Error("t2（收到 END_OF_INPUT）未记录")
	}
	if snap.Timings.FirstAudioOutAt.IsZero() {
		t.Error("t3（首个下行音频）未记录")
	}
	if got := rec.audioCount(); got != 1 {
		t.Errorf("下行音频段数 = %d，want 1", got)
	}
	if got := rec.transcriptCount(); got != 2 {
		t.Errorf("转发转写 = %d，want 2", got)
	}

	list, err := st.Transcripts().ListBySession(ctx, "s-1")
	if err != nil {
		t.Fatalf("ListBySession: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("持久化转写 = %d，want 2", len(list))
	}
	if list[0].Speaker != trip.SpeakerUser || list[1].Speaker != trip.SpeakerAssistant {
		t.Errorf("说话方顺序不符合预期：%+v", list)
	}
	if list[0].TurnID != "turn-1" {
		t.Errorf("转写 turn_id = %q，want turn-1", list[0].TurnID)
	}

	statuses := rec.statusList()
	if !containsState(statuses, StateThinking) || !containsState(statuses, StateSpeaking) {
		t.Errorf("状态序列缺少 thinking/speaking：%v", statuses)
	}
}

func TestCloseSettlesUsageAndSession(t *testing.T) {
	r, _, st := newRuntime(t)
	ctx := context.Background()

	if err := r.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	u, err := st.Usages().Get(ctx, "s-1")
	if err != nil {
		t.Fatalf("用量应落库：%v", err)
	}
	if u.SessionSeconds < 0 {
		t.Errorf("usage.SessionSeconds = %d，不应为负", u.SessionSeconds)
	}
	if u.EndedAt == nil {
		t.Error("用量记录应带 ended_at")
	}
	sess, err := st.Sessions().Get(ctx, "s-1")
	if err != nil {
		t.Fatalf("Get session: %v", err)
	}
	if sess.EndedAt == nil {
		t.Error("会话记录应带 ended_at")
	}

	// 幂等
	if err := r.Close(ctx); err != nil {
		t.Errorf("重复 Close 应幂等，实际 %v", err)
	}
}

func TestInterruptDropsAudioUntilNextTurn(t *testing.T) {
	r, rec, _ := newRuntime(t)
	ctx := context.Background()

	r.OnAudio([]byte{1, 2}, time.Now())
	if got := rec.audioCount(); got != 1 {
		t.Fatalf("初始音频 = %d，want 1", got)
	}

	if err := r.Interrupt(ctx); err != nil {
		t.Fatalf("Interrupt: %v", err)
	}
	if !r.Snapshot().Interrupted {
		t.Fatal("打断后 interrupted 应为 true")
	}

	r.OnAudio([]byte{3, 4}, time.Now())
	if got := rec.audioCount(); got != 1 {
		t.Fatalf("打断期间不应转发音频，实际 %d", got)
	}

	// 下一轮开始时清掉打断标记（fake 在 interrupted 时丢弃该轮，属预期）
	if err := r.EndOfInput(ctx, "turn-2"); err != nil {
		t.Fatalf("EndOfInput: %v", err)
	}
	if r.Snapshot().Interrupted {
		t.Fatal("新一轮开始后 interrupted 应为 false")
	}
	r.OnAudio([]byte{5, 6}, time.Now())
	if got := rec.audioCount(); got != 2 {
		t.Fatalf("新一轮音频应被转发，实际 %d", got)
	}
}

func TestClosedRejectsOperations(t *testing.T) {
	r, _, _ := newRuntime(t)
	ctx := context.Background()
	if err := r.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := r.SendAudio(ctx, []byte{1}, time.Now(), "turn-1"); !errors.Is(err, ErrClosed) {
		t.Errorf("SendAudio err = %v，want ErrClosed", err)
	}
	if err := r.EndOfInput(ctx, "t"); !errors.Is(err, ErrClosed) {
		t.Errorf("EndOfInput err = %v，want ErrClosed", err)
	}
	if err := r.Interrupt(ctx); !errors.Is(err, ErrClosed) {
		t.Errorf("Interrupt err = %v，want ErrClosed", err)
	}
	if err := r.UpdateFacts(ctx, engine.Facts{TripID: "trip"}); !errors.Is(err, ErrClosed) {
		t.Errorf("UpdateFacts err = %v，want ErrClosed", err)
	}
}

func TestDelegationRecordedAsPending(t *testing.T) {
	r, _, st := newRuntime(t)
	ctx := context.Background()

	r.OnDelegation(engine.Delegation{ID: "d-1", Summary: "标记地点", Context: "用户说标记这里"})

	list, err := st.Delegations().ListBySession(ctx, "s-1")
	if err != nil {
		t.Fatalf("ListBySession: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("委派记录 = %d，want 1", len(list))
	}
	if list[0].Status != store.DelegationPending || list[0].Summary != "标记地点" {
		t.Errorf("委派记录不符合预期：%+v", list[0])
	}
}

func TestInvalidTranscriptForwardedButNotPersisted(t *testing.T) {
	r, rec, st := newRuntime(t)
	ctx := context.Background()

	r.OnTranscript(engine.Transcript{Kind: engine.TranscriptUser, Final: true, Text: "", At: time.Now()})

	list, err := st.Transcripts().ListBySession(ctx, "s-1")
	if err != nil {
		t.Fatalf("ListBySession: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("非法转写不应落库，实际 %d", len(list))
	}
	if got := rec.transcriptCount(); got != 1 {
		t.Errorf("转写仍应转发给设备，实际 %d", got)
	}
}

func TestUsageSnapshotPersisted(t *testing.T) {
	r, rec, st := newRuntime(t)
	ctx := context.Background()

	r.OnUsage(engine.Usage{SessionSeconds: 12, BackendTokens: 34})

	u, err := st.Usages().Get(ctx, "s-1")
	if err != nil {
		t.Fatalf("Get usage: %v", err)
	}
	if u.SessionSeconds != 12 || u.BackendTokens != 34 {
		t.Errorf("用量不符合预期：%+v", u)
	}
	if len(rec.usages) != 1 {
		t.Errorf("用量应转发给设备，实际 %d", len(rec.usages))
	}
}

func TestNewValidation(t *testing.T) {
	ctx := context.Background()

	if _, err := New(ctx, Config{}, fake.New(), &recorder{}, memstore.New(), nil); err == nil {
		t.Error("空 session_id 应报错")
	}
	if _, err := New(ctx, Config{SessionID: "s", DeviceID: "d"}, nil, &recorder{}, memstore.New(), nil); err == nil {
		t.Error("nil engine 应报错")
	}
	if _, err := New(ctx, Config{SessionID: "s", DeviceID: "d"}, fake.New(), nil, memstore.New(), nil); err == nil {
		t.Error("nil transport 应报错")
	}
	if _, err := New(ctx, Config{SessionID: "s", DeviceID: "d"}, fake.New(), &recorder{}, nil, nil); err == nil {
		t.Error("nil store 应报错")
	}
}

func TestConcurrentSinkAndDevice(t *testing.T) {
	r, _, _ := newRuntime(t)
	ctx := context.Background()

	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			r.OnAudio([]byte{1, 2}, time.Now())
		}()
		go func() {
			defer wg.Done()
			_ = r.SendAudio(ctx, make([]byte, 160), time.Now(), "")
			_ = r.Snapshot()
		}()
	}
	wg.Wait()

	_ = r.EndOfInput(ctx, "turn-1")
}

func containsState(list []State, want State) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

type rejectDelegationHook struct{}

func (rejectDelegationHook) BeforeDelegation(context.Context, *engine.Delegation) error {
	return errors.New("权限不足")
}
func (rejectDelegationHook) BeforeSpeak(context.Context, engine.Transcript) error { return nil }

type rejectSpeakHook struct{}

func (rejectSpeakHook) BeforeDelegation(context.Context, *engine.Delegation) error { return nil }
func (rejectSpeakHook) BeforeSpeak(context.Context, engine.Transcript) error {
	return errors.New("内容安全拒绝")
}

func TestHookRejectsDelegation(t *testing.T) {
	r, _, st := newRuntimeWith(t, func(c *Config) { c.Hooks = []Hook{rejectDelegationHook{}} })
	ctx := context.Background()

	r.OnDelegation(engine.Delegation{ID: "d-1", Summary: "标记地点"})

	list, err := st.Delegations().ListBySession(ctx, "s-1")
	if err != nil {
		t.Fatalf("ListBySession: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("被 Hook 拒绝的委派不应落库，实际 %d", len(list))
	}
}

func TestHookRejectsSpeak(t *testing.T) {
	r, rec, st := newRuntimeWith(t, func(c *Config) { c.Hooks = []Hook{rejectSpeakHook{}} })
	ctx := context.Background()

	if err := r.SendAudio(ctx, make([]byte, 3200), time.Now(), "turn-1"); err != nil {
		t.Fatalf("SendAudio: %v", err)
	}
	if err := r.EndOfInput(ctx, "turn-1"); err != nil {
		t.Fatalf("EndOfInput: %v", err)
	}

	list, _ := st.Transcripts().ListBySession(ctx, "s-1")
	if len(list) != 2 {
		t.Fatalf("转写仍应落库（2 条），实际 %d", len(list))
	}
	if got := rec.transcriptCount(); got != 1 {
		t.Fatalf("助手转写应被拦截，实际转发 %d 条", got)
	}
	if got := rec.audioCount(); got != 0 {
		t.Fatalf("助手音频应被拦截，实际转发 %d 段", got)
	}
}

func TestRecorderWritesPCM(t *testing.T) {
	dir := t.TempDir()
	recorder, err := rec.New(dir)
	if err != nil {
		t.Fatalf("rec.New: %v", err)
	}
	r, _, _ := newRuntimeWith(t, func(c *Config) { c.Recorder = recorder })
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		if err := r.SendAudio(ctx, make([]byte, 3200), time.Now(), "turn-1"); err != nil {
			t.Fatalf("SendAudio: %v", err)
		}
	}
	if err := r.EndOfInput(ctx, "turn-1"); err != nil {
		t.Fatalf("EndOfInput: %v", err)
	}
	if err := recorder.Close(); err != nil {
		t.Fatalf("recorder.Close: %v", err)
	}

	in, err := os.ReadFile(recorder.Path("s-1", "turn-1", "in"))
	if err != nil {
		t.Fatalf("read in: %v", err)
	}
	if len(in) != 6400 {
		t.Errorf("输入录制 = %d 字节，want 6400", len(in))
	}
	out, err := os.ReadFile(recorder.Path("s-1", "turn-1", "out"))
	if err != nil {
		t.Fatalf("read out: %v", err)
	}
	if len(out) != 14400 {
		t.Errorf("输出录制 = %d 字节，want 14400", len(out))
	}
}

func TestDeviceToolDispatch(t *testing.T) {
	r, rec, _ := newRuntime(t)
	ctx := context.Background()

	type result struct {
		res DeviceCallResult
		err error
	}
	done := make(chan result, 1)
	go func() {
		res, err := r.Call(ctx, DeviceCall{
			CallID: "c-1", Name: "mark_moment",
			ArgsJSON: `{"note":"看到海了"}`, Timeout: time.Second,
		})
		done <- result{res: res, err: err}
	}()

	deadline := time.Now().Add(time.Second)
	for {
		rec.mu.Lock()
		sent := len(rec.toolCalls)
		rec.mu.Unlock()
		if sent > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("ToolCall 未下发")
		}
		time.Sleep(time.Millisecond)
	}

	rec.mu.Lock()
	call := rec.toolCalls[0]
	rec.mu.Unlock()
	if call.Name != "mark_moment" || call.ArgsJSON != `{"note":"看到海了"}` {
		t.Fatalf("ToolCall = %+v", call)
	}

	r.HandleToolResult("c-1", true, `{"moment_id":"m-1"}`)
	got := <-done
	if got.err != nil {
		t.Fatalf("Call: %v", got.err)
	}
	if !got.res.OK || got.res.ResultJSON != `{"moment_id":"m-1"}` {
		t.Fatalf("结果 = %+v", got.res)
	}
}

func TestDeviceToolTimeout(t *testing.T) {
	r, _, _ := newRuntime(t)
	_, err := r.Call(context.Background(), DeviceCall{
		CallID: "c-timeout", Name: "mark_moment", Timeout: 30 * time.Millisecond,
	})
	if !errors.Is(err, ErrToolTimeout) {
		t.Fatalf("err = %v，want ErrToolTimeout", err)
	}
}

type stubDelegator struct {
	mu     sync.Mutex
	req    DelegationRequest
	res    DelegationResult
	err    error
	called chan struct{}
	once   sync.Once
}

func newStubDelegator(res DelegationResult, err error) *stubDelegator {
	return &stubDelegator{res: res, err: err, called: make(chan struct{})}
}

func (s *stubDelegator) Handle(ctx context.Context, req DelegationRequest) (DelegationResult, error) {
	s.mu.Lock()
	s.req = req
	s.mu.Unlock()
	s.once.Do(func() { close(s.called) })
	return s.res, s.err
}

func (s *stubDelegator) request() DelegationRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.req
}

func eventually(t *testing.T, cond func() bool, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("条件在超时前未满足")
}

func TestDelegationDeliveredToEngine(t *testing.T) {
	dep := newStubDelegator(DelegationResult{Text: "已经帮你标记好了"}, nil)
	r, rec, st := newRuntimeWith(t, func(c *Config) {
		c.Delegator = dep
		c.BackendTimeout = time.Second
	})
	ctx := context.Background()

	r.OnDelegation(engine.Delegation{ID: "d-1", Summary: "标记这里"})

	select {
	case <-dep.called:
	case <-time.After(time.Second):
		t.Fatal("Delegator 未被调用")
	}

	eventually(t, func() bool { return rec.transcriptCount() >= 1 }, time.Second)
	eventually(t, func() bool {
		d, err := st.Delegations().Get(ctx, "d-1")
		return err == nil && d.Status == store.DelegationResolved && d.Result == "已经帮你标记好了"
	}, time.Second)

	req := dep.request()
	if req.SessionID != "s-1" || req.Delegation.ID != "d-1" {
		t.Errorf("委派请求 = %+v", req)
	}
	if req.Dispatcher == nil {
		t.Error("委派请求应携带设备 dispatcher")
	}
}

func TestDelegationFailureDeliversFallback(t *testing.T) {
	dep := newStubDelegator(DelegationResult{}, errors.New("llm down"))
	r, rec, st := newRuntimeWith(t, func(c *Config) {
		c.Delegator = dep
		c.BackendTimeout = time.Second
	})
	ctx := context.Background()

	r.OnDelegation(engine.Delegation{ID: "d-2", Summary: "查天气"})

	select {
	case <-dep.called:
	case <-time.After(time.Second):
		t.Fatal("Delegator 未被调用")
	}

	eventually(t, func() bool {
		d, err := st.Delegations().Get(ctx, "d-2")
		return err == nil && d.Status == store.DelegationFailed
	}, time.Second)
	eventually(t, func() bool { return rec.transcriptCount() >= 1 }, time.Second)
}

// 回归：END_OF_INPUT 不带 turn_id 时应生成 turn_id，而不是在 r.mu 上自死锁。
func TestEndOfInputGeneratesTurnIDWhenMissing(t *testing.T) {
	r, _, _ := newRuntime(t)

	done := make(chan error, 1)
	go func() { done <- r.EndOfInput(context.Background(), "") }()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("EndOfInput: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("EndOfInput 在缺少 turn_id 时阻塞（自死锁回归）")
	}
	if got := r.Snapshot().TurnID; got == "" {
		t.Fatal("缺少 turn_id 时应生成新的 turn_id")
	}
}

// blockingDelegator 直到 ctx 超时才返回，用于验证超时后账本仍能落库。
type blockingDelegator struct {
	started chan struct{}
}

func (b *blockingDelegator) Handle(ctx context.Context, _ DelegationRequest) (DelegationResult, error) {
	close(b.started)
	<-ctx.Done()
	return DelegationResult{}, ctx.Err()
}

// 回归：委派因超时失败时，账本必须被标记为 failed，而不是永远停在 pending。
func TestDelegationTimeoutMarksFailed(t *testing.T) {
	dep := &blockingDelegator{started: make(chan struct{})}
	r, _, st := newRuntimeWith(t, func(c *Config) {
		c.Delegator = dep
		c.BackendTimeout = 50 * time.Millisecond
	})

	r.OnDelegation(engine.Delegation{ID: "d-timeout", Summary: "查很久"})

	select {
	case <-dep.started:
	case <-time.After(time.Second):
		t.Fatal("Delegator 未被调用")
	}

	eventually(t, func() bool {
		d, err := st.Delegations().Get(context.Background(), "d-timeout")
		return err == nil && d.Status == store.DelegationFailed
	}, 2*time.Second)
}
