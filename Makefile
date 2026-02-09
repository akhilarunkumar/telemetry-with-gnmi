.PHONY: build build-server build-collector test test-short test-integration \
       run-server run-collector clean fmt vet lint check all

GO := go
BIN_DIR := bin
SERVER_BIN := $(BIN_DIR)/server
COLLECTOR_BIN := $(BIN_DIR)/collector

# Default target: build everything
all: check build

# --- Build targets ---

build: build-server build-collector

build-server:
	$(GO) build -o $(SERVER_BIN) ./cmd/server/

build-collector:
	$(GO) build -o $(COLLECTOR_BIN) ./cmd/collector/

# --- Test targets ---

test:
	$(GO) test -v -count=1 ./...

test-short:
	$(GO) test -v -short ./...

test-integration:
	$(GO) test -v -count=1 -run TestIntegration .

# --- Run targets ---

run-server: build-server
	./$(SERVER_BIN) -config configs/server.yaml

run-collector: build-collector
	./$(COLLECTOR_BIN) -config configs/collector.yaml

# --- Code quality targets ---

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

lint: fmt vet

check: lint
	$(GO) build ./...

# --- Cleanup ---

clean:
	rm -rf $(BIN_DIR)
