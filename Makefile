SHELL := /bin/bash

override GO := "$(CURDIR)/scripts/toolchain" go
SANHO_HOME ?=
.DEFAULT_GOAL := help
FORMAT ?= text

.PHONY: help toolchain-install toolchain-check toolchain-update test-toolchain
help:
	@echo 'toolchain-install  Install pinned mise, Go and Python locally'
	@echo 'toolchain-check    Report versions and paths (FORMAT=json supported)'
	@echo 'toolchain-update   Change TOOL=go|python VERSION=x.y.z and refresh locks'
	@echo 'cli-build          Build bin/sanho with pinned Go'
	@echo 'cli-install        Install Sanho (requires separate authorization)'
	@echo 'test               Run preparation, unit, integration and e2e checks'

toolchain-install:
	@./scripts/toolchain install

toolchain-check:
	@./scripts/toolchain check "$(FORMAT)"

toolchain-update:
	@./scripts/toolchain update "$(TOOL)" "$(VERSION)"

test-toolchain:
	@./scripts/toolchain python scripts/toolchain_test.py

CLI_CMD := ./cmd/sanho
CLI_BINARY := bin/sanho

VERSION ?=
LDFLAGS := $(if $(strip $(VERSION)),-ldflags "-X main.version=$(strip $(VERSION))")

UNIT_PACKAGES := \
	./cmd/sanho \
	./internal/buildinfo \
	./internal/domain/markers \
	./internal/domain/provenance \
	./internal/domain/publish \
	./internal/infra/appgit \
	./internal/infra/canonical \
	./internal/infra/fsx \
	./internal/infra/gitx \
	./internal/infra/registry \
	./internal/infra/testsupport \
	./internal/infra/wsstate \
	./internal/interface/cli \
	./internal/usecase/admin \
	./internal/usecase/docsync \
	./internal/usecase/publish

CHECK_PACKAGES := \
	./internal/architecture \
	$(UNIT_PACKAGES) \
	./test/cli/integration ./test/cli/e2e ./test/install ./test/docsync ./test/scale

.PHONY: \
	cli-build cli-install install docs-check test-package-ownership test-architecture \
	test test-prepare \
	test-unit test-int test-e2e test-scale \
	build-cli install-cli

# ---- CLI ----

cli-build:
	@mkdir -p bin
	$(GO) build $(LDFLAGS) -o $(CLI_BINARY) $(CLI_CMD)

cli-install:
	$(GO) install $(LDFLAGS) $(CLI_CMD)

docs-check:
	@./scripts/toolchain python scripts/docs_check_test.py
	@./scripts/toolchain python scripts/docs-check.py

install: cli-install

# ---- Tests ----

test:
	$(MAKE) test-prepare
	$(MAKE) test-unit
	$(MAKE) test-int
	$(MAKE) test-e2e

test-prepare:
	$(MAKE) test-toolchain
	$(GO) generate ./...
	$(GO) fmt ./...
	$(GO) mod verify
	$(MAKE) docs-check
	$(MAKE) test-package-ownership
	$(MAKE) test-architecture
	$(GO) vet $(CHECK_PACKAGES)
	$(GO) tool golangci-lint run $(CHECK_PACKAGES)

test-package-ownership:
	@set -euo pipefail; \
	actual_file="$$(mktemp)"; \
	want_file="$$(mktemp)"; \
	trap 'rm -f "$$actual_file" "$$want_file"' EXIT; \
	$(GO) list ./cmd/... ./internal/... | grep -v '/internal/architecture$$' | sort > "$$actual_file"; \
	$(GO) list $(UNIT_PACKAGES) | sort > "$$want_file"; \
	if ! diff -u "$$actual_file" "$$want_file"; then \
		echo "Error: unit package ownership is incomplete."; \
		exit 1; \
	fi

test-architecture:
	$(GO) test ./internal/architecture -count=1

test-unit:
	$(GO) test $(UNIT_PACKAGES) -race

test-int: cli-build
	SANHO_CLI_BINARY="$(CURDIR)/$(CLI_BINARY)" $(GO) test ./test/cli/integration -count=1 -v -race
	$(GO) test ./test/docsync -count=1 -race

# test/cli/e2e is the v0.2 scenario suite restored by P5: the guidance
# guidance-closure table, the scenario matrix, and process-level concurrency.
#
# It runs WITHOUT -race, deliberately. Every assertion here is about
# separate `sanho` and `git` *processes*, so the detector would only
# instrument the test harness that spawns them — buying nothing while
# roughly halving throughput. The in-process suites carry -race: test-unit,
# test/cli/integration, and test/docsync.
test-e2e: cli-build
	SANHO_CLI_BINARY="$(CURDIR)/$(CLI_BINARY)" $(GO) test ./test/cli/e2e -count=1 -v -timeout 20m
	$(GO) test ./test/install -count=1

# Opt-in correctness profile for the large-repository boundary. It is kept
# out of `make test`: timings are evidence, not a release latency threshold.
test-scale: cli-build
	@if [[ "$${SANHO_SCALE:-}" != "1" ]]; then \
		echo "Error: test-scale requires SANHO_SCALE=1."; \
		exit 2; \
	fi
	SANHO_SCALE=1 SANHO_CLI_BINARY="$(CURDIR)/$(CLI_BINARY)" $(GO) test ./test/scale -count=1 -v -timeout 30m

# Compatibility aliases for the previous target names.
build-cli: cli-build
install-cli: cli-install
