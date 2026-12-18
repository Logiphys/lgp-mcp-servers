MODULE      := github.com/Logiphys/lgp-mcp-servers
VERSION     := $(shell git describe --tags --match "v[0-9]*.[0-9]*.[0-9]*" --exclude "*[!v0-9.]*" --always --dirty 2>/dev/null || echo "dev")
BUILD_DATE  := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS     := -s -w -X main.version=$(VERSION) -X main.buildDate=$(BUILD_DATE)
SERVERS     := $(notdir $(patsubst %/,%,$(dir $(wildcard cmd/*-mcp/main.go))))
PLATFORMS   := darwin/arm64 darwin/amd64 windows/amd64

# logiphys-ci-mcp embeds the marketplace skill SHA, tag, and load timestamp via
# linker flags so the version tool can return audit metadata at runtime.
LOGIPHYSCI_PKG := $(MODULE)/pkg/logiphysci
SKILL_SHA      := $(shell test -e external/logiphys-marketplace/.git && git -C external/logiphys-marketplace rev-parse --short HEAD 2>/dev/null || echo "unknown")
SKILL_TAG      := $(shell test -e external/logiphys-marketplace/.git && git -C external/logiphys-marketplace describe --tags --abbrev=0 2>/dev/null || echo "none")
LOADED_AT      := $(BUILD_DATE)
LDFLAGS_LOGIPHYSCI := $(LDFLAGS) \
	-X '$(LOGIPHYSCI_PKG).SkillSHA=$(SKILL_SHA)' \
	-X '$(LOGIPHYSCI_PKG).SkillTag=$(SKILL_TAG)' \
	-X '$(LOGIPHYSCI_PKG).LoadedAt=$(LOADED_AT)'

.PHONY: build build-all servers version
build: $(addprefix build-,$(SERVERS))

servers:
	@echo $(SERVERS)

version:
	@echo "$(VERSION)"

build-all:
	@set -e; for p in $(PLATFORMS); do \
		os=$${p%%/*}; arch=$${p##*/}; \
		ext=""; if [ "$$os" = windows ]; then ext=.exe; fi; \
		$(MAKE) build GOOS=$$os GOARCH=$$arch SUFFIX="-$$os-$$arch$$ext" VERSION="$(VERSION)" BUILD_DATE="$(BUILD_DATE)"; \
	done

build-logiphys-ci-mcp: LDFLAGS := $(LDFLAGS_LOGIPHYSCI)
build-%: FORCE
	go build -ldflags "$(LDFLAGS)" -o dist/$*$(SUFFIX) ./cmd/$*

.PHONY: FORCE
FORCE:

.PHONY: bootstrap new-server
bootstrap:
	go mod download
	uv sync --locked
	uv run prek install --git-dir "$(CURDIR)/.venv"
	git config --local extensions.worktreeConfig true
	git config --worktree core.hooksPath .venv/hooks
	$(MAKE) build

override NAME := $(value NAME)
export NAME
new-server:
	uv run --locked python scripts/new_server.py "$$NAME"

.PHONY: test
test:
	CGO_ENABLED=1 go test ./... -race -count=1

.PHONY: test-cover
test-cover:
	go test ./... -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html

.PHONY: lint
lint:
	GOTOOLCHAIN=$(shell go env GOVERSION) go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run --timeout=5m ./...

.PHONY: actionlint quality verify
actionlint:
	GOTOOLCHAIN=$(shell go env GOVERSION) go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12

.PHONY: check-format
check-format:
	go mod tidy -diff
	@set -e; files=$$("$(shell go env GOROOT)/bin/gofmt" -l cmd pkg tests); test -z "$$files" || { echo "$$files"; exit 1; }

quality: lint actionlint
	go vet ./...
	uv sync --locked
	uv run ruff check
	uv run ruff format --check
	uv run ty check
	uv run pytest
	uv run vulture

verify: quality check-format test check-docs build

.PHONY: check-docs
check-docs:
	bash scripts/check-docs.sh

.PHONY: clean
clean:
	rm -rf dist/ coverage.out coverage.html

.PHONY: help
help:
	@echo "LGP MCP Servers"
	@echo ""
	@echo "  make build            Build all servers for current platform"
	@echo "  make build-all        Cross-compile for macOS + Windows"
	@echo "  make build-<name>     Build single server (e.g. make build-autotask-mcp)"
	@echo "  make test             Run all tests with race detection"
	@echo "  make test-cover       Generate HTML coverage report"
	@echo "  make bootstrap        Install worktree hooks and build all servers"
	@echo "  make new-server NAME=x Generate a Go stdio server"
	@echo "  make verify           Run local CI checks"
	@echo "  make version          Show the build version"
	@echo "  make lint             Run golangci-lint"
	@echo "  make check-docs       Verify docs consistency with code"
	@echo "  make clean            Remove build artifacts"
	@echo "  make help             Show this message"
