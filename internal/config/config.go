// Package config 提供 harness 的配置加载。
//
// 约定：
//   - 只返回值对象，不提供包级全局访问器（依赖注入由 cmd 完成）；
//   - 配置文件 + 环境变量（YUNYEZ_ 前缀，. 替换为 _）共同生效，环境变量优先；
//   - Validate 只校验结构性约束；需要密钥的组件在自身初始化时再校验密钥。
package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
)

const (
	// DefaultPath 是默认配置文件路径（相对仓库根目录）。
	DefaultPath = "configs/harness.yaml"
	// EnvPrefix 是环境变量前缀，例如 YUNYEZ_LIVE_API_KEY。
	EnvPrefix = "YUNYEZ"
	// EnvConfigPath 可用来自定义配置文件路径。
	EnvConfigPath = "YUNYEZ_CONFIG"
)

// Config 是 harness 的完整配置。
type Config struct {
	App     App     `mapstructure:"app"`
	Server  Server  `mapstructure:"server"`
	Session Session `mapstructure:"session"`
	Live    Live    `mapstructure:"live"`
	Agent   Agent   `mapstructure:"agent"`
	Store   Store   `mapstructure:"store"`
	Obs     Obs     `mapstructure:"obs"`
	Secrets Secrets `mapstructure:"secrets"`
}

// Secrets 是运行时配置的引导参数（只在文件/环境变量里，不进数据库）。
type Secrets struct {
	// MasterKey 用于解密数据库中的渠道配置；base64(32B) 或 64 位 hex。
	MasterKey string `mapstructure:"master_key"`
	// RefreshInterval 是运行时配置的轮询间隔。
	RefreshInterval time.Duration `mapstructure:"refresh_interval"`
}

// App 是应用级信息。
type App struct {
	Name string `mapstructure:"name"`
	Env  string `mapstructure:"env"`
}

// Server 是 gRPC 服务端配置。
type Server struct {
	GRPCAddr    string `mapstructure:"grpc_addr"`
	DeviceToken string `mapstructure:"device_token"`
}

// Session 是会话运行时配置。
type Session struct {
	Engine         string        `mapstructure:"engine"` // fake | qwenlive
	IdleTimeout    time.Duration `mapstructure:"idle_timeout"`
	BackendTimeout time.Duration `mapstructure:"backend_timeout"`
}

// Live 是前台语音模型（Qwen-Audio-Live）的**兜底**配置。
//
// 正常情况下这些值来自数据库（runtime_settings.live），这里的值只在
// 数据库不可用或尚未初始化时生效。
type Live struct {
	WorkspaceID   string `mapstructure:"workspace_id"`
	Region        string `mapstructure:"region"`
	Endpoint      string `mapstructure:"endpoint"` // 私有网关；留空则用官方端点
	APIKey        string `mapstructure:"api_key"`
	FrontendModel string `mapstructure:"frontend_model"`
	Voice         string `mapstructure:"voice"`
	Instructions  string `mapstructure:"instructions"`
}

// Agent 是后台大脑（LLM）的**兜底**配置。
type Agent struct {
	BaseURL string `mapstructure:"base_url"`
	APIKey  string `mapstructure:"api_key"`
	Model   string `mapstructure:"model"`
}

// Store 是持久化配置。
type Store struct {
	Driver      string `mapstructure:"driver"` // memory | postgres
	PostgresDSN string `mapstructure:"postgres_dsn"`
}

// Obs 是可观测性配置。
type Obs struct {
	LogLevel  string `mapstructure:"log_level"`
	RecordDir string `mapstructure:"record_dir"`
}

