.PHONY: build build-all release-check test test-short test-cpu vet run web-site web-build web-serve seeds pgo

build:
	@mkdir -p bin
	go build -ldflags="-X main.version=dev-$(shell git rev-parse --short HEAD 2>/dev/null) -X main.commit=$(shell git rev-parse HEAD 2>/dev/null) -X main.date=$(shell date -u '+%Y-%m-%dT%H:%M:%SZ')" -o bin/twvault ./cmd/twvault

build-all: ## Snapshot build of all platforms into dist/ (needs goreleaser)
	goreleaser build --snapshot --clean

release-check: ## Validate .goreleaser.yaml
	goreleaser check

test:
	go test ./...

test-short:
	go test -short ./...

# Full CPU validation against the SingleStepTests 8088 suite (~650MB of
# fixtures). Point SST_DIR at a checkout of github.com/SingleStepTests/8088/v2.
test-cpu:
	SST_DIR=$(SST_DIR) go test -timeout 30m ./internal/cpu/

# Profile-guided optimisation: go build uses a main package's
# default.pgo by default. The profile is of rivals playing 1.03d, which
# is almost all emulator time, and makes the emulator about 11% faster.
# Rerun and commit after big changes to internal/cpu or internal/dos.
PGO_MAINS = cmd/twvault cmd/twweb-wasm twmp/cmd/twmp

pgo:
	cd twmp/internal/rivals && TWMP_RIVALS_BENCH=1 TWMP_RIVALS_N=5 \
		XDG_DATA_HOME=$$(mktemp -d) go test -count=1 -run TestBenchmarkRivals \
		-cpuprofile $(CURDIR)/default.pgo .
	for d in $(PGO_MAINS); do cp default.pgo $$d/default.pgo; done
	rm -f default.pgo twmp/internal/rivals/rivals.test

vet:
	test -z "$$(gofmt -l .)" && go vet ./...

# Registration codes in .env (TW_0X_KEY, TW_1X_KEY, TW_2X_NAME/TW_2X_KEY)
# add registered copies to the menu (e.g. twvault --mode 1.03d-reg).
run: build
	set -a; [ ! -f .env ] || . ./.env; set +a; ./bin/twvault --mode 1.03d

# Browser version: the engine as WebAssembly (cmd/twweb-wasm), embedded in
# the static file server (cmd/twweb) with the front end in web/static. The
# version and helper pages and the field guide's data are written from
# history/ by cmd/twsite (not committed; web-site alone rebuilds them).
WEB_STATIC = web/static
WEB_ADDR ?= :8080

web-site:
	go run ./cmd/twsite -history history -out $(WEB_STATIC)

web-build: web-site
	rm -f $(WEB_STATIC)/tw.wasm.gz $(WEB_STATIC)/tw.wasm.br
	cp -f "$$(go env GOROOT)/lib/wasm/wasm_exec.js" $(WEB_STATIC)/wasm_exec.js
	GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o $(WEB_STATIC)/tw.wasm ./cmd/twweb-wasm
	gzip -9 -k -f $(WEB_STATIC)/tw.wasm
	if command -v brotli >/dev/null; then brotli -q 11 -k -f $(WEB_STATIC)/tw.wasm; fi
	go build -o bin/twweb ./cmd/twweb

# Pre-made games for the browser: each version's first-run setup, run
# natively (where it is fast) into web/static/seeds, which web-build then
# embeds in cmd/twweb. Optional: without seeds the browser runs the setup
# itself. Committed: rerun and commit when the game archives or setup
# behaviour change.
SEEDS = $(WEB_STATIC)/seeds

seeds:
	rm -rf $(SEEDS)
	go run ./cmd/twseed -out $(SEEDS)

# Serves web/static from disk, so "make web-build" in another shell is
# picked up on the next page load.
web-serve: web-build
	./bin/twweb -addr $(WEB_ADDR) -dir $(WEB_STATIC)
