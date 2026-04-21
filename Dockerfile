# Build stage
FROM golang:1.26-alpine AS builder

WORKDIR /build

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

# Copy module files first (Docker layer caching)
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build optimized production binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w -extldflags=-static" \
    -o /brain .

# ─────────────────────────────────────────────
# Runtime stage — minimal image
# ─────────────────────────────────────────────
FROM scratch

# Copy SSL certificates (for HTTPS API calls)
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

# Copy timezone data
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

# Copy binary
COPY --from=builder /brain /brain

# Create data directory structure
# (Volume must be mounted at /data in production)

EXPOSE 8080

ENV PORT=8080
ENV MEMORY_DIR=/data/memory

ENTRYPOINT ["/brain"]
