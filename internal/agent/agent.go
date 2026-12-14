// Package agent 是后台大脑：按委派构造事实上下文、驱动 LLM 与工具、返回可播报文本。
//
// 它只处理"事实"（转写窗口、行程、时间地点、工具），不镜像前台对话上下文。
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"yunyez/internal/session"
	"yunyez/internal/store"
	"yunyez/internal/tool"
)

const systemPrompt = `你是旅行同伴设备的后台助手。你会收到一次"委派"：前台语音模型把需要推理或执行的任务交给你。
规则：
1. 需要事实或设备动作时调用工具，不要编造结果。
2. 最终只输出一句可直接朗读的中文结论；不要 Markdown、不要列表、不要复述上下文。
3. 工具失败时如实说明，并建议用户下一步可以怎么做。
4. 信息不足时，输出一句需要用户补充什么，不要猜参数执行。`

// Message 是发给 LLM 的一条消息。
type Message struct {
	Role       string
	Content    string
	ToolCalls  []ToolCall
	ToolCallID string
}

// ToolCall 是模型发起的工具调用。
type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// ChatRequest 是一次非流式对话请求。
type ChatRequest struct {
	Messages []Message
	Tools    []tool.Spec
}

// ChatResponse 是一次对话结果。
type ChatResponse struct {
	Content          string
	ToolCalls        []ToolCall
	PromptTokens     int64
	CompletionTokens int64
}

// Client 是 LLM 客户端。
type Client interface {
	Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)
}

// ClientFactory 每次委派解析一次客户端，使 LLM 渠道配置可以热更新。
type ClientFactory func() (Client, error)

// Agent 实现 session.Delegator。
type Agent struct {
	newClient ClientFactory
	registry  *tool.Registry
	store     store.Store
	log       *zap.Logger
	maxSteps  int
}

var _ session.Delegator = (*Agent)(nil)

// New 创建后台 agent（固定客户端）。
func New(client Client, registry *tool.Registry, st store.Store, logger *zap.Logger) *Agent {
	return NewWithFactory(func() (Client, error) { return client, nil }, registry, st, logger)
}

// NewWithFactory 创建后台 agent，每次委派通过工厂取客户端。
func NewWithFactory(f ClientFactory, registry *tool.Registry, st store.Store, logger *zap.Logger) *Agent {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Agent{newClient: f, registry: registry, store: st, log: logger, maxSteps: 4}
}

// Handle 执行一次委派：LLM ↔ 工具循环，最多 maxSteps 步。
func (a *Agent) Handle(ctx context.Context, req session.DelegationRequest) (session.DelegationResult, error) {
	if a.newClient == nil {
		return session.DelegationResult{}, fmt.Errorf("agent: llm client 未配置")
	}
	client, err := a.newClient()
	if err != nil {
		return session.DelegationResult{}, fmt.Errorf("agent: 解析 llm 配置: %w", err)
	}
	if client == nil {
		return session.DelegationResult{}, fmt.Errorf("agent: llm client 未配置")
	}

	messages := []Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: buildUserPrompt(req)},
	}
	env := tool.Env{
		Dispatcher: req.Dispatcher,
		Store:      a.store,
		SessionID:  req.SessionID,
		TripID:     req.Facts.TripID,
	}

	for step := 0; step < a.maxSteps; step++ {
		resp, err := client.Chat(ctx, ChatRequest{
			Messages: messages,
			Tools:    a.registry.Specs(),
		})
		if err != nil {
			return session.DelegationResult{}, fmt.Errorf("agent: llm: %w", err)
		}

		if len(resp.ToolCalls) == 0 {
			text := strings.TrimSpace(resp.Content)
			if text == "" {
				return session.DelegationResult{}, fmt.Errorf("agent: 模型返回空结果")
			}
			return session.DelegationResult{Text: text}, nil
		}

		messages = append(messages, Message{
			Role:      "assistant",
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
		})

		for _, call := range resp.ToolCalls {
			out, err := a.execTool(ctx, env, call)
			if err != nil {
				a.log.Warn("tool failed",
					zap.String("tool", call.Name), zap.String("call_id", call.ID), zap.Error(err))
				out = `{"error":` + strconv.Quote(err.Error()) + `}`
			}
			messages = append(messages, Message{
				Role:       "tool",
				ToolCallID: call.ID,
				Content:    truncate(out, 2000),
			})
		}
	}

	return session.DelegationResult{}, fmt.Errorf("agent: 超过最大工具步数 %d", a.maxSteps)
}

func (a *Agent) execTool(ctx context.Context, env tool.Env, call ToolCall) (string, error) {
	t, ok := a.registry.Get(call.Name)
	if !ok {
		return "", fmt.Errorf("未知工具 %q", call.Name)
	}
	args := json.RawMessage(call.Arguments)
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	return t.Execute(ctx, env, args)
}

func buildUserPrompt(req session.DelegationRequest) string {
	var b strings.Builder

	b.WriteString("【本次委派】\n")
	b.WriteString("摘要：" + strings.TrimSpace(req.Delegation.Summary) + "\n")
	if req.Delegation.Context != "" {
		b.WriteString("上下文：" + truncate(req.Delegation.Context, 500) + "\n")
	}

	b.WriteString("\n【当前事实】\n")
	b.WriteString("trip_id：" + req.Facts.TripID + "\n")
	if req.Facts.Locale != "" {
		b.WriteString("locale：" + req.Facts.Locale + "\n")
	}
	if req.Facts.Timezone != "" {
		b.WriteString("timezone：" + req.Facts.Timezone + "\n")
	}

	if len(req.Transcripts) > 0 {
		b.WriteString("\n【最近对话】\n")
		for _, t := range req.Transcripts {
			b.WriteString(string(t.Speaker) + "：" + truncate(t.Text, 200) + "\n")
		}
	}
	return b.String()
}

func truncate(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}
