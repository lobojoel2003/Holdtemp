# syntax=docker/dockerfile:1
# Multi-arch image: Go cross-compiles on the build machine (no emulation),
# the result runs as a non-root user on a distroless base.

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT
ARG VERSION=dev
ARG COMMIT=""
ARG DATE=""
ARG BUILD=0
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} \
    go build -trimpath -ldflags "-s -w \
      -X github.com/lobojoel2003/holdtemp/internal/version.Version=${VERSION} \
      -X github.com/lobojoel2003/holdtemp/internal/version.Commit=${COMMIT} \
      -X github.com/lobojoel2003/holdtemp/internal/version.Date=${DATE} \
      -X github.com/lobojoel2003/holdtemp/internal/version.Build=${BUILD}" \
      -o /out/holdtemp ./cmd/holdtemp && \
    mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
ARG VERSION=dev
LABEL org.opencontainers.image.title="Holdtemp" \
      org.opencontainers.image.description="Cooler and cooling logs from cheap sensors for small kitchens" \
      org.opencontainers.image.source="https://github.com/lobojoel2003/Holdtemp" \
      org.opencontainers.image.licenses="AGPL-3.0-or-later" \
      org.opencontainers.image.version="${VERSION}"
COPY --from=build /out/holdtemp /usr/bin/holdtemp
COPY --from=build --chown=nonroot:nonroot /out/data /data
WORKDIR /data
# Put holdtemp.yaml in /data (or set HOLDTEMP_CONFIG); the database is /data/holdtemp.db.
VOLUME ["/data"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 CMD ["/usr/bin/holdtemp", "healthcheck"]
ENTRYPOINT ["/usr/bin/holdtemp"]
CMD ["serve"]
