// Package session 是会话运行时：会话状态机、转写持久化、打断与事件转发。
//
// 所有权：
//   - 设备事件（音频/控制/工具结果）由 gateway 调用 Runtime 的方法进入；
//   - 引擎事件（音频/转写/委派/用量/错误）通过实现 engine.Sink 进入；
//   - 持久化只经由 store，不直接碰数据库。
//
// 并发：设备读循环与引擎 goroutine 会同时调用，所有共享字段由 mu 保护；
// 调用 transport/store 时不持锁，避免慢 IO 阻塞状态机。
package session

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"yunyez/internal/engine"
	"yunyez/internal/store"
	"yunyez/internal/trip"
)

var (
	// ErrClosed 表示会话已关闭。
	ErrClosed = errors.New("session: closed")
	// ErrInvalid 表示参数非法。
	ErrInvalid = errors.New("session: invalid argument")
	// ErrToolTimeout 表示设备工具执行超时。
	ErrToolTimeout = errors.New("session: device tool timeout")
)

// DeviceCall 是下发给设备的工具调用。
type DeviceCall struct {
	CallID   string
	Name     string
	ArgsJSON string
	Timeout  time.Duration
}

// DeviceCallResult 是设备返回的工具结果。
type DeviceCallResult struct {
	OK         bool
	ResultJSON string
}

// DeviceDispatcher 由 Runtime 实现，供后台 agent 的工具调用使用。
type DeviceDispatcher interface {
	Call(ctx context.Context, call DeviceCall) (DeviceCallResult, error)
}

// DelegationRequest 是交给后台 agent 的委派上下文。
type DelegationRequest struct {
	SessionID   string
	TurnID      string
	Delegation  engine.Delegation
	Transcripts []trip.Transcript
	Facts       engine.Facts
	Dispatcher  DeviceDispatcher
}

// DelegationResult 是后台 agent 回注给前台的结果。
type DelegationResult struct {
	Text        string // 让前台播报
	Instruction string // 让前台追问
}

// Delegator 由后台 agent 实现。
type Delegator interface {
	Handle(ctx context.Context, req DelegationRequest) (DelegationResult, error)
}

// State 是会话对外可见的状态。
type State string

const (
	StateConnecting State = "connecting"
	StateListening  State = "listening"
	StateThinking   State = "thinking"
	StateSpeaking   State = "speaking"
	StateIdle       State = "idle"
	StateClosed     State = "closed"
)

// Transport 是 runtime 向设备下发事件的窄接口（由 gateway 实现）。
type Transport interface {
	SendAudio(pcm []byte, at time.Time) error
	SendTranscript(t engine.Transcript) error
	SendStatus(s State) error
	SendUsage(u engine.Usage) error
	SendError(code, message string) error
	SendToolCall(call engine.ToolCall) error
}

// Recorder 把上下行 PCM 落盘（由 obs/rec 实现）。
type Recorder interface {
	Write(sessionID, turnID, kind string, pcm []byte) error
}

// Hook 是显式的横切挂载点（ADR-009）：返回错误即拒绝该动作。
//
// BeforeDelegation 可拒绝委派（限额/权限）；BeforeSpeak 可拒绝播报（内容安全）。
type Hook interface {
	BeforeDelegation(ctx context.Context, d *engine.Delegation) error
	BeforeSpeak(ctx context.Context, t engine.Transcript) error
}

// Config 是开启一场会话的参数。
type Config struct {
	SessionID      string
	DeviceID       string
	EngineName     string
	Input          engine.AudioSpec
	Output         engine.AudioSpec
	Locale         string
	Facts          engine.Facts
	Recorder       Recorder
	Hooks          []Hook
	Delegator      Delegator
	BackendTimeout time.Duration
}

// Timings 是服务端可测的时延点。
//
// 设备侧的 t0（VAD 闭口）只能在设备测量；服务端记录 t2（收到 END_OF_INPUT）
// 与 t3（第一个下行音频进入 harness），用于和真机数据对齐。
type Timings struct {
	OpenedAt        time.Time
	EndOfInputAt    time.Time
	FirstAudioOutAt time.Time
}

// Snapshot 是并发安全的只读快照，用于测试与观测。
type Snapshot struct {
	SessionID   string
	State       State
	TurnID      string
	Interrupted bool
	Timings     Timings
}

