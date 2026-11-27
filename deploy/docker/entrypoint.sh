#!/usr/bin/env bash
set -euo pipefail

mkdir -p /data/certs /data/acme /etc/nginx/conf.d /etc/nginx/stream.d

# 校验 Nginx 主配置并后台启动（如果已存在无效残留文件则提示）
nginx -t
nginx

# 前台运行 HomeLab Portal 主控进程
exec /usr/local/bin/home-portal