// Load 从 path 加载配置并校验。path 为空时依次取 $YUNYEZ_CONFIG、configs/harness.yaml。
func Load(path string) (*Config, error) {
	if path == "" {
		path = os.Getenv(EnvConfigPath)
	}
	if path == "" {
		path = DefaultPath
	}

	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")
	v.SetEnvPrefix(EnvPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	setDefaults(v)

	// AutomaticEnv 不会自动作用于 Unmarshal 的已知键，这里显式绑定需要被覆盖的键。
	for _, key := range []string{
		"server.grpc_addr",
		"server.device_token",
		"session.engine",
		"session.idle_timeout",
		"session.backend_timeout",
		"live.workspace_id",
		"live.region",
		"live.api_key",
		"live.frontend_model",
		"live.voice",
		"agent.base_url",
		"agent.api_key",
		"agent.model",
		"secrets.master_key",
		"secrets.refresh_interval",
		"store.driver",
		"store.postgres_dsn",
		"obs.log_level",
		"obs.record_dir",
	} {
		if err := v.BindEnv(key); err != nil {
			return nil, fmt.Errorf("bind env for %s: %w", key, err)
		}
	}

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("decode config %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", path, err)
	}
	return &cfg, nil
}

// Validate 校验结构性约束。
func (c *Config) Validate() error {
	if c.App.Name == "" {
		return fmt.Errorf("app.name 不能为空")
	}
	if c.Server.GRPCAddr == "" {
		return fmt.Errorf("server.grpc_addr 不能为空")
	}
	if c.Session.Engine != "fake" && c.Session.Engine != "qwenlive" {
		return fmt.Errorf("session.engine 必须是 fake 或 qwenlive，当前为 %q", c.Session.Engine)
	}
	if c.Session.IdleTimeout <= 0 {
		return fmt.Errorf("session.idle_timeout 必须大于 0")
	}
	if c.Session.BackendTimeout <= 0 {
		return fmt.Errorf("session.backend_timeout 必须大于 0")
	}
	switch c.Store.Driver {
	case "memory":
	case "postgres":
		if c.Store.PostgresDSN == "" {
			return fmt.Errorf("store.driver=postgres 时 store.postgres_dsn 必填")
		}
	default:
		return fmt.Errorf("store.driver 必须是 memory 或 postgres，当前为 %q", c.Store.Driver)
	}
	switch strings.ToLower(c.Obs.LogLevel) {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("obs.log_level 必须是 debug/info/warn/error，当前为 %q", c.Obs.LogLevel)
	}
	if c.Session.Engine == "qwenlive" {
		if c.Live.WorkspaceID == "" {
			return fmt.Errorf("session.engine=qwenlive 时 live.workspace_id 必填")
		}
		if c.Live.APIKey == "" {
			return fmt.Errorf("session.engine=qwenlive 时 live.api_key 必填（建议用 YUNYEZ_LIVE_API_KEY）")
		}
		if c.Live.FrontendModel == "" {
			return fmt.Errorf("session.engine=qwenlive 时 live.frontend_model 必填")
		}
	}
	return nil
}

// Redacted 返回一份脱敏副本，用于日志或启动横幅。
func (c Config) Redacted() Config {
	out := c
	if out.Live.APIKey != "" {
		out.Live.APIKey = "***"
	}
	if out.Agent.APIKey != "" {
		out.Agent.APIKey = "***"
	}
	if out.Store.PostgresDSN != "" {
		out.Store.PostgresDSN = "***"
	}
	return out
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("app.name", "yunyez")
	v.SetDefault("app.env", "dev")
	v.SetDefault("server.grpc_addr", ":9090")
	v.SetDefault("server.device_token", "dev-token")
	v.SetDefault("session.engine", "fake")
	v.SetDefault("session.idle_timeout", "180s")
	v.SetDefault("session.backend_timeout", "10s")
	v.SetDefault("live.region", "cn-beijing")
	v.SetDefault("live.frontend_model", "qwen-audio-4.0-realtime-preview")
	v.SetDefault("live.voice", "yunshu")
	v.SetDefault("agent.base_url", "https://dashscope.aliyuncs.com/compatible-mode/v1")
	v.SetDefault("agent.model", "qwen-plus")
	v.SetDefault("store.driver", "memory")
	v.SetDefault("store.postgres_dsn", "postgres://postgres:root@127.0.0.1:5432/yunyez?sslmode=disable")
	v.SetDefault("obs.log_level", "info")
	v.SetDefault("obs.record_dir", "storage/rec")
	v.SetDefault("secrets.refresh_interval", "5s")
}