// Runtime 是一场比赛的运行时。
type Runtime struct {
	cfg   Config
	es    engine.Session
	tr    Transport
	store store.Store
	log   *zap.Logger

	mu             sync.Mutex
	state          State
	turnID         string
	interrupted    bool
	blockSpeak     bool
	closed         bool
	timings        Timings
	pending        map[string]chan DeviceCallResult
	backendTimeout time.Duration
}

var _ engine.Sink = (*Runtime)(nil)

// New 打开引擎、落库会话记录，并进入 LISTENING。
func New(ctx context.Context, cfg Config, eng engine.Engine, tr Transport, st store.Store, logger *zap.Logger) (*Runtime, error) {
	if cfg.SessionID == "" {
		return nil, fmt.Errorf("%w: session_id 不能为空", ErrInvalid)
	}
	if cfg.DeviceID == "" {
		return nil, fmt.Errorf("%w: device_id 不能为空", ErrInvalid)
	}
	if eng == nil || tr == nil || st == nil {
		return nil, fmt.Errorf("%w: engine/transport/store 不能为空", ErrInvalid)
	}
	if cfg.Input.SampleRate == 0 {
		cfg.Input = engine.AudioSpec{SampleRate: 16000, Channels: 1, BitDepth: 16}
	}
	if cfg.Output.SampleRate == 0 {
		cfg.Output = engine.AudioSpec{SampleRate: 24000, Channels: 1, BitDepth: 16}
	}
	if cfg.EngineName == "" {
		cfg.EngineName = "unknown"
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	if cfg.BackendTimeout <= 0 {
		cfg.BackendTimeout = 10 * time.Second
	}

	r := &Runtime{
		cfg:            cfg,
		tr:             tr,
		store:          st,
		log:            logger.With(zap.String("session_id", cfg.SessionID)),
		backendTimeout: cfg.BackendTimeout,
		state:          StateConnecting,
		timings:        Timings{OpenedAt: time.Now()},
		pending:        make(map[string]chan DeviceCallResult),
	}

	es, err := eng.Open(ctx, engine.SessionSpec{
		SessionID: cfg.SessionID,
		DeviceID:  cfg.DeviceID,
		Input:     cfg.Input,
		Output:    cfg.Output,
		Facts:     cfg.Facts,
	}, r)
	if err != nil {
		return nil, fmt.Errorf("open engine: %w", err)
	}
	r.es = es

	if err := st.Sessions().Create(ctx, store.SessionRecord{
		ID:        cfg.SessionID,
		DeviceID:  cfg.DeviceID,
		Engine:    cfg.EngineName,
		StartedAt: r.timings.OpenedAt,
	}); err != nil {
		_, _ = es.Close(ctx)
		return nil, fmt.Errorf("create session record: %w", err)
	}

	r.transition(StateListening)
	return r, nil
}

// SessionID 返回会话 ID。
func (r *Runtime) SessionID() string { return r.cfg.SessionID }

// Capabilities 透传引擎能力。
func (r *Runtime) Capabilities() engine.Capabilities {
	if r.es == nil {
		return engine.Capabilities{}
	}
	return r.es.Capabilities()
}

// Snapshot 返回只读快照。
func (r *Runtime) Snapshot() Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return Snapshot{
		SessionID:   r.cfg.SessionID,
		State:       r.state,
		TurnID:      r.turnID,
		Interrupted: r.interrupted,
		Timings:     r.timings,
	}
}

// SendAudio 把设备音频转交引擎；用户再次开口会从 SPEAKING 回到 LISTENING。
func (r *Runtime) SendAudio(ctx context.Context, pcm []byte, at time.Time, turnID string) error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return ErrClosed
	}
	if turnID != "" {
		r.turnID = turnID
	}
	r.mu.Unlock()

	if len(pcm) == 0 {
		return nil
	}
	if err := r.es.SendAudio(ctx, pcm, at); err != nil {
		return err
	}
	r.record("in", pcm)
	r.transition(StateListening)
	return nil
}

