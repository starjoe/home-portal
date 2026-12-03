import { L } from '@/i18n'

export interface User {
  id: number
  username: string
  display_name: string
  email: string
  email_verified: boolean
  role: 'admin' | 'member'
  totp_enabled: boolean
  enabled: boolean
  created_at: string
  updated_at: string
}

export interface AuthStatus {
  initialized: boolean
  authenticated: boolean
  pending_2fa: boolean
  user: User | null
  site_title: string
  is_lan: boolean
  admin_lan_only: boolean
  admin_allowed: boolean
  registration_enabled: boolean
  registration_require_email_verify: boolean
  email_verification_enabled: boolean
  password_reset_enabled: boolean
}

export interface ServicePortMapping {
  label?: string
  proto: 'tcp' | 'udp' | 'tcp/udp'
  wan_port: number
  listen_port?: number
  upstream_host?: string
  upstream_port: number
}

export interface ServicePathRoute {
  label?: string
  path: string
  match_type?: 'prefix' | 'exact' | 'prefer_prefix'
  upstream_scheme?: '' | 'http' | 'https'
  upstream_host?: string
  upstream_port: number
  strip_prefix?: boolean
  websocket_enabled: boolean
  read_timeout_sec?: number
}

export interface ServiceEndpoint {
  id?: string
  name?: string
  is_primary?: boolean
  protocol: 'l7' | 'l4'
  router_id: number
  domain?: string
  wan_port?: number
  listen_port?: number
  upstream_scheme?: 'http' | 'https'
  upstream_host?: string
  upstream_port?: number
  cert_id?: number
  force_https: boolean
  websocket_enabled: boolean
  real_ip_enabled: boolean
  auto_issue_cert?: boolean
  client_max_body_size?: string
  custom_nginx_config?: string
  path_routes?: ServicePathRoute[]
  l4_proto?: 'tcp' | 'udp' | 'tcp/udp'
  l4_direct_forward?: boolean
  extra_ports?: ServicePortMapping[]
}

export interface PortalService {
  id: number
  name: string
  group_name: string
  description: string
  icon: string
  favicon_url: string
  sort_order: number
  visibility: 'public' | 'member' | 'admin'
  lan_url: string
  external_url: string
  wan_url: string
  expose_wan: boolean
  protocol: 'l7' | 'l4'
  l4_proto: 'tcp' | 'udp' | 'tcp/udp'
  l4_direct_forward?: boolean
  extra_ports?: ServicePortMapping[]
  endpoints_count?: number
  l7_count?: number
  l4_port_count?: number
  status: string
  health_status: 'unknown' | 'online' | 'offline'
  health_latency_ms: number
}

export interface ServicePreviewMeta {
  title: string
  description: string
  theme_color: string
  og_image: string
  can_embed: boolean
  status_code: number
  target_url: string
}

export interface BingWallpaperItem {
  idx: number
  startdate: string
  title: string
  copyright: string
  image_url: string
}

export type OnlineWallpaperSource = 'wallhaven' | 'picsum'

export interface OnlineWallpaperItem {
  id: string
  source: OnlineWallpaperSource
  title: string
  subtitle: string
  thumb_url: string
  image_url: string
}

export interface SiteMetaResult {
  title: string
  description: string
  url: string
}

export interface PersonalPrefsResponse {
  has_data: boolean
  data: any
  updated_at: string | null
}

export interface DefaultPortalNavResponse {
  has_data: boolean
  data: any
  updated_at: string | null
}

export interface PortalIPInfo {
  client_ip: string
  ip_version: string
  is_lan: boolean
  network_scope: 'loopback' | 'lan' | 'cgnat' | 'wan' | 'unknown'
  public_ip: string
  country: string
  region: string
  city: string
  isp: string
  org: string
  asn: string
  timezone: string
  lookup_ok: boolean
  source: string
  updated_at: string
}

export interface ServiceModel {
  id: number
  name: string
  group_name: string
  description: string
  icon: string
  sort_order: number
  visibility: 'public' | 'member' | 'admin'
  lan_url: string
  external_url: string
  expose_wan: boolean
  protocol: 'l7' | 'l4'
  l4_proto: 'tcp' | 'udp' | 'tcp/udp'
  l4_direct_forward?: boolean
  domain: string
  wan_port: number
  listen_port: number
  upstream_host: string
  upstream_port: number
  upstream_scheme: 'http' | 'https'
  extra_ports?: ServicePortMapping[]
  path_routes?: ServicePathRoute[]
  endpoints?: ServiceEndpoint[]
  cert_id: number
  force_https: boolean
  websocket_enabled: boolean
  real_ip_enabled: boolean
  client_max_body_size: string
  custom_nginx_config: string
  router_id: number
  status: 'draft' | 'running' | 'disabled' | 'error' | 'drift'
  last_error: string
  health_status: 'unknown' | 'online' | 'offline'
  health_latency_ms: number
  health_checked_at?: string | null
  auto_issue_cert?: boolean
}

