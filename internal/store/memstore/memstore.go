// Package memstore 是 store 的内存实现，用于单元测试与无数据库的本地运行。
//
// 语义与 Postgres 实现保持一致：重复主键返回 ErrDuplicate，未命中返回 ErrNotFound，
// 返回值一律深拷贝，调用方修改不会影响已存储数据。
package memstore

import (
	"context"
	"sort"
	"sync"
	"time"

	"yunyez/internal/store"
	"yunyez/internal/trip"
)

// Store 是内存版存储。
type Store struct {
	mu            sync.RWMutex
	sessions      map[string]store.SessionRecord
	transcripts   map[string][]trip.Transcript
	transcriptIDs map[string]struct{}
	delegations   []store.DelegationRecord
	delegationIdx map[string]int
	usages        map[string]store.UsageRecord
	trips         map[string]trip.Trip
	segments      map[string][]trip.Segment
	segmentIDs    map[string]struct{}
	settings      map[string]store.SettingsEntry
	settingsVer   int64
}

var _ store.Store = (*Store)(nil)

// New 创建空存储。
func New() *Store {
	return &Store{
		sessions:      make(map[string]store.SessionRecord),
		transcripts:   make(map[string][]trip.Transcript),
		transcriptIDs: make(map[string]struct{}),
		delegations:   nil,
		delegationIdx: make(map[string]int),
		usages:        make(map[string]store.UsageRecord),
		trips:         make(map[string]trip.Trip),
		segments:      make(map[string][]trip.Segment),
		segmentIDs:    make(map[string]struct{}),
		settings:      make(map[string]store.SettingsEntry),
	}
}

func (s *Store) Sessions() store.SessionRepo       { return sessionRepo{s} }
func (s *Store) Transcripts() store.TranscriptRepo { return transcriptRepo{s} }
func (s *Store) Delegations() store.DelegationRepo { return delegationRepo{s} }
func (s *Store) Usages() store.UsageRepo           { return usageRepo{s} }
func (s *Store) Trips() store.TripRepo             { return tripRepo{s} }
func (s *Store) Segments() store.SegmentRepo       { return segmentRepo{s} }
func (s *Store) Settings() store.SettingsRepo      { return settingsRepo{s} }

func (s *Store) Ping(ctx context.Context) error { return nil }
func (s *Store) Close()                         {}

// ---- 深拷贝 ----

func copyTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := *t
	return &v
}

func copySession(v store.SessionRecord) store.SessionRecord {
	v.EndedAt = copyTimePtr(v.EndedAt)
	return v
}

func copyDelegation(v store.DelegationRecord) store.DelegationRecord {
	v.ResolvedAt = copyTimePtr(v.ResolvedAt)
	return v
}

func copyUsage(v store.UsageRecord) store.UsageRecord {
	v.EndedAt = copyTimePtr(v.EndedAt)
	return v
}

func copyTrip(v trip.Trip) trip.Trip {
	v.EndedAt = copyTimePtr(v.EndedAt)
	return v
}

func copySegment(v trip.Segment) trip.Segment {
	v.EndedAt = copyTimePtr(v.EndedAt)
	return v
}

func copyTranscript(v trip.Transcript) trip.Transcript {
	v.EndedAt = copyTimePtr(v.EndedAt)
	return v
}

func copyTranscripts(v []trip.Transcript) []trip.Transcript {
	out := make([]trip.Transcript, len(v))
	for i := range v {
		out[i] = copyTranscript(v[i])
	}
	return out
}

func copySegments(v []trip.Segment) []trip.Segment {
	out := make([]trip.Segment, len(v))
	for i := range v {
		out[i] = copySegment(v[i])
	}
	return out
}

// ---- sessions ----

type sessionRepo struct{ s *Store }

func (r sessionRepo) Create(ctx context.Context, v store.SessionRecord) error {
	if err := v.Validate(); err != nil {
		return err
	}
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.sessions[v.ID]; ok {
		return store.ErrDuplicate
	}
	r.s.sessions[v.ID] = copySession(v)
	return nil
}

func (r sessionRepo) Close(ctx context.Context, id string, endedAt time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	v, ok := r.s.sessions[id]
	if !ok {
		return store.ErrNotFound
	}
	v.EndedAt = copyTimePtr(&endedAt)
	r.s.sessions[id] = v
	return nil
}

func (r sessionRepo) Get(ctx context.Context, id string) (store.SessionRecord, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	v, ok := r.s.sessions[id]
	if !ok {
		return store.SessionRecord{}, store.ErrNotFound
	}
	return copySession(v), nil
}

// ---- transcripts ----

type transcriptRepo struct{ s *Store }

func (r transcriptRepo) Append(ctx context.Context, v trip.Transcript) error {
	if err := v.Validate(); err != nil {
		return err
	}
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.transcriptIDs[v.ID]; ok {
		return store.ErrDuplicate
	}
	r.s.transcriptIDs[v.ID] = struct{}{}
	r.s.transcripts[v.SessionID] = append(r.s.transcripts[v.SessionID], copyTranscript(v))
	return nil
}

func (r transcriptRepo) ListBySession(ctx context.Context, sessionID string) ([]trip.Transcript, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	v := copyTranscripts(r.s.transcripts[sessionID])
	// 同刻事件保留插入序；不能拿随机 ID 当 tiebreak。
	sort.SliceStable(v, func(i, j int) bool {
		return v[i].StartedAt.Before(v[j].StartedAt)
	})
	return v, nil
}

// ---- delegations ----

type delegationRepo struct{ s *Store }