// EndOfInput 表示用户本轮说完：清掉打断标记、记录 t2、进入 THINKING。
func (r *Runtime) EndOfInput(ctx context.Context, turnID string) error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return ErrClosed
	}
	if turnID == "" {
		// 注意：这里仍持有 r.mu，不能再次加锁（sync.Mutex 不可重入）。
		turnID = r.turnID
		if turnID == "" {
			turnID = uuid.NewString()
		}
	}
	r.turnID = turnID
	r.interrupted = false
	r.blockSpeak = false
	r.timings.EndOfInputAt = time.Now()
	r.mu.Unlock()

	r.log.Info("end_of_input", zap.String("turn_id", turnID))
	r.transition(StateThinking)
	return r.es.CommitInput(ctx, turnID)
}

// Interrupt 处理用户插话：标记停止转发，并通知引擎。
func (r *Runtime) Interrupt(ctx context.Context) error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return ErrClosed
	}
	r.interrupted = true
	r.mu.Unlock()

	r.transition(StateListening)
	return r.es.Interrupt(ctx)
}

// UpdateFacts 更新注入给前台模型的事实。
func (r *Runtime) UpdateFacts(ctx context.Context, facts engine.Facts) error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return ErrClosed
	}
	r.cfg.Facts = facts
	r.mu.Unlock()
	return r.es.UpdateFacts(ctx, facts)
}

// Close 结算会话：引擎关闭 → 用量与结束时间落库。
func (r *Runtime) Close(ctx context.Context) error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	r.state = StateClosed
	openedAt := r.timings.OpenedAt
	r.mu.Unlock()

	usage, closeErr := r.es.Close(ctx)
	now := time.Now()

	if err := r.store.Usages().Upsert(ctx, store.UsageRecord{
		SessionID:      r.cfg.SessionID,
		Engine:         r.cfg.EngineName,
		SessionSeconds: usage.SessionSeconds,
		BackendTokens:  usage.BackendTokens,
		StartedAt:      openedAt,
		EndedAt:        &now,
	}); err != nil {
		r.log.Warn("persist usage failed", zap.Error(err))
	}
	if err := r.store.Sessions().Close(ctx, r.cfg.SessionID, now); err != nil && !errors.Is(err, store.ErrNotFound) {
		r.log.Warn("close session record failed", zap.Error(err))
	}
	if err := r.tr.SendStatus(StateClosed); err != nil {
		r.log.Warn("send closed status failed", zap.Error(err))
	}
	if closeErr != nil {
		return fmt.Errorf("close engine: %w", closeErr)
	}
	return nil
}

// Call 下发一次设备工具调用并等待结果。
func (r *Runtime) Call(ctx context.Context, call DeviceCall) (DeviceCallResult, error) {
	if call.CallID == "" {
		return DeviceCallResult{}, fmt.Errorf("%w: call_id 不能为空", ErrInvalid)
	}
	timeout := call.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Second
	}

	ch := make(chan DeviceCallResult, 1)
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return DeviceCallResult{}, ErrClosed
	}
	r.pending[call.CallID] = ch
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.pending, call.CallID)
		r.mu.Unlock()
	}()

	if err := r.tr.SendToolCall(engine.ToolCall{
		CallID:    call.CallID,
		Name:      call.Name,
		ArgsJSON:  call.ArgsJSON,
		TimeoutMS: int32(timeout / time.Millisecond),
	}); err != nil {
		return DeviceCallResult{}, err
	}

	select {
	case res := <-ch:
		return res, nil
	case <-time.After(timeout):
		return DeviceCallResult{}, ErrToolTimeout
	case <-ctx.Done():
		return DeviceCallResult{}, ctx.Err()
	}
}

// HandleToolResult 由 gateway 在收到设备 ToolResult 时调用。
func (r *Runtime) HandleToolResult(callID string, ok bool, resultJSON string) {
	r.mu.Lock()
	ch := r.pending[callID]
	r.mu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- DeviceCallResult{OK: ok, ResultJSON: resultJSON}:
	default:
	}
}

// ---- engine.Sink ----

// OnAudio 转发引擎音频；被打断或已关闭时丢弃。
func (r *Runtime) OnAudio(pcm []byte, at time.Time) {
	if len(pcm) == 0 {
		return
	}
	r.mu.Lock()
	if r.closed || r.interrupted || r.blockSpeak {
		r.mu.Unlock()
		return
	}
	if r.timings.FirstAudioOutAt.IsZero() {
		r.timings.FirstAudioOutAt = time.Now()
		if !r.timings.EndOfInputAt.IsZero() {
			r.log.Info("first_audio_out",
				zap.String("turn_id", r.turnID),
				zap.Int64("since_end_of_input_ms", r.timings.FirstAudioOutAt.Sub(r.timings.EndOfInputAt).Milliseconds()),
			)
		}
	}
	r.mu.Unlock()

	r.record("out", pcm)
	r.transition(StateSpeaking)
	if err := r.tr.SendAudio(pcm, at); err != nil {
		r.log.Warn("send audio failed", zap.Error(err))
	}
}

