# A job sandbox has the flake's tools at this profile but not on PATH: append it
# (a `nix develop` shell still wins).
export PATH := $(PATH):/nix/var/nix/profiles/devshell/bin

test:
	go test ./...

test/cov/report:
	go test ./... -covermode=set -coverprofile=coverage.out
	go tool cover -func=coverage.out | tail -1

test/cov/diff:
	go test ./... -covermode=set -coverprofile=coverage.out
	../scripts/diff_coverage.sh go coverage.out

tools/lint:
	@../scripts/require_tools.sh golangci-lint

lint: tools/lint
	golangci-lint run

# CI lints on macOS; syscall field types differ per OS, so nolint directives can be unused there.
lint/darwin: tools/lint
	GOOS=darwin CGO_ENABLED=0 golangci-lint run

lint/fix: tools/lint
	golangci-lint run --fix

# VERSION is the release whose base image (wardcase/Containerfile) this binary runs.
VERSION ?= dev
# The wardcase release whose base image jobs run in (wardcase-v<version> tags).
WARDCASE_VERSION ?= dev
RELEASE ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)

build:
	go build -ldflags "-X main.Version=$(VERSION)" -o bin/wardcase ./cmd/wardcase

# The wardcase CLI of the same release, embedded in the runner (cmd/factory-runner/
# wardcase_bundle.go) so a self-update ships both and a `wardcase --version` matches.
bundle/wardcase:
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath \
		-ldflags="-w -s -X main.Version=$(WARDCASE_VERSION)" \
		-o cmd/factory-runner/embedded/wardcase ./cmd/wardcase

# The Mac runner. CGO_ENABLED=1 fails a cgo-less build rather than shipping the
# no-menu-bar stub.
build/runner: bundle/wardcase
	CGO_ENABLED=1 go build -ldflags="-w -s -X main.Release=$(RELEASE) -X main.WardcaseVersion=$(WARDCASE_VERSION) -X main.UpdatePublicKey=$(UPDATE_PUBLIC_KEY)" \
		-o=./bin/factory-runner-darwin-arm64 ./cmd/factory-runner

# Packages FactoryRunner.app + the drag-to-Applications .dmg plus the raw binary
# into ./dist/.  (macOS only: sips/iconutil/hdiutil.)
dist: build/runner
	../scripts/check_darwin_linkage.sh ./bin/factory-runner-darwin-arm64
	RELEASE=$(RELEASE) ./cmd/factory-runner/assets/package.sh

image:
	container build -t ghcr.io/xdoubleu/wardcase:dev -f Containerfile ..

# Timing-flake check: repeated, on one and four CPUs (-cpu 1 and 4).
test/flaky:
	go test -count=3 -cpu 1,4 ./internal/runner/ ./cmd/factory-runner/

tools/mutation:
	@../scripts/require_tools.sh gremlins

# Mirrors api/'s target: gremlins on Go packages changed vs origin/main, mutants
# scoped to changed lines; fails if a changed line's mutant is SKIPPED.
test/mutation/diff: tools/mutation
	@pkgs=$$(python3 ../tools/diff_packages_go.py) || exit 1; \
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
			python3 ../tools/check_mutation_report_go.py "$$pkg" "$$report" || status=1; \
		done; \
		rm -f "$$report"; \
		exit $$status; \
	fi

# CI also runs macOS: type-check and compile every package and its tests for
# darwin (no cgo), so build-tag and API breaks surface without a Mac.
check/darwin:
	GOOS=darwin CGO_ENABLED=0 go vet ./...
	@for p in $$(GOOS=darwin CGO_ENABLED=0 go list ./...); do \
		GOOS=darwin CGO_ENABLED=0 go test -c -o /dev/null $$p || exit 1; \
	done

# List targets with the comment above each.
help:
	@../scripts/make_help.sh
.PHONY: help
