# Multi-stage build: stage 1 compiles, stage 2 runs.
#
# Why multi-stage?
# The Go compiler and its cache are around 400MB. Your app binary is maybe 10MB.
# Without multi-stage, your production image ships the compiler — bloated and a
# larger attack surface (more software = more potential CVEs).
# With multi-stage, the final image contains ONLY the binary + a minimal OS.
# The compiler never touches production.
#
# CGO_ENABLED=0: compiles a statically-linked binary (no external .so dependencies).
# This means we can run it on scratch or alpine without worrying about libc versions.
#
# -ldflags="-w -s": strips debug info and symbol tables from the binary.
# Reduces binary size by ~30% with no runtime cost.

FROM golang:alpine AS builder

WORKDIR /app
# Copy go.mod and go.sum first, before the source code.
# Docker caches each instruction as a layer. If go.mod/go.sum haven't changed,
# Docker reuses the cached `go mod download` layer — no re-downloading 50MB of deps.
# If you copied all source first, any code change would invalidate the dep layer.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-w -s" -o /merchant-api ./cmd/server/

# Final image: Alpine Linux (~5MB) + our binary (~10MB) = ~15MB total image.
# Compare to a full Ubuntu-based Go image: ~800MB.
FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY --from=builder /merchant-api /merchant-api
EXPOSE 8081
CMD ["/merchant-api"]