// OnTranscript 持久化并转发转写。
func (r *Runtime) OnTranscript(t engine.Transcript) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	turnID := t.TurnID
	if turnID == "" {
		turnID = r.turnID
	}
	r.mu.Unlock()

	speaker := trip.SpeakerAssistant
	if t.Kind == engine.TranscriptUser {
		speaker = trip.SpeakerUser
	}
	startedAt := t.At
	if startedAt.IsZero() {
		startedAt = time.Now()
	}

	rec := trip.Transcript{
		ID:        uuid.NewString(),
		SessionID: r.cfg.SessionID,
		TurnID:    turnID,
		Speaker:   speaker,
		Text:      t.Text,
		Final:     t.Final,
		StartedAt: startedAt,
		AudioMS:   t.AudioMS,
	}
	if t.Final {
		ended := startedAt
		rec.EndedAt = &ended
	}

	if err := rec.Validate(); err != nil {
		r.log.Warn("invalid transcript dropped from store", zap.Error(err), zap.String("turn_id", turnID))
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if err := r.store.Transcripts().Append(ctx, rec); err != nil {
			r.log.Warn("persist transcript failed", zap.Error(err), zap.String("turn_id", turnID))
		}
		cancel()
	}

	if t.Kind == engine.TranscriptAssistant && t.Final && !r.allowSpeak(rec) {
		return
	}

	if err := r.tr.SendTranscript(t); err != nil {
		r.log.Warn("send transcript failed", zap.Error(err))
	}
}

// allowSpeak 依次执行 Hook；任一拒绝则不允许播报。
func (r *Runtime) allowSpeak(t trip.Transcript) bool {
	if len(r.cfg.Hooks) == 0 {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	et := engine.Transcript{Kind: engine.TranscriptAssistant, Text: t.Text, Final: true, TurnID: t.TurnID, AudioMS: t.AudioMS, At: t.StartedAt}
	for _, h := range r.cfg.Hooks {
		if h == nil {
			continue
		}
		if err := h.BeforeSpeak(ctx, et); err != nil {
			r.log.Warn("speak rejected by hook", zap.Error(err), zap.String("turn_id", t.TurnID))
			r.mu.Lock()
			r.blockSpeak = true
			r.mu.Unlock()
			return false
		}
	}
	return true
}

// record 写入录制文件；失败只记录，不影响主链路。
func (r *Runtime) record(kind string, pcm []byte) {
	if r.cfg.Recorder == nil {
		return
	}
	r.mu.Lock()
	turnID := r.turnID
	r.mu.Unlock()
	if turnID == "" {
		turnID = "turn-0"
	}
	if err := r.cfg.Recorder.Write(r.cfg.SessionID, turnID, kind, pcm); err != nil {
		r.log.Warn("record pcm failed", zap.String("kind", kind), zap.Error(err))
	}
}

// OnDelegation 记录委派账本。后台 agent 在 M3 接入，这里只落 pending。
func (r *Runtime) OnDelegation(d engine.Delegation) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	turnID := r.turnID
	r.mu.Unlock()

	at := d.At
	if at.IsZero() {
		at = time.Now()
	}
	id := d.ID
	if id == "" {
		id = uuid.NewString()
	}

	if len(r.cfg.Hooks) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		dd := d
		for _, h := range r.cfg.Hooks {
			if h == nil {
				continue
			}
			if err := h.BeforeDelegation(ctx, &dd); err != nil {
				r.log.Warn("delegation rejected by hook", zap.Error(err), zap.String("delegation_id", id))
				cancel()
				return
			}
		}
		cancel()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := r.store.Delegations().Create(ctx, store.DelegationRecord{
		ID:        id,
		SessionID: r.cfg.SessionID,
		TurnID:    turnID,
		Summary:   d.Summary,
		Context:   d.Context,
		Status:    store.DelegationPending,
		CreatedAt: at,
	}); err != nil {
		r.log.Warn("persist delegation failed", zap.Error(err), zap.String("delegation_id", id))
		return
	}
	r.log.Info("delegation recorded",
		zap.String("delegation_id", id),
		zap.String("turn_id", turnID),
		zap.String("summary", d.Summary),
	)

	if r.cfg.Delegator == nil {
		r.log.Warn("no delegator configured; leaving delegation pending", zap.String("delegation_id", id))
		return
	}
	go r.runDelegation(id, d, turnID, at)
}

