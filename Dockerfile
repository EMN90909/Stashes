# syntax=docker/dockerfile:1.7

FROM node:22-bookworm-slim AS neon-storage-build
WORKDIR /app
COPY neon.ts ./neon.ts
COPY scripts/neon-storage-smoke.mjs ./scripts/neon-storage-smoke.mjs
COPY scripts/render-neon-storage-build.sh ./scripts/render-neon-storage-build.sh
RUN chmod +x ./scripts/render-neon-storage-build.sh
RUN --mount=type=secret,id=neon_api_key,dst=/run/secrets/neon_api_key,required=false \
    ./scripts/render-neon-storage-build.sh

FROM ubuntu:24.04 AS auth-view
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl python3 libstdc++6 && rm -rf /var/lib/apt/lists/*
WORKDIR /app
RUN curl -fsSL --retry 3 https://github.com/EMN90909/Noqeri/releases/download/v0.1.5.6/noqeri-sdk-v0.1.5.6-linux-x86_64.tar.gz -o /tmp/sdk.tar.gz && \
    echo '3ad7073a7fd99c2263706b5847cddb25cd20efc78739c5f06eb6e20b3e659b13  /tmp/sdk.tar.gz' | sha256sum -c - && \
    mkdir /opt/noqeri && tar -xzf /tmp/sdk.tar.gz -C /opt/noqeri && rm /tmp/sdk.tar.gz
COPY web ./web
COPY scripts/build_auth.py ./scripts/build_auth.py
RUN compiler="$(find /opt/noqeri -type f -name noqeri-web -print -quit)" && test -x "$compiler" && python3 scripts/build_auth.py "$compiler"

FROM golang:1.22-bookworm AS build
WORKDIR /app
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN go mod tidy
RUN go test ./...
RUN go build -o /usr/local/bin/stashes ./cmd/stashes

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates git && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /usr/local/bin/stashes /usr/local/bin/stashes
COPY --from=auth-view /app/web ./web
COPY migrations ./migrations
ENV PORT=8080 STASHES_DATA_DIR=/app/data STASHES_WEB_DIR=/app/web
EXPOSE 8080
CMD ["stashes"]
