BINARY      := anexia
PKG         := github.com/ProbstenHias/anexia-cli
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT      ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE        ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS     := -s -w \
	-X $(PKG)/internal/cli.version=$(VERSION) \
	-X $(PKG)/internal/cli.commit=$(COMMIT) \
	-X $(PKG)/internal/cli.date=$(DATE)

GOLANGCI_LINT := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
GORELEASER    := github.com/goreleaser/goreleaser/v2@v2.20.7
INSTALL_DIR   := $(or $(GOBIN),$(shell go env GOPATH)/bin)

.PHONY: help build install test cover lint fmt tidy ci docs release-snapshot clean

help:
	@printf '%s\n' 'build             Build bin/anexia' \
	  'install           Install anexia into GOBIN or GOPATH/bin' \
	  'test              Run tests with the race detector' \
	  'cover             Run race tests and write coverage reports' \
	  'lint              Check Go code and formatting' \
	  'docs              Regenerate the command reference' \
	  'fmt               Format Go code' \
	  'tidy              Update go.mod and go.sum' \
	  'ci                Run lint and coverage with the 80% minimum' \
	  'clean             Remove build, coverage and release output' \
	  'release-snapshot  Build local release archives without publishing'

build:
	go build -trimpath -ldflags '$(LDFLAGS)' -o bin/$(BINARY) ./cmd/$(BINARY)

install: build
	mkdir -p "$(INSTALL_DIR)"
	install -m 0755 bin/$(BINARY) "$(INSTALL_DIR)/$(BINARY)"

test:
	go test -race ./...

cover:
	go test -race -coverprofile=coverage.out -covermode=atomic ./...
	go tool cover -html=coverage.out -o coverage.html
	@summary=$$(go tool cover -func=coverage.out) && \
	  printf '%s\n' "$$summary" | awk '/^total:/ { print; ok = ($$NF + 0 >= 80) } END { if (!ok) { print "Coverage must be at least 80%"; exit 1 } }'

lint:
	go run $(GOLANGCI_LINT) run

fmt:
	go run $(GOLANGCI_LINT) fmt

tidy:
	go mod tidy

ci: lint cover

docs:
	go run ./internal/tools/gendocs -markdown

release-snapshot:
	go run $(GORELEASER) release --snapshot --clean

clean:
	rm -rf bin dist coverage.out coverage.html
