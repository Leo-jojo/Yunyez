// Package qwenlive 是 Qwen-Audio-Live 的前台语音引擎适配器。
//
// 协议要点（以官方文档为准）：
//   - 端点 /api-ws/v1/live；旧的 /api-ws/v1/realtime 官方已声明不再维护；
//   - URL 上的 model 是服务标识（qwen-audio-3.1-live），session.model 是前台模型；
//   - turn_detection.type=duplex 全双工；delegation.type=client 把任务交给应用；
//   - 上行 16k PCM16 base64；下行 24k PCM16 base64；
//   - 转写是 delta 事件，需本地聚合后定稿（引擎按静默间隔封口）。
package qwenlive

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	"yunyez/internal/engine"
)

const serviceModel = "qwen-audio-3.1-live"

// Config 是适配器配置。
type Config struct {
	WorkspaceID   string
	Region        string
	APIKey        string
	FrontendModel string
	Voice         string
	Instructions  string

	// Endpoint 非空时直接使用（测试或私有网关），否则按 WorkspaceID/Region 拼接。
	Endpoint string

	HelloTimeout    time.Duration // 等 session.updated，默认 10s
	CloseTimeout    time.Duration // 等 session.closed，默认 2s
	TranscriptFlush time.Duration // 转写 delta 的封口间隔，默认 700ms
}

// Engine 实现 engine.Engine。
type Engine struct {
	cfg Config
}

// New 校验并构造适配器。
func New(cfg Config) (*Engine, error) {
	if cfg.HelloTimeout <= 0 {
		cfg.HelloTimeout = 10 * time.Second
	}
	if cfg.CloseTimeout <= 0 {
		cfg.CloseTimeout = 2 * time.Second
	}
	if cfg.TranscriptFlush <= 0 {
		cfg.TranscriptFlush = 700 * time.Millisecond
	}
	if cfg.FrontendModel == "" {
		cfg.FrontendModel = "qwen-audio-4.0-realtime-preview"
	}
	if cfg.Endpoint == "" {
		if cfg.WorkspaceID == "" || cfg.Region == "" || cfg.APIKey == "" {
			return nil, fmt.Errorf("qwenlive: 未配置 Endpoint 时 workspace_id/region/api_key 必填")
		}
	}
	return &Engine{cfg: cfg}, nil
}

func (c Config) url() string {
	if c.Endpoint != "" {
		return c.Endpoint
	}
	return fmt.Sprintf("wss://%s.%s.maas.aliyuncs.com/api-ws/v1/live?model=%s",
		c.WorkspaceID, c.Region, serviceModel)
}

// Open 建立 WS、发送 session.update 并等待 session.updated。
func (e *Engine) Open(ctx context.Context, spec engine.SessionSpec, sink engine.Sink) (engine.Session, error) {
	if sink == nil {
		return nil, fmt.Errorf("qwenlive: sink 不能为空")
	}

	header := http.Header{}
	if e.cfg.APIKey != "" {
		header.Set("Authorization", "Bearer "+e.cfg.APIKey)
	}

	conn, resp, err := websocket.DefaultDialer.DialContext(ctx, e.cfg.url(), header)
	if err != nil {
		if resp != nil {
			_ = resp.Body.Close()
			return nil, fmt.Errorf("qwenlive: dial %s: %w (http %d)", e.cfg.url(), err, resp.StatusCode)
		}
		return nil, fmt.Errorf("qwenlive: dial %s: %w", e.cfg.url(), err)
	}

	s := newSession(e.cfg, spec, sink, conn)
	go s.readLoop()

	if err := s.sendSessionUpdate(); err != nil {
		_ = conn.Close()
		return nil, err
	}

	select {
	case <-s.ready:
		return s, nil
	case <-s.done:
		_ = conn.Close()
		return nil, fmt.Errorf("qwenlive: 握手期间连接关闭")
	case <-time.After(e.cfg.HelloTimeout):
		_ = conn.Close()
		return nil, fmt.Errorf("qwenlive: 等待 session.updated 超时")
	case <-ctx.Done():
		_ = conn.Close()
		return nil, ctx.Err()
	}
}