export interface SystemSettings {
  site_title: string
  ddns_domain: string
  default_wan_https_port: number
  host_lan_ip: string
  lan_probe_enabled: boolean
  admin_lan_only: boolean
  admin_allow_cidrs: string
  admin_deny_status: number
  acme_email: string
  acme_ca: string
  default_dns_credential_id: number
  registration_enabled: boolean
  registration_require_email_verify: boolean
  password_reset_enabled: boolean
  smtp_enabled: boolean
  smtp_host: string
  smtp_port: number
  smtp_encryption: 'starttls' | 'ssl' | 'none' | string
  smtp_username: string
  has_smtp_password?: boolean
  smtp_from_email: string
  smtp_from_name: string
  smtp_skip_tls_verify: boolean
}

export type SaveSystemSettingsPayload = SystemSettings & {
  smtp_password?: string
  clear_smtp_password?: boolean
}

export interface DNSProviderField {
  env_key: string
  label: string
  placeholder: string
  secret: boolean
  required: boolean
}

export interface DNSProviderMeta {
  code: string
  display_name: string
  description: string
  fields: DNSProviderField[]
}

export interface DNSCredential {
  id: number
  name: string
  provider: string
  config_masked: Record<string, string>
  created_at: string
}

export interface Certificate {
  id: number
  name: string
  domains: string[]
  dns_credential_id: number
  ca_provider: string
  cert_path: string
  key_path: string
  issuer: string
  expires_at: string | null
  auto_renew: boolean
  status: string
  last_error: string
  created_at: string
}

export interface RouterConfig {
  id: number
  name: string
  type: 'opnsense' | 'openwrt'
  endpoint: string
  auth_masked: string
  wan_interface: string
  insecure_skip_verify: boolean
  enabled: boolean
  is_default: boolean
  last_sync_at: string | null
}

export interface ManagedRule {
  id: number
  router_id: number
  wan_port: number
  proto: string
  target_ip: string
  target_port: number
  dnat_rule_id: string
  filter_rule_id: string
  description: string
  sync_status: string
  last_checked_at: string | null
  last_error: string
}

export interface RemotePortForward {
  kind: string
  uuid: string
  enabled: boolean
  interface: string
  proto: string
  wan_port: number
  wan_port_text?: string
  target_ip: string
  target_port: number
  target_port_text?: string
  description: string
  managed: boolean
}

export interface DriftItem {
  kind: string
  rule_id?: number
  remote_uuid?: string
  remote_kind?: string
  wan_port: number
  proto: string
  local_target: string
  remote_target: string
  description: string
  reason: string
}

export interface DriftReport {
  router_id: number
  router_name: string
  checked_at: string
  items: DriftItem[]
}

export interface NginxConfigFile {
  layer: 'l7' | 'l4'
  name: string
  path: string
  content: string
  service_id?: number
  managed?: boolean
}

export interface AuditLog {
  id: number
  user_id: number
  username: string
  action: string
  target_type: string
  target_id: string
  client_ip: string
  status: 'success' | 'failed'
  detail_json: string
  created_at: string
}

export interface AccessLog {
  id: number
  source: 'portal' | 'nginx' | string
  service_id: number
  service_name: string
  host: string
  scheme: string
  server_port: number
  method: string
  path: string
  query_string: string
  protocol: string
  tls_version: string
  status_code: number
  request_length: number
  bytes_sent: number
  latency_ms: number
  upstream_status: string
  upstream_latency_ms: number
  client_ip: string
  remote_addr: string
  xff: string
  ip_version: string
  network_scope: string
  ip_country: string
  ip_country_code: string
  ip_region: string
  ip_city: string
  ip_isp: string
  ip_asn: string
  is_lan: boolean
  username: string
  auth_type: string
  referer: string
  referer_host: string
  origin: string
  user_agent: string
  content_type: string
  request_id: string
  upstream_addr: string
  risk_level: 'none' | 'low' | 'medium' | 'high' | string
  security_flags: string
  created_at: string
}

