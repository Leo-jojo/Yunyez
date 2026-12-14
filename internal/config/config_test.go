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
	if cfg.Session.IdleTimeout != 180*time.Second {
		t.Errorf("idle_timeout = %v, want 180s", cfg.Session.IdleTimeout)
	}
	if cfg.Obs.LogLevel != "info" {
		t.Errorf("log_level = %q, want info", cfg.Obs.LogLevel)
	}
}

func TestEnvOverridesConfig(t *testing.T) {
	t.Setenv("YUNYEZ_SERVER_GRPC_ADDR", ":19999")
	path := writeConfig(t, `
app:
  name: test
server:
  grpc_addr: ":9090"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.GRPCAddr != ":19999" {
		t.Fatalf("grpc_addr = %q, want :19999（环境变量应覆盖配置文件）", cfg.Server.GRPCAddr)
	}
}

func TestPostgresDriverRequiresDSN(t *testing.T) {
	_, err := Load(writeConfig(t, "app:\n  name: test\nstore:\n  driver: postgres\n  postgres_dsn: \"\"\n"))
	if err == nil {
		t.Fatal("postgres 驱动缺少 DSN 应报错")
	}
}

// 引导配置不再接受模型渠道字段：YAML 里写了也不会被解析、也不会触发校验错误。
func TestModelChannelConfigIgnored(t *testing.T) {
	cfg, err := Load(writeConfig(t, `
app:
  name: test
session:
  engine: qwenlive
live:
  api_key: sk-should-not-boot
agent:
  api_key: sk-should-not-boot
`))
	if err != nil {
		t.Fatalf("Load 不应因模型字段而失败: %v", err)
	}
	if cfg.Server.GRPCAddr != ":9090" {
		t.Errorf("grpc_addr = %q, want :9090", cfg.Server.GRPCAddr)
	}
}

func TestRedacted(t *testing.T) {
	c := Config{
		Store: Store{PostgresDSN: "postgres://u:p@h/db"},
	}.Redacted()
	if c.Store.PostgresDSN != "***" {
		t.Fatalf("Redacted 未脱敏: %+v", c)
	}
}
