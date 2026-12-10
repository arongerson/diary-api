FROM golang:1.27.4 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/diary-api ./cmd/api && CGO_ENABLED=0 go build -trimpath -o /out/storage-audit ./cmd/storage-audit
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl && rm -rf /var/lib/apt/lists/* && mkdir -p /data/attachments && chown -R 10001:10001 /data
COPY --from=build /out/ /usr/local/bin/
USER 10001:10001
ENV MEDIA_STORAGE_ROOT=/data/attachments APP_PORT=8080
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s CMD curl -fsS http://127.0.0.1:8080/api/v1/ready || exit 1
ENTRYPOINT ["/usr/local/bin/diary-api"]
