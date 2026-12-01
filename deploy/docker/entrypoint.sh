#!/usr/bin/env bash
set -euo pipefail

mkdir -p /data/certs /data/acme /data/backups /etc/nginx/conf.d /etc/nginx/stream.d /var/log/nginx
touch /var/log/nginx/homelab-access.log
chown www-data:www-data /var/log/nginx/homelab-access.log || true

# 在宿主机 hard limit 允许范围内自动提升软文件描述符上限，满足 Nginx 与 Go 高并发连接需求
CUR_HARD="$(ulimit -Hn 2>/dev/null || echo 1024)"
if [ "$CUR_HARD" = "unlimited" ] || [ "${CUR_HARD:-0}" -ge 65535 ] 2>/dev/null; then
  ulimit -Sn 65535 2>/dev/null || true
elif [ "${CUR_HARD:-0}" -gt 1024 ] 2>/dev/null; then
  ulimit -Sn "$CUR_HARD" 2>/dev/null || true
fi

# 校验 Nginx 主配置并后台启动（如果已存在无效残留文件则提示）
nginx -t
nginx

# 前台运行 HomeLab Portal 主控进程
exec /usr/local/bin/home-portal
