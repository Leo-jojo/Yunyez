// Package tool 提供工具注册、参数校验与执行入口。
//
// 工具分两类：
//   - server：在 harness 内执行（查行程、写记忆等）；
//   - device：经 session.Runtime 下发设备执行（标记瞬间、停录等）。
//
// 工具不拼 prompt、不决定何时调用，那是 agent 的职责。
package tool

import (
	"context"
	"encoding/json"
	"sort"

	"yunyez/internal/session"
	"yunyez/internal/store"
)

// Spec 是给模型的工具定义（OpenAI function calling 的 function 部分）。
type Spec struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

// Env 是执行时注入的依赖。
type Env struct {
	Dispatcher session.DeviceDispatcher
	Store      store.Store
	SessionID  string
	TripID     string
}

// Tool 是一个可被模型调用的工具。
type Tool interface {
	Spec() Spec
	Execute(ctx context.Context, env Env, args json.RawMessage) (string, error)
}

// Registry 是按名字索引的工具集合。
type Registry struct {
	m map[string]Tool
}

// NewRegistry 创建注册表。
func NewRegistry(tools ...Tool) *Registry {
	r := &Registry{m: make(map[string]Tool, len(tools))}
	for _, t := range tools {
		if t == nil {
			continue
		}
		r.m[t.Spec().Name] = t
	}
	return r
}

// Get 按名字取工具。
func (r *Registry) Get(name string) (Tool, bool) {
	if r == nil {
		return nil, false
	}
	t, ok := r.m[name]
	return t, ok
}

// Specs 返回按名字排序的工具定义，保证提示词稳定。
func (r *Registry) Specs() []Spec {
	if r == nil {
		return nil
	}
	out := make([]Spec, 0, len(r.m))
	for _, t := range r.m {
		out = append(out, t.Spec())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
