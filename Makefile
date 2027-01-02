# promtool check and unit tests of infra/prometheus-rules. Needs promtool or Docker.
lint/prometheus-rules:
	./scripts/infra/lint_prometheus_rules.sh

# Pre-merge gate: infra-apply wouldn't fail on a malformed prometheus.yml.
lint/infra:
	./scripts/infra/lint_infra.sh

# Describe each app's API in its openapi.yaml, and make the web's types from that.
# Needs a test database. api-test and web-lint fail when one is behind.
openapi:
	UPDATE_OPENAPI=1 go test -count=1 -p 1 -run '^TestDescription$$' ./apps/...
	npm run generate:api -w @tools/platform-web

lint/pocket-id:
	tofu -chdir=infra/pocket-id fmt -check -diff
	tofu -chdir=infra/pocket-id init -backend=false -input=false >/dev/null
	tofu -chdir=infra/pocket-id validate
	./scripts/infra/plan_pocket_id.sh

# Check the workflows: syntax, expressions, runner names. Settings: .github/actionlint.yaml.
lint/workflows:
	actionlint

# Build the flake's dev shell: the toolchain CI and the job image share.
flake/build:
	nix develop .# --command true

# Install the repo's git hooks.
hooks:
	git config core.hooksPath .githooks

# Fail when a script lost its executable bit.
lint/script-modes:
	./scripts/lint/lint_script_modes.sh

# Exercise the deploy job's scripts against a stubbed GitHub, Kamal and host.
lint/deploy-version:
	./scripts/kamal/test_update_kamal_proxy.sh
	./scripts/kamal/test_app_networks.sh
	./scripts/kamal/test_cutover_gateway.sh
	./scripts/kamal/test_selfupdate_gateway.sh

# Line budgets for agent instruction files, skills and decision docs, and backticked
# repo paths that must exist: the xdoubleu/skills doc-budgets plugin at a
# pinned commit, on its built-in defaults (no repo config). Set DOC_BUDGETS_DIR
# to a plugin checkout to run offline.
# renovate: datasource=git-refs depName=https://github.com/xdoubleu/skills
DOC_BUDGETS_VERSION ?= f5fdc75cdaa97587711c6dec0e323e9a5c71106a
DOC_BUDGETS_DIR ?= $(or $(XDG_CACHE_HOME),$(HOME)/.cache)/doc-budgets/$(DOC_BUDGETS_VERSION)
lint/docs:
	@test -x "$(DOC_BUDGETS_DIR)/scripts/lint_docs.sh" || \
		./scripts/ci/fetch_doc_budgets.sh $(DOC_BUDGETS_VERSION) "$(DOC_BUDGETS_DIR)"
	"$(DOC_BUDGETS_DIR)/scripts/lint_docs.sh"
	"$(DOC_BUDGETS_DIR)/scripts/lint_doc_paths.sh"

# Exercise scripts/ci/fetch_doc_budgets.sh against a fake proxy, and the
# changed-area rules against a synthetic repo.
lint/docs/test:
	./scripts/mutation/test_mutation_diff.sh
	./scripts/ci/test_fetch_doc_budgets.sh
	./scripts/ci/test_ci_changes.sh
	./scripts/ci/test_test_tools.sh

# Everything ci-pass aggregates, selected by the path filter vs origin/main.
# One line per check; JSON summary at $CI_REPORT. CI_ALL=1 ignores the diff.
ci:
	./scripts/ci/ci.sh $(BASE)

# --- Go: the api server ---

# Per-worktree cache: the shared default mixes worktrees' paths into output.
# ?= lets a sandbox redirect it out of a read-only checkout.
export GOLANGCI_LINT_CACHE ?= $(CURDIR)/.golangci-cache

# A job sandbox has the flake's tools at this profile but not on PATH and no C
# compiler: append it (a `nix develop` shell still wins) and build pure Go there.
export PATH := $(PATH):/nix/var/nix/profiles/devshell/bin
ifeq ($(shell command -v cc 2>/dev/null),)
export CGO_ENABLED ?= 0
endif

