# syntax=docker/dockerfile:1
#
# YourSpotify-extended image (app only; PostgreSQL is external).
# Build: docker buildx build --platform linux/amd64 -f deploy/docker/Dockerfile -t yourspotify-extended .

ARG GO_VERSION=1.26
ARG NODE_VERSION=22

# --- Frontend build ------------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:${NODE_VERSION}-trixie-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# --- Go build (pure Go, cross-compiled on the build platform) -------------------
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-trixie AS build
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
    -ldflags="-s -w -X yourspotify-extended/internal/httpapi.Version=${VERSION}" -o /out/app ./cmd/app

# --- Runtime ---------------------------------------------------------------------
FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends tini ca-certificates tzdata \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/app /usr/local/bin/app
# /tmp/imports: uploaded Spotify data exports until the import is done.
# Owner 99:100 = nobody:users, the Unraid default.
RUN mkdir -p /tmp/imports && chown 99:100 /tmp/imports
ENV HTTP_ADDR=:8080 IMPORT_DIR=/tmp/imports
EXPOSE 8080
USER 99:100
HEALTHCHECK --interval=30s --timeout=10s --start-period=30s --retries=3 CMD ["/usr/local/bin/app", "healthcheck"]
STOPSIGNAL SIGTERM
ENTRYPOINT ["/usr/bin/tini", "--", "/usr/local/bin/app"]
CMD ["serve"]
