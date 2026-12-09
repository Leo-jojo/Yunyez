GO  ?= go
BUF ?= buf

# 过渡期（M0–M4）只构建新架构；v0 遗留代码已冻结，M5 删除后把 build/test 切回 ./...
NEW_PKGS := ./cmd/... ./api/gen/... ./internal/config/... ./internal/obs/... ./internal/gateway/... \
            ./internal/session/... ./internal/engine/... ./internal/agent/... \
            ./internal/tool/... ./internal/trip/... ./internal/store/...

.PHONY: build build-all test test-all proto lint run-harness run-sim db-up db-down tidy clean

build:
	$(GO) build $(NEW_PKGS)

build-all:
	$(GO) build ./...

test:
	$(GO) test -race $(NEW_PKGS)

test-all:
	$(GO) test ./...

# 只处理新契约；api/proto/ai 与 api/proto/common 是 v0 遗留，M5 删除。
proto:
	$(BUF) generate --path api/proto/yunyez

lint:
	$(GO) vet $(NEW_PKGS)
	$(BUF) lint --path api/proto/yunyez

run-harness:
	$(GO) run ./cmd/harness

run-sim:
	$(GO) run ./cmd/simdevice

db-up:
	docker compose up -d postgres

db-down:
	docker compose down

tidy:
	$(GO) mod tidy

clean:
	rm -rf bin
