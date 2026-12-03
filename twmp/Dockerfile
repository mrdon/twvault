# syntax=docker/dockerfile:1.6
# twmp, the turn-based multiplayer server. Built from the repository root
# (twmp imports twvault's packages), as its own Dokku app:
#
#	dokku builder-dockerfile:set twkelvin dockerfile-path twmp/Dockerfile
#	dokku app-json:set twkelvin appjson-path twmp/app.json
#	dokku storage:ensure-directory twkelvin
#	dokku storage:mount twkelvin /var/lib/dokku/data/storage/twkelvin:/data
#	dokku postgres:link twkelvin-db twkelvin
#
# Templates, static files and migrations are embedded in the binary;
# migrations run at start-up, before the health check can pass.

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

# uid 32767 is the owner "dokku storage:ensure-directory" gives volumes by
# default, so the mounted /data is writable without extra setup.
RUN apk add --no-cache ca-certificates && \
    addgroup -g 32767 twmp && adduser -D -H -u 32767 -G twmp twmp && \
    mkdir /data && chown twmp:twmp /data

COPY --from=builder /twmp /usr/local/bin/twmp

USER twmp
ENV PORT=8080 \
    TW_LOG=/dev/stdout \
    TWMP_DATA=/data

EXPOSE 8080

CMD ["twmp"]
