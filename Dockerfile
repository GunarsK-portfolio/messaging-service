# Build stage
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS builder

ARG TARGETARCH

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build the binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build -ldflags="-w -s" -o worker ./cmd/worker

# Production stage
FROM alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf

# Security update - CACHE_BUST is set by CI to force fresh apk upgrade
ARG CACHE_BUST
RUN apk upgrade --no-cache && apk add --no-cache ca-certificates tzdata

# Create non-root user
RUN addgroup -g 1000 app && adduser -D -u 1000 -G app app

WORKDIR /app

# Copy binary from builder
COPY --from=builder /app/worker .

# Set ownership
RUN chown -R app:app /app

# Switch to non-root user
USER app

# No EXPOSE - worker has no HTTP server

# Basic healthcheck - verify process is running
# For queue workers, actual health is monitored via RabbitMQ connection and logs
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD pgrep -x worker || exit 1

# Run the binary
CMD ["./worker"]
