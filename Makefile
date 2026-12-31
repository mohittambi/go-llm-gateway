# Common development commands. Run "make help" to list them.
# Use bash and fail a pipeline if any command in it fails.
SHELL := /usr/bin/env bash
.SHELLFLAGS := -eu -o pipefail -c

BINARY := bin/gateway
GOLANGCI_LINT_VERSION := v2.0.2
GOLANGCI_LINT ?= golangci-lint

# Embed the Git description when available; otherwise keep the development version.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/mohittambi/go-llm-gateway/internal/version.Version=$(VERSION)

.DEFAULT_GOAL := help

.PHONY: help run build test lint fmt tidy tools clean

help: ## List available commands
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  %-8s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

run: ## Build and run the gateway in the foreground
	$(MAKE) build
	./$(BINARY)

build: ## Build bin/gateway with the version embedded
	mkdir -p bin
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/gateway

test: ## Run all tests with the race detector (requires a C compiler)
	go test -race ./...

lint: ## Check formatting, run go vet, and run golangci-lint
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "These files need gofmt (run: make fmt):"; \
		echo "$$unformatted"; \
		exit 1; \
	fi
	go vet ./...
	@command -v $(GOLANGCI_LINT) >/dev/null 2>&1 || { echo "golangci-lint is not installed. Run: make tools"; exit 1; }
	$(GOLANGCI_LINT) run ./...

fmt: ## Format all Go files
	gofmt -w .

tidy: ## Synchronize go.mod and go.sum with imported packages
	go mod tidy

tools: ## Install the pinned golangci-lint version into your Go binary directory
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

clean: ## Remove the locally built binary
	rm -f $(BINARY)
