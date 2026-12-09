-- 0001_init：旅行记录的初始 schema。
-- 只建 M1 需要的表；3D/地图相关表等到 recon 阶段再加。

CREATE TABLE IF NOT EXISTS trips (
    id          TEXT PRIMARY KEY,
    device_id   TEXT NOT NULL,
    title       TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL,
    started_at  TIMESTAMPTZ NOT NULL,
    ended_at    TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS sessions (
    id          TEXT PRIMARY KEY,
    device_id   TEXT NOT NULL,
    engine      TEXT NOT NULL,
    started_at  TIMESTAMPTZ NOT NULL,
    ended_at    TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS transcripts (
    id          TEXT PRIMARY KEY,
    seq         BIGSERIAL NOT NULL,
    session_id  TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    turn_id     TEXT NOT NULL,
    segment_id  TEXT NOT NULL DEFAULT '',
    speaker     TEXT NOT NULL,
    text        TEXT NOT NULL,
    final       BOOLEAN NOT NULL,
    started_at  TIMESTAMPTZ NOT NULL,
    ended_at    TIMESTAMPTZ,
    audio_ms    BIGINT NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_transcripts_session_time
    ON transcripts (session_id, started_at, seq);

CREATE TABLE IF NOT EXISTS delegations (
    id          TEXT PRIMARY KEY,
    seq         BIGSERIAL NOT NULL,
    session_id  TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    turn_id     TEXT NOT NULL DEFAULT '',
    summary     TEXT NOT NULL DEFAULT '',
    context     TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL,
    result      TEXT NOT NULL DEFAULT '',
    error       TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL,
    resolved_at TIMESTAMPTZ,
    elapsed_ms  BIGINT NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_delegations_session_time
    ON delegations (session_id, created_at, seq);

CREATE TABLE IF NOT EXISTS usage_records (
    session_id      TEXT PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE,
    engine          TEXT NOT NULL,
    session_seconds BIGINT NOT NULL DEFAULT 0,
    backend_tokens  BIGINT NOT NULL DEFAULT 0,
    started_at      TIMESTAMPTZ NOT NULL,
    ended_at        TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS segments (
    id          TEXT PRIMARY KEY,
    trip_id     TEXT NOT NULL REFERENCES trips(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL,
    uri         TEXT NOT NULL DEFAULT '',
    started_at  TIMESTAMPTZ NOT NULL,
    ended_at    TIMESTAMPTZ,
    bytes       BIGINT NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_segments_trip_time
    ON segments (trip_id, started_at);
