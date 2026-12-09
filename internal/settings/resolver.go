package settings

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"yunyez/internal/store"
)

// Resolver 持有当前运行时配置，并周期性从数据库刷新。
//
// 语义：
//   - Current() 永不阻塞、永不返回半成品：只用 atomic 换整份快照；
//   - 数据库不可用时保留上一份好配置；从未成功过则用兜底配置；
//   - 刷新按版本号探测，未变化时零解密开销。
type Resolver struct {
	repo     store.SettingsRepo
	cipher   *Cipher
	fallback Snapshot
	log      *zap.Logger
	interval time.Duration

	cur atomic.Pointer[Snapshot]

	mu          sync.Mutex
	lastVersion int64
	lastErr     string
}

// Options 是解析器参数。
type Options struct {
	Repo     store.SettingsRepo
	Cipher   *Cipher
	Fallback Snapshot // 来自引导配置（YAML/环境变量）
	Interval time.Duration
	Logger   *zap.Logger
}

// NewResolver 构造解析器；未提供 cipher 时只用兜底配置。
func NewResolver(opts Options) (*Resolver, error) {
	if opts.Logger == nil {
		opts.Logger = zap.NewNop()
	}
	if opts.Interval <= 0 {
		opts.Interval = 5 * time.Second
	}
	opts.Fallback.Source = "fallback"
	if err := opts.Fallback.Validate(); err != nil {
		return nil, err
	}

	r := &Resolver{
		repo:     opts.Repo,
		cipher:   opts.Cipher,
		fallback: opts.Fallback,
		log:      opts.Logger,
		interval: opts.Interval,
	}
	if opts.Repo == nil || opts.Cipher == nil {
		r.log.Warn("运行时配置未启用，使用引导配置兜底（DB 或主密钥缺失）")
	}
	r.cur.Store(&opts.Fallback)
	return r, nil
}

// Current 返回当前快照（只读）。调用方不得修改返回值中的切片/指针（当前没有）。
func (r *Resolver) Current() Snapshot {
	s := r.cur.Load()
	if s == nil {
		return r.fallback
	}
	return *s
}

// Enabled 表示是否真的接了数据库热更新。
func (r *Resolver) Enabled() bool { return r.repo != nil && r.cipher != nil }

// Reload 立即从数据库刷新一次。
func (r *Resolver) Reload(ctx context.Context) error {
	if !r.Enabled() {
		return nil
	}

	version, err := r.repo.MaxVersion(ctx)
	if err != nil {
		return r.recordError(ctx, err)
	}

	r.mu.Lock()
	unchanged := version == r.lastVersion && version != 0
	r.mu.Unlock()
	if unchanged {
		return nil
	}

	entries, err := r.repo.List(ctx)
	if err != nil {
		return r.recordError(ctx, err)
	}

	snap := r.fallback
	// 数据库可达但一条配置都没有时，实际生效的仍是兜底值，如实标注来源。
	if len(entries) > 0 {
		snap.Source = "db"
	}
	snap.Version = version
	snap.LoadedAt = time.Now().UnixMilli()

	for _, e := range entries {
		plain, derr := r.cipher.Decrypt(e.ValueEnc, e.Section)
		if derr != nil {
			// 单段解密失败不应让整份配置回到兜底：其余段仍然可用。
			r.log.Error("解密配置段失败，保留该段的兜底值",
				zap.String("section", e.Section), zap.Error(derr))
			continue
		}
		if derr := decodeInto(e.Section, plain, &snap); derr != nil {
			r.log.Error("解析配置段失败，保留该段的兜底值",
				zap.String("section", e.Section), zap.Error(derr))
		}
	}

	if err := snap.Validate(); err != nil {
		return r.recordError(ctx, err)
	}

	r.mu.Lock()
	r.lastVersion = version
	r.lastErr = ""
	r.mu.Unlock()
	r.cur.Store(&snap)

	r.log.Info("运行时配置已加载",
		zap.Int64("version", version),
		zap.Bool("live_enabled", snap.Live.Enabled),
		zap.String("agent_model", snap.Agent.Model),
	)
	return nil
}

// Start 启动后台刷新；ctx 取消即退出。
func (r *Resolver) Start(ctx context.Context) {
	if !r.Enabled() {
		return
	}
	go func() {
		if err := r.Reload(ctx); err != nil {
			r.log.Warn("首次加载运行时配置失败，使用兜底", zap.Error(err))
		}
		t := time.NewTicker(r.interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if err := r.Reload(ctx); err != nil {
					r.log.Warn("刷新运行时配置失败", zap.Error(err))
				}
			}
		}
	}()
}

// Put 加密并写入一段配置（供管理命令使用）。
func (r *Resolver) Put(ctx context.Context, section string, live, agent Channel, tools Tools) (int64, error) {
	if !r.Enabled() {
		return 0, ErrNoKey
	}
	plain, err := encodeSection(section, live, agent, tools)
	if err != nil {
		return 0, err
	}
	enc, err := r.cipher.Encrypt(plain, section)
	if err != nil {
		return 0, err
	}
	return r.repo.Put(ctx, section, enc)
}

// DecryptEntry 供管理命令读取单段配置。
func (r *Resolver) DecryptEntry(e store.SettingsEntry) ([]byte, error) {
	if r.cipher == nil {
		return nil, ErrNoKey
	}
	return r.cipher.Decrypt(e.ValueEnc, e.Section)
}

func (r *Resolver) recordError(ctx context.Context, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	r.mu.Lock()
	changed := r.lastErr != err.Error()
	r.lastErr = err.Error()
	r.mu.Unlock()
	if changed {
		r.log.Warn("读取运行时配置失败，继续使用上一份配置", zap.Error(err))
	}
	return err
}