export interface AccessLogSummary {
  total_requests: number
  unique_ips: number
  error_requests: number
  error_rate: number
  total_bytes: number
  avg_latency_ms: number
  lan_requests: number
  wan_requests: number
  nginx_requests: number
  portal_requests: number
  risk_requests: number
  high_risk_requests: number
  referer_requests: number
}

export interface AccessLogStatusBucket {
  class: string
  count: number
}

export interface AccessLogRiskBucket {
  level: 'high' | 'medium' | 'low' | 'none' | string
  count: number
}

export interface AccessLogMethodBucket {
  method: string
  count: number
}

export interface AccessLogTimelinePoint {
  bucket: string
  total: number
  ok_count: number
  error_count: number
  bytes_sent: number
}

export interface AccessLogAnalytics {
  range: string
  summary: AccessLogSummary
  status_breakdown: AccessLogStatusBucket[]
  risk_breakdown: AccessLogRiskBucket[]
  method_breakdown: AccessLogMethodBucket[]
  timeline: AccessLogTimelinePoint[]
  nginx_log_active: boolean
}

export interface AccessLogRankingItem {
  key: string
  sub_label: string
  country: string
  country_code: string
  location: string
  isp: string
  asn: string
  risk_count: number
  requests: number
  unique_ips: number
  error_count: number
  error_rate: number
  avg_latency_ms: number
  total_bytes: number
  is_lan: boolean
  last_seen: string
}

export interface BackupCounts {
  users: number
  portal_prefs: number
  dns_credentials: number
  certificates: number
  routers: number
  services: number
  managed_rules: number
  acme_files: number
  audit_logs: number
}

export interface BackupSummary {
  include_settings: boolean
  include_users: boolean
  include_portal_prefs: boolean
  include_services: boolean
  include_infra: boolean
  include_certs_files: boolean
  include_secrets: boolean
  include_audit_logs: boolean
  counts: BackupCounts
}

export interface BackupInspectPreview {
  site_title?: string
  ddns_domain?: string
  service_names: string[]
  usernames: string[]
  router_names: string[]
  cert_names: string[]
  warnings: string[]
}

export interface BackupInspectResult {
  format: string
  version: number
  exported_at: string
  note?: string
  encrypted: boolean
  encrypt_mode: 'none' | 'passphrase' | 'master-key' | string
  unlocked: boolean
  summary: BackupSummary
  preview?: BackupInspectPreview
}

export interface BackupExportOptions {
  include_settings: boolean
  include_users: boolean
  include_portal_prefs: boolean
  include_services: boolean
  include_infra: boolean
  include_certs_files: boolean
  include_secrets: boolean
  include_audit_logs: boolean
  encrypt_mode: 'passphrase' | 'master-key' | 'none'
  passphrase: string
  note: string
}

export interface BackupRestoreOptions {
  passphrase: string
  mode: 'merge' | 'replace'
  restore_settings: boolean
  restore_users: boolean
  restore_portal_prefs: boolean
  restore_services: boolean
  restore_infra: boolean
  restore_certs_files: boolean
  restore_audit_logs: boolean
  overwrite_existing: boolean
  create_pre_backup: boolean
  rebuild_nginx: boolean
}

export interface BackupModuleCount {
  created: number
  updated: number
  skipped: number
}

export interface BackupRestoreCounts {
  settings_updated: boolean
  users: BackupModuleCount
  portal_prefs: BackupModuleCount
  dns_credentials: BackupModuleCount
  certificates: BackupModuleCount
  routers: BackupModuleCount
  services: BackupModuleCount
  managed_rules: BackupModuleCount
  audit_logs: BackupModuleCount
}

export interface BackupRestoreResult {
  mode: 'merge' | 'replace' | string
  pre_backup_filename?: string
  counts: BackupRestoreCounts
  cert_files_restored: number
  acme_files_restored: number
  nginx_applied: number
  reauth_required: boolean
  warnings: string[]
  notices: string[]
}

export interface LocalBackupItem {
  filename: string
  size_bytes: number
  exported_at: string
  note?: string
  encrypted: boolean
  encrypt_mode: string
  summary: BackupSummary
}