# Each make invocation gets its own database suffix, so two test runs, even in
# one checkout, never share or drop each other's template and copies.
ifeq ($(origin TEST_DB_RUN),undefined)
TEST_DB_RUN := $(shell echo $$$$-$$(date +%s))
endif
export TEST_DB_RUN

# Every test package copies an empty template database
# (common/api/testhelper/worktree_db.go); this drops this run's template and
# copies.
test/db/clean:
	@base=test_$$(printf %s "$(CURDIR)" | sha256sum | cut -c1-10)_$(TEST_DB_RUN); \
	echo "SELECT format('DROP DATABASE IF EXISTS %I WITH (FORCE)', datname) FROM pg_database WHERE datname = '$${base}' OR starts_with(datname, '$${base}_') \\gexec" \
		| psql -q -h 127.0.0.1 -U postgres -v ON_ERROR_STOP=1 >/dev/null

# Drops all test databases for this checkout, including copies left by failed
# runs or deleted worktrees. Not for use while another run is testing here.
test/db/clean-all:
	@name=test_$$(printf %s "$(CURDIR)" | sha256sum | cut -c1-10); \
	echo "SELECT format('DROP DATABASE IF EXISTS %I WITH (FORCE)', datname) FROM pg_database WHERE datname = '$${name}' OR starts_with(datname, '$${name}_') \\gexec" \
		| psql -q -h 127.0.0.1 -U postgres -v ON_ERROR_STOP=1 >/dev/null

comma := ,
space := $(subst ,, )
# How many test packages run at once. Every one holds database connections.
TEST_PACKAGES ?= 4

# Recreate the local Postgres volume; use when a failure looks like test-order
# pollution rather than a real regression.
db/reset:
	docker-compose down -v
	docker-compose up -d

# Tools come from the flake's dev shell (`nix develop`); these only check PATH.
tools/lint/go:
	@./scripts/dev/require_tools.sh golangci-lint gci gosec golines

tools/lint/golines:
	@./scripts/dev/require_tools.sh golines

tools/lint/sql:
	@./scripts/dev/require_tools.sh sqlfluff

tools/lint/sqlc:
	@./scripts/dev/require_tools.sh sqlc

tools/mutation:
	@./scripts/dev/require_tools.sh gremlins

tools/vuln:
	@./scripts/dev/require_tools.sh govulncheck

tools/arch:
	@./scripts/dev/require_tools.sh godepgraph

tools/lint: tools/lint/go tools/lint/sql

tools: tools/lint

# Where the Go code lives: the root also holds the web app and other modules.
GO_DIRS = apps common/api services
# An app's own code: its folder, and its program when it has one.
APP_DIRS = $(patsubst %/,%,$(wildcard apps/$(a)/api/))
APP_PACKAGES = $(addprefix ./,$(addsuffix /...,$(APP_DIRS)))

# --tab-len 1 matches lll, which counts a tab as one column.
GOLINES = golines -m 88 --tab-len 1 --ignore-generated

lint/sql: tools/lint/sql
	sqlfluff lint --dialect postgres $(GO_DIRS)

# Generated sqlc code stays in step with the .sql query files.
lint/sqlc: tools/lint/sqlc
	@for f in apps/*/api/sqlc.yaml; do \
		[ -e "$$f" ] || continue; \
		echo "sqlc diff $$f"; \
		sqlc diff -f "$$f" || exit 1; \
	done

sqlc/generate: tools/lint/sqlc
	@for f in apps/*/api/sqlc.yaml; do \
		[ -e "$$f" ] || continue; \
		echo "sqlc generate $$f"; \
		sqlc generate -f "$$f" || exit 1; \
	done

# New migration with a UTC timestamp version, so parallel branches never collide.
# app=<name> (apps/<name>)
migration/new:
	@test -n "$(app)" -a -n "$(name)" || { echo "usage: make migration/new app=<app> name=<name>"; exit 1; }
	@dir=apps/$(app)/migrations; [ -d apps/$(app)/api ] && dir=apps/$(app)/api/migrations; \
	test -d "$$dir" || { echo "no migrations dir $$dir"; exit 1; }; \
	f="$$dir/$$(date -u +%Y%m%d%H%M%S)_$(name).sql"; \
	printf -- '-- +goose Up\n\n-- +goose Down\n' > "$$f"; echo "$$f"

