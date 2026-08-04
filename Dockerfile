### Multi-stage build: builder (Go 1.25) -> distroless runtime

FROM --platform=${TARGETPLATFORM} golang:1.25-bookworm AS builder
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

# Collect runtime shared libraries required by the binary into /out/libs so
# the final (distroless) image can include them. We resolve actual file
# paths via ldd and copy those files. Also fall back to common locations.
RUN mkdir -p /out/libs \
    && set -eux; \
    # find shared libs referenced by the binary and copy them
    if command -v ldd >/dev/null 2>&1; then \
        for lib in $(ldd /out/itron-go-mqtt | awk '/=>/ {print $3}'); do \
            if [ -n "$lib" ] && [ -e "$lib" ]; then cp -L "$lib" /out/libs/; fi; \
        done; \
    fi; \
    # fallbacks: copy common libssl/libcrypto locations if present
    (cp -v /usr/lib/*/libssl.so* /out/libs/ 2>/dev/null || true) && \
    (cp -v /usr/lib/*/libcrypto.so* /out/libs/ 2>/dev/null || true) || true; \
    (cp -v /lib/*/libssl.so* /out/libs/ 2>/dev/null || true) && \
    (cp -v /lib/*/libcrypto.so* /out/libs/ 2>/dev/null || true) || true

### Final image: distroless C++ runtime for smaller attack surface
FROM gcr.io/distroless/cc

# Copy binary
COPY --from=builder /out/itron-go-mqtt /itron-go-mqtt

# Copy any discovered libs from builder into the final image (if present)
COPY --from=builder /out/libs/ /usr/lib/

# Endpoint definitions are loaded at runtime via the relative path
# "configs/<file>.yaml", so they must sit under the working dir.
COPY --from=builder /src/configs/ /configs/

# Default working dir
WORKDIR /

ENTRYPOINT ["/itron-go-mqtt"]