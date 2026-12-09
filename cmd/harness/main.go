// Command harness 是 Yunyez 服务端主进程。
//
// M0 阶段只验证配置加载与日志初始化；gRPC 网关在 M1 接入。
package main

import (
	"fmt"
	"os"

	"go.uber.org/zap"

	"yunyez/internal/config"
	obslog "yunyez/internal/obs/log"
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

	logger.Info("harness 启动（M0 骨架）",
		zap.String("env", cfg.App.Env),
		zap.String("grpc_addr", cfg.Server.GRPCAddr),
		zap.String("engine", cfg.Session.Engine),
	)
	return nil
}
