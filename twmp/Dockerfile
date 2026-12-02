# syntax=docker/dockerfile:1.6
# twmp, the turn-based multiplayer server. Built from the repository root
# (twmp imports twvault's packages), as its own Dokku app:
#
#	dokku builder-dockerfile:set twmp dockerfile-path twmp/Dockerfile
#	dokku app-json:set twmp appjson-path twmp/app.json

FROM golang:1.26-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /twmp ./twmp/cmd/twmp

# Runtime stage: just the one static binary.
FROM alpine:3.22

RUN apk add --no-cache ca-certificates && adduser -D -H twmp

COPY --from=builder /twmp /usr/local/bin/twmp

USER twmp
ENV PORT=8080 \
    TW_LOG=/dev/stdout

EXPOSE 8080

CMD ["twmp"]
