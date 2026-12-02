#!/usr/bin/env bash
set -euo pipefail

export PATH="$PATH:/usr/local/go/bin:$HOME/go/bin"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

echo "=== [1/4] 同步 Go 依赖 (go mod tidy) ==="
go mod tidy

echo "=== [2/4] 运行全部 Go 单元测试 (含 -race 竞态检测，无缓存) ==="
go test -count=1 -v -race ./...

echo "=== [3/4] 编译单二进制产物 (含内嵌前端 SPA) ==="
mkdir -p bin
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/home-portal ./cmd/server
ls -lh bin/home-portal

echo "=== [4/4] 使用本机 Nginx 校验主配置及 L7/L4 渲染模板语法 ==="
TMP_NGX=$(mktemp -d)
trap 'rm -rf "$TMP_NGX"' EXIT
mkdir -p "$TMP_NGX/conf.d" "$TMP_NGX/stream.d" "$TMP_NGX/logs"
sed "s|/etc/nginx/conf.d|$TMP_NGX/conf.d|g; s|/etc/nginx/stream.d|$TMP_NGX/stream.d|g; s|/var/log/nginx/|$TMP_NGX/logs/|g; s|/run/nginx.pid|$TMP_NGX/nginx.pid|g; s|user www-data;|# user www-data;|g" deploy/nginx/nginx.conf > "$TMP_NGX/nginx.conf"

if command -v openssl >/dev/null 2>&1; then
  openssl req -x509 -newkey rsa:2048 -nodes -keyout "$TMP_NGX/privkey.pem" -out "$TMP_NGX/fullchain.pem" -days 1 -subj "/CN=*.home.example.com" >/dev/null 2>&1
  cat > "$TMP_NGX/conf.d/app_sample.conf" <<EOF
server {
    listen 8443 ssl;
    listen [::]:8443 ssl;
    http2 on;
    ssl_certificate $TMP_NGX/fullchain.pem;
    ssl_certificate_key $TMP_NGX/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_prefer_server_ciphers on;
    ssl_session_cache shared:SSL:10m;
    ssl_session_timeout 10m;
    server_name sample.home.example.com;
    client_max_body_size 100m;
    location / {
        proxy_pass http://127.0.0.1:8096;
        proxy_set_header Host \$http_host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_http_version 1.1;
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection "upgrade";
    }
}
EOF
  cat > "$TMP_NGX/conf.d/00_homelab_blacklist.conf" <<EOF
# Managed by HomeLab Portal - Auto-Ban IP Blacklist (L7 HTTP/HTTPS)
deny 203.0.113.10;
deny 198.51.100.0/24;
EOF
  cat > "$TMP_NGX/stream.d/00_homelab_blacklist.conf" <<EOF
# Managed by HomeLab Portal - Auto-Ban IP Blacklist (L4 Stream)
deny 203.0.113.10;
deny 198.51.100.0/24;
EOF
  cat > "$TMP_NGX/stream.d/app_sample_l4.conf" <<EOF
server {
    listen 25565;
    listen [::]:25565;
    proxy_pass 127.0.0.1:25565;
}
server {
    listen 25565 udp reuseport;
    listen [::]:25565 udp reuseport;
    proxy_pass 127.0.0.1:25565;
}
EOF
fi

if command -v nginx >/dev/null 2>&1; then
  nginx -t -c "$TMP_NGX/nginx.conf"
  echo "Nginx 主配置与 L7/L4 样例校验通过！"
else
  echo "未安装 nginx，跳过真实 nginx -t 检查"
fi

echo "=== WSL 全量验收通过 ==="
