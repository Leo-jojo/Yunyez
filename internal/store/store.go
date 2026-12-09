// Package store 定义持久化接口与记录类型。
//
// 约定：
//   - 接口按聚合拆分（Sessions/Transcripts/...），便于替换实现与写 fake；
//   - 记录类型的 Validate 只做结构校验，跨聚合一致性由调用方负责；
//   - 实现必须在重复主键时返回 ErrDuplicate，未命中时返回 ErrNotFound。
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"yunyez/internal/trip"
)

var (
	// ErrNotFound 表示记录不存在。
	ErrNotFound = errors.New("store: not found")
	// ErrDuplicate 表示主键冲突（可用于幂等写入）。
	ErrDuplicate = errors.New("store: duplicate key")
	// ErrInvalid 表示调用参数非法。
	ErrInvalid = errors.New("store: invalid argument")
)

// Store 是持久化门面。
type Store interface {
	Sessions() SessionRepo
	Transcripts() TranscriptRepo
	Delegations() DelegationRepo
	Usages() UsageRepo
	Trips() TripRepo
	Segments() SegmentRepo
	Settings() SettingsRepo

	Ping(ctx context.Context) error
	Close()
}

// SessionRecord 是一场语音会话的持久化记录。
type SessionRecord struct {
	ID        string
	DeviceID  string
	Engine    string
	StartedAt time.Time
	EndedAt   *time.Time
}

// Validate 校验会话记录。
func (s SessionRecord) Validate() error {
	if s.ID == "" {
		return fmt.Errorf("session.id 不能为空")
	}
	if s.DeviceID == "" {
		return fmt.Errorf("session.device_id 不能为空")
	}
	if s.Engine == "" {
		return fmt.Errorf("session.engine 不能为空")
	}
	if s.StartedAt.IsZero() {
		return fmt.Errorf("session.started_at 不能为零值")
	}
	if s.EndedAt != nil && s.EndedAt.Before(s.StartedAt) {
		return fmt.Errorf("session.ended_at 早于 started_at")
	}
	return nil
}

// SessionRepo 管理会话。
type SessionRepo interface {
	Create(ctx context.Context, s SessionRecord) error
	Close(ctx context.Context, id string, endedAt time.Time) error
	Get(ctx context.Context, id string) (SessionRecord, error)
}

// TranscriptRepo 管理转写。
type TranscriptRepo interface {
	Append(ctx context.Context, t trip.Transcript) error
	ListBySession(ctx context.Context, sessionID string) ([]trip.Transcript, error)
}

// DelegationStatus 是委派任务状态。
type DelegationStatus string

const (
	DelegationPending  DelegationStatus = "pending"
	DelegationResolved DelegationStatus = "resolved"
	DelegationFailed   DelegationStatus = "failed"
)

// DelegationRecord 是后台委派任务的账本记录。
type DelegationRecord struct {
	ID         string
	SessionID  string
	TurnID     string
	Summary    string
	Context    string
	Status     DelegationStatus
	Result     string
	Error      string
	CreatedAt  time.Time
	ResolvedAt *time.Time
	ElapsedMS  int64
}

// Validate 校验委派记录。
func (d DelegationRecord) Validate() error {
	if d.ID == "" {
		return fmt.Errorf("delegation.id 不能为空")
	}
	if d.SessionID == "" {
		return fmt.Errorf("delegation.session_id 不能为空")
	}
	switch d.Status {
	case DelegationPending, DelegationResolved, DelegationFailed:
	default:
		return fmt.Errorf("delegation.status 非法：%q", d.Status)
	}
	if d.CreatedAt.IsZero() {
		return fmt.Errorf("delegation.created_at 不能为零值")
	}
	if d.ElapsedMS < 0 {
		return fmt.Errorf("delegation.elapsed_ms 不能为负")
	}
	return nil
}

// DelegationRepo 管理委派账本。
type DelegationRepo interface {
	Create(ctx context.Context, d DelegationRecord) error
	Resolve(ctx context.Context, id string, status DelegationStatus, result, errMsg string, resolvedAt time.Time, elapsedMS int64) error
	Get(ctx context.Context, id string) (DelegationRecord, error)
	ListBySession(ctx context.Context, sessionID string) ([]DelegationRecord, error)
}

// UsageRecord 是一场比赛的用量快照。
type UsageRecord struct {
	SessionID      string
	Engine         string
	SessionSeconds int64
	BackendTokens  int64
	StartedAt      time.Time
	EndedAt        *time.Time
}

// Validate 校验用量记录。
func (u UsageRecord) Validate() error {
	if u.SessionID == "" {
		return fmt.Errorf("usage.session_id 不能为空")
	}
	if u.Engine == "" {
		return fmt.Errorf("usage.engine 不能为空")
	}
	if u.SessionSeconds < 0 || u.BackendTokens < 0 {
		return fmt.Errorf("usage 数值不能为负")
	}
	if u.StartedAt.IsZero() {
		return fmt.Errorf("usage.started_at 不能为零值")
	}
	return nil
}

// UsageRepo 管理用量（按 session 覆盖式写入）。
type UsageRepo interface {
	Upsert(ctx context.Context, u UsageRecord) error
	Get(ctx context.Context, sessionID string) (UsageRecord, error)
}

// SettingsEntry 是一段运行时配置（值已加密）。
type SettingsEntry struct {
	Section   string // live | agent | tools
	ValueEnc  []byte // 密文；明文从不落库
	Version   int64  // 单调递增，用于变更检测
	UpdatedAt time.Time
}

// Validate 校验配置条目。
func (e SettingsEntry) Validate() error {
	if e.Section == "" {
		return fmt.Errorf("settings.section 不能为空")
	}
	if len(e.ValueEnc) == 0 {
		return fmt.Errorf("settings.value_enc 不能为空")
	}
	return nil
}

// SettingsRepo 管理运行时配置（热更新的源头）。
type SettingsRepo interface {
	// Put 覆盖写入一段配置并返回新版本号。
	Put(ctx context.Context, section string, valueEnc []byte) (int64, error)
	Get(ctx context.Context, section string) (SettingsEntry, error)
	List(ctx context.Context) ([]SettingsEntry, error)
	// MaxVersion 返回当前最大版本号，用于廉价地探测变更。
	MaxVersion(ctx context.Context) (int64, error)
}

// TripRepo 管理旅行。
type TripRepo interface {
	Create(ctx context.Context, t trip.Trip) error
	Get(ctx context.Context, id string) (trip.Trip, error)
	End(ctx context.Context, id string, endedAt time.Time) error
}

// SegmentRepo 管理媒体片段。
type SegmentRepo interface {
	Create(ctx context.Context, s trip.Segment) error
	Seal(ctx context.Context, id, uri string, endedAt time.Time, bytes int64) error
	ListByTrip(ctx context.Context, tripID string) ([]trip.Segment, error)
}
