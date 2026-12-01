# syntax=docker/dockerfile:1
# Multi-arch image: build stages run on the builder's platform and
# cross-compile; only the final stage is per-target.

FROM --platform=$BUILDPLATFORM oven/bun:1.4.4 AS web
WORKDIR /src/web
COPY web/package.json web/bun.lock ./
RUN bun install --frozen-lockfile
COPY web/ ./
RUN bun run build

FROM --platform=$BUILDPLATFORM golang:1.27.4 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/build/app ./web/build/app
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/pigeonbox ./cmd/pigeonbox \
 && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/pigeonbox /pigeonbox
# Owned by nonroot (65532) so a fresh named volume is writable.
COPY --from=build --chown=65532:65532 /out/data /data
ENV PIGEONBOX_DATA_DIR=/data \
    PIGEONBOX_HTTP_ADDR=:8025 \
    PIGEONBOX_SMTP_ADDR=:1025
VOLUME /data
EXPOSE 8025 1025
USER nonroot:nonroot
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/pigeonbox", "healthcheck"]
ENTRYPOINT ["/pigeonbox"]
CMD ["serve"]
