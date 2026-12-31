# Part of OpenTendril
# SPDX-License-Identifier: Apache-2.0
# Purpose: Root build, test, deployment, and source-hygiene targets for OpenTendril.
#   Release identity is read from VERSION; cmd/stem builds use selective
#   gotreesitter grammar tags.
#
# Declared phony so the committed root `stem`/`tendril` binaries don't make
# these targets look "up to date" and get skipped (which broke `make install`).
.PHONY: stem install mcp-client install-mcp-client stem-all build up down health test-stem test-install test-dev-deploy test-documentation test-greenhouse-compose test-all hooks hygiene clean check-all help dev-deploy dev-rollback

# --- Stem Binaries ---
# Canonical release identity is the root VERSION file. Artifact names read it
# from there so this Makefile cannot drift to a second numeric version.
STEM_VERSION := $(shell cat VERSION)
ifeq ($(strip $(STEM_VERSION)),)
$(error canonical VERSION is missing or empty)
endif
BUILD_VERSION := $(STEM_VERSION)+dev
STEM_BUILD_TAGS := grammar_subset grammar_subset_python grammar_subset_javascript grammar_subset_typescript grammar_subset_tsx
GO_LDFLAGS := -s -w -X github.com/opentendril/opentendril/internal/buildinfo.Version=$(BUILD_VERSION)
STEM_DIR := cmd/stem
DIST_DIR := cmd/stem/dist
MCP_CLIENT_DIR := cmd/tendril-mcp

stem: ## Build the tendril binary (does not install it)
	@echo "🌱 Building the Stem version $(BUILD_VERSION) for $$(go env GOOS)/$$(go env GOARCH)..."
	@cd $(STEM_DIR) && go build -tags "$(STEM_BUILD_TAGS)" -ldflags="$(GO_LDFLAGS)" -o tendril .
	@echo ""
	@echo "✅ Built: $(STEM_DIR)/tendril"
	@echo "   Nothing has been installed. Choose where it goes:"
	@echo ""
	@echo "   Governed install — hand it to the Stem's own user (see docs/GUIDE-INSTALL.md):"
	@echo "     sudo install -d -o tendril -g tendril -m 750 /home/tendril/.local/bin"
	@echo "     sudo install -o tendril -g tendril -m 750 $(STEM_DIR)/tendril /home/tendril/.local/bin/tendril"
	@echo ""
	@echo "   Single-user install — put it on your own PATH:"
	@echo "     make install"
	@echo ""

install: stem ## Build, then install tendril to your own ~/.local/bin
	@mkdir -p ~/.local/bin
	@mv $(STEM_DIR)/tendril ~/.local/bin/tendril
	@echo "✅ Installed: ~/.local/bin/tendril ($$(~/.local/bin/tendril --version))"
	@echo "   This is a SINGLE-USER install — the Stem will run as you."
	@echo "   Run 'tendril hardiness' to see what that means for the delegation boundary."
	@echo "   Ensure ~/.local/bin is on your PATH."

mcp-client: ## Build the restricted tendril-mcp client (does not install it)
	@echo "🌱 Building the MCP client version $(BUILD_VERSION) for $$(go env GOOS)/$$(go env GOARCH)..."
	@cd $(MCP_CLIENT_DIR) && go build -ldflags="$(GO_LDFLAGS)" -o tendril-mcp .
	@echo ""
	@echo "✅ Built: $(MCP_CLIENT_DIR)/tendril-mcp"
	@echo "   Nothing has been installed. This is the restricted MCP client only."
	@echo "   It cannot construct a Stem. To put it on an ordinary account's PATH:"
	@echo ""
	@echo "     make install-mcp-client"
	@echo ""

install-mcp-client: mcp-client ## Build, then install only tendril-mcp to your own ~/.local/bin
	@mkdir -p ~/.local/bin
	@mv $(MCP_CLIENT_DIR)/tendril-mcp ~/.local/bin/tendril-mcp
	@echo "✅ Installed: ~/.local/bin/tendril-mcp ($$(~/.local/bin/tendril-mcp --version))"
	@echo "   This installs ONLY the restricted MCP client."
	@echo "   It does not install, copy, or expose the full tendril Stem binary."
	@echo "   Ensure ~/.local/bin is on your PATH."

