package main

import (
	"context"
	"encoding/base64"
	"sync"
	"testing"

	"go.uber.org/zap"

	"yunyez/internal/engine/fake"
	"yunyez/internal/settings"
	"yunyez/internal/store/memstore"
)

func testMasterKey() string {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i*3 + 1)
	}
	return base64.StdEncoding.EncodeToString(key)
}

func newTestResolver(t *testing.T) (*settings.Resolver, *memstore.Store) {
	t.Helper()
	st := memstore.New()
	cipher, err := settings.NewCipherFromEnv(testMasterKey())
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	r, err := settings.NewResolver(settings.Options{
		Repo:     st.Settings(),
		Cipher:   cipher,
		Fallback: settings.Snapshot{Live: settings.Channel{Enabled: false}, Agent: settings.Channel{Enabled: false}},
	})
	if err != nil {
		t.Fatalf("resolver: %v", err)
	}
	return r, st
}

// 这是本次改造的核心断言：改配置后，下一场会话用新渠道，不需要重启进程。
func TestProviderSwitchesEngineOnConfigChange(t *testing.T) {
	resolver, _ := newTestResolver(t)
	ctx := context.Background()

	p := &liveProvider{resolver: resolver, fakeEng: fake.New(), log: zap.NewNop()}

	eng, name, err := p.Engine()
	if err != nil {
		t.Fatalf("Engine: %v", err)
	}
	if name != "fake" || eng == nil {
		t.Fatalf("未配置 live 时应回退 fake，实际 name=%q", name)
	}

	// 写入数据库配置并刷新。
	if _, err := resolver.Put(ctx, settings.SectionLive, settings.Channel{
		BaseURL: "ws://127.0.0.1:1/api-ws/v1/live", // 私有端点，避免依赖业务空间
		APIKey:  "sk-test",
		Model:   "frontend-model",
		Enabled: true,
	}, settings.Channel{}, settings.Tools{}); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if err := resolver.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	eng, name, err = p.Engine()
	if err != nil {
		t.Fatalf("Engine after config: %v", err)
	}
	if name != "qwenlive" || eng == nil {
		t.Fatalf("配置 live 后应使用 qwenlive，实际 name=%q", name)
	}

	// 禁用后应立刻回落 fake。
	if _, err := resolver.Put(ctx, settings.SectionLive, settings.Channel{Enabled: false}, settings.Channel{}, settings.Tools{}); err != nil {
		t.Fatalf("Put disabled: %v", err)
	}
	if err := resolver.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if _, name, _ = p.Engine(); name != "fake" {
		t.Fatalf("禁用后应回退 fake，实际 %q", name)
	}
}

func TestBootstrapSnapshotDefaultsToDisabledChannels(t *testing.T) {
	snap := bootstrapToSnapshot()
	if snap.Live.Enabled {
		t.Error("兜底快照的 live 渠道应禁用（模型配置只来自数据库）")
	}
	if snap.Agent.Enabled {
		t.Error("兜底快照的 agent 渠道应禁用（模型配置只来自数据库）")
	}
	if !snap.Tools.MarkMoment || !snap.Tools.StopCapture || !snap.Tools.TripStatus {
		t.Error("兜底快照应默认启用三个工具")
	}
}

func TestAgentClientFactoryFollowsConfig(t *testing.T) {
	resolver, _ := newTestResolver(t)
	ctx := context.Background()
	factory := agentClientFactory(resolver)

	if _, err := factory(); err == nil {
		t.Fatal("agent 未配置时应报错")
	}

	if _, err := resolver.Put(ctx, settings.SectionAgent, settings.Channel{}, settings.Channel{
		BaseURL: "https://example.invalid/v1",
		APIKey:  "k",
		Model:   "m",
		Enabled: true,
	}, settings.Tools{}); err != nil {
		t.Fatalf("Put agent: %v", err)
	}
	if err := resolver.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	c1, err := factory()
	if err != nil {
		t.Fatalf("factory: %v", err)
	}
	c2, err := factory()
	if err != nil {
		t.Fatalf("factory 2: %v", err)
	}
	if c1 != c2 {
		t.Fatal("配置未变化时应复用同一个客户端")
	}

	if _, err := resolver.Put(ctx, settings.SectionAgent, settings.Channel{}, settings.Channel{
		BaseURL: "https://example.invalid/v1",
		APIKey:  "k",
		Model:   "m2",
		Enabled: true,
	}, settings.Tools{}); err != nil {
		t.Fatalf("Put agent 2: %v", err)
	}
	if err := resolver.Reload(ctx); err != nil {
		t.Fatalf("Reload 2: %v", err)
	}
	c3, err := factory()
	if err != nil {
		t.Fatalf("factory 3: %v", err)
	}
	if c3 == c1 {
		t.Fatal("模型变化后应重建客户端")
	}
}

func TestBootstrapSnapshotMarksDisabledWithoutKey(t *testing.T) {
	snap := bootstrapToSnapshot()
	if snap.Live.Enabled {
		t.Error("没有运行时配置时 live 不应启用")
	}
	if snap.Agent.Enabled {
		t.Error("没有运行时配置时 agent 不应启用")
	}
}

// 回归：工厂会被多场并发委派调用，缓存读写必须无数据竞争（-race 下验证）。
func TestAgentClientFactoryConcurrent(t *testing.T) {
	resolver, _ := newTestResolver(t)
	ctx := context.Background()
	if _, err := resolver.Put(ctx, settings.SectionAgent, settings.Channel{}, settings.Channel{
		BaseURL: "https://example.invalid/v1",
		APIKey:  "k",
		Model:   "m",
		Enabled: true,
	}, settings.Tools{}); err != nil {
		t.Fatalf("Put agent: %v", err)
	}
	if err := resolver.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	factory := agentClientFactory(resolver)
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := factory(); err != nil {
				t.Errorf("factory: %v", err)
			}
		}()
	}
	wg.Wait()
}
