# A job sandbox has the flake's tools at this profile but not on PATH: append it
# (a `nix develop` shell still wins).
export PATH := $(PATH):/nix/var/nix/profiles/devshell/bin

test:
	go test ./...

# Most board rules are exercised by the api's tests, whose profile (make -C
# ../api test/cov/report) keeps wardkeep's blocks in coverage.out.wardkeep; merged here
# at the highest count per block.
test/cov/report:
	go test -count=1 ./... -covermode=set -coverprofile=coverage.out
	if [ -f ../api/coverage.out.wardkeep ]; then \
		cp coverage.out coverage.own; \
		echo "mode: set" > coverage.out; \
		{ tail -n +2 coverage.own; tail -n +2 ../api/coverage.out.wardkeep; } \
			| sort -t' ' -k1,1 -k3,3rn | awk '!seen[$$1]++' >> coverage.out; \
		rm coverage.own; \
	fi
	go tool cover -func=coverage.out | tail -1

test/cov/diff: test/cov/report
	../scripts/diff_coverage.sh go coverage.out

tools/lint:
	@../scripts/require_tools.sh golangci-lint

lint: tools/lint
	golangci-lint run

lint/fix: tools/lint
	golangci-lint run --fix

ui:
	cd ../web && npm run build:board

# The wardcase release whose base image jobs run in (wardcase-v<version> tags).
WARDCASE_VERSION ?= dev

# The downloadable app: one static binary with the board and engine inside, for
# Apple silicon, as dist/wardkeep-darwin-arm64.tar.gz. Run `make ui` first.
dist:
	mkdir -p dist
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath \
		-ldflags="-s -w -X tools.xdoubleu.com/wardkeep/local.ImageVersion=$(WARDCASE_VERSION)" \
		-o dist/wardkeep ./cmd/wardkeep
	tar -C dist -czf dist/wardkeep-darwin-arm64.tar.gz wardkeep

build:
	go build ./...

# The board RPCs the local app serves, generated apart from api/gen so the module
# never imports the api; the api does not import wardkeep/gen (one proto registry).
proto/generate:
	@../scripts/require_tools.sh buf protoc-gen-go protoc-gen-connect-go
	buf generate --template buf.gen.yaml

run:
	go run ./cmd/wardkeep
