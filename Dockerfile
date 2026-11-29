# syntax=docker/dockerfile:1
FROM golang:1.26-alpine3.23 AS builder

# go-sqlite3 compiles the bundled SQLite C source through CGO.
RUN apk add --no-cache build-base
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY templates/ ./templates/
COPY static/ ./static/
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /out/warung .

FROM alpine:3.23 AS runtime
RUN apk add --no-cache ca-certificates \
    && addgroup -S -g 10001 warung \
    && adduser -S -D -H -u 10001 -G warung warung \
    && mkdir -p /app /data \
    && chown warung:warung /data
WORKDIR /app
COPY --from=builder /out/warung /app/warung
ENV ADDR=0.0.0.0:8080 \
    DB_PATH=/data/warung.db
USER warung:warung
EXPOSE 8080
VOLUME ["/data"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD wget --spider -q http://127.0.0.1:8080/login || exit 1
ENTRYPOINT ["/app/warung"]
