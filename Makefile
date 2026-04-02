BINARY   := dkt
MODULE   := github.com/brunokazadi/dkt
VERSION  := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS  := -s -w -X main.version=$(VERSION)

GO       := go
GOFLAGS  := -trimpath
LINT     := golangci-lint

# --- Build -------------------------------------------------------------------

.PHONY: build
build: ## Build the binary for the current platform
	$(GO) build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o bin/$(BINARY) .

.PHONY: build-all
build-all: ## Cross-compile for linux, darwin, windows (amd64 + arm64)
	@mkdir -p dist
	GOOS=linux   GOARCH=amd64 $(GO) build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o dist/$(BINARY)-linux-amd64 .
	GOOS=linux   GOARCH=arm64 $(GO) build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o dist/$(BINARY)-linux-arm64 .
	GOOS=darwin  GOARCH=amd64 $(GO) build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o dist/$(BINARY)-darwin-amd64 .
	GOOS=darwin  GOARCH=arm64 $(GO) build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o dist/$(BINARY)-darwin-arm64 .
	GOOS=windows GOARCH=amd64 $(GO) build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o dist/$(BINARY)-windows-amd64.exe .

.PHONY: install
install: ## Install dkt into $GOPATH/bin
	$(GO) install $(GOFLAGS) -ldflags '$(LDFLAGS)' .

# --- Test & Lint --------------------------------------------------------------

.PHONY: test
test: ## Run all tests with race detector
	$(GO) test -race -cover -count=1 ./...

.PHONY: test-verbose
test-verbose:
	$(GO) test -race -cover -count=1 -v ./...

.PHONY: lint
lint: ## Run golangci-lint
	$(LINT) run ./...

.PHONY: fmt
fmt: ## Format all Go files
	$(GO) fmt ./...
	goimports -w .

.PHONY: vet
vet: ## Run go vet
	$(GO) vet ./...

# --- Docker (for testing dkt itself) -----------------------------------------

.PHONY: docker-build
docker-build: ## Build the dkt Docker image
	docker build -t $(BINARY):$(VERSION) .

# --- Release ------------------------------------------------------------------

.PHONY: snapshot
snapshot: ## Build a release snapshot with goreleaser (no publish)
	goreleaser release --snapshot --clean

# --- Helpers ------------------------------------------------------------------

.PHONY: clean
clean: ## Remove build artifacts
	rm -rf bin/ dist/

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

.DEFAULT_GOAL := help