lint/migrations:
	./scripts/lint/test_check_migration_versions.sh
	./scripts/lint/check_migration_versions.sh
	sqlfluff lint --dialect postgres apps/*/api/migrations

lint/kamal-secrets:
	./scripts/kamal/check_kamal_secrets.sh

lint/cross-schema:
	./scripts/lint/test_check_cross_schema.sh
	./scripts/lint/check_cross_schema.sh

lint/scalar-subqueries:
	./scripts/lint/test_check_scalar_subqueries.sh
	./scripts/lint/check_scalar_subqueries.sh

# bare `go` statements under apps/ (use Base.Background.Go)
lint/goroutines:
	./scripts/lint/test_check_goroutines.sh
	./scripts/lint/check_goroutines.sh

# One struct per file. The list is the packages that already comply; add each one
# as it is fixed.
ONE_STRUCT_DIRS =

lint/one-struct:
	go test ./scripts/lint/onestruct
	go run ./scripts/lint/onestruct $(ONE_STRUCT_DIRS) scripts/lint/onestruct

# wide TEXT columns read outside a marked single-row read
lint/wide-text:
	./scripts/lint/test_check_wide_text.sh
	./scripts/lint/check_wide_text.sh

# Mermaid package-dependency diagram of the platform's packages.
# Diagnostic only; output is not committed.
arch/diagram: tools/arch
	godepgraph -format mermaid -s -novendor \
		-onlyprefixes tools.xdoubleu.com \
		tools.xdoubleu.com/common/api/... > package-graph.mmd

lint: tools/lint
	golangci-lint run
	$(MAKE) lint/golines
	$(MAKE) lint/sql
	$(MAKE) lint/repo

# One or more apps by name: make lint/apps APPS="polls trains".
lint/apps: tools/lint
	@for app in $(APPS); do $(MAKE) -C apps/$$app lint/api || exit 1; done

# The code the apps share, and what only shows over the whole repo.
lint/shared: tools/lint
	golangci-lint run ./common/api/... ./services/... ./scripts/lint/onestruct/... ./scripts/lint/gateway/...
	$(MAKE) lint/golines GO_DIRS="common/api services"
	$(MAKE) lint/sql GO_DIRS="common/api services"
	$(MAKE) lint/repo

# Lint the changed areas using the same selection as CI (no tests or builds).
lint/precommit:
	./scripts/ci/lint_precommit.sh $(BASE)

lint/repo:
	$(MAKE) lint/migrations
	$(MAKE) lint/kamal-secrets
	$(MAKE) lint/cross-schema
	$(MAKE) lint/scalar-subqueries
	$(MAKE) lint/goroutines
	$(MAKE) lint/wide-text
	$(MAKE) lint/one-struct
	$(MAKE) lint/sqlc

lint/pkg: tools/lint
	golangci-lint run ./$(PKG)/...

lint/fix/pkg: tools/lint
	$(GOLINES) -w ./$(PKG)
	golangci-lint run --fix ./$(PKG)/...
	gci write --skip-generated -s standard -s default -s "prefix(tools.xdoubleu.com)" ./$(PKG)

lint/fix: tools/lint
	$(GOLINES) -w $(GO_DIRS)
	golangci-lint run --fix
	gci write --skip-generated -s standard -s default -s "prefix(tools.xdoubleu.com)" $(GO_DIRS)
	sqlfluff fix --dialect postgres $(GO_DIRS)

# Fails when lint/fix would rewrite anything: lll accepts //nolint:lll, golines doesn't.
lint/golines: tools/lint/golines
	@diff=$$($(GOLINES) --dry-run $(GO_DIRS)); \
	if [ -n "$$diff" ]; then echo "$$diff"; echo "golines drift: run make lint/fix"; exit 1; fi

# Not part of lint: a new disclosure would fail unrelated work, so CI runs it on
# a schedule (api-vuln.yml).
lint/vuln: tools/vuln
	govulncheck ./...

lint/go/ci:
	golangci-lint run

lint/sql/ci:
	sqlfluff lint --dialect postgres $(GO_DIRS)

# TZ=UTC: tests assert UTC timestamps (movies watch dates) while pgx scans
# TIMESTAMPTZ into time.Local; CI hosts are UTC, so pin it locally too.
test:
	TZ=UTC go test -count=1 -p $(TEST_PACKAGES) ./...
	@$(MAKE) --no-print-directory test/db/clean

test/v:
	TZ=UTC go test -p 1 ./... -v
	@$(MAKE) --no-print-directory test/db/clean

test/race:
	TZ=UTC go test -p 1 ./... -race -v
	@$(MAKE) --no-print-directory test/db/clean

# Converts PDFs in testdata/pdf.local/ (gitignored) to EPUB for manual review.
pdf/check:
	go test ./apps/books/api/internal/services/... -run TestPDFCheck -v -count=1

test/pprof:
	TZ=UTC go test -p 1 ./... -cpuprofile cpu.prof -memprofile mem.prof
	@$(MAKE) --no-print-directory test/db/clean

# Runs gremlins on Go packages changed vs origin/main (one invocation per
# package); --diff further scopes mutants to changed lines. gremlins matches
# `git diff` paths to package-relative mutant paths, so it runs from the
# package dir with diff.relative (and diff.context=0: it undercounts
# multi-block hunks); check_mutation_report_go.py fails if a changed line's
# mutant is still SKIPPED and lists NOT COVERED ones. Serial because test packages share Postgres
# schemas. .gremlins.yaml excludes *_mock.go.
test/mutation/diff: tools/mutation
	@pkgs=$$(python3 scripts/mutation/diff_packages_go.py) || exit 1; \
	if [ -z "$$pkgs" ]; then \
		echo "No changed Go packages vs origin/main -- nothing to mutation-test."; \
	else \
		status=0; \
		report=$$(mktemp); \
		for pkg in $$pkgs; do \
			echo "Diff-scoped mutation testing: $$pkg"; \
			(cd "$$pkg" && \
				GOFLAGS="$$GOFLAGS -p=1 -count=1" GIT_CONFIG_COUNT=2 \
				GIT_CONFIG_KEY_0=diff.relative GIT_CONFIG_VALUE_0=true \
				GIT_CONFIG_KEY_1=diff.context GIT_CONFIG_VALUE_1=0 \
				gremlins unleash --diff origin/main --workers 1 \
					--output "$$report" "$$PWD") && \
			python3 scripts/mutation/check_mutation_report_go.py "$$pkg" "$$report" || status=1; \
		done; \
		rm -f "$$report"; \
		exit $$status; \
	fi

# Full-repo baseline; slow, not for routine use.
test/mutation: tools/mutation
	GOFLAGS="$$GOFLAGS -p=1 -count=1" gremlins unleash --workers 1 ./...

# Overridable so a sandbox can point coverage artifacts outside the checkout.
COVERAGE ?= coverage.out

# -count=1: a cached package result would leave stale blocks in the profile.
test/cov/report:
	TZ=UTC go test -p $(TEST_PACKAGES) -count=1 ./... -coverpkg=./common/api/...,./apps/... -covermode=set -coverprofile=$(COVERAGE).tmp
	$(MAKE) test/cov/merge
	$(MAKE) test/db/clean

# Each app's tests cover that app's changed lines, the shared tests the rest.
test/cov/apps:
	TZ=UTC go test -p $(TEST_PACKAGES) -count=1 $(foreach a,$(APPS),$(APP_PACKAGES)) -coverpkg=$(subst $(space),$(comma),$(strip $(foreach a,$(APPS),./apps/$(a)/...))) -covermode=set -coverprofile=$(COVERAGE).tmp
	$(MAKE) test/cov/merge
	$(MAKE) test/db/clean
	./scripts/ci/diff_coverage.sh go $(foreach a,$(APPS),--include 'apps/$(a)/**') $(COVERAGE)

test/cov/shared:
	TZ=UTC go test -p $(TEST_PACKAGES) -count=1 $$(go list ./... | grep -v '^tools.xdoubleu.com/apps/') -coverpkg=./common/api/... -covermode=set -coverprofile=$(COVERAGE).tmp
	$(MAKE) test/cov/merge
	$(MAKE) test/db/clean
	./scripts/ci/diff_coverage.sh go --exclude 'apps/**' $(COVERAGE)

test/cov/merge:
	cat $(COVERAGE).tmp | grep -v "_mock.go" > $(COVERAGE).filtered
	echo "mode: set" > $(COVERAGE)
	# -coverpkg makes other binaries emit count=0 duplicates of a block; keep the
	# highest count per block.
	tail -n +2 $(COVERAGE).filtered | sort -t' ' -k1,1 -k3,3rn | awk '!seen[$$1]++' >> $(COVERAGE)

test/cov: test/cov/report
	go tool cover -html=$(COVERAGE) -o=coverage.html
	make test/cov/open

# Test-pyramid overview and unit-vs-integration duplicate coverage audit.
# Deterministic: same commit + inputs yield identical data and contentHash.
test/overview:
	python3 scripts/test_overview.py

test/coverage-audit:
	python3 scripts/test_coverage_audit.py static

# Test output goes to $(COVERAGE).log (only failures are echoed) so the
# changed-lines table is the last thing printed. COV_REUSE=1 re-reads the
# existing profile without re-running the suite.
test/cov/diff:
ifndef COV_REUSE
	@pg_isready -q -h 127.0.0.1 || { echo "no Postgres on 127.0.0.1: DB-backed tests cannot run, changed-line coverage would be overstated (scripts/dev/sandbox_postgres.sh starts one)"; exit 1; }
	@TZ=UTC go test -p $(TEST_PACKAGES) -count=1 ./... -coverpkg=./common/api/...,./apps/... -covermode=set -coverprofile=$(COVERAGE).tmp > $(COVERAGE).log 2>&1 \
		|| { grep -v -e '^ok ' -e 'no test files' -e '^coverage:' $(COVERAGE).log; echo "tests failed (full log: $(COVERAGE).log)"; exit 1; }
	@$(MAKE) --no-print-directory test/cov/merge > /dev/null
	@$(MAKE) --no-print-directory test/db/clean
endif
	@./scripts/ci/diff_coverage.sh go $(COVERAGE)

test/cov/open:
	open ./coverage.html

test/cov/per-pkg:
	go test ./apps/todos/api \
		-coverpkg=./apps/todos/api/... \
		-covermode=set -count=1 -coverprofile=cov_todos_pkg.out
	go test ./apps/todos/api/... \
		-coverpkg=./apps/todos/api/... \
		-covermode=set -count=1 -coverprofile=cov_todos_internal.out
	go test ./apps/games/api \
		-coverpkg=./apps/games/api/... \
		-covermode=set -count=1 -coverprofile=cov_games_pkg.out
	go test ./apps/games/api/internal/... ./apps/games/api/inbound/... \
		-coverpkg=./apps/games/api/... \
		-covermode=set -count=1 -coverprofile=cov_games_internal.out
	go test ./apps/books/api \
		-coverpkg=./apps/books/api/... \
		-covermode=set -count=1 -coverprofile=cov_books_pkg.out
	go test ./apps/books/api/internal/... ./apps/books/api/inbound/... \
		-coverpkg=./apps/books/api/... \
		-covermode=set -count=1 -coverprofile=cov_books_internal.out
	go test ./apps/food/api/... \
		-coverpkg=./apps/food/api/... \
		-covermode=set -count=1 -coverprofile=cov_food_pkg.out
	go test ./common/api/app \
		-coverpkg=./common/api/app \
		-covermode=set -count=1 -coverprofile=cov_internal_app.out
	./scripts/ci/diff_coverage.sh merge \
		cov_todos_pkg.out cov_todos_internal.out \
		cov_games_pkg.out cov_games_internal.out \
		cov_books_pkg.out cov_books_internal.out \
		cov_food_pkg.out \
		cov_internal_app.out

# List targets with the comment above each.
help:
	@./scripts/dev/make_help.sh
.PHONY: help
