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

NO_NETWORK_ENV := \
	GIT_CONFIG_NOSYSTEM=1 \
	GIT_TERMINAL_PROMPT=0 \
	GIT_ALLOW_PROTOCOL=file:ext \
	GIT_SSH_COMMAND=/usr/bin/false \
	GOPROXY=off \
	GONOSUMDB='*'

UNIT_PACKAGES := \
	./cmd/sanho \
	./internal/buildinfo \
	./internal/domain/markers \
	./internal/domain/provenance \
	./internal/domain/publish \
	./internal/infra/fsx \
	./internal/infra/registry \
	./internal/infra/testsupport \
	./internal/infra/wsstate \
	./internal/interface/cli \
	./internal/usecase/admin \
	./internal/usecase/docsync \
	./internal/usecase/publish

INT_INTERNAL_PACKAGES := \
	./internal/infra/appgit \
	./internal/infra/canonical \
	./internal/infra/gitx

INT_PACKAGES := $(INT_INTERNAL_PACKAGES) \
	./test/docsync \
	./test/cli/integration

E2E_PACKAGES := \
	./test/cli/e2e

DEPLOY_E2E_PACKAGES := \
	./test/cli/e2e \
	./test/install \
	./test/scale

CHECK_PACKAGES := \
	./internal/architecture \
	$(UNIT_PACKAGES) \
	$(INT_PACKAGES) \
	$(DEPLOY_E2E_PACKAGES)

.PHONY: \
	cli-build cli-install install docs-check test-package-ownership test-architecture \
	test test-deploy test-prepare \
	test-unit test-deploy-unit test-int test-deploy-int test-e2e test-deploy-e2e test-scale \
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
	@rm -rf tmp/test-failures
	$(MAKE) test-prepare
	$(MAKE) test-unit
	$(MAKE) test-int
	$(MAKE) test-e2e

test-deploy:
	@rm -rf tmp/test-failures
	$(MAKE) test-deploy-unit
	$(MAKE) test-deploy-int
	$(MAKE) test-deploy-e2e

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
	unit_file="$$(mktemp)"; \
	int_file="$$(mktemp)"; \
	union_file="$$(mktemp)"; \
	overlap_file="$$(mktemp)"; \
	trap 'rm -f "$$actual_file" "$$unit_file" "$$int_file" "$$union_file" "$$overlap_file"' EXIT; \
	$(GO) list ./cmd/... ./internal/... | grep -v '/internal/architecture$$' | sort > "$$actual_file"; \
	$(GO) list $(UNIT_PACKAGES) | sort > "$$unit_file"; \
	$(GO) list $(INT_INTERNAL_PACKAGES) | sort > "$$int_file"; \
	comm -12 "$$unit_file" "$$int_file" > "$$overlap_file"; \
	if [[ -s "$$overlap_file" ]]; then \
		echo "Error: packages listed in both UNIT_PACKAGES and INT_INTERNAL_PACKAGES:"; \
		cat "$$overlap_file"; \
		exit 1; \
	fi; \
	sort -u "$$unit_file" "$$int_file" > "$$union_file"; \
	if ! diff -u "$$actual_file" "$$union_file"; then \
		echo "Error: package ownership across UNIT_PACKAGES and INT_INTERNAL_PACKAGES is incomplete."; \
		exit 1; \
	fi

test-architecture:
	$(GO) test ./internal/architecture -count=1

test-unit:
	$(NO_NETWORK_ENV) $(GO) test $(UNIT_PACKAGES) -skip '^TestDeploy' -count=1 -v -race

test-deploy-unit:
	$(NO_NETWORK_ENV) $(GO) test $(UNIT_PACKAGES) -run '^TestDeploy' -count=1 -v -race

test-int:
	$(NO_NETWORK_ENV) $(GO) test $(INT_PACKAGES) -skip '^TestDeploy' -count=1 -v -race -timeout 20m

test-deploy-int:
	$(NO_NETWORK_ENV) $(GO) test $(INT_PACKAGES) -run '^TestDeploy' -count=1 -v -race -timeout 20m

# test/cli/e2e drives the built binary through real `git` processes.
#
# It runs WITHOUT -race, deliberately. Every assertion here is about
# separate `sanho` and `git` *processes*, so the detector would only
# instrument the test harness that spawns them — buying nothing while
# roughly halving throughput. The in-process suites carry -race: test-unit
# and test-int.
#
# Routine checks skip ^TestDeploy; closeout/release runs execute those
# (plus test/install and test/scale) through test-deploy-e2e.
test-e2e: cli-build
	SANHO_CLI_BINARY="$(CURDIR)/$(CLI_BINARY)" $(GO) test $(E2E_PACKAGES) -skip '^TestDeploy' -count=1 -v -timeout 20m

test-deploy-e2e: cli-build
	SANHO_CLI_BINARY="$(CURDIR)/$(CLI_BINARY)" $(GO) test $(DEPLOY_E2E_PACKAGES) -run '^TestDeploy' -count=1 -v -timeout 30m

# Backward-compatible focused alias for the large-repository boundary.
# Deploy runs execute ./test/scale directly via test-deploy-e2e without this guard.
test-scale: cli-build
	@if [[ "$${SANHO_SCALE:-}" != "1" ]]; then \
		echo "Error: test-scale requires SANHO_SCALE=1."; \
		exit 2; \
	fi
	SANHO_CLI_BINARY="$(CURDIR)/$(CLI_BINARY)" $(GO) test ./test/scale -run '^TestDeploy' -count=1 -v -timeout 30m

# Compatibility aliases for the previous target names.
build-cli: cli-build
install-cli: cli-install
