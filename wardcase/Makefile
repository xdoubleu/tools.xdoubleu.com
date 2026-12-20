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

lint/fix: tools/lint
	golangci-lint run --fix

# VERSION is the release whose base image (wardcase/Containerfile) this binary runs.
VERSION ?= dev

build:
	go build -ldflags "-X main.Version=$(VERSION)" -o bin/wardcase ./cmd/wardcase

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
