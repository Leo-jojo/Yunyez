package settings

import (
	"context"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"yunyez/internal/store"
	"yunyez/internal/store/memstore"
)

func testKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i * 7)
	}
	return key
}

func TestCipherRoundTrip(t *testing.T) {
	c, err := NewCipher(testKey(t))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	plain := []byte(`{"api_key":"sk-secret"}`)

	enc, err := c.Encrypt(plain, SectionLive)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if string(enc) == string(plain) {
		t.Fatal("密文不应等于明文")
	}
	got, err := c.Decrypt(enc, SectionLive)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if string(got) != string(plain) {
		t.Fatalf("解密结果 = %s，want %s", got, plain)
	}

	if _, err := c.Decrypt(enc, SectionAgent); err == nil {
		t.Fatal("AAD 不匹配应解密失败")
	}
}

func TestCipherRejectsWrongKey(t *testing.T) {
	c1, _ := NewCipher(testKey(t))
	other := make([]byte, 32)
	other[0] = 0xFF
	c2, _ := NewCipher(other)

	enc, _ := c1.Encrypt([]byte("x"), SectionLive)
	if _, err := c2.Decrypt(enc, SectionLive); err == nil {
		t.Fatal("错误主密钥应解密失败")
	}
}

func TestParseKey(t *testing.T) {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i)
	}
	if _, err := ParseKey(base64.StdEncoding.EncodeToString(raw)); err != nil {
		t.Fatalf("base64 主密钥应通过：%v", err)
	}
	if _, err := ParseKey(""); !errors.Is(err, ErrNoKey) {
		t.Fatalf("空主密钥应返回 ErrNoKey，实际 %v", err)
	}
	if _, err := ParseKey("short"); err == nil {
		t.Fatal("非法主密钥应报错")
	}
}

func newTestResolver(t *testing.T) (*Resolver, *memstore.Store) {
	t.Helper()
	st := memstore.New()
	c, err := NewCipher(testKey(t))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	r, err := NewResolver(Options{
		Repo:   st.Settings(),
		Cipher: c,
		Fallback: Snapshot{
			Live:  Channel{BaseURL: "wss://fallback.example/live", Model: "fallback-model", APIKey: "fallback-key", Enabled: true},
			Agent: Channel{BaseURL: "https://fallback.example/v1", Model: "fallback-llm", Enabled: true},
		},
		Interval: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}
	return r, st
}

func TestResolverFallsBackWithoutDB(t *testing.T) {
	r, _ := newTestResolver(t)
	ctx := context.Background()

	if err := r.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	snap := r.Current()
	if snap.Source != "fallback" {
		t.Fatalf("source = %q，want fallback", snap.Source)
	}
	if snap.Live.Model != "fallback-model" {
		t.Errorf("Live.Model = %q", snap.Live.Model)
	}
}

func TestResolverPicksUpDBConfig(t *testing.T) {
	r, _ := newTestResolver(t)
	ctx := context.Background()

	if _, err := r.Put(ctx, SectionLive, Channel{
		BaseURL: "wss://db.example/live", Model: "db-model", APIKey: "db-key", Enabled: true,
	}, Channel{}, Tools{}); err != nil {
		t.Fatalf("Put live: %v", err)
	}
	if _, err := r.Put(ctx, SectionAgent, Channel{}, Channel{
		BaseURL: "https://db.example/v1", Model: "db-llm", APIKey: "db-llm-key", Enabled: true,
	}, Tools{}); err != nil {
		t.Fatalf("Put agent: %v", err)
	}

	if err := r.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	snap := r.Current()
	if snap.Source != "db" {
		t.Fatalf("source = %q，want db", snap.Source)
	}
	if snap.Live.Model != "db-model" || snap.Live.APIKey != "db-key" {
		t.Errorf("Live = %+v", snap.Live.Redacted())
	}
	if snap.Agent.Model != "db-llm" {
		t.Errorf("Agent.Model = %q", snap.Agent.Model)
	}
	if snap.Version == 0 {
		t.Error("版本号应大于 0")
	}
}

func TestResolverHotReloadByVersion(t *testing.T) {
	r, _ := newTestResolver(t)
	ctx := context.Background()

	if _, err := r.Put(ctx, SectionLive, Channel{BaseURL: "wss://a", Model: "m1", APIKey: "k", Enabled: true}, Channel{}, Tools{}); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if err := r.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if got := r.Current().Live.Model; got != "m1" {
		t.Fatalf("Live.Model = %q，want m1", got)
	}

	if _, err := r.Put(ctx, SectionLive, Channel{BaseURL: "wss://a", Model: "m2", APIKey: "k", Enabled: true}, Channel{}, Tools{}); err != nil {
		t.Fatalf("Put 2: %v", err)
	}
	if err := r.Reload(ctx); err != nil {
		t.Fatalf("Reload 2: %v", err)
	}
	if got := r.Current().Live.Model; got != "m2" {
		t.Fatalf("热更新后 Live.Model = %q，want m2", got)
	}
}

func TestResolverKeepsLastGoodOnFailure(t *testing.T) {
	r, _ := newTestResolver(t)
	ctx := context.Background()

	if _, err := r.Put(ctx, SectionLive, Channel{BaseURL: "wss://a", Model: "good", APIKey: "k", Enabled: true}, Channel{}, Tools{}); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if err := r.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	// 写入一段无法解密的配置，模拟损坏数据或主密钥轮换。
	if _, err := r.repo.Put(ctx, SectionAgent, []byte("not-a-ciphertext")); err != nil {
		t.Fatalf("raw put: %v", err)
	}
	if err := r.Reload(ctx); err != nil {
		t.Fatalf("Reload with bad section 不应失败：%v", err)
	}
	snap := r.Current()
	if snap.Live.Model != "good" {
		t.Errorf("好配置应保留，实际 Live.Model = %q", snap.Live.Model)
	}
	if snap.Agent.Model != "fallback-llm" {
		t.Errorf("坏配置段应保留兜底值，实际 %q", snap.Agent.Model)
	}
}

func TestResolverDisabledWithoutCipher(t *testing.T) {
	r, err := NewResolver(Options{
		Repo:     memstore.New().Settings(),
		Cipher:   nil,
		Fallback: Snapshot{Live: Channel{Enabled: false}},
	})
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}
	if r.Enabled() {
		t.Fatal("无主密钥时应禁用 DB 配置")
	}
	if err := r.Reload(context.Background()); err != nil {
		t.Fatalf("禁用状态 Reload 应为 no-op：%v", err)
	}
	if _, err := r.Put(context.Background(), SectionLive, Channel{}, Channel{}, Tools{}); !errors.Is(err, ErrNoKey) {
		t.Fatalf("禁用状态 Put 应返回 ErrNoKey，实际 %v", err)
	}
}

func TestSnapshotRedacted(t *testing.T) {
	s := Snapshot{Live: Channel{APIKey: "sk-1234567890"}}
	if got := s.Redacted().Live.APIKey; got == "sk-1234567890" {
		t.Fatalf("Redacted 未脱敏：%s", got)
	}
}

func TestStoreEntryValidation(t *testing.T) {
	if err := (store.SettingsEntry{}).Validate(); err == nil {
		t.Fatal("空 section 应报错")
	}
	if err := (store.SettingsEntry{Section: "live"}).Validate(); err == nil {
		t.Fatal("空密文应报错")
	}
}