export interface AutoBanPolicy {
  enabled: boolean
  enforce_portal: boolean
  enforce_nginx: boolean
  enforce_router: boolean
  router_id: number
  router_alias_name: string
  protect_lan: boolean
  whitelist_cidrs: string
  default_ban_minutes: number
  escalation_enabled: boolean
  auth_brute_enabled: boolean
  auth_brute_window_sec: number
  auth_brute_threshold: number
  auth_brute_ban_minutes: number
  admin_probe_enabled: boolean
  admin_probe_window_sec: number
  admin_probe_threshold: number
  admin_probe_ban_minutes: number
  vuln_scan_enabled: boolean
  vuln_scan_window_sec: number
  vuln_scan_threshold: number
  vuln_scan_ban_minutes: number
  vuln_scan_patterns: string
  error_burst_enabled: boolean
  error_burst_window_sec: number
  error_burst_threshold: number
  error_burst_ban_minutes: number
  updated_at?: string
}

export interface BannedIP {
  id: number
  ip: string
  status: 'active' | 'expired' | 'unbanned' | string
  reason_type: 'manual' | 'auth_bruteforce' | 'admin_probe' | 'vuln_scan' | 'error_burst' | string
  reason_detail: string
  source: string
  trigger_count: number
  offense_count: number
  sample_path: string
  permanent: boolean
  expires_at: string | null
  banned_by: string
  nginx_synced: boolean
  router_synced: boolean
  router_sync_error: string
  unbanned_at: string | null
  unbanned_by: string
  created_at: string
  updated_at: string
}

export interface BlacklistStats {
  active_count: number
  permanent_count: number
  total_count: number
  today_bans_count: number
  auto_bans_count: number
  manual_bans_count: number
  router_error_count: number
}

export interface AutoBanOverview {
  policy: AutoBanPolicy
  stats: BlacklistStats
  routers: RouterConfig[]
}

export interface AutoBanSyncResult {
  active_count: number
  nginx_synced: boolean
  nginx_error?: string
  router_synced: boolean
  router_error?: string
  router_report?: {
    alias_name: string
    alias_uuid: string
    rule_uuid: string
    added: number
    removed: number
    total: number
  }
}

export class ApiError extends Error {
  status: number
  data: any
  constructor(message: string, status: number, data?: any) {
    super(message)
    this.status = status
    this.data = data
  }
}

async function request<T>(url: string, options: RequestInit = {}): Promise<T> {
  const headers: Record<string, string> = {
    ...(options.headers as Record<string, string> || {}),
  }
  if (options.body && !(options.body instanceof FormData)) {
    headers['Content-Type'] = 'application/json'
  }
  const resp = await fetch(url, {
    credentials: 'include',
    ...options,
    headers,
  })
  const text = await resp.text()
  let data: any = {}
  try {
    data = text ? JSON.parse(text) : {}
  } catch {
    data = { error: text }
  }
  if (!resp.ok) {
    throw new ApiError(data?.error || L(`请求失败 (${resp.status})`, `Request failed (${resp.status})`), resp.status, data)
  }
  return data as T
}

async function requestBlob(url: string, options: RequestInit = {}): Promise<{ blob: Blob; filename: string }> {
  const headers: Record<string, string> = {
    ...(options.headers as Record<string, string> || {}),
  }
  if (options.body && !(options.body instanceof FormData)) {
    headers['Content-Type'] = 'application/json'
  }
  const resp = await fetch(url, {
    credentials: 'include',
    ...options,
    headers,
  })
  if (!resp.ok) {
    const text = await resp.text()
    let data: any = {}
    try {
      data = text ? JSON.parse(text) : {}
    } catch {
      data = { error: text }
    }
    throw new ApiError(data?.error || L(`请求失败 (${resp.status})`, `Request failed (${resp.status})`), resp.status, data)
  }
  const headerName = resp.headers.get('X-Backup-Filename') || ''
  let filename = headerName
  if (!filename) {
    const cd = resp.headers.get('Content-Disposition') || ''
    const m = /filename="?([^";]+)"?/i.exec(cd)
    if (m && m[1]) {
      filename = m[1]
    }
  }
  const blob = await resp.blob()
  return { blob, filename: filename || `homelab-backup-${Date.now()}.json` }
}

