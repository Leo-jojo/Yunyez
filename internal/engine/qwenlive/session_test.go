package qwenlive

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"yunyez/internal/engine"
)

var upgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

type sink struct {
	audio       chan []byte
	transcripts chan engine.Transcript
	delegations chan engine.Delegation
	usages      chan engine.Usage
	errs        chan error
}

func newSink() *sink {
	return &sink{
		audio:       make(chan []byte, 32),
		transcripts: make(chan engine.Transcript, 32),
		delegations: make(chan engine.Delegation, 32),
		usages:      make(chan engine.Usage, 32),
		errs:        make(chan error, 32),
	}
}

func (s *sink) OnAudio(pcm []byte, at time.Time) {
	s.audio <- append([]byte(nil), pcm...)
}
func (s *sink) OnTranscript(t engine.Transcript) { s.transcripts <- t }
func (s *sink) OnDelegation(d engine.Delegation) { s.delegations <- d }
func (s *sink) OnUsage(u engine.Usage)           { s.usages <- u }
func (s *sink) OnError(err error)                { s.errs <- err }

func wait[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(2 * time.Second):
		t.Fatalf("等待 %s 超时", what)
	}
	var zero T
	return zero
}

func wsEndpoint(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/api-ws/v1/live?model=qwen-audio-3.1-live"
}

func TestRoundTrip(t *testing.T) {
	clientMsgs := make(chan map[string]any, 8)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		var first map[string]any
		if err := conn.ReadJSON(&first); err != nil {
			return
		}
		clientMsgs <- first

		_ = conn.WriteJSON(map[string]any{"type": "session.updated"})
		_ = conn.WriteJSON(map[string]any{
			"type":  "session.output_audio.delta",
			"delta": base64.StdEncoding.EncodeToString([]byte{1, 2, 3}),
		})
		_ = conn.WriteJSON(map[string]any{"type": "session.input_transcript.delta", "delta": "你"})
		_ = conn.WriteJSON(map[string]any{"type": "session.input_transcript.delta", "delta": "好"})
		_ = conn.WriteJSON(map[string]any{
			"type": "session.delegation.created", "delegation_id": "d-1",
			"summary": "标记地点", "context": "用户说标记这里",
		})
		_ = conn.WriteJSON(map[string]any{"type": "session.usage.updated", "usage": map[string]any{"seconds": 5}})

		var appendMsg map[string]any
		if err := conn.ReadJSON(&appendMsg); err != nil {
			return
		}
		clientMsgs <- appendMsg

		var closeMsg map[string]any
		if err := conn.ReadJSON(&closeMsg); err != nil {
			return
		}
		clientMsgs <- closeMsg
		_ = conn.WriteJSON(map[string]any{"type": "session.closed", "usage": map[string]any{"seconds": 7}})
		time.Sleep(50 * time.Millisecond)
	}))
	defer srv.Close()

	eng, err := New(Config{
		Endpoint:        wsEndpoint(t, srv),
		APIKey:          "test-key",
		FrontendModel:   "frontend-m",
		Voice:           "v",
		Instructions:    "你是旅伴",
		TranscriptFlush: 30 * time.Millisecond,
		HelloTimeout:    time.Second,
		CloseTimeout:    time.Second,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	sk := newSink()
	sess, err := eng.Open(context.Background(), engine.SessionSpec{SessionID: "s-1"}, sk)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	first := wait(t, clientMsgs, "session.update")
	if first["type"] != "session.update" {
		t.Fatalf("首帧 = %v，want session.update", first["type"])
	}
	sessionCfg, _ := first["session"].(map[string]any)
	if sessionCfg["model"] != "frontend-m" {
		t.Errorf("session.model = %v，want frontend-m", sessionCfg["model"])
	}
	if td, _ := sessionCfg["turn_detection"].(map[string]any); td["type"] != "duplex" {
		t.Errorf("turn_detection = %v，want duplex", sessionCfg["turn_detection"])
	}
	if del, _ := sessionCfg["delegation"].(map[string]any); del["type"] != "client" {
		t.Errorf("delegation = %v，want client", sessionCfg["delegation"])
	}
	if sessionCfg["voice"] != "v" {
		t.Errorf("voice = %v，want v", sessionCfg["voice"])
	}

	if err := sess.SendAudio(context.Background(), []byte{9, 9}, time.Now()); err != nil {
		t.Fatalf("SendAudio: %v", err)
	}
	appendMsg := wait(t, clientMsgs, "input_audio.append")
	if appendMsg["type"] != "session.input_audio.append" {
		t.Fatalf("上行事件 = %v，want session.input_audio.append", appendMsg["type"])
	}
	raw, err := base64.StdEncoding.DecodeString(appendMsg["audio"].(string))
	if err != nil || string(raw) != string([]byte{9, 9}) {
		t.Fatalf("上行音频 = %v（err=%v），want [9 9]", raw, err)
	}

	if got := wait(t, sk.audio, "下行音频"); string(got) != string([]byte{1, 2, 3}) {
		t.Errorf("下行音频 = %v，want [1 2 3]", got)
	}
	tr := wait(t, sk.transcripts, "转写")
	if tr.Text != "你好" || !tr.Final || tr.Kind != engine.TranscriptUser {
		t.Errorf("转写 = %+v，want user/你好/final", tr)
	}
	dg := wait(t, sk.delegations, "委派")
	if dg.ID != "d-1" || dg.Summary != "标记地点" {
		t.Errorf("委派 = %+v", dg)
	}
	if u := wait(t, sk.usages, "用量"); u.SessionSeconds != 5 {
		t.Errorf("用量 = %d，want 5", u.SessionSeconds)
	}

	usage, err := sess.Close(context.Background())
	if err != nil {
		t.Fatalf("Close: %v", err)
	}
	if usage.SessionSeconds != 7 {
		t.Errorf("最终用量 = %d，want 7", usage.SessionSeconds)
	}
	closeMsg := wait(t, clientMsgs, "session.close")
	if closeMsg["type"] != "session.close" {
		t.Errorf("关闭事件 = %v，want session.close", closeMsg["type"])
	}
}

func TestOpenTimesOutWithoutSessionUpdated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		var first map[string]any
		_ = conn.ReadJSON(&first)
		time.Sleep(300 * time.Millisecond)
	}))
	defer srv.Close()

	eng, err := New(Config{Endpoint: wsEndpoint(t, srv), HelloTimeout: 100 * time.Millisecond})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := eng.Open(context.Background(), engine.SessionSpec{SessionID: "s"}, newSink()); err == nil {
		t.Fatal("缺少 session.updated 时应握手超时")
	}
}

