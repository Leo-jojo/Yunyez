// Package postgres 是 store 的 Postgres 实现（pgx/v5）。
//
// 迁移内嵌在 migrations/ 下，由 Migrate 按文件名顺序执行并记账。
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"yunyez/internal/store"
	"yunyez/internal/trip"
)

// Store 是 Postgres 版存储。
type Store struct {
	pool *pgxpool.Pool
}

var _ store.Store = (*Store)(nil)

// Open 连接数据库并校验可达性。
func Open(ctx context.Context, dsn string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse postgres dsn: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &Store{pool: pool}, nil
}

// Ping 检查连接。
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Close 释放连接池。
func (s *Store) Close() { s.pool.Close() }

func (s *Store) Sessions() store.SessionRepo       { return sessionRepo{s.pool} }
func (s *Store) Transcripts() store.TranscriptRepo { return transcriptRepo{s.pool} }
func (s *Store) Delegations() store.DelegationRepo { return delegationRepo{s.pool} }
func (s *Store) Usages() store.UsageRepo           { return usageRepo{s.pool} }
func (s *Store) Trips() store.TripRepo             { return tripRepo{s.pool} }
func (s *Store) Segments() store.SegmentRepo       { return segmentRepo{s.pool} }
func (s *Store) Settings() store.SettingsRepo      { return settingsRepo{s.pool} }

// mapErr 把驱动错误归一到 store 的稳定错误。
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return store.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return store.ErrDuplicate
	}
	return err
}

// ---- sessions ----

type sessionRepo struct{ pool *pgxpool.Pool }

func (r sessionRepo) Create(ctx context.Context, v store.SessionRecord) error {
	if err := v.Validate(); err != nil {
		return err
	}
	_, err := r.pool.Exec(ctx,
		`INSERT INTO sessions (id, device_id, engine, started_at, ended_at) VALUES ($1,$2,$3,$4,$5)`,
		v.ID, v.DeviceID, v.Engine, v.StartedAt, v.EndedAt)
	return mapErr(err)
}