export const api = {
  // 认证与 2FA
  authStatus: () => request<AuthStatus>('/api/auth/status'),
  setup: (payload: any) => request<{ user: User }>('/api/auth/setup', { method: 'POST', body: JSON.stringify(payload) }),
  sendRegisterCode: (email: string) =>
    request<{ ok: boolean; expires_in: number; cooldown: number }>('/api/auth/register/send-code', {
      method: 'POST',
      body: JSON.stringify({ email }),
    }),
  register: (payload: { username: string; display_name?: string; email?: string; password: string; code?: string }) =>
    request<{ user: User }>('/api/auth/register', { method: 'POST', body: JSON.stringify(payload) }),
  sendPasswordResetCode: (email: string) =>
    request<{ ok: boolean; message: string; expires_in: number; cooldown: number }>('/api/auth/password-reset/send-code', {
      method: 'POST',
      body: JSON.stringify({ email }),
    }),
  confirmPasswordReset: (payload: { email: string; code: string; new_password: string }) =>
    request<{ ok: boolean }>('/api/auth/password-reset/confirm', { method: 'POST', body: JSON.stringify(payload) }),
  login: (payload: { username: string; password: string }) =>
    request<{ require_2fa: boolean; user?: User }>('/api/auth/login', { method: 'POST', body: JSON.stringify(payload) }),
  verify2FA: (code: string) =>
    request<{ user: User; used_recovery: boolean }>('/api/auth/verify-2fa', { method: 'POST', body: JSON.stringify({ code }) }),
  logout: () => request<{ ok: boolean }>('/api/auth/logout', { method: 'POST' }),
  changePassword: (old_password: string, new_password: string) =>
    request<{ ok: boolean }>('/api/auth/password', { method: 'POST', body: JSON.stringify({ old_password, new_password }) }),
  setup2FA: () => request<{ secret: string; otpauth_url: string }>('/api/auth/2fa/setup', { method: 'POST' }),
  confirm2FA: (code: string) =>
    request<{ totp_enabled: boolean; recovery_codes: string[] }>('/api/auth/2fa/confirm', { method: 'POST', body: JSON.stringify({ code }) }),
  disable2FA: (password: string) =>
    request<{ totp_enabled: boolean }>('/api/auth/2fa/disable', { method: 'POST', body: JSON.stringify({ password }) }),

  // 前台引导页
  lanProbe: () => request<{ ok: boolean; is_lan: boolean; client_ip: string }>('/api/public/lan-probe'),
  portalIPInfo: (params?: { lang?: string; refresh?: boolean }) => {
    const q = new URLSearchParams()
    if (params?.lang) q.set('lang', params.lang)
    if (params?.refresh) q.set('refresh', '1')
    const suffix = q.toString() ? `?${q.toString()}` : ''
    return request<PortalIPInfo>(`/api/portal/ip-info${suffix}`)
  },
  getDefaultPortalNav: () => request<DefaultPortalNavResponse>('/api/portal/default-nav'),
  portalServices: () => request<{ site_title: string; ddns_domain: string; services: PortalService[] }>('/api/portal/services'),
  portalServicePreview: (id: number) => request<ServicePreviewMeta>(`/api/portal/services/${id}/preview`),
  portalBingWallpapers: (params?: { refresh?: boolean }) => {
    const suffix = params?.refresh ? '?refresh=1' : ''
    return request<{
      items: BingWallpaperItem[]
      offline?: boolean
      error?: string
      refreshed?: boolean
      updated_at?: string
    }>(`/api/portal/wallpaper/bing${suffix}`)
  },
  portalDiscoverWallpapers: (params: { source: OnlineWallpaperSource; refresh?: boolean }) => {
    const q = new URLSearchParams({ source: params.source })
    if (params.refresh) q.set('refresh', '1')
    return request<{
      items: OnlineWallpaperItem[]
      source: OnlineWallpaperSource
      offline?: boolean
      error?: string
      refreshed?: boolean
      updated_at?: string
    }>(`/api/portal/wallpaper/discover?${q.toString()}`)
  },
  portalSiteMeta: (url: string) => request<SiteMetaResult>(`/api/portal/site-meta?url=${encodeURIComponent(url)}`),
  getPortalPrefs: () => request<PersonalPrefsResponse>('/api/portal/prefs'),
  savePortalPrefs: (data: unknown) =>
    request<{ ok: boolean; updated_at: string }>('/api/portal/prefs', { method: 'PUT', body: JSON.stringify(data) }),

  // 管理面
  dashboard: () => request<{ stats: any; recent_audits: AuditLog[] }>('/api/admin/dashboard'),
  getSettings: () => request<{ settings: SystemSettings }>('/api/admin/settings'),
  saveSettings: (s: SaveSystemSettingsPayload) => request<{ settings: SystemSettings }>('/api/admin/settings', { method: 'PUT', body: JSON.stringify(s) }),
  testSMTP: (payload: Partial<SaveSystemSettingsPayload> & { to_email: string }) =>
    request<{ ok: boolean; message: string }>('/api/admin/settings/smtp-test', { method: 'POST', body: JSON.stringify(payload) }),
  getAdminDefaultPortalNav: () => request<DefaultPortalNavResponse>('/api/admin/default-portal'),
  saveAdminDefaultPortalNav: (data: unknown) =>
    request<{ ok: boolean; updated_at: string }>('/api/admin/default-portal', { method: 'PUT', body: JSON.stringify(data) }),
  resetAdminDefaultPortalNav: () =>
    request<{ ok: boolean }>('/api/admin/default-portal', { method: 'DELETE' }),

  listServices: () => request<{ services: ServiceModel[] }>('/api/admin/services'),
  createService: (s: Partial<ServiceModel>) => request<{ service: ServiceModel }>('/api/admin/services', { method: 'POST', body: JSON.stringify(s) }),
  updateService: (id: number, s: Partial<ServiceModel>) => request<{ service: ServiceModel }>(`/api/admin/services/${id}`, { method: 'PUT', body: JSON.stringify(s) }),
  disableServiceWAN: (id: number) => request<{ service: ServiceModel; warning?: string }>(`/api/admin/services/${id}/disable-wan`, { method: 'POST' }),
  deleteService: (id: number) => request<{ ok: boolean }>(`/api/admin/services/${id}`, { method: 'DELETE' }),
  previewNginx: (s: Partial<ServiceModel>) => request<{ config: string }>('/api/admin/services/preview-nginx', { method: 'POST', body: JSON.stringify(s) }),
  checkServiceHealth: (id: number) => request<{ health_status: string; health_latency_ms: number }>(`/api/admin/services/${id}/health-check`, { method: 'POST' }),

  listDNSProviders: () => request<{ providers: DNSProviderMeta[] }>('/api/admin/dns-providers'),
  listDNSCredentials: () => request<{ credentials: DNSCredential[] }>('/api/admin/dns-credentials'),
  createDNSCredential: (payload: { name: string; provider: string; config: Record<string, string> }) =>
    request<{ credential: DNSCredential }>('/api/admin/dns-credentials', { method: 'POST', body: JSON.stringify(payload) }),
  testDNSCredentialDraft: (payload: { provider: string; config: Record<string, string> }) =>
    request<{ ok: boolean; message: string; domains?: string[] }>('/api/admin/dns-credentials/test', { method: 'POST', body: JSON.stringify(payload) }),
  testDNSCredential: (id: number) =>
    request<{ ok: boolean; message: string; domains?: string[] }>(`/api/admin/dns-credentials/${id}/test`, { method: 'POST' }),
  deleteDNSCredential: (id: number) => request<{ ok: boolean }>(`/api/admin/dns-credentials/${id}`, { method: 'DELETE' }),

  listCertificates: () => request<{ certificates: Certificate[] }>('/api/admin/certificates'),
  issueCertificate: (payload: { name: string; domains: string[]; dns_credential_id: number; email?: string; ca_provider?: string; auto_renew: boolean }) =>
    request<{ certificate: Certificate }>('/api/admin/certificates', { method: 'POST', body: JSON.stringify(payload) }),
  renewCertificate: (id: number) => request<{ certificate: Certificate }>(`/api/admin/certificates/${id}/renew`, { method: 'POST' }),
  deleteCertificate: (id: number) => request<{ ok: boolean }>(`/api/admin/certificates/${id}`, { method: 'DELETE' }),

  listRouters: () => request<{ routers: RouterConfig[] }>('/api/admin/routers'),
  saveRouter: (payload: any) => request<{ router: RouterConfig }>('/api/admin/routers', { method: 'POST', body: JSON.stringify(payload) }),
  deleteRouter: (id: number) => request<{ ok: boolean }>(`/api/admin/routers/${id}`, { method: 'DELETE' }),
  testRouter: (id: number) => request<{ ok: boolean; message: string }>(`/api/admin/routers/${id}/test`, { method: 'POST' }),
  listManagedRules: (routerId = 0) => request<{ rules: ManagedRule[] }>(`/api/admin/routers/managed-rules?router_id=${routerId}`),
  listRouterPortForwards: (routerId: number) =>
    request<{ router_id: number; router_name: string; rules: RemotePortForward[]; managed_count: number; external_count: number }>(`/api/admin/routers/${routerId}/port-forwards`),
  deleteRouterPortForward: (routerId: number, uuid: string) =>
    request<{ ok: boolean }>(`/api/admin/routers/${routerId}/port-forwards/${encodeURIComponent(uuid)}`, { method: 'DELETE' }),
  detectDrift: (id: number) => request<DriftReport>(`/api/admin/routers/${id}/drift`, { method: 'POST' }),
  reconcileDrift: (id: number) => request<DriftReport>(`/api/admin/routers/${id}/reconcile`, { method: 'POST' }),

  nginxConfigs: () => request<{ dry_run: boolean; files: NginxConfigFile[] }>('/api/admin/nginx/configs'),
  saveNginxConfig: (payload: { layer: 'l7' | 'l4'; name: string; content: string; create?: boolean }) =>
    request<{ ok: boolean; file: NginxConfigFile }>('/api/admin/nginx/configs', { method: 'PUT', body: JSON.stringify(payload) }),
  deleteNginxConfig: (layer: 'l7' | 'l4', name: string) =>
    request<{ ok: boolean }>(`/api/admin/nginx/configs?layer=${encodeURIComponent(layer)}&name=${encodeURIComponent(name)}`, { method: 'DELETE' }),
  nginxTest: () => request<{ ok: boolean; output: string }>('/api/admin/nginx/test', { method: 'POST' }),
  nginxReload: () => request<{ ok: boolean; output: string }>('/api/admin/nginx/reload', { method: 'POST' }),

  listUsers: () => request<{ users: User[] }>('/api/admin/users'),
  createUser: (payload: any) => request<{ user: User }>('/api/admin/users', { method: 'POST', body: JSON.stringify(payload) }),
  updateUser: (id: number, payload: any) => request<{ user: User }>(`/api/admin/users/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deleteUser: (id: number) => request<{ ok: boolean }>(`/api/admin/users/${id}`, { method: 'DELETE' }),

  listAuditLogs: (params: { action?: string; status?: string; keyword?: string; page?: number; page_size?: number }) => {
    const q = new URLSearchParams()
    if (params.action) q.set('action', params.action)
    if (params.status) q.set('status', params.status)
    if (params.keyword) q.set('keyword', params.keyword)
    if (params.page) q.set('page', String(params.page))
    if (params.page_size) q.set('page_size', String(params.page_size))
    return request<{ logs: AuditLog[]; total: number }>(`/api/admin/audit-logs?${q.toString()}`)
  },

  listAccessLogs: (params: {
    source?: string
    status_class?: string
    method?: string
    network?: string
    host?: string
    client_ip?: string
    risk_level?: string
    referer?: string
    country?: string
    security_flag?: string
    keyword?: string
    range?: string
    page?: number
    page_size?: number
  }) => {
    const q = new URLSearchParams()
    if (params.source) q.set('source', params.source)
    if (params.status_class) q.set('status_class', params.status_class)
    if (params.method) q.set('method', params.method)
    if (params.network) q.set('network', params.network)
    if (params.host) q.set('host', params.host)
    if (params.client_ip) q.set('client_ip', params.client_ip)
    if (params.risk_level) q.set('risk_level', params.risk_level)
    if (params.referer) q.set('referer', params.referer)
    if (params.country) q.set('country', params.country)
    if (params.security_flag) q.set('security_flag', params.security_flag)
    if (params.keyword) q.set('keyword', params.keyword)
    if (params.range) q.set('range', params.range)
    if (params.page) q.set('page', String(params.page))
    if (params.page_size) q.set('page_size', String(params.page_size))
    return request<{ logs: AccessLog[]; total: number; page: number; page_size: number; hosts: string[] }>(`/api/admin/access-logs?${q.toString()}`)
  },
  getAccessLogAnalytics: (params: { range?: string; source?: string; network?: string }) => {
    const q = new URLSearchParams()
    if (params.range) q.set('range', params.range)
    if (params.source) q.set('source', params.source)
    if (params.network) q.set('network', params.network)
    return request<AccessLogAnalytics>(`/api/admin/access-logs/analytics?${q.toString()}`)
  },
  getAccessLogRankings: (params: { dimension: string; range?: string; source?: string; network?: string; page?: number; page_size?: number }) => {
    const q = new URLSearchParams()
    q.set('dimension', params.dimension)
    if (params.range) q.set('range', params.range)
    if (params.source) q.set('source', params.source)
    if (params.network) q.set('network', params.network)
    if (params.page) q.set('page', String(params.page))
    if (params.page_size) q.set('page_size', String(params.page_size))
    return request<{ dimension: string; items: AccessLogRankingItem[]; total: number; page: number; page_size: number }>(`/api/admin/access-logs/analytics/rankings?${q.toString()}`)
  },
  clearAccessLogs: (olderThanDays = 0) =>
    request<{ ok: boolean; deleted: number }>(`/api/admin/access-logs?older_than_days=${olderThanDays}`, { method: 'DELETE' }),

  // 数据备份、导入导出与本地快照
  exportBackup: (opts: BackupExportOptions) =>
    requestBlob('/api/admin/backup/export', { method: 'POST', body: JSON.stringify(opts) }),
  inspectBackupFile: (file: File, passphrase = '') => {
    const fd = new FormData()
    fd.append('file', file)
    if (passphrase) fd.append('passphrase', passphrase)
    return request<BackupInspectResult>('/api/admin/backup/inspect', { method: 'POST', body: fd })
  },
  inspectLocalBackup: (filename: string, passphrase = '') =>
    request<BackupInspectResult>('/api/admin/backup/inspect', {
      method: 'POST',
      body: JSON.stringify({ filename, passphrase }),
    }),
  importBackupFile: (file: File, opts: BackupRestoreOptions) => {
    const fd = new FormData()
    fd.append('file', file)
    fd.append('options', JSON.stringify(opts))
    return request<BackupRestoreResult>('/api/admin/backup/import', { method: 'POST', body: fd })
  },
  listLocalBackups: () => request<{ backups: LocalBackupItem[]; backups_dir: string }>('/api/admin/backups'),
  createLocalBackup: (opts: BackupExportOptions) =>
    request<{ backup: LocalBackupItem }>('/api/admin/backups', { method: 'POST', body: JSON.stringify(opts) }),
  downloadLocalBackup: (filename: string) =>
    requestBlob(`/api/admin/backups/${encodeURIComponent(filename)}/download`),
  restoreLocalBackup: (filename: string, opts: BackupRestoreOptions) =>
    request<BackupRestoreResult>(`/api/admin/backups/${encodeURIComponent(filename)}/restore`, {
      method: 'POST',
      body: JSON.stringify(opts),
    }),
  deleteLocalBackup: (filename: string) =>
    request<{ ok: boolean }>(`/api/admin/backups/${encodeURIComponent(filename)}`, { method: 'DELETE' }),

  // 自动拉黑与双层防火墙联动
  getAutoBanOverview: () => request<AutoBanOverview>('/api/admin/autoban/overview'),
  saveAutoBanPolicy: (payload: AutoBanPolicy) =>
    request<{ policy: AutoBanPolicy }>('/api/admin/autoban/policy', { method: 'PUT', body: JSON.stringify(payload) }),
  listBannedIPs: (params: { status?: string; reason_type?: string; keyword?: string; page?: number; page_size?: number }) => {
    const q = new URLSearchParams()
    if (params.status) q.set('status', params.status)
    if (params.reason_type) q.set('reason_type', params.reason_type)
    if (params.keyword) q.set('keyword', params.keyword)
    if (params.page) q.set('page', String(params.page))
    if (params.page_size) q.set('page_size', String(params.page_size))
    return request<{ items: BannedIP[]; total: number; page: number; page_size: number; stats: BlacklistStats }>(`/api/admin/autoban/bans?${q.toString()}`)
  },
  createManualBan: (payload: {
    ip: string
    duration_minutes?: number
    permanent?: boolean
    reason_detail?: string
    sample_path?: string
    source?: string
  }) => request<{ item: BannedIP }>('/api/admin/autoban/bans', { method: 'POST', body: JSON.stringify(payload) }),
  unbanIP: (id: number) => request<{ item: BannedIP }>(`/api/admin/autoban/bans/${id}/unban`, { method: 'POST' }),
  deleteBanRecord: (id: number) => request<{ ok: boolean }>(`/api/admin/autoban/bans/${id}`, { method: 'DELETE' }),
  syncAutoBan: () => request<{ result: AutoBanSyncResult }>('/api/admin/autoban/sync', { method: 'POST' }),
  testAutoBanRouter: (payload: { router_id: number; alias_name: string }) =>
    request<{ ok: boolean; alias_uuid: string; rule_uuid: string }>('/api/admin/autoban/router-test', { method: 'POST', body: JSON.stringify(payload) }),
}
