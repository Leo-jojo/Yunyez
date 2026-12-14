package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"yunyez/internal/session"
)

// MarkMoment 让设备标记当前瞬间。
type MarkMoment struct{}

func (MarkMoment) Spec() Spec {
	return Spec{
		Name:        "mark_moment",
		Description: "在当前时刻为用户标记一个瞬间（例如用户说“标记这里”）。note 是一句话备注。",
		Parameters:  json.RawMessage(`{"type":"object","properties":{"note":{"type":"string","description":"一句话备注"}},"required":["note"],"additionalProperties":false}`),
	}
}

func (MarkMoment) Execute(ctx context.Context, env Env, args json.RawMessage) (string, error) {
	return callDevice(ctx, env, "mark_moment", args, 1500*time.Millisecond)
}

// StopCapture 让设备暂停采集。
type StopCapture struct{}

func (StopCapture) Spec() Spec {
	return Spec{
		Name:        "stop_capture",
		Description: "暂停设备当前的音频/画面采集（用户说“先别录了”）。",
		Parameters:  json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
	}
}

func (StopCapture) Execute(ctx context.Context, env Env, args json.RawMessage) (string, error) {
	return callDevice(ctx, env, "stop_capture", args, 1500*time.Millisecond)
}

// TripStatus 查询当前行程状态（服务端执行）。
type TripStatus struct{}

func (TripStatus) Spec() Spec {
	return Spec{
		Name:        "get_trip_status",
		Description: "查询当前行程：状态、已进行时长、已记录的片段数量。",
		Parameters:  json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
	}
}

func (TripStatus) Execute(ctx context.Context, env Env, args json.RawMessage) (string, error) {
	if env.Store == nil {
		return "", fmt.Errorf("get_trip_status: store 不可用")
	}
	if env.TripID == "" {
		return "", fmt.Errorf("get_trip_status: 当前没有行程")
	}
	tr, err := env.Store.Trips().Get(ctx, env.TripID)
	if err != nil {
		return "", fmt.Errorf("get_trip_status: %w", err)
	}
	segs, err := env.Store.Segments().ListByTrip(ctx, env.TripID)
	if err != nil {
		return "", fmt.Errorf("get_trip_status: %w", err)
	}

	out := map[string]any{
		"trip_id":          tr.ID,
		"status":           string(tr.Status),
		"title":            tr.Title,
		"duration_seconds": int64(tr.Duration(time.Now()).Seconds()),
		"segments":         len(segs),
		"started_at":       tr.StartedAt.Format(time.RFC3339),
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return "", fmt.Errorf("get_trip_status: %w", err)
	}
	return string(raw), nil
}

func callDevice(ctx context.Context, env Env, name string, args json.RawMessage, timeout time.Duration) (string, error) {
	if env.Dispatcher == nil {
		return "", fmt.Errorf("%s: 设备不可用", name)
	}
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	res, err := env.Dispatcher.Call(ctx, session.DeviceCall{
		CallID:   uuid.NewString(),
		Name:     name,
		ArgsJSON: string(args),
		Timeout:  timeout,
	})
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	if !res.OK {
		return "", fmt.Errorf("%s: 设备执行失败: %s", name, res.ResultJSON)
	}
	return res.ResultJSON, nil
}
