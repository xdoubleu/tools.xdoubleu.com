# promtool check and unit tests of infra/prometheus-rules. Needs promtool or Docker.
lint/prometheus-rules:
	./scripts/lint_prometheus_rules.sh

# Pre-merge gate: infra-apply wouldn't fail on a malformed prometheus.yml.
lint/infra:
	./scripts/lint_infra.sh

# Describe each app's API in its openapi.yaml, and make the web's types from that.
# Needs a test database. api-test and web-lint fail when one is behind.
openapi:
	UPDATE_OPENAPI=1 go test -count=1 -p 1 -run '^TestDescription$$' ./apps/...
	npm run generate:api -w platform/web

lint/pocket-id:
	tofu -chdir=infra/pocket-id fmt -check -diff
	tofu -chdir=infra/pocket-id init -backend=false -input=false >/dev/null
	tofu -chdir=infra/pocket-id validate
	./scripts/plan_pocket_id.sh

# Fail on leftover merge-conflict markers in any tracked file.
lint/conflict-markers:
	@! git grep -n -E '^(<{7} |>{7} )' -- .

# Check the workflows: syntax, expressions, runner names. Settings: .github/actionlint.yaml.
lint/workflows:
	actionlint

# Build the flake's dev shell: the toolchain CI and the job image share.
flake/build:
	nix develop .# --command true

# Fail when a script lost its executable bit.
lint/script-modes:
	./scripts/lint_script_modes.sh

# Exercise the deploy job's scripts against a stubbed GitHub, Kamal and host.
lint/deploy-version:
	./scripts/test_resolve_deploy_version.sh
	./scripts/test_update_kamal_proxy.sh

# The Mac sandbox probe needs macOS 26 and `container`; CI only parses it.
lint/sandbox-probe:
	bash -n scripts/factory_sandbox_probe.sh
	bash -n scripts/factory_finish.sh

# Factory-job finish step: gates for the changed modules, prints the Checks: line.
factory/finish:
	./scripts/factory_finish.sh $(BASE)

# Line budgets for agent instruction files, skills and decision docs, and backticked
# repo paths that must exist: the xdoubleu/skills doc-budgets plugin at a
# pinned commit, on its built-in defaults (no repo config). A factory job fetches
# it through the egress proxy. Set DOC_BUDGETS_DIR to a plugin checkout to run
# offline.
# renovate: datasource=git-refs depName=https://github.com/xdoubleu/skills
DOC_BUDGETS_VERSION ?= f5fdc75cdaa97587711c6dec0e323e9a5c71106a
DOC_BUDGETS_DIR ?= $(or $(XDG_CACHE_HOME),$(HOME)/.cache)/doc-budgets/$(DOC_BUDGETS_VERSION)
lint/docs:
	@test -x "$(DOC_BUDGETS_DIR)/scripts/lint_docs.sh" || \
		./scripts/fetch_doc_budgets.sh $(DOC_BUDGETS_VERSION) "$(DOC_BUDGETS_DIR)"
	"$(DOC_BUDGETS_DIR)/scripts/lint_docs.sh"
	"$(DOC_BUDGETS_DIR)/scripts/lint_doc_paths.sh"

# Exercise scripts/fetch_doc_budgets.sh against a fake proxy, and the
# changed-area rules against a synthetic repo.
lint/docs/test:
	./scripts/test_mutation_diff.sh
	./scripts/test_fetch_doc_budgets.sh
	./scripts/test_ci_changes.sh
	./scripts/test_dod_config.sh

# Everything ci-pass aggregates, selected by the path filter vs origin/main.
# One line per check; JSON summary at $CI_REPORT. CI_ALL=1 ignores the diff.
ci:
	./scripts/ci.sh $(BASE)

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

# Apply every migration (cmd/api's TestMain does it; idempotent). Test targets
# depend on it: other packages fail with 42P01 on an unmigrated database. With
# no Postgres up, it tries a throwaway local one (scripts/sandbox_postgres.sh).
db/migrate:
	@pg_isready -q -h 127.0.0.1 || ./scripts/sandbox_postgres.sh >&2 || true
	TEST_DB_TEMPLATE=1 TZ=UTC go test -count=1 ./cmd/api -run TestApplyMigrations_LockTimeout

