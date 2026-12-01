FROM golang:1.27-alpine AS build
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/api ./cmd/migrate

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S app \
    && adduser -S -G app app \
    && mkdir -p /var/lib/keel/uploads /app/config \
    && chown -R app:app /var/lib/keel /app

WORKDIR /app
COPY --from=build /out/api /out/migrate /app/
COPY configs/server.prod.example.yaml /app/config/server.yaml

USER app
EXPOSE 8080 9090
HEALTHCHECK --interval=15s --timeout=3s --start-period=20s --retries=3 \
  CMD wget -q -O - http://127.0.0.1:8080/health/ready || exit 1
ENTRYPOINT ["/app/api", "-config", "/app/config/server.yaml"]
