# HomeLab Portal（家庭网络引导页与基础设施一体化平台）

<p align="center">
  <a href="README.md">English</a> | <strong>简体中文</strong>
</p>

[![Build and Publish Docker Image](https://github.com/starjoe/home-portal/actions/workflows/docker-publish.yml/badge.svg)](https://github.com/starjoe/home-portal/actions/workflows/docker-publish.yml)

面向 **动态公网 IPv4 + DDNS** 家庭网络（Homelab）环境的一体化门户与网络运维平台。以 **纯 Go 无 CGO 单二进制**（内嵌 Vue 3 SPA）或 **单容器**（内置官方最新稳定版 Nginx）形式交付，将双语智能服务引导页、多端点 L7/L4 反向代理编排、ACME DNS-01 泛域名证书自动化、OPNsense 端口转发联动、访问日志分析、双层自动拉黑防火墙以及加密备份迁移整合于一体。

## 核心特性

### 1. 双语智能门户与个性化引导页
- **内外网自动切换**：前端探测 `/api/public/lan-probe` 自动选择内网直连或外网 DDNS 地址，支持右上角「自动 / 强制内网 / 强制外网」手动切换，并由后台定时巡检服务健康状态与延迟（HTTP/HTTPS/TCP/UDP）。
- **高可定制现代界面**：支持「紧凑 / 标准 / 预览」三种视图模式、2–6 列网格自定义、卡片玻璃透明度调节、深浅多套主题、可选实时时钟，以及「简体中文 / English」实时双语切换。
- **集成搜索与快捷工具栏**：支持本地服务筛选、内置与自定义搜索引擎、行内算式求值、直达 URL 跳转与快捷翻译（`必应`、`Google`、`DeepL`、`百度`）。
- **多源壁纸系统**：支持内置精选预设、Bing 每日壁纸（支持强制刷新与缓存穿透）、在线精选壁纸发现（`Wallhaven`、`Picsum`）、自定义 URL 以及本地图片上传，配合模糊度与遮罩暗度调节。
- **访客 IP 徽章**：支持在 Cloudflare（`CF-Connecting-IP` / `True-Client-IP`）及可信反向代理后识别真实访客 IP，并展示 GeoIP 归属地详情。
- **云端同步与默认模板**：已登录成员的个人书签、引擎与外观偏好自动同步至服务端；管理员可通过 **默认导航页配置** 为访客与新账号统一定制初始引导页模板。

### 2. 以应用为中心的多端点联动编排（L7 / L4 / 混合暴露）
- **单应用多业务端点**：单个应用可配置多条独立外网暴露端点（`Endpoints`），灵活组合 L7 HTTPS 反向代理、L4 TCP/UDP Stream 转发或 L7+L4 混合暴露。
- **精细化 L7 反代控制**：支持子路径反代规则（`PathRoutes`，含前缀/优选前缀/精确匹配、前缀剥离）、WebSocket 代理、上传体大小限制与自定义 Nginx 指令。
- **跨端口映射与共享端口复用**：支持 L7 外网端口与本机 Nginx 监听端口分离；多域名共用同一外网端口（如 `8443`）时自动执行引用计数，仅最后一个服务下线时才移除路由器端口规则。
- **灵活的 L4 端口转发**：支持 TCP、UDP 及 TCP/UDP 双协议 Stream 转发、附加多端口映射，以及跳过 Nginx Stream 的路由器直通 DNAT 模式（`L4DirectForward`）。
- **事务式发布回滚与漂移对账**：发布服务时自动串联「证书匹配/DNS-01 签发 → 独立 Nginx 配置生成与 `nginx -t` 预检重载 → OPNsense Destination NAT + 受控 Filter Rule 放行（注入 `[HomePortal:managed:...]` 标识）」，任一步失败按逆序自动回滚；后台每 30 分钟巡检路由漂移并支持一键修复对账。

### 3. ACME DNS-01 自动化证书
- 基于 `go-acme/lego/v4`，支持 **Let's Encrypt**（正式环境与 Staging 测试环境）及 **ZeroSSL**。
- 内置 **10 家 DNS-01 服务商**：Cloudflare、阿里云 DNS (`alidns`)、腾讯云 DNS (`tencentcloud`)、DNSPod (`dnspod`)、华为云 DNS (`huaweicloud`)、AWS Route 53 (`route53`)、Porkbun、GoDaddy、DigitalOcean 与 RFC2136（自建 BIND/PowerDNS）。
- 支持未保存草稿及已存凭证的连通性测试，并在证书到期前 30 天内自动续期且触发 Nginx 热加载。

### 4. 托管 Nginx 可视化与源码编辑器
- 统一浏览与管理 L7（`conf.d`）和 L4（`stream.d`）配置文件。
- 对受管应用提供可视化端点配置编辑，同时支持原始配置直编、新建/删除自定义配置文件、`nginx -t` 预检校验与一键热重载。

### 5. 访问日志、IP 归属地补全与安全分析
- **全链路日志采集**：统一记录 Portal HTTP 请求与 Nginx 结构化 JSON 访问日志（`homelab_json` 每 10 秒增量入库），默认保留 30 天 / 最多 100,000 条。
- **异步公网 IP 情报补全**：通过多源降级链（`ip-api` → `ipwho.is` → `ip.sb`，SQLite 缓存 7 天）异步补全公网访客的国家、省市、ISP 与 ASN，不阻塞请求热路径。
- **隐私脱敏与安全风险标记**：自动脱敏敏感 Query 参数，仅记录认证方式而不写入明文 Token/Cookie；解析 Referer/Origin 来源并自动标注 SQL 注入、XSS、路径穿越、命令注入、扫描器 User-Agent 及异常 HTTP 方法等风险请求。
- **可视化日志分析**：提供访问趋势、状态码分布以及高频访客 IP、Host、路径与来源站点排行。

### 6. 自动拉黑与双层防火墙联动
- **四大行为检测器**：Portal 登录/2FA 爆破、公网探测管理后台、高危漏洞/敏感路径扫描（支持自定义特征）以及高频 4xx/5xx 异常突发，支持 24 小时内累犯封禁时长自动翻倍（最高 7 天）。
- **三层防线执行**：Portal 应用层毫秒级内存拦截（支持 Cloudflare 真实访客 IP）、托管 Nginx L7/L4 黑名单同步（`00_homelab_blacklist.conf` 预检热重载），以及可选的 **OPNsense** 网关 External Alias 封禁联动（默认表名 `HomePortal_Blacklist`，每 30 分钟自动对账）。
- **防误封保护红线**：回环地址、Cloudflare 官方边缘节点网段与当前操作者 IP 强制永不拉黑；默认保护私网/CGNAT 与管理白名单网段，并支持自定义永久白名单 CIDR。

### 7. 安全认证、隔离与邮箱流程
- 采用 Argon2id 密码哈希、AES-256-GCM 凭证加密存储、RFC 6238 TOTP 2FA（含一次性恢复码）、按角色可见性控制（`public` / `member` / `admin`）与全链路审计日志。
- 严格 **LAN Guard 局域网隔离**：同时拦截未经授权的公网 `/api/admin/*` 接口请求与前端 `/admin*` / `/setup*` 路由（可配置返回 `403` 或 `404`），并与自动拉黑探测统计联动。
- 可选 **SMTP 邮件集成**：支持开放自助注册、邮箱验证码校验、自助找回/重置密码以及管理员后台 SMTP 发信测试。

### 8. 加密数据备份、本地快照与跨机迁移
- 支持按模块勾选导出与恢复（全局设置、用户账号、个人引导页偏好、应用与编排、DNS/证书/路由基础设施、证书与 ACME 账户文件、敏感密钥、审计日志），便携式 JSON 信封最大支持 64 MiB。
- 支持 `none`（无加密）、`passphrase`（用户口令 KDF 派生密钥）与 `master-key` 三种模式；导入前可先校验信封摘要，并选择 `merge`（合并）或 `replace`（覆盖）恢复模式；内置服务端本地快照管理（创建、下载、恢复、删除）。

## 管理后台模块一览

| 分组 | 模块页面 |
| --- | --- |
| **概览与门户** | **概览仪表盘**、**默认导航页配置** |
| **网络与编排** | **应用与编排中心**、**SSL 证书与 DNS**、**路由联动与对账**、**托管 Nginx** |
| **系统与安全** | **用户与 2FA 安全**、**自动拉黑与防护**、**全局系统设置**、**数据备份与迁移**、**访问日志**、**日志分析**、**安全审计日志** |

## Docker Compose 生产部署

### 方式一：直接拉取预构建多架构镜像（推荐）

无需源码与编译环境，仅需下载仓库中的 [`docker-compose.yml`](docker-compose.yml)（可选配置 [`.env.example`](.env.example)）：

```bash
cp .env.example .env   # 可选：自定义端口、时区或 HOMELAB_MASTER_KEY
docker compose up -d
```

默认拉取 `ghcr.io/starjoe/home-portal:latest`（支持 `linux/amd64` 与 `linux/arm64`，内置 `nginx:stable`），默认监听 `:8080`，并在启动日志中自动打印本机各网卡局域网访问地址。

### 方式二：从源码本地构建

```bash
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
```

多阶段 [`Dockerfile`](Dockerfile) 在宿主机原生架构一次性构建前端 SPA，并通过 Go 原生交叉编译生成多架构产物，无需依赖慢速 QEMU 仿真。

### 运行与部署说明
- **Host 网络模式**：[`docker-compose.yml`](docker-compose.yml) 推荐使用 `network_mode: host`，使新增 L4 TCP/UDP 与自定义 L7 端口无需重建容器即可生效，同时让 Nginx 与 Go 后端获取真实客户端局域网 IP 以触发 LAN Guard。
- **持久化目录**：`./data:/data` 保存 SQLite 数据库（`homelab.db`）、自动生成的 `master.key`、TLS 证书、ACME 账户及本地快照；`./nginx-conf/conf.d` 与 `./nginx-conf/stream.d` 持久化托管 Nginx 配置（默认配置 `ulimits.nofile` 为 `65535`）。
- **物理机 / Systemd 部署**：仓库内提供了 [`deploy/systemd/home-portal.service`](deploy/systemd/home-portal.service)、[`deploy/sudoers/home-portal`](deploy/sudoers/home-portal) 与 [`deploy/nginx/nginx.conf`](deploy/nginx/nginx.conf) 参考配置。

### 环境变量说明

完整示例见 [`.env.example`](.env.example)，全部配置定义见 [`internal/config/config.go`](internal/config/config.go)。

#### 核心变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `TZ` | `Asia/Shanghai` | 容器时区 |
| `HOMELAB_IMAGE` | `ghcr.io/starjoe/home-portal:latest` | 预构建镜像地址 |
| `HOMELAB_LISTEN_ADDR` | `:8080` | Web 引导页与控制台监听地址 |
| `HOMELAB_ADMIN_LAN_ONLY` | `true` | 是否启用管理面局域网隔离 |
| `HOMELAB_ADMIN_ALLOW_CIDRS` | `127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7` | 允许访问管理后台的 CIDR 列表 |
| `HOMELAB_ADMIN_DENY_STATUS` | `403` | 公网来源拦截状态码（`403` 或 `404`） |
| `HOMELAB_COOKIE_SECURE` | `false` | 通过 HTTPS 访问管理后台时建议设为 `true` |
| `HOMELAB_TRUSTED_PROXIES` | `127.0.0.1,::1` | 受信任反向代理 IP（用于解析 `X-Forwarded-For`） |
| `HOMELAB_MASTER_KEY` | 留空自动生成 | 64 位 Hex 主密钥（32 字节）；留空则自动生成并持久化到 `./data/master.key` |

#### 高级 / 可选变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `HOMELAB_DATA_DIR` | `./data`（Docker 中为 `/data`） | 运行数据根目录 |
| `HOMELAB_DB_PATH` | `<DATA_DIR>/homelab.db` | SQLite 数据库文件路径 |
| `HOMELAB_MASTER_KEY_FILE` | `<DATA_DIR>/master.key` | 自动生成主密钥的持久化路径 |
| `HOMELAB_BACKUPS_DIR` | `<DATA_DIR>/backups` | 服务端本地备份快照存放目录 |
| `HOMELAB_NGINX_CONF_DIR` | `./nginx-conf/conf.d`（Docker 中为 `/etc/nginx/conf.d`） | 托管 Nginx L7 配置目录 |
| `HOMELAB_NGINX_STREAM_DIR` | `./nginx-conf/stream.d`（Docker 中为 `/etc/nginx/stream.d`） | 托管 Nginx L4 Stream 配置目录 |
| `HOMELAB_NGINX_ACCESS_LOG` | `/var/log/nginx/homelab-access.log` | `homelab_json` 结构化 Nginx 访问日志路径 |
| `HOMELAB_NGINX_BIN` | `nginx`（Docker 中为 `/usr/sbin/nginx`） | Nginx 可执行文件路径 |
| `HOMELAB_NGINX_USE_SUDO` | `false` | 是否通过 `sudo` 执行 `nginx -t` 与 `nginx -s reload`（宿主机非 root 部署） |
| `HOMELAB_NGINX_DRY_RUN` | `false` | 是否跳过真实执行 `nginx` 命令（本地开发调试用） |
| `HOMELAB_ACCESS_LOG_RETENTION_DAYS` | `30` | 访问日志保留天数（上限 100,000 条） |
| `HOMELAB_IP_GEO_ENRICH_ENABLED` | `true` | 是否开启公网访客 IP 异步 GeoIP/ASN 归属地补全 |

## 本地开发与验证（WSL / Linux）

技术栈基于 **Go 1.23**（`modernc.org/sqlite` 纯 Go SQLite、Gin、`go-acme/lego/v4`）与 **Vue 3.5 + TypeScript + Vite 6 + Tailwind CSS v4 + Pinia**（常用构建目标见 [`Makefile`](Makefile)）：

```bash
# 1. 构建前端静态产物（或直接运行 make web）
cd web && npm install && npm run type-check && npm run build && cd ..

# 2. 在 WSL 中安装 Go 1.23 与 Nginx（首次）
bash scripts/wsl-setup.sh

# 3. 运行全部单测、竞态检查、单二进制编译与 Nginx 模板校验
bash scripts/wsl-verify.sh

# 4. 本地开发/联调模式启动（无真实 nginx 时可加 HOMELAB_NGINX_DRY_RUN=true）
HOMELAB_NGINX_DRY_RUN=true ./bin/home-portal
```

## 目录结构

- `cmd/server/`：Go 主程序入口与启动网络地址打印
- `internal/config/`：环境变量配置加载
- `internal/crypto/`：AES-256-GCM 加解密、备份口令 KDF、Argon2id 密码哈希与 RFC 6238 TOTP
- `internal/models/` & `internal/store/`：核心领域模型、SQLite (WAL 模式) 持久化仓储与迁移
- `internal/nginx/`：L7/L4 配置模板渲染、原子替换、`nginx -t` 预检回滚、`homelab_json` 日志增量采集与 L7/L4 黑名单同步
- `internal/acme/`：基于 `go-acme/lego/v4` 的 10 家 DNS-01 泛域名申请与到期自动续期
- `internal/router/`：`RouterProvider` 抽象、`OPNsenseProvider`（DNAT、Filter 与黑名单 External Alias 联动）及 `OpenWrtProvider` 预留
- `internal/orchestrator/`：多端点一键编排状态机、端口引用计数、配置漂移检测与对账修复
- `internal/autoban/`：四大攻击检测器、防误封红线与 Portal / Nginx / OPNsense 双层封禁引擎
- `internal/ipinfo/`：公网 IP 异步 GeoIP/ASN 补全器、Query 敏感词脱敏与安全风险识别
- `internal/backup/`：加密便携式备份导入导出与本地快照管理
- `internal/mail/`：注册验证与密码重置 SMTP 发信器
- `internal/scheduler/`：后台健康检查、证书续期、漂移与黑名单对账、日志入库/清理、封禁到期及会话验证码清理
- `internal/api/` & `internal/middleware/`：REST API、Cookie 会话、2FA、Cloudflare 真实 IP 解析、黑名单拦截、访问日志记录与 LAN Guard
- `web/`：Vue 3 + TypeScript + Tailwind CSS v4 双语 SPA（构建输出至 `internal/webui/dist/` 并通过 `internal/webui/embed.go` 内嵌）
- `deploy/` & `scripts/`：Docker entrypoint、Nginx 主配置（`homelab_json`）、systemd/sudoers 示例及 WSL 初始化验证脚本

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
4. 在 HomeLab Portal 管理后台：
   - 进入 **「路由联动与对账」**：直接点击 **「导入文件」** 选择下载的 `*_apikey.txt`（或直接把文件内容粘贴进 `API Key` 输入框，系统会自动拆分识别 `key=` 和 `secret=`）；若使用自签名 HTTPS 证书请保持勾选 **「忽略自签名证书」**；若为多拨或自定义 WAN 口，请在 OPNsense **Interfaces → Assignments** 核对接口逻辑名（默认 `wan`，也可能是 `opt1` 等）；点击 **「保存路由器」** 后再点击 **「测试连通性」** 验证权限。
   - 若启用 **「自动拉黑与防护 → OPNsense 路由器防线」**：点击 **「检测权限并初始化规则」** 自动创建或校验 External Alias（默认 `HomePortal_Blacklist`）及 WAN 拦截规则。*（若站点流量经过 Cloudflare 等 CDN 代理，不建议开启网关层 IP 拦截，以免误封 CDN 节点。）*