func TestErrorEventForwarded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		var first map[string]any
		_ = conn.ReadJSON(&first)
		_ = conn.WriteJSON(map[string]any{"type": "session.updated"})
		_ = conn.WriteJSON(map[string]any{"type": "error", "error": map[string]any{"code": "AUTH", "message": "bad key"}})
		time.Sleep(200 * time.Millisecond)
	}))
	defer srv.Close()

	eng, err := New(Config{Endpoint: wsEndpoint(t, srv), HelloTimeout: time.Second})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	sk := newSink()
	if _, err := eng.Open(context.Background(), engine.SessionSpec{SessionID: "s"}, sk); err != nil {
		t.Fatalf("Open: %v", err)
	}
	got := wait(t, sk.errs, "错误事件")
	if !strings.Contains(got.Error(), "AUTH") {
		t.Errorf("错误 = %v，应包含 AUTH", got)
	}
}

func TestConfigValidation(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("缺少 Endpoint 与业务空间配置应报错")
	}
	if _, err := New(Config{Endpoint: "ws://127.0.0.1:1/live"}); err != nil {
		t.Fatalf("提供 Endpoint 时应通过校验：%v", err)
	}
}

// 回归：供应商主动发 session.closed 后，读循环退出也必须关闭底层连接，
// 否则 Close 会因 s.closed 提前返回，连接泄漏到进程退出。
func TestProviderCloseClosesConn(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		var first map[string]any
		if err := conn.ReadJSON(&first); err != nil {
			return
		}
		_ = conn.WriteJSON(map[string]any{"type": "session.updated"})
		// 留出窗口让客户端 Open 先返回，避免与 session.closed 竞争。
		time.Sleep(50 * time.Millisecond)
		_ = conn.WriteJSON(map[string]any{"type": "session.closed", "usage": map[string]any{"seconds": 3}})
		// 等客户端关闭连接；读到 EOF 即返回。
		_, _, _ = conn.ReadMessage()
	}))
	defer srv.Close()

	eng, err := New(Config{Endpoint: wsEndpoint(t, srv), HelloTimeout: time.Second, CloseTimeout: time.Second})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	iface, err := eng.Open(context.Background(), engine.SessionSpec{SessionID: "s-1"}, newSink())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	s := iface.(*session)

	select {
	case <-s.done:
	case <-time.After(2 * time.Second):
		t.Fatal("provider session.closed 后会话未结束")
	}

	// 连接应已关闭：再写必然失败。
	s.writeMu.Lock()
	werr := s.conn.WriteMessage(websocket.TextMessage, []byte("ping"))
	s.writeMu.Unlock()
	if werr == nil {
		t.Fatal("provider 主动关闭后底层连接应已关闭，但写入仍成功")
	}

	// Close 仍应幂等返回最终用量，且不阻塞。
	usage, err := s.Close(context.Background())
	if err != nil {
		t.Fatalf("Close: %v", err)
	}
	if usage.SessionSeconds != 3 {
		t.Errorf("最终用量 = %d，want 3", usage.SessionSeconds)
	}
}