# Every run migrates its own template database and every test package copies it
# (platform/api/testhelper/worktree_db.go); this drops this run's template and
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
	@./scripts/require_tools.sh golangci-lint gci gosec golines

tools/lint/golines:
	@./scripts/require_tools.sh golines

tools/lint/sql:
	@./scripts/require_tools.sh sqlfluff

tools/lint/sqlc:
	@./scripts/require_tools.sh sqlc

tools/proto:
	@./scripts/require_tools.sh buf

# For environments that can't reach buf.build; the plugins must match
# buf.gen.yaml's pins (make lint/proto-local-versions).
tools/proto/local: tools/proto
	@./scripts/require_tools.sh protoc-gen-go protoc-gen-connect-go

tools/mutation:
	@./scripts/require_tools.sh gremlins

tools/vuln:
	@./scripts/require_tools.sh govulncheck

tools/arch:
	@./scripts/require_tools.sh godepgraph

tools/lint: tools/lint/go tools/lint/sql

tools: tools/lint tools/proto

# Where the Go code lives: the root also holds the web app and other modules.
GO_DIRS = apps cmd kit platform
# An app's own code: its folder, and its program when it has one.
APP_DIRS = $(patsubst %/,%,$(wildcard apps/$(a)/api/ cmd/$(a)/))
APP_PACKAGES = $(addprefix ./,$(addsuffix /...,$(APP_DIRS)))

# --tab-len 1 matches lll, which counts a tab as one column.
GOLINES = golines -m 88 --tab-len 1 --ignore-generated

lint/sql: tools/lint/sql
	sqlfluff lint --dialect postgres $(GO_DIRS)

lint/proto: tools/proto
	buf lint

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
# app=<name> (apps/<name>) | global
migration/new:
	@test -n "$(app)" -a -n "$(name)" || { echo "usage: make migration/new app=<app> name=<name>"; exit 1; }
	@case "$(app)" in \
		global) dir=cmd/api/migrations ;; \
		*) dir=apps/$(app)/migrations; [ -d apps/$(app)/api ] && dir=apps/$(app)/api/migrations ;; \
	esac; \
	test -d "$$dir" || { echo "no migrations dir $$dir"; exit 1; }; \
	f="$$dir/$$(date -u +%Y%m%d%H%M%S)_$(name).sql"; \
	printf -- '-- +goose Up\n\n-- +goose Down\n' > "$$f"; echo "$$f"

