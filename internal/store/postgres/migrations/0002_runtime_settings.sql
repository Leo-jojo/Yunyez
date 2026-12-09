-- 0002_runtime_settings：运行时配置（渠道/密钥等），值一律加密存储。
-- 引导配置（监听地址、日志级别、DSN、主密钥）仍在 YAML/环境变量里：
-- 没有它们就连不上数据库，这是不可避免的先后关系。

CREATE SEQUENCE IF NOT EXISTS runtime_settings_version_seq START 1;

CREATE TABLE IF NOT EXISTS runtime_settings (
    section    TEXT PRIMARY KEY,
    value_enc  BYTEA NOT NULL,
    version    BIGINT NOT NULL DEFAULT nextval('runtime_settings_version_seq'),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_runtime_settings_version ON runtime_settings (version);
