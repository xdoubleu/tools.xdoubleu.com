# promtool check and unit tests of infra/prometheus-rules. Needs promtool or Docker.
lint/prometheus-rules:
	./scripts/lint_prometheus_rules.sh

# Pre-merge gate: infra-apply wouldn't fail on a malformed prometheus.yml.
lint/infra:
	./scripts/lint_infra.sh

# Fail on leftover merge-conflict markers in any tracked file.
lint/conflict-markers:
	./scripts/lint_conflict_markers.sh

# Fail if any workflow YAML doesn't parse.
lint/workflows:
	./scripts/lint_workflows.sh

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

# Exercise scripts/check_feature_gate.sh against a synthetic repo, and
# scripts/fetch_doc_budgets.sh against a fake proxy.
lint/docs/test:
	./scripts/test_check_feature_gate.sh
	./scripts/test_mutation_diff.sh
	./scripts/test_fetch_doc_budgets.sh
	./scripts/test_ci_changes.sh

# Everything ci-pass aggregates, selected by the path filter vs origin/main.
# One line per check; JSON summary at $CI_REPORT. CI_ALL=1 ignores the diff.
ci:
	./scripts/ci.sh $(BASE)
