# HomeLab Portal（家庭网络引导页与基础设施一体化平台）

<p align="center">
  <a href="README.md">English</a> | <strong>简体中文</strong>
</p>

[![Build and Publish Docker Image](https://github.com/starjoe/home-portal/actions/workflows/docker-publish.yml/badge.svg)](https://github.com/starjoe/home-portal/actions/workflows/docker-publish.yml)

面向 **动态公网 IPv4 + DDNS** 家庭网络（Homelab）环境的一体化门户与网络运维平台：将「家庭服务导航引导页」、「ACME DNS-01 自动化证书」、「托管 Nginx L7/L4 反向代理」与「OPNsense 端口转发联动」整合为单二进制 / 单容器服务。

## 核心特性

1. **以应用/服务为中心的一键联动编排**：发布服务时自动完成「泛域名证书匹配/DNS-01 签发 → 生成独立 Nginx L7/L4 配置并 `nginx -t` 预检重载 → OPNsense Destination NAT + 受控 Filter Rule 放行」；任一步失败按逆序自动回滚。
2. **规则隔离与端口引用计数**：所有路由器规则注入 `[HomePortal:managed:...]` 标识，严禁触碰手工策略；多 L7 域名共用外网端口（如 `8443`）时自动做引用计数，仅最后一个服务下线才删除端口规则。
3. **内外网自动切换引导页**：前端探测内网探针 `/api/public/lan-probe` 自动选择内网直连或外网 DDNS 地址，支持右上角「自动 / 强制内网 / 强制外网」手动切换，带轻量在线状态与延迟指示。
4. **安全与访问控制**：Argon2id 密码哈希、AES-256-GCM 凭证加密、管理员 TOTP 2FA + 一次性恢复码、管理面局域网隔离（LAN Guard）、按角色可见性过滤与全链路审计日志。

## Docker Compose 生产部署

### 方式一：直接拉取预构建镜像（推荐）

无需源码与编译环境，仅需下载仓库中的 `docker-compose.yml`（可选配置 `.env`）：

```bash
cp .env.example .env   # 可选：自定义端口、时区或 HOMELAB_MASTER_KEY
docker compose up -d
```

默认拉取 `ghcr.io/starjoe/home-portal:latest`（支持 `linux/amd64` 与 `linux/arm64`，内置官方最新稳定版 Nginx），监听 `:8080`。

### 方式二：从源码本地构建

```bash
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
```

### 常用环境变量

完整说明可参考 [`.env.example`](.env.example)。建议使用 `network_mode: host` 以无缝支持 L4 动态端口转发与真实客户端局域网 IP 识别，并通过管理后台全局设置启用管理面内网隔离。

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `TZ` | `Asia/Shanghai` | 容器时区 |
| `HOMELAB_IMAGE` | `ghcr.io/starjoe/home-portal:latest` | 预构建镜像地址 |
| `HOMELAB_LISTEN_ADDR` | `:8080` | Web 引导页与控制台监听地址 |
| `HOMELAB_ADMIN_LAN_ONLY` | `true` | 是否启用管理面局域网隔离 |
| `HOMELAB_ADMIN_ALLOW_CIDRS` | `127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7` | 允许访问管理后台的 CIDR 列表 |
| `HOMELAB_ADMIN_DENY_STATUS` | `403` | 公网来源拦截状态码（`403` 或 `404`） |
| `HOMELAB_COOKIE_SECURE` | `false` | 通过 HTTPS 访问管理后台时建议设为 `true` |
| `HOMELAB_TRUSTED_PROXIES` | `127.0.0.1,::1` | 受信任反向代理 IP |
| `HOMELAB_MASTER_KEY` | 留空自动生成 | 64 位 Hex 主密钥（32 字节）；留空则自动生成并持久化到 `./data/master.key` |

## 快速开始（WSL Ubuntu 22.04 本地编译与验证）

```bash
# 1. 构建前端静态产物（或直接运行 make web）
cd web && npm install && npm run type-check && npm run build && cd ..

# 2. 在 WSL 中安装 Go 1.23 与 Nginx（首次）
bash scripts/wsl-setup.sh

# 3. 运行全部单测、竞态检查与单二进制编译
bash scripts/wsl-verify.sh

# 4. 本地开发/联调模式启动（无真实 nginx 时可加 HOMELAB_NGINX_DRY_RUN=true）
HOMELAB_NGINX_DRY_RUN=true ./bin/home-portal
```

## 目录结构

- `cmd/server/`：Go 主程序入口
- `internal/config/`：环境变量配置加载
- `internal/crypto/`：AES-256-GCM 加解密、Argon2id 密码哈希、RFC 6238 TOTP
- `internal/store/`：SQLite (WAL 模式) 持久化仓储与迁移
- `internal/nginx/`：L7/L4 配置模板渲染、原子替换、`nginx -t` 预检与失败自动回滚
- `internal/acme/`：基于 `go-acme/lego/v4` 的 DNS-01 泛域名申请与到期自动续期
- `internal/router/`：`RouterProvider` 抽象、`OPNsenseProvider` 实现与 `OpenWrtProvider` 预留
- `internal/orchestrator/`：一键编排状态机、端口引用计数、配置漂移检测与一键修复
- `internal/scheduler/`：后台健康检查、证书续期巡检、漂移巡检与会话清理
- `internal/api/` & `internal/middleware/`：REST API、Cookie 会话、2FA、LAN Guard
- `web/`：Vue 3 + TypeScript + Tailwind CSS v4 SPA（构建输出至 `internal/webui/dist/` 并通过 `embed.FS` 内嵌）
- `deploy/` & `scripts/`：Docker Compose、systemd/sudoers、Nginx 主配置及 WSL 初始化验证脚本

## OPNsense API 密钥获取与权限配置

1. 登录 OPNsense Web 管理后台，进入 **System → Access → Users**，点击右上角 **+** 新建专用 API 用户（例如 `homeportal`，建议加入 `admins` 组或单独赋权）。
2. 若需按最小权限原则单独赋权，保存用户后编辑其 **Effective Privileges**，勾选以下权限：
   - `Firewall: Automation: Destination NAT`（对应 `d_nat` 接口）
   - `Firewall: Automation: Filter`（对应 `filter` 接口）
   - `Firewall: Apply`（或在部分版本中包含在上述 Automation/Firewall 权限中）
   - 若开启 **「自动拉黑与防护 → OPNsense 路由器防线」**，还需额外勾选 `Firewall: Alias` 与 `Diagnostics: PF Table IP addresses`
3. 再次编辑该用户，滑到页面最底部的 **API keys** 区域，点击 **+** 号；浏览器会自动下载一个 `<host>_<user>_apikey.txt` 文件（格式如下，**仅展示/下载这一次**）：
   ```ini
   key=你的API_Key
   secret=你的API_Secret
   ```
4. 在 HomeLab Portal 管理后台 **「路由联动与对账」** 页面：
   - 直接点击 **「导入文件」** 选择下载的 `*_apikey.txt`（或直接把文件内容粘贴进 `API Key` 输入框，系统会自动拆分识别 `key=` 和 `secret=`）。
   - 如果 OPNsense 后台使用自签名 HTTPS 证书，请保持勾选 **「忽略自签名证书」**。
   - 若为多拨或自定义 WAN 口，请在 OPNsense **Interfaces → Assignments** 核对接口逻辑名（默认 `wan`，也可能是 `opt1` 等）。
   - 点击 **「保存路由器」** 后，点击 **「测试连通性」** 验证 API Key 权限是否生效。
