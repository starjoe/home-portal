# HomeLab Portal

<p align="center">
  <strong>English</strong> | <a href="README.zh-CN.md">简体中文</a>
</p>

[![Build and Publish Docker Image](https://github.com/starjoe/home-portal/actions/workflows/docker-publish.yml/badge.svg)](https://github.com/starjoe/home-portal/actions/workflows/docker-publish.yml)

An all-in-one homelab service portal and network operations platform built for **dynamic public IPv4 + DDNS** home networks. It unifies a **LAN/WAN auto-switching service dashboard**, **ACME DNS-01 wildcard certificate automation**, a **managed Nginx L7/L4 reverse proxy** (latest stable Nginx), and **OPNsense port-forwarding orchestration** into a single binary or single container.

## Key Features

1. **App-Centric One-Click Orchestration with Rollback**: Publishing a service automatically runs wildcard certificate matching / DNS-01 issuance → isolated Nginx L7/L4 config generation and `nginx -t` preflight reload → OPNsense Destination NAT + controlled Filter rules. Any failure triggers an automatic reverse rollback.
2. **Rule Isolation & Port Reference Counting**: Every router rule is tagged with `[HomePortal:managed:...]` so manual firewall rules are never touched. Multiple L7 services sharing the same WAN port (e.g. `8443`) are reference-counted, removing the port forward only when the last service is unpublished.
3. **Auto LAN/WAN Switching Portal**: Probing `/api/public/lan-probe` automatically selects direct LAN URLs or external DDNS URLs, with a top-right switcher (`Auto / Force LAN / Force WAN`), lightweight health indicators, and latency checks.
4. **Security & Access Control**: Argon2id password hashing, AES-256-GCM credential encryption, admin TOTP 2FA with one-time recovery codes, LAN Guard admin isolation, role-based service visibility, and full audit logging.

## Quick Start with Docker Compose

### Option 1: Prebuilt Image (Recommended)

No source code or build toolchain required — download [`docker-compose.yml`](docker-compose.yml) (and optionally [`.env.example`](.env.example)):

```bash
cp .env.example .env   # Optional: customize port, timezone, or HOMELAB_MASTER_KEY
docker compose up -d
```

This pulls `ghcr.io/starjoe/home-portal:latest` (`linux/amd64` and `linux/arm64`, bundled with the latest stable official Nginx) and listens on `:8080` by default.

### Option 2: Build from Source

```bash
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
```

### Environment Variables

See [`.env.example`](.env.example) for full details. `network_mode: host` is recommended so dynamic L4 TCP/UDP ports work without recreating the container and both Nginx and the Go backend can see real LAN client IPs for LAN Guard enforcement.

| Variable | Default | Description |
| --- | --- | --- |
| `TZ` | `Asia/Shanghai` | Container timezone |
| `HOMELAB_IMAGE` | `ghcr.io/starjoe/home-portal:latest` | Prebuilt container image |
| `HOMELAB_LISTEN_ADDR` | `:8080` | Web portal and admin listen address |
| `HOMELAB_ADMIN_LAN_ONLY` | `true` | Restrict admin endpoints to LAN CIDRs |
| `HOMELAB_ADMIN_ALLOW_CIDRS` | `127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7` | Allowed CIDRs for admin access |
| `HOMELAB_ADMIN_DENY_STATUS` | `403` | HTTP status returned to blocked WAN clients (`403` or `404`) |
| `HOMELAB_COOKIE_SECURE` | `false` | Set `true` when accessing the admin UI over HTTPS |
| `HOMELAB_TRUSTED_PROXIES` | `127.0.0.1,::1` | Trusted proxy IPs for `X-Forwarded-For` |
| `HOMELAB_MASTER_KEY` | Auto-generated | 64-char hex key (32 bytes); auto-generated into `./data/master.key` if empty |

## Local Development & Verification (WSL / Linux)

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

- `cmd/server/` — Go application entrypoint
- `internal/config/` — Environment configuration loader
- `internal/crypto/` — AES-256-GCM cipher, Argon2id password hashing, RFC 6238 TOTP
- `internal/store/` — SQLite (WAL mode) repositories and migrations
- `internal/nginx/` — L7/L4 config template rendering, atomic writes, `nginx -t` preflight, and rollback
- `internal/acme/` — DNS-01 wildcard issuance and auto-renewal via `go-acme/lego/v4`
- `internal/router/` — `RouterProvider` interface, `OPNsenseProvider` implementation, and `OpenWrtProvider` stub
- `internal/orchestrator/` — Publish/unpublish state machine, port ref-counting, drift detection, and reconciliation
- `internal/scheduler/` — Background health checks, certificate renewal, drift checks, and session cleanup
- `internal/api/` & `internal/middleware/` — REST API, cookie sessions, 2FA, and LAN Guard
- `web/` — Vue 3 + TypeScript + Tailwind CSS v4 SPA (built into `internal/webui/dist/` and embedded via `embed.FS`)
- `deploy/` & `scripts/` — Docker entrypoint, Nginx base config, systemd/sudoers examples, and WSL verification scripts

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
4. In the HomeLab Portal admin UI under **Router & Reconciliation**:
   - Click **Import File** to upload the downloaded `*_apikey.txt` (or paste its contents directly into the `API Key` field—the parser splits `key=` and `secret=` automatically).
   - Keep **Ignore Self-Signed Certificate** checked if OPNsense uses a self-signed HTTPS certificate.
   - If using multi-WAN or a custom interface, verify the logical interface name under **Interfaces → Assignments** in OPNsense (default `wan`, or e.g. `opt1`).
   - Click **Save Router**, then click **Test Connection** to verify API permissions.
