// Command harness 是 Yunyez 服务端主进程。
//
// 装配顺序：配置 → 日志 → store → engine → recorder → gateway → gRPC。
// 引擎支持 fake 与 qwenlive；store 支持 memory 与 postgres。
package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"

	pb "yunyez/api/gen/yunyez/v1"
	"yunyez/internal/agent"
	"yunyez/internal/config"
	"yunyez/internal/engine"
	"yunyez/internal/engine/fake"
	"yunyez/internal/gateway"
	obslog "yunyez/internal/obs/log"
	"yunyez/internal/obs/rec"
	"yunyez/internal/session"
	"yunyez/internal/store"
	"yunyez/internal/store/memstore"
	"yunyez/internal/store/postgres"
	"yunyez/internal/tool"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "harness: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load("")
	if err != nil {
		return err
	}

	logger, err := obslog.New(obslog.Config{
		Level: cfg.Obs.LogLevel,
		JSON:  cfg.App.Env != "dev",
	})
	if err != nil {
		return err
	}
	defer func() { _ = logger.Sync() }()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, closeStore, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer closeStore()

	eng := openEngine()

	resolver, err := buildResolver(cfg, st, logger)
	if err != nil {
		return err
	}
	resolver.Start(ctx)

	var recorder session.Recorder
	if cfg.Obs.RecordDir != "" {
		r, err := rec.New(cfg.Obs.RecordDir)
		if err != nil {
			return fmt.Errorf("init recorder: %w", err)
		}
		defer func() { _ = r.Close() }()
		recorder = r
	}

	registry := tool.NewRegistry(tool.MarkMoment{}, tool.StopCapture{}, tool.TripStatus{})
	delegator := agent.NewWithFactory(agentClientFactory(resolver), registry, st, logger)

	provider := &liveProvider{
		resolver: resolver,
		fakeEng:  eng,
		log:      logger,
	}

	mgr := gateway.NewManager(gateway.ManagerOptions{
		EngineProvider: provider,
		Store:          st,
		Recorder:       recorder,
		Delegator:      delegator,
		BackendTimeout: cfg.Session.BackendTimeout,
		Logger:         logger,
	})
	srv := grpc.NewServer()
	pb.RegisterConversationServiceServer(srv, gateway.NewServer(gateway.Config{
		DeviceToken: cfg.Server.DeviceToken,
	}, mgr, logger))

	lis, err := net.Listen("tcp", cfg.Server.GRPCAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.Server.GRPCAddr, err)
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(lis) }()

	snap := resolver.Current()
	logger.Info("harness 启动",
		zap.String("addr", cfg.Server.GRPCAddr),
		zap.String("store", cfg.Store.Driver),
		zap.Bool("recording", recorder != nil),
		zap.Bool("runtime_config", resolver.Enabled()),
		zap.String("config_source", snap.Source),
		zap.Bool("live_enabled", snap.Live.Enabled),
		zap.Bool("agent_enabled", snap.Agent.Enabled),
	)

	select {
	case <-ctx.Done():
		logger.Info("收到退出信号，开始优雅关闭")
	case err := <-serveErr:
		if err != nil {
			return fmt.Errorf("grpc serve: %w", err)
		}
		return nil
	}

	shutdownDone := make(chan struct{})
	go func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		mgr.CloseAll(closeCtx)
		srv.GracefulStop()
		close(shutdownDone)
	}()

	select {
	case <-shutdownDone:
	case <-time.After(8 * time.Second):
		logger.Warn("优雅关闭超时，强制停止")
		srv.Stop()
	}
	return nil
}

func openStore(ctx context.Context, cfg *config.Config) (store.Store, func(), error) {
	switch cfg.Store.Driver {
	case "postgres":
		pg, err := postgres.Open(ctx, cfg.Store.PostgresDSN)
		if err != nil {
			return nil, nil, fmt.Errorf("open postgres: %w", err)
		}
		if err := pg.Migrate(ctx); err != nil {
			pg.Close()
			return nil, nil, fmt.Errorf("migrate postgres: %w", err)
		}
		return pg, pg.Close, nil
	default:
		return memstore.New(), func() {}, nil
	}
}

// openEngine 返回前台引擎的兜底实现。
//
// 真实引擎由 liveProvider 按运行时配置在每场会话开始时构造；live 渠道未启用时
// 回退到这个 fake 引擎。
func openEngine() engine.Engine {
	return fake.New()
}
