# The first two stages run on the machine that builds, which is much faster than
# emulating the one the image is for.
FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY --from=web /src/internal/web/dist/ internal/web/dist/
# Down here, so that a new version does not download everything again.
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X linklet/internal/server.Version=$VERSION" -o /linklet ./cmd/linklet

# Only the program, and the certificates to download the blocklists.
FROM scratch
LABEL org.opencontainers.image.licenses="AGPL-3.0-only"
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /linklet /linklet
# config.toml and linklet.db are looked for here.
WORKDIR /data
USER 1000:1000
ENTRYPOINT ["/linklet"]
