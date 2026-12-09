package gateway

import (
	"context"
	"errors"
	"sync"

	"go.uber.org/zap"

	"yunyez/internal/engine"
	"yunyez/internal/session"
	"yunyez/internal/store"
)

// ErrDuplicateSession 表示同一 session_id 已有活跃会话。
var ErrDuplicateSession = errors.New("gateway: session already exists")

// Manager 管理活跃会话：创建、查重、关闭。
//
// M1 一条流一场会话；Manager 的存在是为了断线收尾与未来的多设备并发。
type Manager struct {
	eng        engine.Engine
	st         store.Store
	engineName string
	recorder   session.Recorder
	log        *zap.Logger

	mu       sync.Mutex
	sessions map[string]*session.Runtime
}

// NewManager 创建会话管理器。
func NewManager(eng engine.Engine, st store.Store, engineName string, recorder session.Recorder, logger *zap.Logger) *Manager {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Manager{
		eng:        eng,
		st:         st,
		engineName: engineName,
		recorder:   recorder,
		log:        logger,
		sessions:   make(map[string]*session.Runtime),
	}
}

// Open 创建并登记一场会话。
func (m *Manager) Open(ctx context.Context, cfg session.Config, tr session.Transport) (*session.Runtime, error) {
	m.mu.Lock()
	if _, ok := m.sessions[cfg.SessionID]; ok {
		m.mu.Unlock()
		return nil, ErrDuplicateSession
	}
	m.mu.Unlock()

	cfg.EngineName = m.engineName
	cfg.Recorder = m.recorder

	rt, err := session.New(ctx, cfg, m.eng, tr, m.st, m.log)
	if err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			return nil, ErrDuplicateSession
		}
		return nil, err
	}

	m.mu.Lock()
	if _, ok := m.sessions[cfg.SessionID]; ok {
		m.mu.Unlock()
		_ = rt.Close(ctx)
		return nil, ErrDuplicateSession
	}
	m.sessions[cfg.SessionID] = rt
	m.mu.Unlock()
	return rt, nil
}

// Close 结算并移除会话；不存在时返回 nil（幂等）。
func (m *Manager) Close(ctx context.Context, sessionID string) error {
	m.mu.Lock()
	rt, ok := m.sessions[sessionID]
	delete(m.sessions, sessionID)
	m.mu.Unlock()
	if !ok {
		return nil
	}
	return rt.Close(ctx)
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
