# Laid out like a kubebuilder Makefile: each target carries a `## help text` and
# targets are grouped under `##@ Section` headings. `make help` prints both.

BINARY ?= squint
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS ?= -s -w -X main.version=$(VERSION)
PREFIX ?= /usr/local

# Tools are installed into ./bin so the versions are the project's, not the machine's.
LOCALBIN ?= $(shell pwd)/bin
GOLANGCI_LINT ?= $(LOCALBIN)/golangci-lint
# Keep in step with the version in .github/workflows/ci.yml.
GOLANGCI_LINT_VERSION ?= v2.13.2
GORELEASER ?= goreleaser

.DEFAULT_GOAL := help

##@ General

.PHONY: help
help: ## Show this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Development

.PHONY: fmt
fmt: golangci-lint ## Format the code.
	$(GOLANGCI_LINT) fmt

.PHONY: vet
vet: ## Run go vet.
	go vet ./...

.PHONY: lint
lint: golangci-lint ## Run the linters.
	$(GOLANGCI_LINT) run

.PHONY: lint-fix
lint-fix: golangci-lint ## Run the linters and apply their fixes.
	$(GOLANGCI_LINT) run --fix

.PHONY: test
test: ## Run the tests with the race detector.
	go test -race ./...

.PHONY: cover
cover: ## Run the tests and write coverage to cover.out.
	go test -race -coverprofile=cover.out ./...
	go tool cover -func=cover.out | tail -n 1

.PHONY: tidy
tidy: ## Tidy go.mod and go.sum.
	go mod tidy

.PHONY: check
check: fmt vet lint test ## Run everything CI runs.

##@ Build

.PHONY: build
build: ## Build the binary into ./bin.
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(LOCALBIN)/$(BINARY) .

.PHONY: run
run: ## Render a file: make run ARGS=README.md
	go run . $(ARGS)

.PHONY: install
install: build ## Install the binary into $(PREFIX)/bin.
	install -d $(DESTDIR)$(PREFIX)/bin
	install -m 0755 $(LOCALBIN)/$(BINARY) $(DESTDIR)$(PREFIX)/bin/$(BINARY)

.PHONY: clean
clean: ## Remove build output.
	rm -rf $(LOCALBIN) dist cover.out

##@ Release

.PHONY: release-check
release-check: ## Validate the GoReleaser configuration.
	$(GORELEASER) check

.PHONY: snapshot
snapshot: ## Build all release artifacts locally, without publishing.
	$(GORELEASER) release --snapshot --clean

##@ Tools

.PHONY: golangci-lint
golangci-lint: $(GOLANGCI_LINT) ## Install golangci-lint into ./bin.
$(GOLANGCI_LINT):
	GOBIN=$(LOCALBIN) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
