package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"yunyez/internal/engine"
	"yunyez/internal/session"
	"yunyez/internal/store/memstore"
	"yunyez/internal/tool"
	"yunyez/internal/trip"
)

type fakeClient struct {
	responses []ChatResponse
	requests  []ChatRequest
	err       error
}

func (f *fakeClient) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	f.requests = append(f.requests, req)
	if f.err != nil {
		return ChatResponse{}, f.err
	}
	if len(f.responses) == 0 {
		return ChatResponse{}, errors.New("没有脚本化响应")
	}
	r := f.responses[0]
	f.responses = f.responses[1:]
	return r, nil
}

type fakeDispatcher struct {
	calls  []session.DeviceCall
	result string
}

func (f *fakeDispatcher) Call(ctx context.Context, call session.DeviceCall) (session.DeviceCallResult, error) {
	f.calls = append(f.calls, call)
	return session.DeviceCallResult{OK: true, ResultJSON: f.result}, nil
}

func delegationFixture(d session.DeviceDispatcher) session.DelegationRequest {
	return session.DelegationRequest{
		SessionID:  "s-1",
		TurnID:     "turn-1",
		Delegation: engine.Delegation{ID: "d-1", Summary: "标记这里", Context: "用户说标记这里"},
		Facts:      engine.Facts{TripID: "trip-1", Timezone: "Asia/Shanghai"},
		Transcripts: []trip.Transcript{
			{Speaker: trip.SpeakerUser, Text: "标记这里"},
		},
		Dispatcher: d,
	}
}

func TestAgentToolLoop(t *testing.T) {
	disp := &fakeDispatcher{result: `{"moment_id":"m-1"}`}
	client := &fakeClient{responses: []ChatResponse{
		{ToolCalls: []ToolCall{{ID: "call-1", Name: "mark_moment", Arguments: `{"note":"看到海了"}`}}},
		{Content: "已经帮你标记好了"},
	}}
	a := New(client, tool.NewRegistry(tool.MarkMoment{}), memstore.New(), nil)

	res, err := a.Handle(context.Background(), delegationFixture(disp))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if res.Text != "已经帮你标记好了" {
		t.Errorf("结果 = %q", res.Text)
	}
	if len(disp.calls) != 1 || disp.calls[0].Name != "mark_moment" {
		t.Fatalf("设备调用 = %+v", disp.calls)
	}
	if disp.calls[0].ArgsJSON != `{"note":"看到海了"}` {
		t.Errorf("参数 = %s", disp.calls[0].ArgsJSON)
	}

	if len(client.requests) != 2 {
		t.Fatalf("LLM 调用次数 = %d，want 2", len(client.requests))
	}
	second := client.requests[1].Messages
	last := second[len(second)-1]
	if last.Role != "tool" || last.ToolCallID != "call-1" || !strings.Contains(last.Content, "moment_id") {
		t.Errorf("工具结果未回注：%+v", last)
	}
}

func TestAgentNoTool(t *testing.T) {
	client := &fakeClient{responses: []ChatResponse{{Content: "今天走了三公里"}}}
	a := New(client, tool.NewRegistry(), memstore.New(), nil)

	res, err := a.Handle(context.Background(), delegationFixture(nil))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if res.Text != "今天走了三公里" {
		t.Errorf("结果 = %q", res.Text)
	}
}

func TestAgentMaxSteps(t *testing.T) {
	loop := make([]ChatResponse, 10)
	for i := range loop {
		loop[i] = ChatResponse{ToolCalls: []ToolCall{{ID: "c", Name: "mark_moment", Arguments: `{}`}}}
	}
	client := &fakeClient{responses: loop}
	a := New(client, tool.NewRegistry(tool.MarkMoment{}), memstore.New(), nil)
	a.maxSteps = 2

	if _, err := a.Handle(context.Background(), delegationFixture(&fakeDispatcher{})); err == nil {
		t.Fatal("超过最大步数应报错")
	}
}

func TestAgentLLMError(t *testing.T) {
	client := &fakeClient{err: errors.New("boom")}
	a := New(client, tool.NewRegistry(), memstore.New(), nil)
	if _, err := a.Handle(context.Background(), delegationFixture(nil)); err == nil {
		t.Fatal("LLM 错误应向上返回")
	}
}

func TestOpenAIChatWithToolCall(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("auth = %s", r.Header.Get("Authorization"))
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"choices":[{"message":{"content":"","tool_calls":[
				{"id":"call-1","type":"function","function":{"name":"mark_moment","arguments":"{\"note\":\"海\"}"}}
			]}}],
			"usage":{"prompt_tokens":10,"completion_tokens":5}
		}`))
	}))
	defer srv.Close()

	c, err := NewOpenAI(OpenAIConfig{BaseURL: srv.URL + "/v1", APIKey: "test-key", Model: "qwen-plus"})
	if err != nil {
		t.Fatalf("NewOpenAI: %v", err)
	}

	res, err := c.Chat(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "标记这里"}},
		Tools:    tool.NewRegistry(tool.MarkMoment{}).Specs(),
	})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].Name != "mark_moment" {
		t.Fatalf("ToolCalls = %+v", res.ToolCalls)
	}
	if res.PromptTokens != 10 || res.CompletionTokens != 5 {
		t.Errorf("usage = %+v", res)
	}

	if gotBody["model"] != "qwen-plus" {
		t.Errorf("model = %v", gotBody["model"])
	}
	tools, _ := gotBody["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools = %v", gotBody["tools"])
	}
	fn := tools[0].(map[string]any)["function"].(map[string]any)
	if fn["name"] != "mark_moment" {
		t.Errorf("tool name = %v", fn["name"])
	}
}

func TestOpenAIErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"bad key"}}`))
	}))
	defer srv.Close()

	c, err := NewOpenAI(OpenAIConfig{BaseURL: srv.URL, Model: "m"})
	if err != nil {
		t.Fatalf("NewOpenAI: %v", err)
	}
	if _, err := c.Chat(context.Background(), ChatRequest{Messages: []Message{{Role: "user", Content: "hi"}}}); err == nil {
		t.Fatal("非 200 应报错")
	}
}
