# 基线记录（重启前）

日期：2026-12-09
Commit：`04dd995`（tag `pre-restart`）

## 结论

| 检查 | 结果 | 说明 |
|---|---|---|
| `go build ./...` | **未能在开发沙箱内验证** | `GOMODCACHE`（`~/go/pkg/mod`）只读，Go 无法写 `.lock` 与下载缺失依赖；不是代码错误 |
| `go test ./...` | 未验证 | 同上 |
| `protoc` / `buf` / 插件 | 可用 | `protoc 36.1`、`buf 1.68.2`、`protoc-gen-go 1.36.11`、`protoc-gen-go-grpc 1.6.2` |
| Go 版本 | 可用 | 工具链 `go1.25.8`；`go.mod` 声明 `go 1.24.8` |

## 复现方式（在正常开发机执行）

```bash
git checkout pre-restart
go build ./... 2>&1 | tee /tmp/build.log
go test ./...  2>&1 | tee /tmp/test.log
```

把输出补记到本节，作为"重启前到底能不能编过"的正式基线。

## 已知的构建/测试风险（来自代码阅读）

1. 无根 `main.go`、无 `cmd/`；`go run .` 与文档里的 `go build ./cmd/server` 都会失败。
2. 部分包在 `init()` 中读取配置，测试需要 `configs/` 与工作目录配合。
3. `internal/pkg/agent/metering`、`internal/service/device` 等测试可能依赖 Postgres/Redis；未起基础设施时会失败。
4. `internal/pkg/logger` 在初始化时读配置并写文件，测试可能污染 `storage/logs`。

## 对新架构的约定

新代码（`internal/{gateway,session,engine,agent,tool,trip,store,obs}`、`cmd/*`）必须能在**无外部服务**的情况下通过 `go build` 与单元测试；Postgres 只在集成测试中用到，且用内存实现兜底。

## 开发环境变化（2026-12-09）

- 原开发机：Ubuntu 22.04；当前：WSL + Arch Linux。
- **不在本地安装 Postgres**。`store` 的集成测试由 `YUNYEZ_TEST_POSTGRES_DSN` 门控，默认跳过；`memstore` 覆盖日常单测。
- 后续计划：把开发/测试库托管到云（优先免费额度，如 Neon / Supabase），拿到 DSN 后直接：
  ```bash
  YUNYEZ_TEST_POSTGRES_DSN='<cloud-dsn>' go test ./internal/store/postgres/... -v
  ```
  这条只影响测试与本地联调，不影响生产选型。

