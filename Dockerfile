# ---- Stage 1: Build ----
FROM golang:1.24-alpine AS builder

RUN apk add --no-cache gcc musl-dev

WORKDIR /build

# Copy dependency files first — cached unless go.mod/go.sum change
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build a statically linked binary with all optimizations
# -trimpath: reproducible builds, strips local paths from binary
# -ldflags: strip debug info (-s) and symbol table (-w) for smaller binary
# -p 4: parallel compilation jobs
ARG BUILD_VERSION=dev
RUN CGO_ENABLED=1 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w -X main.Version=${BUILD_VERSION}" \
    -p 4 \
    -o /build/app \
    .

# ---- Stage 2: Runtime ----
FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S appgroup \
    && adduser -S appuser -G appgroup

WORKDIR /app

COPY --from=builder /build/app .

RUN chown -R appuser:appgroup /app

USER appuser

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -qO- http://localhost:8080/health || exit 1

ENTRYPOINT ["./app"]