stem-all: ## Cross-compile Stem for linux and macOS
	mkdir -p $(DIST_DIR)
	cd $(STEM_DIR) && GOOS=linux GOARCH=amd64 go build -tags "$(STEM_BUILD_TAGS)" -ldflags="$(GO_LDFLAGS)" -o dist/tendril-$(STEM_VERSION)-linux-amd64 .
	cd $(STEM_DIR) && GOOS=linux GOARCH=arm64 go build -tags "$(STEM_BUILD_TAGS)" -ldflags="$(GO_LDFLAGS)" -o dist/tendril-$(STEM_VERSION)-linux-arm64 .
	cd $(STEM_DIR) && GOOS=darwin GOARCH=amd64 go build -tags "$(STEM_BUILD_TAGS)" -ldflags="$(GO_LDFLAGS)" -o dist/tendril-$(STEM_VERSION)-darwin-amd64 .
	cd $(STEM_DIR) && GOOS=darwin GOARCH=arm64 go build -tags "$(STEM_BUILD_TAGS)" -ldflags="$(GO_LDFLAGS)" -o dist/tendril-$(STEM_VERSION)-darwin-arm64 .
	@echo "✅ Binaries in $(DIST_DIR)/"
	@ls -lh $(DIST_DIR)/

# --- Docker ---
build: ## Build all containers
	@echo "🌱 Building containers from OpenTendril version $(BUILD_VERSION)..."
	bash scripts/greenhouse-compose.sh build

up: ## Start the Go Stem orchestrator locally
	go run -tags "$(STEM_BUILD_TAGS)" ./cmd/stem serve

down: ## Stop all services
	docker compose down

health: ## Check service health
	@echo "Stem:" && curl -s http://localhost:18881/health | python3 -m json.tool

# --- Development ---
test-stem: ## Run Go tests in a sterile Docker container
	docker compose --profile test run --rm test-go

test-install: ## Run first-party local installer tests (no network, no host mutation)
	bash scripts/install-test.sh

test-dev-deploy: ## Run hermetic Greenhouse development deployment tests (no host mutation)
	bash scripts/dev-deploy-test.sh

dev-deploy: ## Deploy Stem, MCP client, and Greenhouse from this clean checkout
	bash scripts/dev-deploy.sh deploy

dev-rollback: ## Restore the preserved release Greenhouse container
	bash scripts/dev-deploy.sh rollback

test-documentation: ## Validate the Greenhouse documentation manifest and build identity
	cd ui && npm ci --omit=dev --ignore-scripts && npm run test:docs

test-greenhouse-compose: ## Validate checkout identity passed to the Compose Greenhouse build
	bash scripts/greenhouse-compose-test.sh

test-all: test-stem test-documentation test-greenhouse-compose ## Run all tests

hooks: ## Install the repo's git hooks (gofmt-on-commit + source-hygiene guards)
	git config core.hooksPath .githooks
	@echo "✅ core.hooksPath set to .githooks. pre-commit now runs gofmt and the taxonomy, issue-ref, and em dash guards."

hygiene: ## Run the source-hygiene guards locally, mirroring what CI enforces on a PR
	@git fetch --no-tags origin main
	bash scripts/check-no-em-dash-test.sh
	bash scripts/check-taxonomy.sh
	bash scripts/check-pollinator-git-governance.sh
	bash scripts/check-no-issue-refs.sh origin/main
	bash scripts/check-no-em-dash.sh origin/main

check-all: ## Full pre-merge gate: clean build + all tests + source hygiene (see .github/CONTRIBUTING.md / TESTING.md)
	$(MAKE) stem
	$(MAKE) test-install
	$(MAKE) test-dev-deploy
	$(MAKE) test-all
	$(MAKE) hygiene

clean: ## Remove build artifacts
	rm -rf $(DIST_DIR) cmd/stem/tendril cmd/tendril-mcp/tendril-mcp
	docker compose down -v --remove-orphans

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-22s\033[0m %s\n", $$1, $$2}'

.DEFAULT_GOAL := help
