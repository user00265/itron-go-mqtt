### Multi-stage build: builder (Go 1.25) -> distroless runtime

FROM --platform=$BUILDPLATFORM golang:1.25-bookworm AS builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src

# Install OpenSSL development libraries for CGO/OpenSSL build
RUN apt-get update && apt-get install -y --no-install-recommends \
    libssl-dev \
    pkg-config \
    && rm -rf /var/lib/apt/lists/*

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build the static-ish binary. Note: OpenSSL commonly links dynamically; we build normally and copy required libs below.
RUN CGO_ENABLED=1 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} go build -ldflags='-s -w' -o /out/itron-go-mqtt ./

### Final image: distroless C++ runtime for smaller attack surface
FROM --platform=${TARGETPLATFORM} gcr.io/distroless/cc

# Copy binary
COPY --from=builder /out/itron-go-mqtt /itron-go-mqtt

# Attempt to copy common libssl/libcrypto locations from builder to final image.
COPY --from=builder /usr/lib/*/libssl.so* /usr/lib/ || true
COPY --from=builder /usr/lib/*/libcrypto.so* /usr/lib/ || true

# Default working dir
WORKDIR /

ENTRYPOINT ["/itron-go-mqtt"]