lint/migrations:
	./scripts/test_check_migration_versions.sh
	./scripts/check_migration_versions.sh
	sqlfluff lint --dialect postgres apps/*/api/migrations

lint/kamal-secrets:
	./scripts/check_kamal_secrets.sh

lint/cross-schema:
	./scripts/test_check_cross_schema.sh
	./scripts/check_cross_schema.sh

lint/scalar-subqueries:
	./scripts/test_check_scalar_subqueries.sh
	./scripts/check_scalar_subqueries.sh

# bare `go` statements under apps/ (use Base.Background.Go)
lint/goroutines:
	./scripts/test_check_goroutines.sh
	./scripts/check_goroutines.sh

# One struct per file. The list is the packages that already comply; add each one
# as it is fixed.
ONE_STRUCT_DIRS = $(addprefix apps/factory/api/internal/,\
	alerting ciagreement jobaccounts joblog routines slacktext)

lint/one-struct:
	go test ./tools/onestruct
	go run ./tools/onestruct $(ONE_STRUCT_DIRS) tools/onestruct

# wide TEXT columns read outside a marked single-row read
lint/wide-text:
	./scripts/test_check_wide_text.sh
	./scripts/check_wide_text.sh

lint/proto-local-versions:
	./scripts/check_proto_local_versions.sh

# Mermaid package-dependency diagram of this module's own packages (gen/
# excluded). Diagnostic only; output is not committed.
arch/diagram: tools/arch
	godepgraph -format mermaid -s -novendor \
		-onlyprefixes tools.xdoubleu.com \
		-ignoreprefixes tools.xdoubleu.com/gen \
		tools.xdoubleu.com/cmd/api > package-graph.mmd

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
	golangci-lint run ./cmd/... ./kit/... ./platform/... ./infra/services/gateway/... ./tools/...
	$(MAKE) lint/golines GO_DIRS="cmd kit platform"
	$(MAKE) lint/sql GO_DIRS="cmd kit platform"
	$(MAKE) lint/repo

# Lint the changed areas using the same selection as CI (no tests or builds).
lint/preflight:
	./scripts/lint_preflight.sh $(BASE)

lint/repo:
	$(MAKE) lint/proto
	$(MAKE) lint/migrations
	$(MAKE) lint/kamal-secrets
	$(MAKE) lint/cross-schema
	$(MAKE) lint/scalar-subqueries
	$(MAKE) lint/goroutines
	$(MAKE) lint/wide-text
	$(MAKE) lint/one-struct
	$(MAKE) lint/proto-local-versions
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
	make lint/proto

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

proto/generate: tools/proto
	buf generate

# Same output as proto/generate, using local plugins instead of buf.build.
proto/generate/local: tools/proto/local
	buf generate --template buf.gen.local.yaml

# Mirrors CI's proto-staleness check. Compares gen/ before and after
# regenerating, so freshly generated but uncommitted stubs pass.
proto/check: tools/proto
	@before=$$(find gen -type f | sort | xargs sha256sum); \
	buf generate; \
	after=$$(find gen -type f | sort | xargs sha256sum); \
	[ "$$before" = "$$after" ] || { echo "gen/ is out of date — run 'make proto/generate' and 'npm run generate' (web), then commit the results." >&2; exit 1; }

# proto/check with local plugins, for sandboxes that can't reach buf.build.
proto/check/local: tools/proto/local
	@before=$$(find gen -type f | sort | xargs sha256sum); \
	buf generate --template buf.gen.local.yaml; \
	after=$$(find gen -type f | sort | xargs sha256sum); \
	[ "$$before" = "$$after" ] || { echo "gen/ is out of date — run 'make proto/generate' and 'npm run generate' (web), then commit the results." >&2; exit 1; }

build:
	go build -o=./bin/api ./cmd/api

run:
	go run ./cmd/api

debug:
	dlv debug --headless --listen=:2345 --api-version=2 --accept-multiclient ./cmd/api

# TZ=UTC: tests assert UTC timestamps (movies watch dates) while pgx scans
# TIMESTAMPTZ into time.Local; CI hosts are UTC, so pin it locally too.
test: db/migrate
	TZ=UTC go test -count=1 -p $(TEST_PACKAGES) ./...
	@$(MAKE) --no-print-directory test/db/clean

test/v: db/migrate
	TZ=UTC go test -p 1 ./... -v
	@$(MAKE) --no-print-directory test/db/clean

# Every read of an app on production-shaped data (one PR on several tasks, ...):
# fails on any error. The seed lives in apps/factory/api/internal/messyseed.
test/reads: db/migrate
	TZ=UTC go test -count=1 -run TestMessyReads ./apps/factory/api
	@$(MAKE) --no-print-directory test/db/clean

test/race: db/migrate
	TZ=UTC go test -p 1 ./... -race -v
	@$(MAKE) --no-print-directory test/db/clean

# Converts PDFs in testdata/pdf.local/ (gitignored) to EPUB for manual review.
pdf/check:
	go test ./apps/books/api/internal/services/... -run TestPDFCheck -v -count=1

test/pprof: db/migrate
	TZ=UTC go test -p 1 ./... -cpuprofile cpu.prof -memprofile mem.prof -bench ./cmd/api
	@$(MAKE) --no-print-directory test/db/clean

# Runs gremlins on Go packages changed vs origin/main (one invocation per
# package); --diff further scopes mutants to changed lines. gremlins matches
# `git diff` paths to package-relative mutant paths, so it runs from the
# package dir with diff.relative (and diff.context=0: it undercounts
# multi-block hunks); check_mutation_report_go.py fails if a changed line's
# mutant is still SKIPPED and lists NOT COVERED ones. Serial because test packages share Postgres
# schemas. .gremlins.yaml excludes gen/ and *_mock.go.
test/mutation/diff: tools/mutation
	@pkgs=$$(python3 tools/diff_packages_go.py) || exit 1; \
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
			python3 tools/check_mutation_report_go.py "$$pkg" "$$report" || status=1; \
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
test/cov/report: db/migrate
	TZ=UTC go test -p $(TEST_PACKAGES) -count=1 ./... -coverpkg=./cmd/api,./kit/...,./platform/...,./apps/... -covermode=set -coverprofile=$(COVERAGE).tmp
	$(MAKE) test/cov/merge
	$(MAKE) test/db/clean

# Each app's tests cover that app's changed lines, the shared tests the rest.
test/cov/apps: db/migrate
	TZ=UTC go test -p $(TEST_PACKAGES) -count=1 $(foreach a,$(APPS),$(APP_PACKAGES)) -coverpkg=$(subst $(space),$(comma),$(strip $(foreach a,$(APPS),./apps/$(a)/...))) -covermode=set -coverprofile=$(COVERAGE).tmp
	$(MAKE) test/cov/merge
	$(MAKE) test/db/clean
	./scripts/diff_coverage.sh go $(foreach a,$(APPS),--include 'apps/$(a)/**') $(COVERAGE)

test/cov/shared: db/migrate
	TZ=UTC go test -p $(TEST_PACKAGES) -count=1 $$(go list ./... | grep -v '^tools.xdoubleu.com/apps/') -coverpkg=./cmd/api,./kit/...,./platform/... -covermode=set -coverprofile=$(COVERAGE).tmp
	$(MAKE) test/cov/merge
	$(MAKE) test/db/clean
	./scripts/diff_coverage.sh go --exclude 'apps/**' $(COVERAGE)

test/cov/merge:
	cat $(COVERAGE).tmp | grep -v "_mock.go" | grep -v "/gen/" > $(COVERAGE).filtered
	echo "mode: set" > $(COVERAGE)
	# -coverpkg makes other binaries emit count=0 duplicates of a block; keep the
	# highest count per block.
	tail -n +2 $(COVERAGE).filtered | sort -t' ' -k1,1 -k3,3rn | awk '!seen[$$1]++' >> $(COVERAGE)

test/cov: test/cov/report
	go tool cover -html=$(COVERAGE) -o=coverage.html
	make test/cov/open

# Test output goes to $(COVERAGE).log (only failures are echoed) so the
# changed-lines table is the last thing printed. COV_REUSE=1 re-reads the
# existing profile without re-running the suite.
test/cov/diff:
ifndef COV_REUSE
	@pg_isready -q -h 127.0.0.1 || { echo "no Postgres on 127.0.0.1: DB-backed tests cannot run, changed-line coverage would be overstated (scripts/sandbox_postgres.sh starts one)"; exit 1; }
	@$(MAKE) --no-print-directory db/migrate > /dev/null
	@TZ=UTC go test -p $(TEST_PACKAGES) -count=1 ./... -coverpkg=./cmd/api,./kit/...,./platform/...,./apps/... -covermode=set -coverprofile=$(COVERAGE).tmp > $(COVERAGE).log 2>&1 \
		|| { grep -v -e '^ok ' -e 'no test files' -e '^coverage:' $(COVERAGE).log; echo "tests failed (full log: $(COVERAGE).log)"; exit 1; }
	@$(MAKE) --no-print-directory test/cov/merge > /dev/null
	@$(MAKE) --no-print-directory test/db/clean
endif
	@./scripts/diff_coverage.sh go $(COVERAGE)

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
	go test ./cmd/api \
		-coverpkg=./cmd/api,./kit/...,./platform/... \
		-covermode=set -count=1 -coverprofile=cov_api_pkg.out
	go test ./platform/api/app \
		-coverpkg=./platform/api/app \
		-covermode=set -count=1 -coverprofile=cov_internal_app.out
	./scripts/diff_coverage.sh merge \
		cov_todos_pkg.out cov_todos_internal.out \
		cov_games_pkg.out cov_games_internal.out \
		cov_books_pkg.out cov_books_internal.out \
		cov_food_pkg.out \
		cov_api_pkg.out \
		cov_internal_app.out

# List targets with the comment above each.
help:
	@./scripts/make_help.sh
.PHONY: help
