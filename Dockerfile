# syntax=docker/dockerfile:1.6
# ^^ enables RUN --mount=type=cache for the Go caches.
#
# The browser version of tw (cmd/twweb): a static file server for a site
# whose games run entirely in the visitor's browser as WebAssembly. The
# server never runs game code.

# Build stage. GOCACHE/GOMODCACHE are cache-mounted so incremental builds
# don't re-download modules or recompile unchanged packages.
FROM golang:1.26-alpine AS builder

# make drives the build; gzip and brotli precompress tw.wasm.
RUN apk add --no-cache make gzip brotli

WORKDIR /app

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

# seeds runs every version's first-run setup (e.g. BIGBANG) natively in
# the emulator and packages the results as web/static/seeds, so browsers
# start a game straight away instead of running setup as WebAssembly. Each
# build makes new (random) universes. web-build compiles the engine to
# web/static/tw.wasm (plus .gz/.br) and copies the toolchain's
# wasm_exec.js next to it; the server below embeds web/static (seeds
# included) and the original game archives.
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    make seeds web-build && \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /twweb ./cmd/twweb

# Runtime stage: just the one static binary.
FROM alpine:3.22

RUN apk add --no-cache ca-certificates && adduser -D -H twweb

COPY --from=builder /twweb /usr/local/bin/twweb

USER twweb
ENV PORT=8080 \
    TW_LOG=/dev/stdout

EXPOSE 8080

CMD ["twweb"]
