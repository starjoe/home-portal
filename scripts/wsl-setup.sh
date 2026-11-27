#!/usr/bin/env bash
set -euo pipefail

echo "=== [1/3] 更新 APT 并安装 Nginx / 构建工具 ==="
sudo apt-get update
sudo apt-get install -y curl git nginx ca-certificates

if ! command -v go >/dev/null 2>&1; then
  echo "=== [2/3] 安装 Go 1.23.4 (linux-amd64) ==="
  GO_VER="1.23.4"
  curl -fsSL "https://go.dev/dl/go${GO_VER}.linux-amd64.tar.gz" -o /tmp/go.tar.gz
  sudo rm -rf /usr/local/go
  sudo tar -C /usr/local -xzf /tmp/go.tar.gz
  rm -f /tmp/go.tar.gz
  if ! grep -q '/usr/local/go/bin' ~/.bashrc; then
    echo 'export PATH="$PATH:/usr/local/go/bin:$HOME/go/bin"' >> ~/.bashrc
  fi
  export PATH="$PATH:/usr/local/go/bin:$HOME/go/bin"
else
  echo "=== [2/3] 已检测到 Go: $(go version) ==="
fi

echo "=== [3/3] 环境准备完成 ==="
go version
nginx -v