// runDelegation 异步执行后台 agent，并把结果回注前台。
func (r *Runtime) runDelegation(id string, d engine.Delegation, turnID string, createdAt time.Time) {
	ctx, cancel := context.WithTimeout(context.Background(), r.backendTimeout)
	defer cancel()

	transcripts, err := r.store.Transcripts().ListBySession(ctx, r.cfg.SessionID)
	if err != nil {
		r.log.Warn("load transcripts for delegation failed", zap.Error(err))
	}
	if len(transcripts) > 6 {
		transcripts = transcripts[len(transcripts)-6:]
	}

	r.mu.Lock()
	facts := r.cfg.Facts
	closed := r.closed
	r.mu.Unlock()
	if closed {
		return
	}

	res, err := r.cfg.Delegator.Handle(ctx, DelegationRequest{
		SessionID:   r.cfg.SessionID,
		TurnID:      turnID,
		Delegation:  d,
		Transcripts: transcripts,
		Facts:       facts,
		Dispatcher:  r,
	})

	now := time.Now()
	elapsed := now.Sub(createdAt).Milliseconds()
	if err != nil {
		// 落库用独立 ctx：此时 ctx 可能已因超时/取消而失效。
		r.resolveDelegation(id, store.DelegationFailed, "", err.Error(), now, elapsed)
		r.deliver(engine.Delivery{DelegationID: id, Text: "这个我暂时没查成，稍后再试。"})
		return
	}
	r.resolveDelegation(id, store.DelegationResolved, res.Text, "", now, elapsed)
	if res.Text == "" && res.Instruction == "" {
		return
	}
	r.deliver(engine.Delivery{DelegationID: id, Text: res.Text, Instruction: res.Instruction})
}

// resolveDelegation 用独立超时写入委派结果，避免业务 ctx 已取消导致账本停在 pending。
func (r *Runtime) resolveDelegation(id string, status store.DelegationStatus, result, errMsg string, at time.Time, elapsedMS int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := r.store.Delegations().Resolve(ctx, id, status, result, errMsg, at, elapsedMS); err != nil {
		r.log.Warn("resolve delegation failed", zap.Error(err), zap.String("delegation_id", id))
	}
}

func (r *Runtime) deliver(d engine.Delivery) {
	r.mu.Lock()
	closed := r.closed
	r.mu.Unlock()
	if closed {
		return
	}
	if err := r.es.Deliver(context.Background(), d); err != nil {
		r.log.Warn("deliver failed", zap.Error(err), zap.String("delegation_id", d.DelegationID))
	}
}

// OnUsage 覆盖式持久化用量并转发给设备。
func (r *Runtime) OnUsage(u engine.Usage) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	openedAt := r.timings.OpenedAt
	r.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := r.store.Usages().Upsert(ctx, store.UsageRecord{
		SessionID:      r.cfg.SessionID,
		Engine:         r.cfg.EngineName,
		SessionSeconds: u.SessionSeconds,
		BackendTokens:  u.BackendTokens,
		StartedAt:      openedAt,
	}); err != nil {
		r.log.Warn("persist usage snapshot failed", zap.Error(err))
	}

	if err := r.tr.SendUsage(u); err != nil {
		r.log.Warn("send usage failed", zap.Error(err))
	}
}

// OnError 记录并转发引擎错误。
func (r *Runtime) OnError(err error) {
	if err == nil {
		return
	}
	r.log.Error("engine error", zap.Error(err))
	if serr := r.tr.SendError("ENGINE_ERROR", err.Error()); serr != nil {
		r.log.Warn("send error failed", zap.Error(serr))
	}
}

// ---- internal ----

func (r *Runtime) transition(next State) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	changed := r.state != next
	r.state = next
	r.mu.Unlock()

	if !changed {
		return
	}
	if err := r.tr.SendStatus(next); err != nil {
		r.log.Warn("send status failed", zap.String("state", string(next)), zap.Error(err))
	}
}