func (r sessionRepo) Close(ctx context.Context, id string, endedAt time.Time) error {
	tag, err := r.pool.Exec(ctx, `UPDATE sessions SET ended_at=$2 WHERE id=$1`, id, endedAt)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (r sessionRepo) Get(ctx context.Context, id string) (store.SessionRecord, error) {
	var v store.SessionRecord
	err := r.pool.QueryRow(ctx,
		`SELECT id, device_id, engine, started_at, ended_at FROM sessions WHERE id=$1`, id).
		Scan(&v.ID, &v.DeviceID, &v.Engine, &v.StartedAt, &v.EndedAt)
	return v, mapErr(err)
}

// ---- transcripts ----

type transcriptRepo struct{ pool *pgxpool.Pool }

func (r transcriptRepo) Append(ctx context.Context, v trip.Transcript) error {
	if err := v.Validate(); err != nil {
		return err
	}
	_, err := r.pool.Exec(ctx,
		`INSERT INTO transcripts (id, session_id, turn_id, segment_id, speaker, text, final, started_at, ended_at, audio_ms)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		v.ID, v.SessionID, v.TurnID, v.SegmentID, string(v.Speaker), v.Text, v.Final, v.StartedAt, v.EndedAt, v.AudioMS)
	return mapErr(err)
}

func (r transcriptRepo) ListBySession(ctx context.Context, sessionID string) ([]trip.Transcript, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, session_id, turn_id, segment_id, speaker, text, final, started_at, ended_at, audio_ms
		 FROM transcripts WHERE session_id=$1 ORDER BY started_at, seq`, sessionID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()

	out := make([]trip.Transcript, 0)
	for rows.Next() {
		var (
			v       trip.Transcript
			speaker string
		)
		if err := rows.Scan(&v.ID, &v.SessionID, &v.TurnID, &v.SegmentID, &speaker, &v.Text,
			&v.Final, &v.StartedAt, &v.EndedAt, &v.AudioMS); err != nil {
			return nil, mapErr(err)
		}
		v.Speaker = trip.Speaker(speaker)
		out = append(out, v)
	}
	return out, mapErr(rows.Err())
}

// ---- delegations ----

type delegationRepo struct{ pool *pgxpool.Pool }

func (r delegationRepo) Create(ctx context.Context, v store.DelegationRecord) error {
	if err := v.Validate(); err != nil {
		return err
	}
	_, err := r.pool.Exec(ctx,
		`INSERT INTO delegations (id, session_id, turn_id, summary, context, status, result, error, created_at, resolved_at, elapsed_ms)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		v.ID, v.SessionID, v.TurnID, v.Summary, v.Context, string(v.Status), v.Result, v.Error, v.CreatedAt, v.ResolvedAt, v.ElapsedMS)
	return mapErr(err)
}

func (r delegationRepo) Resolve(ctx context.Context, id string, status store.DelegationStatus, result, errMsg string, resolvedAt time.Time, elapsedMS int64) error {
	if status != store.DelegationResolved && status != store.DelegationFailed {
		return store.ErrInvalid
	}
	tag, err := r.pool.Exec(ctx,
		`UPDATE delegations SET status=$2, result=$3, error=$4, resolved_at=$5, elapsed_ms=$6 WHERE id=$1`,
		id, string(status), result, errMsg, resolvedAt, elapsedMS)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (r delegationRepo) Get(ctx context.Context, id string) (store.DelegationRecord, error) {
	var (
		v      store.DelegationRecord
		status string
	)
	err := r.pool.QueryRow(ctx,
		`SELECT id, session_id, turn_id, summary, context, status, result, error, created_at, resolved_at, elapsed_ms
		 FROM delegations WHERE id=$1`, id).
		Scan(&v.ID, &v.SessionID, &v.TurnID, &v.Summary, &v.Context, &status, &v.Result, &v.Error, &v.CreatedAt, &v.ResolvedAt, &v.ElapsedMS)
	v.Status = store.DelegationStatus(status)
	return v, mapErr(err)
}

func (r delegationRepo) ListBySession(ctx context.Context, sessionID string) ([]store.DelegationRecord, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, session_id, turn_id, summary, context, status, result, error, created_at, resolved_at, elapsed_ms
		 FROM delegations WHERE session_id=$1 ORDER BY created_at, seq`, sessionID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()

	out := make([]store.DelegationRecord, 0)
	for rows.Next() {
		var (
			v      store.DelegationRecord
			status string
		)
		if err := rows.Scan(&v.ID, &v.SessionID, &v.TurnID, &v.Summary, &v.Context, &status,
			&v.Result, &v.Error, &v.CreatedAt, &v.ResolvedAt, &v.ElapsedMS); err != nil {
			return nil, mapErr(err)
		}
		v.Status = store.DelegationStatus(status)
		out = append(out, v)
	}
	return out, mapErr(rows.Err())
}

// ---- usages ----

type usageRepo struct{ pool *pgxpool.Pool }

func (r usageRepo) Upsert(ctx context.Context, v store.UsageRecord) error {
	if err := v.Validate(); err != nil {
		return err
	}
	_, err := r.pool.Exec(ctx,
		`INSERT INTO usage_records (session_id, engine, session_seconds, backend_tokens, started_at, ended_at)
		 VALUES ($1,$2,$3,$4,$5,$6)
		 ON CONFLICT (session_id) DO UPDATE SET
		   engine=EXCLUDED.engine,
		   session_seconds=EXCLUDED.session_seconds,
		   backend_tokens=EXCLUDED.backend_tokens,
		   started_at=EXCLUDED.started_at,
		   ended_at=EXCLUDED.ended_at`,
		v.SessionID, v.Engine, v.SessionSeconds, v.BackendTokens, v.StartedAt, v.EndedAt)
	return mapErr(err)
}

func (r usageRepo) Get(ctx context.Context, sessionID string) (store.UsageRecord, error) {
	var v store.UsageRecord
	err := r.pool.QueryRow(ctx,
		`SELECT session_id, engine, session_seconds, backend_tokens, started_at, ended_at
		 FROM usage_records WHERE session_id=$1`, sessionID).
		Scan(&v.SessionID, &v.Engine, &v.SessionSeconds, &v.BackendTokens, &v.StartedAt, &v.EndedAt)
	return v, mapErr(err)
}

// ---- trips ----

type tripRepo struct{ pool *pgxpool.Pool }

func (r tripRepo) Create(ctx context.Context, v trip.Trip) error {
	if err := v.Validate(); err != nil {
		return err
	}
	_, err := r.pool.Exec(ctx,
		`INSERT INTO trips (id, device_id, title, status, started_at, ended_at) VALUES ($1,$2,$3,$4,$5,$6)`,
		v.ID, v.DeviceID, v.Title, string(v.Status), v.StartedAt, v.EndedAt)
	return mapErr(err)
}

func (r tripRepo) End(ctx context.Context, id string, endedAt time.Time) error {
	tag, err := r.pool.Exec(ctx, `UPDATE trips SET status=$2, ended_at=$3 WHERE id=$1`,
		id, string(trip.TripStatusEnded), endedAt)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (r tripRepo) Get(ctx context.Context, id string) (trip.Trip, error) {
	var (
		v      trip.Trip
		status string
	)
	err := r.pool.QueryRow(ctx,
		`SELECT id, device_id, title, status, started_at, ended_at FROM trips WHERE id=$1`, id).
		Scan(&v.ID, &v.DeviceID, &v.Title, &status, &v.StartedAt, &v.EndedAt)
	v.Status = trip.TripStatus(status)
	return v, mapErr(err)
}

// ---- segments ----

type segmentRepo struct{ pool *pgxpool.Pool }

func (r segmentRepo) Create(ctx context.Context, v trip.Segment) error {
	if err := v.Validate(); err != nil {
		return err
	}
	_, err := r.pool.Exec(ctx,
		`INSERT INTO segments (id, trip_id, kind, uri, started_at, ended_at, bytes) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		v.ID, v.TripID, string(v.Kind), v.URI, v.StartedAt, v.EndedAt, v.Bytes)
	return mapErr(err)
}

func (r segmentRepo) Seal(ctx context.Context, id, uri string, endedAt time.Time, bytes int64) error {
	tag, err := r.pool.Exec(ctx, `UPDATE segments SET uri=$2, ended_at=$3, bytes=$4 WHERE id=$1`,
		id, uri, endedAt, bytes)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (r segmentRepo) ListByTrip(ctx context.Context, tripID string) ([]trip.Segment, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, trip_id, kind, uri, started_at, ended_at, bytes
		 FROM segments WHERE trip_id=$1 ORDER BY started_at, id`, tripID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()

	out := make([]trip.Segment, 0)
	for rows.Next() {
		var (
			v    trip.Segment
			kind string
		)
		if err := rows.Scan(&v.ID, &v.TripID, &kind, &v.URI, &v.StartedAt, &v.EndedAt, &v.Bytes); err != nil {
			return nil, mapErr(err)
		}
		v.Kind = trip.SegmentKind(kind)
		out = append(out, v)
	}
	return out, mapErr(rows.Err())
}

// ---- settings ----

type settingsRepo struct{ pool *pgxpool.Pool }

func (r settingsRepo) Put(ctx context.Context, section string, valueEnc []byte) (int64, error) {
	entry := store.SettingsEntry{Section: section, ValueEnc: valueEnc}
	if err := entry.Validate(); err != nil {
		return 0, err
	}
	var version int64
	err := r.pool.QueryRow(ctx,
		`INSERT INTO runtime_settings (section, value_enc, version, updated_at)
		 VALUES ($1,$2, nextval('runtime_settings_version_seq'), now())
		 ON CONFLICT (section) DO UPDATE SET
		   value_enc=EXCLUDED.value_enc,
		   version=nextval('runtime_settings_version_seq'),
		   updated_at=now()
		 RETURNING version`,
		section, valueEnc).Scan(&version)
	return version, mapErr(err)
}

func (r settingsRepo) Get(ctx context.Context, section string) (store.SettingsEntry, error) {
	var v store.SettingsEntry
	err := r.pool.QueryRow(ctx,
		`SELECT section, value_enc, version, updated_at FROM runtime_settings WHERE section=$1`, section).
		Scan(&v.Section, &v.ValueEnc, &v.Version, &v.UpdatedAt)
	return v, mapErr(err)
}

func (r settingsRepo) List(ctx context.Context) ([]store.SettingsEntry, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT section, value_enc, version, updated_at FROM runtime_settings ORDER BY section`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()

	out := make([]store.SettingsEntry, 0)
	for rows.Next() {
		var v store.SettingsEntry
		if err := rows.Scan(&v.Section, &v.ValueEnc, &v.Version, &v.UpdatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, v)
	}
	return out, mapErr(rows.Err())
}

func (r settingsRepo) MaxVersion(ctx context.Context) (int64, error) {
	var v int64
	err := r.pool.QueryRow(ctx, `SELECT COALESCE(MAX(version),0) FROM runtime_settings`).Scan(&v)
	return v, mapErr(err)
}
