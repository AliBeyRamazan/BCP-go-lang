# Brain AI System — Makefile
# ─────────────────────────────────────────────

APP_NAME     := brain
BINARY       := $(APP_NAME).exe
MAIN_PKG     := .
GO           := go
GOFLAGS      := -v
LDFLAGS      := -ldflags="-s -w"
RACE         := -race
COVER_OUT    := coverage.out
COVER_HTML   := coverage.html
PORT         ?= 8080
MODEL        ?= llama3
ENDPOINT     ?= http://localhost:11434/api
MEMORY_DIR   ?= ./data/memory

.PHONY: all build build-release run test test-race test-cover \
        bench lint fmt vet tidy clean docker-build docker-run \
        check install-tools help

# ─────────────────────────────────────────────
# Default
# ─────────────────────────────────────────────
all: fmt vet test build

# ─────────────────────────────────────────────
# Build
# ─────────────────────────────────────────────

## build: Compile the brain binary (development, with race detector info)
build:
	@echo "🔨 Building $(BINARY)..."
	$(GO) build $(GOFLAGS) -o $(BINARY) $(MAIN_PKG)

## build-release: Compile optimized production binary (stripped symbols)
build-release:
	@echo "🚀 Building production binary..."
	$(GO) build $(LDFLAGS) -o $(BINARY) $(MAIN_PKG)

# ─────────────────────────────────────────────
# Run
# ─────────────────────────────────────────────

## run: Start the brain HTTP server
run:
	@echo "🧠 Starting Brain AI System on :$(PORT)..."
	PORT=$(PORT) \
	MODEL_NAME=$(MODEL) \
	MODEL_ENDPOINT=$(ENDPOINT) \
	MEMORY_DIR=$(MEMORY_DIR) \
	$(GO) run $(MAIN_PKG)

## run-binary: Run the pre-built binary
run-binary: build
	./$(BINARY)

# ─────────────────────────────────────────────
# Test
# ─────────────────────────────────────────────

## test: Run all unit tests
test:
	@echo "🧪 Running tests..."
	$(GO) test ./... -timeout 60s

## test-race: Run tests with race detector (detects concurrency bugs)
test-race:
	@echo "🏁 Running tests with race detector..."
	$(GO) test $(RACE) ./... -timeout 120s

## test-cover: Run tests with coverage report
test-cover:
	@echo "📊 Running tests with coverage..."
	$(GO) test $(RACE) ./... -coverprofile=$(COVER_OUT) -covermode=atomic -timeout 120s
	$(GO) tool cover -html=$(COVER_OUT) -o $(COVER_HTML)
	@echo "Coverage report: $(COVER_HTML)"
	$(GO) tool cover -func=$(COVER_OUT) | tail -1

## test-verbose: Run tests with verbose output
test-verbose:
	$(GO) test -v ./... -timeout 60s

# ─────────────────────────────────────────────
# Benchmarks
# ─────────────────────────────────────────────

## bench: Run benchmarks for all packages
bench:
	@echo "⚡ Running benchmarks..."
	$(GO) test -bench=. -benchmem ./... -run=^$ -timeout 120s

## bench-memory: Run memory-specific benchmarks
bench-memory:
	$(GO) test -bench=. -benchmem ./memory/... -run=^$ -timeout 60s

## bench-ml: Run ML inference benchmarks
bench-ml:
	$(GO) test -bench=. -benchmem ./ml/... -run=^$ -timeout 60s

# ─────────────────────────────────────────────
# Code Quality
# ─────────────────────────────────────────────

## fmt: Format all Go source files
fmt:
	@echo "📝 Formatting..."
	$(GO) fmt ./...

## vet: Run static analysis
vet:
	@echo "🔍 Running go vet..."
	$(GO) vet ./...

## tidy: Tidy and verify go.mod / go.sum
tidy:
	@echo "🧹 Tidying modules..."
	$(GO) mod tidy
	$(GO) mod verify

## lint: Run golangci-lint (must be installed)
lint:
	@which golangci-lint > /dev/null 2>&1 || (echo "golangci-lint not found, install from https://golangci-lint.run/usage/install/" && exit 1)
	golangci-lint run ./...

## check: Full quality check (fmt + vet + test)
check: fmt vet test
	@echo "✅ All checks passed"

# ─────────────────────────────────────────────
# Tools
# ─────────────────────────────────────────────

## install-tools: Install development tools
install-tools:
	@echo "🔧 Installing tools..."
	go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest

# ─────────────────────────────────────────────
# Docker
# ─────────────────────────────────────────────

## docker-build: Build Docker image
docker-build:
	@echo "🐳 Building Docker image..."
	docker build -t $(APP_NAME):latest .

## docker-run: Run Docker container
docker-run:
	docker run -p $(PORT):$(PORT) \
		-e MODEL_ENDPOINT=$(ENDPOINT) \
		-e MODEL_NAME=$(MODEL) \
		-e MEMORY_DIR=/data/memory \
		-v $(PWD)/data:/data \
		$(APP_NAME):latest

## docker-compose-up: Start full stack with Ollama
docker-compose-up:
	docker-compose up -d

## docker-compose-down: Stop full stack
docker-compose-down:
	docker-compose down

# ─────────────────────────────────────────────
# Data Management
# ─────────────────────────────────────────────

## init-dirs: Create required data directories
init-dirs:
	mkdir -p data/memory data/logs

## clean-memory: Remove all stored memory (DESTRUCTIVE)
clean-memory:
	@echo "⚠️  Removing all memory data..."
	rm -rf data/memory/*

# ─────────────────────────────────────────────
# Cleanup
# ─────────────────────────────────────────────

## clean: Remove build artifacts
clean:
	@echo "🗑️  Cleaning..."
	rm -f $(BINARY) $(COVER_OUT) $(COVER_HTML)
	$(GO) clean -cache

# ─────────────────────────────────────────────
# HTTP API Quick Tests (requires running server)
# ─────────────────────────────────────────────

## api-health: Check API health endpoint
api-health:
	curl -s http://localhost:$(PORT)/api/health | python -m json.tool

## api-chat: Send a test message to the brain
api-chat:
	curl -s -X POST http://localhost:$(PORT)/api/chat \
		-H "Content-Type: application/json" \
		-d '{"session_id": "demo-001", "message": "What is machine learning?"}' \
		| python -m json.tool

## api-feedback: Send positive feedback
api-feedback:
	curl -s -X POST http://localhost:$(PORT)/api/feedback \
		-H "Content-Type: application/json" \
		-d '{"session_id": "demo-001", "score": 0.9, "comment": "Great response!"}' \
		| python -m json.tool

# ─────────────────────────────────────────────
# Help
# ─────────────────────────────────────────────

## help: Display this help
help:
	@echo ""
	@echo "🧠 Brain AI System — Available Commands"
	@echo "════════════════════════════════════════"
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/## /  /'
	@echo ""
