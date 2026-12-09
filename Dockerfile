# The admin UI is embedded static HTML/CSS/JS, so the Go build stage is the
# only builder. The runtime image stays small and runs as a non-root user.
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=0.1.0-dev
RUN target_os="${TARGETOS:-linux}" \
    && target_arch="${TARGETARCH:-$(go env GOARCH)}" \
    && CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" go build -trimpath \
    -ldflags="-s -w -X gorizon-router/internal/buildinfo.Version=${VERSION}" \
    -o /out/gorizon-router ./cmd/gorizon

FROM alpine:3.24
RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -H -u 10001 gorizon
WORKDIR /app
COPY --from=build /out/gorizon-router /usr/local/bin/gorizon-router
RUN mkdir -p /app/data && chown -R gorizon:gorizon /app
USER gorizon
ENV GORIZON_PORT=8080 \
    GORIZON_DATA_DIR=/app/data
EXPOSE 8080
VOLUME ["/app/data"]
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["gorizon-router"]
