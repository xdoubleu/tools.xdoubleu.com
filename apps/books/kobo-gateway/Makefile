# A job sandbox has the flake's tools at this profile but not on PATH: append it
# (a `nix develop` shell still wins).
export PATH := $(PATH):/nix/var/nix/profiles/devshell/bin

RELEASE ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
BUILD ?= $(shell git rev-list --count HEAD 2>/dev/null || echo 1)
VERSION ?= $(BUILD)
UPDATE_PUBLIC_KEY ?=
SPARKLE_TOOLS_DIR ?=

tools/sparkle:
	./scripts/fetch-sparkle.sh

test: tools/sparkle
	swift test

build: tools/sparkle
	swift build -c release

dist: build
	RELEASE=$(RELEASE) BUILD=$(BUILD) VERSION=$(VERSION) \
		UPDATE_PUBLIC_KEY=$(UPDATE_PUBLIC_KEY) SPARKLE_TOOLS_DIR=$(SPARKLE_TOOLS_DIR) \
		./scripts/package.sh

# List targets with the comment above each.
help:
	@../../../scripts/dev/make_help.sh
.PHONY: help
