# HomeLab Portal

<p align="center">
  <strong>English</strong> | <a href="README.zh-CN.md">简体中文</a>
</p>

[![Build and Publish Docker Image](https://github.com/starjoe/home-portal/actions/workflows/docker-publish.yml/badge.svg)](https://github.com/starjoe/home-portal/actions/workflows/docker-publish.yml)

An all-in-one homelab service portal and network operations platform built for **dynamic public IPv4 + DDNS** home networks. Distributed as a **single zero-CGO Go binary** (with an embedded Vue 3 SPA) or a **single container** (bundled with the latest stable official Nginx), it unifies a smart bilingual service dashboard, multi-endpoint L7/L4 reverse proxy orchestration, ACME DNS-01 wildcard certificate automation, OPNsense port-forwarding sync, access log analytics, a dual-layer auto-ban firewall, and encrypted backup/migration.

## Key Features

### 1. Smart Bilingual Portal & Personalization
- **Auto LAN/WAN Switching**: Probes `/api/public/lan-probe` to select direct LAN URLs or external DDNS URLs automatically, with a top-right `Auto / Force LAN / Force WAN` switcher and periodic background health & latency checks (HTTP/HTTPS/TCP/UDP).
- **Modern Customizable UI**: Offers `Compact / Standard / Preview` view modes, configurable 2–6 columns, card surface opacity controls, dark/light themes, an optional real-time clock, and a live `zh-CN` / `en-US` bilingual switcher.
- **Integrated Search & Quick Tools**: Supports local service filtering, built-in and custom search engines, inline math evaluation, direct URL navigation, and quick translation (`Bing`, `Google`, `DeepL`, `Baidu`).
- **Multi-Source Wallpapers**: Built-in presets, Bing daily wallpapers (with force refresh and cache busting), curated online discovery (`Wallhaven`, `Picsum`), custom URLs, and local image uploads with blur and dim sliders.
- **Visitor IP Badge**: Displays the visitor's real IP behind Cloudflare (`CF-Connecting-IP` / `True-Client-IP`) or trusted proxies, paired with GeoIP details.
- **Cloud Sync & Default Templates**: Signed-in users sync personal bookmarks and preferences to the backend, while admins configure the **Default Portal** layout served to guests and new accounts.

### 2. App-Centric Multi-Endpoint Orchestration (L7 / L4 / Hybrid)
- **Multi-Endpoint Services**: A single application can declare multiple independent exposure endpoints (`Endpoints`)—L7 HTTPS reverse proxy, L4 TCP/UDP Stream forwarding, or L7+L4 hybrid exposure.
- **Rich L7 Proxy Controls**: Supports sub-path routing (`PathRoutes`) with prefix/prefer-prefix/exact matching, prefix stripping, WebSocket proxying, client body size limits, and custom Nginx directives.
- **Cross-Port Mapping & Shared Port Reuse**: Maps distinct WAN ports to local Nginx listen ports and reference-counts shared L7 WAN ports (e.g. `8443`) across multiple domains, removing the router forward only when the last service stops using that port.
- **Flexible L4 Forwarding**: Supports TCP, UDP, and TCP/UDP Stream forwarding, additional port mappings, and optional router direct DNAT (`L4DirectForward`) bypassing Nginx Stream.
- **Transactional Rollback & Drift Reconciliation**: Publishing executes certificate matching/issuance → isolated Nginx config generation & `nginx -t` preflight reload → OPNsense Destination NAT + Filter rules tagged `[HomePortal:managed:...]`, rolling back in reverse order on failure. Periodic drift detection runs every 30 minutes with one-click reconciliation.

### 3. ACME DNS-01 Certificate Automation
- Powered by `go-acme/lego/v4`, supporting **Let's Encrypt** (Production & Staging) and **ZeroSSL**.
- Built-in support for **10 DNS-01 providers**: Cloudflare, Alibaba Cloud DNS (`alidns`), Tencent Cloud DNS (`tencentcloud`), DNSPod (`dnspod`), Huawei Cloud DNS (`huaweicloud`), AWS Route 53 (`route53`), Porkbun, GoDaddy, DigitalOcean, and RFC2136 (self-hosted BIND/PowerDNS).
- Supports testing DNS credentials (both unsaved drafts and stored records) and automatic renewal within 30 days of expiration with Nginx hot reload.

### 4. Managed Nginx Visual & Raw Editor
- Unified browser and editor for L7 (`conf.d`) and L4 (`stream.d`) configurations.
- Provides visual endpoint editing for managed services, raw config editing, custom config file creation/deletion, `nginx -t` preflight syntax validation, and one-click reload.

### 5. Access Logs, IP Geo Enrichment & Security Analytics
- **Unified Log Pipeline**: Captures Portal HTTP requests and ingests structured Nginx JSON logs (`homelab_json` every 10 seconds), with configurable retention (default 30 days / up to 100,000 rows).
- **Async IP Geo & Network Enrichment**: Enriches public visitor IPs asynchronously with country, region, city, ISP, and ASN via multi-provider fallback (`ip-api` → `ipwho.is` → `ip.sb`, cached in SQLite for 7 days).
- **Privacy & Risk Analysis**: Redacts sensitive query parameters, records auth type without logging plaintext tokens or cookies, parses Referer/Origin headers, and flags SQLi, XSS, path traversal, command injection, scanner User-Agents, and unusual HTTP methods.
- **Interactive Log Analytics**: Visualizes traffic trends, HTTP status code distributions, and top visitor IPs, hosts, paths, and referers.

### 6. Auto-Ban & Dual-Layer Firewall
- **Four Behavior Detectors**: Auth/2FA brute-force, WAN admin probing, vulnerability/sensitive path scanning (customizable patterns), and 4xx/5xx error bursts, with optional 24-hour repeat-offense duration doubling (up to 7 days).
- **Layered Enforcement**: Instant in-memory Portal middleware blocking (Cloudflare real-IP aware), managed Nginx L7/L4 blacklist sync (`00_homelab_blacklist.conf` with preflight reload), and optional **OPNsense** WAN gateway blocking via an External Alias (default `HomePortal_Blacklist`, reconciled every 30 minutes).
- **Anti-Lockout Safeguards**: Loopback addresses, Cloudflare official edge CIDRs, and the active operator IP are always protected; private LAN/CGNAT and admin allowlist CIDRs are protected by default alongside custom whitelist CIDRs.

### 7. Security, Identity & Email Flows
- Argon2id password hashing, AES-256-GCM encryption for stored secrets, RFC 6238 TOTP 2FA with one-time recovery codes, role-based visibility (`public` / `member` / `admin`), and full audit logging.
- Strict **LAN Guard** isolating `/api/admin/*` APIs and SPA `/admin*` / `/setup*` routes (returns configurable `403` or `404` to non-allowlisted clients and feeds WAN probe detection).
- Optional **SMTP** configuration enabling self-service registration, email verification codes, password reset flows, and admin SMTP test emails.

### 8. Encrypted Backup, Local Snapshots & Cross-Host Migration
- Modular export and import across settings, users, portal preferences, services, DNS/cert/router infrastructure, cert/ACME files, secrets, and audit logs (up to 64 MiB portable JSON envelopes).
- Supports `none`, `passphrase` (Argon2id/KDF-derived key), and `master-key` encryption modes, pre-restore envelope inspection, `merge` or `replace` restore modes, and server-side local snapshot management (create, download, restore, delete).

## Admin Console Modules

| Group | Modules |
| --- | --- |
| **Overview & Portal** | **Dashboard**, **Default Portal** |
| **Infrastructure** | **Services & Proxy**, **SSL & DNS**, **Router & Sync**, **Managed Nginx** |
| **System** | **Users & 2FA**, **Auto-Ban & Firewall**, **Settings**, **Backup & Restore**, **Access Logs**, **Log Analytics**, **Audit Logs** |

## Quick Start with Docker Compose

### Option 1: Prebuilt Multi-Arch Image (Recommended)

No source code or build toolchain required — download [`docker-compose.yml`](docker-compose.yml) (and optionally [`.env.example`](.env.example)):

```bash
cp .env.example .env   # Optional: customize port, timezone, or HOMELAB_MASTER_KEY
docker compose up -d
```

This pulls `ghcr.io/starjoe/home-portal:latest` (`linux/amd64` and `linux/arm64`, bundled with `nginx:stable`) and listens on `:8080` by default. On startup, the server logs all detected host LAN/loopback access URLs.

### Option 2: Build from Source

```bash
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
```

The multi-stage [`Dockerfile`](Dockerfile) builds the Vue 3 SPA once on the host architecture and cross-compiles the Go binary natively without slow QEMU emulation.

### Runtime & Deployment Notes
- **Host Networking**: `network_mode: host` is recommended in [`docker-compose.yml`](docker-compose.yml) so dynamic L4 TCP/UDP and custom L7 ports work without recreating the container and both Nginx and the Go backend see real LAN client IPs for LAN Guard enforcement.
- **Persistent Volumes**: `./data:/data` stores the SQLite database (`homelab.db`), auto-generated `master.key`, TLS certificates, ACME account state, and local backup snapshots; `./nginx-conf/conf.d` and `./nginx-conf/stream.d` persist managed Nginx configs (`ulimits.nofile` is set to `65535`).
- **Bare-Metal / Systemd**: Reference files are provided in [`deploy/systemd/home-portal.service`](deploy/systemd/home-portal.service), [`deploy/sudoers/home-portal`](deploy/sudoers/home-portal), and [`deploy/nginx/nginx.conf`](deploy/nginx/nginx.conf).

### Environment Variables

See [`.env.example`](.env.example) for the starter template and [`internal/config/config.go`](internal/config/config.go) for all options.

#### Core Variables

| Variable | Default | Description |
| --- | --- | --- |
| `TZ` | `Asia/Shanghai` | Container timezone |
| `HOMELAB_IMAGE` | `ghcr.io/starjoe/home-portal:latest` | Prebuilt container image |
| `HOMELAB_LISTEN_ADDR` | `:8080` | Web portal and admin listen address |
| `HOMELAB_ADMIN_LAN_ONLY` | `true` | Restrict admin endpoints and routes to LAN CIDRs |
| `HOMELAB_ADMIN_ALLOW_CIDRS` | `127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7` | Allowed CIDRs for admin access |
| `HOMELAB_ADMIN_DENY_STATUS` | `403` | HTTP status returned to blocked WAN clients (`403` or `404`) |
| `HOMELAB_COOKIE_SECURE` | `false` | Set `true` when accessing the admin UI over HTTPS |
| `HOMELAB_TRUSTED_PROXIES` | `127.0.0.1,::1` | Trusted proxy IPs for `X-Forwarded-For` |
| `HOMELAB_MASTER_KEY` | Auto-generated | 64-char hex key (32 bytes); auto-generated into `./data/master.key` if empty |

#### Advanced / Optional Variables

| Variable | Default | Description |
| --- | --- | --- |
| `HOMELAB_DATA_DIR` | `./data` (`/data` in Docker) | Root directory for runtime data |
| `HOMELAB_DB_PATH` | `<DATA_DIR>/homelab.db` | SQLite database file path |
| `HOMELAB_MASTER_KEY_FILE` | `<DATA_DIR>/master.key` | File path used when auto-generating the master key |
| `HOMELAB_BACKUPS_DIR` | `<DATA_DIR>/backups` | Directory for server-side local backup snapshots |
| `HOMELAB_NGINX_CONF_DIR` | `./nginx-conf/conf.d` (`/etc/nginx/conf.d` in Docker) | Managed Nginx L7 HTTP/HTTPS config directory |
| `HOMELAB_NGINX_STREAM_DIR` | `./nginx-conf/stream.d` (`/etc/nginx/stream.d` in Docker) | Managed Nginx L4 Stream config directory |
| `HOMELAB_NGINX_ACCESS_LOG` | `/var/log/nginx/homelab-access.log` | Structured `homelab_json` Nginx access log path |
| `HOMELAB_NGINX_BIN` | `nginx` (`/usr/sbin/nginx` in Docker) | Nginx executable path |
| `HOMELAB_NGINX_USE_SUDO` | `false` | Run `nginx -t` / `nginx -s reload` via `sudo` (bare-metal deployments) |
| `HOMELAB_NGINX_DRY_RUN` | `false` | Skip executing `nginx` commands (useful for local dev) |
| `HOMELAB_ACCESS_LOG_RETENTION_DAYS` | `30` | Access log retention window in days (max 100,000 rows) |
| `HOMELAB_IP_GEO_ENRICH_ENABLED` | `true` | Enable async GeoIP/ASN enrichment for public visitor IPs |

## Local Development & Verification (WSL / Linux)

Built with **Go 1.23** (pure-Go SQLite via `modernc.org/sqlite`, Gin, `go-acme/lego/v4`) and **Vue 3.5 + TypeScript + Vite 6 + Tailwind CSS v4 + Pinia** (see [`Makefile`](Makefile)):

```bash
# 1. Build the embedded Vue 3 frontend (or run `make web`)
cd web && npm install && npm run type-check && npm run build && cd ..

# 2. Install Go 1.23 and Nginx in WSL (first-time setup)
bash scripts/wsl-setup.sh

# 3. Run unit tests (-race), build the single binary, and validate Nginx templates
bash scripts/wsl-verify.sh

# 4. Run locally without a live Nginx instance (dry-run mode)
HOMELAB_NGINX_DRY_RUN=true ./bin/home-portal
```

## Project Structure

- `cmd/server/` — Go application entrypoint and startup network address logger
- `internal/config/` — Environment configuration loader
- `internal/crypto/` — AES-256-GCM cipher, passphrase KDF, Argon2id password hashing, RFC 6238 TOTP
- `internal/models/` & `internal/store/` — Domain models, SQLite (WAL mode) repositories, and schema migrations
- `internal/nginx/` — L7/L4 config template rendering, atomic writes, `nginx -t` preflight & rollback, `homelab_json` log ingestor, and L7/L4 blacklist sync
- `internal/acme/` — DNS-01 certificate issuance and auto-renewal across 10 DNS providers via `go-acme/lego/v4`
- `internal/router/` — `RouterProvider` interface, `OPNsenseProvider` (DNAT, Filter, and External Alias blacklist sync), and `OpenWrtProvider` stub
- `internal/orchestrator/` — Multi-endpoint publish/unpublish state machine, port ref-counting, drift detection, and reconciliation
- `internal/autoban/` — Behavior detectors, anti-lockout guards, and Portal/Nginx/OPNsense auto-ban engine
- `internal/ipinfo/` — Async public IP Geo/ASN enricher, query redaction, and HTTP security risk classifier
- `internal/backup/` — Encrypted portable backup export/import and server-side local snapshot manager
- `internal/mail/` — SMTP mailer for registration verification and password reset emails
- `internal/scheduler/` — Background health checks, certificate renewal, drift & blacklist reconciliation, log ingestion/cleanup, ban expiration, and session/code cleanup
- `internal/api/` & `internal/middleware/` — REST API, cookie sessions, 2FA, Cloudflare real-IP resolution, blacklist guard, access log recorder, and LAN Guard
- `web/` — Vue 3 + TypeScript + Tailwind CSS v4 bilingual SPA (built into `internal/webui/dist/` and embedded via `internal/webui/embed.go`)
- `deploy/` & `scripts/` — Docker entrypoint, Nginx base config (`homelab_json`), systemd/sudoers examples, and WSL setup/verification scripts

## OPNsense API Key & Privilege Setup

1. Sign in to OPNsense, navigate to **System → Access → Users**, and click **+** to create a dedicated API user (e.g. `homeportal`, either in `admins` or with least-privilege permissions).
2. For least-privilege access, edit the user's **Effective Privileges** and enable:
   - `Firewall: Automation: Destination NAT` (`d_nat` API)
   - `Firewall: Automation: Filter` (`filter` API)
   - `Firewall: Apply` (included under the automation/firewall privileges on some versions)
   - If enabling **Auto-Ban & Firewall → OPNsense Firewall Sync**, also enable `Firewall: Alias` and `Diagnostics: PF Table IP addresses`
3. Edit the user again, scroll down to **API keys**, and click **+** to download `<host>_<user>_apikey.txt` (shown **only once**):
   ```ini
   key=YOUR_API_KEY
   secret=YOUR_API_SECRET
   ```
4. In the HomeLab Portal admin UI:
   - Under **Router & Sync**: click **Import File** to upload `*_apikey.txt` (or paste its contents directly into the `API Key` field—the parser splits `key=` and `secret=` automatically), keep **Ignore Self-Signed Certificate** checked for self-signed HTTPS, verify the WAN interface logical name under **Interfaces → Assignments** (default `wan`, or e.g. `opt1`), then click **Save Router** and **Test Connection**.
   - If using **Auto-Ban & Firewall → OPNsense Firewall Sync**, click **Test & Init Alias/Rule** to verify permissions and initialize the External Alias (default `HomePortal_Blacklist`) and WAN block rule. *(Skip OPNsense gateway blocking for domains proxied behind Cloudflare/CDN to avoid blocking CDN edge IPs.)*
