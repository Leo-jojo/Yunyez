package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "harness.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(writeConfig(t, "app:\n  name: test\n"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.GRPCAddr != ":9090" {
		t.Errorf("grpc_addr = %q, want :9090", cfg.Server.GRPCAddr)
	}
	if cfg.Server.DeviceToken != "dev-token" {
		t.Errorf("device_token = %q, want dev-token", cfg.Server.DeviceToken)
	}
	if cfg.Store.Driver != "memory" {
		t.Errorf("store.driver = %q, want memory", cfg.Store.Driver)
	}
	if cfg.Session.Engine != "fake" {
		t.Errorf("engine = %q, want fake", cfg.Session.Engine)
	}
	if cfg.Session.IdleTimeout != 180*time.Second {
		t.Errorf("idle_timeout = %v, want 180s", cfg.Session.IdleTimeout)
	}
	if cfg.Obs.LogLevel != "info" {
		t.Errorf("log_level = %q, want info", cfg.Obs.LogLevel)
	}
}

func TestEnvOverridesConfig(t *testing.T) {
	t.Setenv("YUNYEZ_LIVE_API_KEY", "from-env")
	path := writeConfig(t, `
app:
  name: test
session:
  engine: qwenlive
live:
  workspace_id: ws-test
  frontend_model: qwen-audio-4.0-realtime-preview
  api_key: from-file
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Live.APIKey != "from-env" {
		t.Fatalf("api_key = %q, want from-env（环境变量应覆盖配置文件）", cfg.Live.APIKey)
	}
}

func TestQwenEngineRequiresWorkspace(t *testing.T) {
	_, err := Load(writeConfig(t, `
app:
  name: test
session:
  engine: qwenlive
`))
	if err == nil {
		t.Fatal("期望校验失败，实际通过")
	}
}

func TestPostgresDriverRequiresDSN(t *testing.T) {
	_, err := Load(writeConfig(t, "app:\n  name: test\nstore:\n  driver: postgres\n  postgres_dsn: \"\"\n"))
	if err == nil {
		t.Fatal("postgres 驱动缺少 DSN 应报错")
	}
}

func TestInvalidEngineRejected(t *testing.T) {
	_, err := Load(writeConfig(t, "app:\n  name: test\nsession:\n  engine: cascade\n"))
	if err == nil {
		t.Fatal("期望校验失败，实际通过")
	}
}

func TestRedacted(t *testing.T) {
	c := Config{
		Live:  Live{APIKey: "secret"},
		Agent: Agent{APIKey: "secret"},
		Store: Store{PostgresDSN: "postgres://u:p@h/db"},
	}.Redacted()
	if c.Live.APIKey != "***" || c.Agent.APIKey != "***" || c.Store.PostgresDSN != "***" {
		t.Fatalf("Redacted 未脱敏: %+v", c)
	}
}
