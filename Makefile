.PHONY: build clean test test-integration test-coverage run help

# Binary name
BINARY_NAME=mcp-gateway
DIST_DIR=dist

# Go parameters
GOCMD=go
GOBUILD=$(GOCMD) build
GOCLEAN=$(GOCMD) clean
GOTEST=$(GOCMD) test
GOGET=$(GOCMD) get
GOMOD=$(GOCMD) mod

# Build flags
LDFLAGS=-ldflags "-s -w"

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

build: ## Build the binary to dist/
	$(GOBUILD) $(LDFLAGS) -o $(DIST_DIR)/$(BINARY_NAME) ./cmd/gateway

build-dev: ## Build without optimizations for debugging
	$(GOBUILD) -o $(DIST_DIR)/$(BINARY_NAME) ./cmd/gateway

clean: ## Remove build artifacts
	$(GOCLEAN)
	rm -rf $(DIST_DIR)/$(BINARY_NAME)
	rm -f coverage.out coverage.html

test: ## Run unit tests
	$(GOTEST) -v ./...

test-integration: ## Run integration tests
	$(GOTEST) -v -tags=integration ./...

test-coverage: ## Run tests with coverage report
	$(GOTEST) -coverprofile=coverage.out ./internal/...
	$(GOCMD) tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

deps: ## Download dependencies
	$(GOMOD) download

tidy: ## Tidy go modules
	$(GOMOD) tidy

run: build ## Build and run the gateway
	./$(DIST_DIR)/$(BINARY_NAME)

run-dev: ## Run directly without building
	$(GOCMD) run ./cmd/gateway

lint: ## Run linter (requires golangci-lint)
	golangci-lint run ./...

# Cross-compilation targets
build-linux: ## Build for Linux amd64
	GOOS=linux GOARCH=amd64 $(GOBUILD) $(LDFLAGS) -o $(DIST_DIR)/$(BINARY_NAME)-linux-amd64 ./cmd/gateway

build-linux-arm: ## Build for Linux arm64
	GOOS=linux GOARCH=arm64 $(GOBUILD) $(LDFLAGS) -o $(DIST_DIR)/$(BINARY_NAME)-linux-arm64 ./cmd/gateway

build-darwin: ## Build for macOS amd64
	GOOS=darwin GOARCH=amd64 $(GOBUILD) $(LDFLAGS) -o $(DIST_DIR)/$(BINARY_NAME)-darwin-amd64 ./cmd/gateway

build-darwin-arm: ## Build for macOS arm64 (Apple Silicon)
	GOOS=darwin GOARCH=arm64 $(GOBUILD) $(LDFLAGS) -o $(DIST_DIR)/$(BINARY_NAME)-darwin-arm64 ./cmd/gateway

build-all: build-linux build-linux-arm build-darwin build-darwin-arm ## Build for all platforms
