package settings

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Section 名称。作为 runtime_settings.section 的值，也是加解密的 AAD。
const (
	SectionLive  = "live"
	SectionAgent = "agent"
	SectionTools = "tools"
)

// Channel 是一段供应商渠道配置。
type Channel struct {
	// BaseURL 是自定义端点（私有网关）；留空时按 WorkspaceID/Region 拼官方端点。
	BaseURL string `json:"base_url,omitempty"`
	// WorkspaceID 是供应商业务空间（Qwen-Audio-Live 必需）。
	WorkspaceID string `json:"workspace_id,omitempty"`
	// Region 是业务空间所在地域。
	Region string `json:"region,omitempty"`
	APIKey string `json:"api_key"`
	Model  string `json:"model"`
	Voice  string `json:"voice,omitempty"`
	// Instructions 仅前台语音模型使用。
	Instructions string `json:"instructions,omitempty"`
	Enabled      bool   `json:"enabled"`
}

// Validate 校验渠道配置。
func (c Channel) Validate(name string) error {
	if !c.Enabled {
		return nil
	}
	if strings.TrimSpace(c.BaseURL) == "" && strings.TrimSpace(c.WorkspaceID) == "" {
		return fmt.Errorf("settings: %s 需要 base_url 或 workspace_id", name)
	}
	if strings.TrimSpace(c.Model) == "" {
		return fmt.Errorf("settings: %s.model 不能为空", name)
	}
	return nil
}

// Redacted 返回脱敏副本，用于日志与展示。
func (c Channel) Redacted() Channel {
	out := c
	if out.APIKey != "" {
		out.APIKey = mask(out.APIKey)
	}
	return out
}

// Tools 是工具开关。
type Tools struct {
	MarkMoment  bool `json:"mark_moment"`
	StopCapture bool `json:"stop_capture"`
	TripStatus  bool `json:"trip_status"`
}

// Snapshot 是一次完整读取的结果，整体替换而非逐字段合并。
type Snapshot struct {
	Version  int64
	Source   string // db | fallback
	Live     Channel
	Agent    Channel
	Tools    Tools
	LoadedAt int64 // unix 毫秒；用于观测
}

// Redacted 返回脱敏副本。
func (s Snapshot) Redacted() Snapshot {
	out := s
	out.Live = s.Live.Redacted()
	out.Agent = s.Agent.Redacted()
	return out
}

// Validate 校验整份快照。
func (s Snapshot) Validate() error {
	if err := s.Live.Validate("live"); err != nil {
		return err
	}
	return s.Agent.Validate("agent")
}

// liveDoc / agentDoc 是入库的 JSON 结构，与 Section 一一对应。
type liveDoc = Channel
type agentDoc = Channel

// encodeSection 把一段配置序列化为入库明文。
func encodeSection(section string, live, agent Channel, tools Tools) ([]byte, error) {
	var v any
	switch section {
	case SectionLive:
		v = liveDoc(live)
	case SectionAgent:
		v = agentDoc(agent)
	case SectionTools:
		v = tools
	default:
		return nil, fmt.Errorf("settings: 未知 section %q", section)
	}
	return json.Marshal(v)
}

// decodeInto 把某段的解密明文写入快照。
func decodeInto(section string, plain []byte, snap *Snapshot) error {
	switch section {
	case SectionLive:
		var c Channel
		if err := json.Unmarshal(plain, &c); err != nil {
			return fmt.Errorf("settings: 解析 %s: %w", section, err)
		}
		snap.Live = c
	case SectionAgent:
		var c Channel
		if err := json.Unmarshal(plain, &c); err != nil {
			return fmt.Errorf("settings: 解析 %s: %w", section, err)
		}
		snap.Agent = c
	case SectionTools:
		var t Tools
		if err := json.Unmarshal(plain, &t); err != nil {
			return fmt.Errorf("settings: 解析 %s: %w", section, err)
		}
		snap.Tools = t
	default:
		// 未知 section 忽略：向前兼容，老进程读到新段不应该崩。
	}
	return nil
}

func mask(s string) string {
	if len(s) <= 6 {
		return "***"
	}
	return s[:3] + "***" + s[len(s)-2:]
}
