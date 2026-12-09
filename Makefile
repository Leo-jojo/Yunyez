GO  ?= go
BUF ?= buf

.PHONY: build test proto lint run-harness run-sim db-up db-down tidy clean

build:
	$(GO) build ./...

test:
	$(GO) test -race ./...

proto:
	$(BUF) generate

lint:
	$(GO) vet ./...
	$(BUF) lint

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
