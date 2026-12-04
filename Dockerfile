# Dockerfile for RediGo - Redis Clone in Go
# Multi-stage build for small production image.

# Build stage
FROM golang:1.24-alpine AS builder
WORKDIR /app

# Install build dependencies (ca-certificates for TLS)
RUN apk add --no-cache ca-certificates git

# Copy module files first for layer caching
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build static binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o /redigo ./cmd/redigo-server

# Runtime stage
FROM alpine:3.20
WORKDIR /app

# Install ca-certificates for TLS
RUN apk add --no-cache ca-certificates tzdata

# Copy binary from builder
COPY --from=builder /redigo /redigo

# Create non-root user
RUN addgroup -g 1000 redigo && \
    adduser -D -G redigo -u 1000 redigo

# Create data directory
RUN mkdir -p /data && chown -R redigo:redigo /data

USER redigo

# Expose Redis port and metrics port
EXPOSE 6389 9091

# Default configuration via environment variables
ENV REDIGO_PORT=":6389"
ENV REDIGO_LOG_LEVEL="info"
ENV REDIGO_MAX_CLIENTS="10000"

VOLUME ["/data"]

ENTRYPOINT ["/redigo"]
