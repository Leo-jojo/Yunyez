package main

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"yunyez/internal/agent"
	"yunyez/internal/config"
	"yunyez/internal/engine"
	"yunyez/internal/engine/qwenlive"
	"yunyez/internal/settings"
	"yunyez/internal/store"
)

// liveProvider 按当前运行时配置产出前台引擎。
//
// 每次 Open 重新读快照并新建 qwenlive.Engine（它无状态，真正建连在 Open 里），
// 因此改配置后下一场会话即生效，进行中的对话不受影响。
// 引擎选择完全由运行时配置决定：live 渠道启用则 qwenlive，否则回退 fake。
type liveProvider struct {
	resolver *settings.Resolver
	fakeEng  engine.Engine
	log      *zap.Logger
}

func (p *liveProvider) Engine() (engine.Engine, string, error) {
	snap := p.resolver.Current()
	if !snap.Live.Enabled {
		p.log.Warn("live 渠道未配置或已禁用，回退 fake 引擎",
			zap.String("source", snap.Source), zap.Int64("version", snap.Version))
		return p.fakeEng, "fake", nil
	}

	eng, err := qwenlive.New(qwenlive.Config{
		Endpoint:      snap.Live.BaseURL,
		WorkspaceID:   snap.Live.WorkspaceID,
		Region:        snap.Live.Region,
		APIKey:        snap.Live.APIKey,
		FrontendModel: snap.Live.Model,
		Voice:         snap.Live.Voice,
		Instructions:  snap.Live.Instructions,
	})
	if err != nil {
		return nil, "", fmt.Errorf("构建 qwenlive 引擎: %w", err)
	}
	return eng, "qwenlive", nil
}

// agentClientFactory 每次委派按当前配置构造 LLM 客户端，配置不变时复用。
//
// 工厂会被多场并发的委派 goroutine 调用，缓存必须加锁。
func agentClientFactory(resolver *settings.Resolver) agent.ClientFactory {
	var (
		mu        sync.Mutex
		cached    *agent.OpenAI
		cachedKey string
	)

	return func() (agent.Client, error) {
		snap := resolver.Current()
		ch := snap.Agent
		if !ch.Enabled {
			return nil, fmt.Errorf("后台 agent 渠道未配置或已禁用")
		}
		key := ch.BaseURL + "|" + ch.Model + "|" + ch.APIKey

		mu.Lock()
		defer mu.Unlock()
		if cached != nil && cachedKey == key {
			return cached, nil
		}
		c, err := agent.NewOpenAI(agent.OpenAIConfig{
			BaseURL: ch.BaseURL,
			APIKey:  ch.APIKey,
			Model:   ch.Model,
			Timeout: 20 * time.Second,
		})
		if err != nil {
			return nil, err
		}
		cached, cachedKey = c, key
		return c, nil
	}
}

// bootstrapToSnapshot 构造"数据库不可用"时的兜底快照。
//
// 按配置契约，模型渠道与密钥不在引导配置里，所以兜底快照的 live/agent 一律为
// disabled（前台回退 fake、后台 agent 不可用）；真实渠道应通过 `ctl` 写入数据库。
func bootstrapToSnapshot() settings.Snapshot {
	return settings.Snapshot{
		Live:  settings.Channel{Enabled: false},
		Agent: settings.Channel{Enabled: false},
		Tools: settings.Tools{MarkMoment: true, StopCapture: true, TripStatus: true},
	}
}

// buildResolver 构造运行时配置解析器；DB 或主密钥缺失时退化为只用兜底。
func buildResolver(cfg *config.Config, st store.Store, logger *zap.Logger) (*settings.Resolver, error) {
	var cipher *settings.Cipher
	if strings.TrimSpace(cfg.Secrets.MasterKey) != "" {
		c, err := settings.NewCipherFromEnv(cfg.Secrets.MasterKey)
		if err != nil {
			return nil, fmt.Errorf("解析主密钥: %w", err)
		}
		cipher = c
	} else {
		logger.Warn("未配置 YUNYEZ_SECRETS_MASTER_KEY：数据库中的渠道配置不可用，仅用兜底配置")
	}

	return settings.NewResolver(settings.Options{
		Repo:     st.Settings(),
		Cipher:   cipher,
		Fallback: bootstrapToSnapshot(),
		Interval: cfg.Secrets.RefreshInterval,
		Logger:   logger,
	})
}