func (r delegationRepo) Create(ctx context.Context, v store.DelegationRecord) error {
	if err := v.Validate(); err != nil {
		return err
	}
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.delegationIdx[v.ID]; ok {
		return store.ErrDuplicate
	}
	r.s.delegations = append(r.s.delegations, copyDelegation(v))
	r.s.delegationIdx[v.ID] = len(r.s.delegations) - 1
	return nil
}

func (r delegationRepo) Resolve(ctx context.Context, id string, status store.DelegationStatus, result, errMsg string, resolvedAt time.Time, elapsedMS int64) error {
	if status != store.DelegationResolved && status != store.DelegationFailed {
		return store.ErrInvalid
	}
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	idx, ok := r.s.delegationIdx[id]
	if !ok {
		return store.ErrNotFound
	}
	v := r.s.delegations[idx]
	v.Status = status
	v.Result = result
	v.Error = errMsg
	v.ResolvedAt = copyTimePtr(&resolvedAt)
	v.ElapsedMS = elapsedMS
	r.s.delegations[idx] = v
	return nil
}

func (r delegationRepo) Get(ctx context.Context, id string) (store.DelegationRecord, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	idx, ok := r.s.delegationIdx[id]
	if !ok {
		return store.DelegationRecord{}, store.ErrNotFound
	}
	return copyDelegation(r.s.delegations[idx]), nil
}

func (r delegationRepo) ListBySession(ctx context.Context, sessionID string) ([]store.DelegationRecord, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	out := make([]store.DelegationRecord, 0)
	for _, v := range r.s.delegations {
		if v.SessionID == sessionID {
			out = append(out, copyDelegation(v))
		}
	}
	// 同刻事件保留插入序。
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

// ---- usages ----

type usageRepo struct{ s *Store }

func (r usageRepo) Upsert(ctx context.Context, v store.UsageRecord) error {
	if err := v.Validate(); err != nil {
		return err
	}
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.usages[v.SessionID] = copyUsage(v)
	return nil
}

func (r usageRepo) Get(ctx context.Context, sessionID string) (store.UsageRecord, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	v, ok := r.s.usages[sessionID]
	if !ok {
		return store.UsageRecord{}, store.ErrNotFound
	}
	return copyUsage(v), nil
}

// ---- trips ----

type tripRepo struct{ s *Store }

func (r tripRepo) Create(ctx context.Context, v trip.Trip) error {
	if err := v.Validate(); err != nil {
		return err
	}
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.trips[v.ID]; ok {
		return store.ErrDuplicate
	}
	r.s.trips[v.ID] = copyTrip(v)
	return nil
}

func (r tripRepo) Get(ctx context.Context, id string) (trip.Trip, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	v, ok := r.s.trips[id]
	if !ok {
		return trip.Trip{}, store.ErrNotFound
	}
	return copyTrip(v), nil
}

func (r tripRepo) End(ctx context.Context, id string, endedAt time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	v, ok := r.s.trips[id]
	if !ok {
		return store.ErrNotFound
	}
	v.Status = trip.TripStatusEnded
	v.EndedAt = copyTimePtr(&endedAt)
	r.s.trips[id] = v
	return nil
}

// ---- segments ----

type segmentRepo struct{ s *Store }

func (r segmentRepo) Create(ctx context.Context, v trip.Segment) error {
	if err := v.Validate(); err != nil {
		return err
	}
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.segmentIDs[v.ID]; ok {
		return store.ErrDuplicate
	}
	r.s.segmentIDs[v.ID] = struct{}{}
	r.s.segments[v.TripID] = append(r.s.segments[v.TripID], copySegment(v))
	return nil
}

func (r segmentRepo) Seal(ctx context.Context, id, uri string, endedAt time.Time, bytes int64) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for tripID, list := range r.s.segments {
		for i := range list {
			if list[i].ID != id {
				continue
			}
			list[i].URI = uri
			list[i].EndedAt = copyTimePtr(&endedAt)
			list[i].Bytes = bytes
			if err := list[i].Validate(); err != nil {
				return err
			}
			r.s.segments[tripID] = list
			return nil
		}
	}
	return store.ErrNotFound
}

func (r segmentRepo) ListByTrip(ctx context.Context, tripID string) ([]trip.Segment, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	v := copySegments(r.s.segments[tripID])
	sort.SliceStable(v, func(i, j int) bool {
		return v[i].StartedAt.Before(v[j].StartedAt)
	})
	return v, nil
}

// ---- settings ----

type settingsRepo struct{ s *Store }

func (r settingsRepo) Put(ctx context.Context, section string, valueEnc []byte) (int64, error) {
	entry := store.SettingsEntry{Section: section, ValueEnc: valueEnc}
	if err := entry.Validate(); err != nil {
		return 0, err
	}
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.settingsVer++
	entry.Version = r.s.settingsVer
	entry.UpdatedAt = time.Now()
	entry.ValueEnc = append([]byte(nil), valueEnc...)
	r.s.settings[section] = entry
	return entry.Version, nil
}

func (r settingsRepo) Get(ctx context.Context, section string) (store.SettingsEntry, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	v, ok := r.s.settings[section]
	if !ok {
		return store.SettingsEntry{}, store.ErrNotFound
	}
	v.ValueEnc = append([]byte(nil), v.ValueEnc...)
	return v, nil
}

func (r settingsRepo) List(ctx context.Context) ([]store.SettingsEntry, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	out := make([]store.SettingsEntry, 0, len(r.s.settings))
	for _, v := range r.s.settings {
		cp := v
		cp.ValueEnc = append([]byte(nil), v.ValueEnc...)
		out = append(out, cp)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Section < out[j].Section })
	return out, nil
}

func (r settingsRepo) MaxVersion(ctx context.Context) (int64, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	return r.s.settingsVer, nil
}
