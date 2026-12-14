package gateway

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	"yunyez/internal/engine"
	"yunyez/internal/session"
	"yunyez/internal/store"
	"yunyez/internal/trip"
)

// ErrDuplicateSession 表示同一 session_id 已有活跃会话。
var ErrDuplicateSession = errors.New("gateway: session already exists")

// ManagerOptions 是会话管理器的依赖。
type ManagerOptions struct {
	// EngineProvider 每场会话取一次（支持运行时配置热更新）。
	EngineProvider engine.Provider
	Store          store.Store
	Recorder       session.Recorder
	Delegator      session.Delegator
	BackendTimeout time.Duration
	Logger         *zap.Logger
}

// Manager 管理活跃会话：创建、查重、trip 生命周期与关闭。
type Manager struct {
	provider       engine.Provider
	st             store.Store
	recorder       session.Recorder
	delegator      session.Delegator
	backendTimeout time.Duration
	log            *zap.Logger

	mu       sync.Mutex
	sessions map[string]*session.Runtime
	trips    map[string]string
}

// NewManager 创建会话管理器。
func NewManager(opts ManagerOptions) *Manager {
	if opts.Logger == nil {
		opts.Logger = zap.NewNop()
	}
	if opts.BackendTimeout <= 0 {
		opts.BackendTimeout = 10 * time.Second
	}
	return &Manager{
		provider:       opts.EngineProvider,
		st:             opts.Store,
		recorder:       opts.Recorder,
		delegator:      opts.Delegator,
		backendTimeout: opts.BackendTimeout,
		log:            opts.Logger,
		sessions:       make(map[string]*session.Runtime),
		trips:          make(map[string]string),
	}
}

// Open 创建并登记一场会话，同时开启对应 trip。
func (m *Manager) Open(ctx context.Context, cfg session.Config, tr session.Transport) (*session.Runtime, error) {
	m.mu.Lock()
	if _, ok := m.sessions[cfg.SessionID]; ok {
		m.mu.Unlock()
		return nil, ErrDuplicateSession
	}
	m.mu.Unlock()

	if cfg.Facts.TripID == "" {
		cfg.Facts.TripID = cfg.SessionID
	}
	cfg.Recorder = m.recorder
	cfg.Delegator = m.delegator
	cfg.BackendTimeout = m.backendTimeout

	if m.provider == nil {
		return nil, fmt.Errorf("gateway: 未配置引擎提供者")
	}
	eng, engineName, err := m.provider.Engine()
	if err != nil {
		return nil, fmt.Errorf("gateway: 获取引擎: %w", err)
	}
	cfg.EngineName = engineName

	rt, err := session.New(ctx, cfg, eng, tr, m.st, m.log)
	if err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			return nil, ErrDuplicateSession
		}
		return nil, err
	}

	tripID := cfg.Facts.TripID
	if err := m.st.Trips().Create(ctx, trip.Trip{
		ID:        tripID,
		DeviceID:  cfg.DeviceID,
		Status:    trip.TripStatusActive,
		StartedAt: time.Now(),
	}); err != nil && !errors.Is(err, store.ErrDuplicate) {
		_ = rt.Close(ctx)
		return nil, fmt.Errorf("create trip: %w", err)
	}

	m.mu.Lock()
	if _, ok := m.sessions[cfg.SessionID]; ok {
		m.mu.Unlock()
		_ = rt.Close(ctx)
		return nil, ErrDuplicateSession
	}
	m.sessions[cfg.SessionID] = rt
	m.trips[cfg.SessionID] = tripID
	m.mu.Unlock()
	return rt, nil
}

// Close 结算并移除会话，同时结束对应 trip；不存在时返回 nil（幂等）。
func (m *Manager) Close(ctx context.Context, sessionID string) error {
	m.mu.Lock()
	rt, ok := m.sessions[sessionID]
	tripID := m.trips[sessionID]
	delete(m.sessions, sessionID)
	delete(m.trips, sessionID)
	m.mu.Unlock()

	if !ok {
		return nil
	}
	err := rt.Close(ctx)
	if tripID != "" {
		if terr := m.st.Trips().End(ctx, tripID, time.Now()); terr != nil && !errors.Is(terr, store.ErrNotFound) {
			m.log.Warn("end trip failed", zap.String("trip_id", tripID), zap.Error(terr))
		}
	}
	return err
}

// CloseAll 关闭所有会话（进程退出时使用）。
func (m *Manager) CloseAll(ctx context.Context) {
	m.mu.Lock()
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		_ = m.Close(ctx, id)
	}
}

// Active 返回当前活跃会话数。
func (m *Manager) Active() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

// EngineName 返回当前运行时配置下将使用的引擎名，用于 Ready 事件展示。
//
// 只构造引擎、不建连；真正建连在 Open 里。
func (m *Manager) EngineName() string {
	if m.provider == nil {
		return ""
	}
	_, name, err := m.provider.Engine()
	if err != nil {
		return ""
	}
	return name
}
