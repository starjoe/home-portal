# Stage 1: 构建前端 Vue 3 SPA
FROM node:22-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run type-check && npm run build

# Stage 2: 编译嵌入前端静态资源的 Go 单二进制
FROM golang:1.23-alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY --from=web-builder /src/internal/webui/dist ./internal/webui/dist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/home-portal ./cmd/server

# Stage 3: 运行时镜像（Go 单二进制 + 官方 Nginx 1.27，支持 http2 on; 与内置 stream 模块）
FROM nginx:1.27-bookworm
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates tzdata curl \
    && rm -rf /var/lib/apt/lists/*

ENV TZ=Asia/Shanghai \
    HOMELAB_LISTEN_ADDR=:8080 \
    HOMELAB_DATA_DIR=/data \
    HOMELAB_NGINX_CONF_DIR=/etc/nginx/conf.d \
    HOMELAB_NGINX_STREAM_DIR=/etc/nginx/stream.d \
    HOMELAB_NGINX_BIN=/usr/sbin/nginx

COPY deploy/nginx/nginx.conf /etc/nginx/nginx.conf
COPY deploy/docker/entrypoint.sh /entrypoint.sh
COPY --from=go-builder /out/home-portal /usr/local/bin/home-portal
RUN sed -i 's/\r$//' /entrypoint.sh \
    && chmod +x /entrypoint.sh \
    && rm -f /etc/nginx/conf.d/default.conf /etc/nginx/sites-enabled/default \
    && mkdir -p /data/certs /data/acme /etc/nginx/conf.d /etc/nginx/stream.d /var/cache/nginx /var/log/nginx \
    && chown -R www-data:www-data /var/cache/nginx /var/log/nginx

EXPOSE 8080
VOLUME ["/data", "/etc/nginx/conf.d", "/etc/nginx/stream.d"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD sh -c 'PORT="${HOMELAB_LISTEN_ADDR##*:}"; curl -fsS "http://127.0.0.1:${PORT:-8080}/api/public/lan-probe" >/dev/null || exit 1'

ENTRYPOINT ["/entrypoint.sh"]
