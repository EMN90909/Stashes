FROM golang:1.22-bookworm AS build
WORKDIR /app
COPY go.mod ./
COPY go.sum ./
COPY cmd ./cmd
COPY internal ./internal
RUN go mod tidy
RUN go build -o /usr/local/bin/stashes ./cmd/stashes

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates git && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /usr/local/bin/stashes /usr/local/bin/stashes
COPY web ./web
COPY migrations ./migrations
ENV PORT=8080 STASHES_DATA_DIR=/app/data STASHES_WEB_DIR=/app/web
EXPOSE 8080
CMD ["stashes"]
