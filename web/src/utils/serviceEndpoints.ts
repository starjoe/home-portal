import { L } from '@/i18n'
import type {
  RouterConfig,
  ServiceEndpoint,
  ServiceModel,
  ServicePathRoute,
  ServicePortMapping,
  SystemSettings,
} from '@/api/client'

export interface EditablePortRow {
  label: string
  proto: 'tcp' | 'udp' | 'tcp/udp'
  wan_port: number | ''
  upstream_host: string
  upstream_port: number | ''
}

export interface EditablePathRow {
  label: string
  path: string
  match_type: 'prefix' | 'exact' | 'prefer_prefix'
  upstream_scheme: '' | 'http' | 'https'
  upstream_host: string
  upstream_port: number | ''
  strip_prefix: boolean
  websocket_enabled: boolean
  read_timeout_sec: number | ''
}

export interface EditableEndpoint {
  uid: string
  id: string
  name: string
  is_primary: boolean
  protocol: 'l7' | 'l4'
  router_id: number
  domain: string
  wan_port: number | ''
  listen_port: number | ''
  upstream_scheme: 'http' | 'https'
  upstream_host: string
  upstream_port: number | ''
  cert_id: number
  force_https: boolean
  websocket_enabled: boolean
  real_ip_enabled: boolean
  auto_issue_cert: boolean
  client_max_body_size: string
  custom_nginx_config: string
  path_routes: EditablePathRow[]
  show_path_routes: boolean
  l4_direct_forward: boolean
  port_rows: EditablePortRow[]
  show_extra_ports: boolean
  range_open: boolean
  range_text: string
  range_proto: 'tcp' | 'udp' | 'tcp/udp'
  range_hint: string
  expanded: boolean
}

let uidCounter = 1
export function nextEndpointUID(prefix = 'ep'): string {
  uidCounter += 1
  return `${prefix}-${Date.now().toString(36)}-${uidCounter}`
}

export function defaultEnabledRouterId(routers: RouterConfig[]): number {
  return routers.find((r) => r.enabled && r.is_default)?.id || routers.find((r) => r.enabled)?.id || 0
}

export function toEditablePortRow(ep: Partial<ServicePortMapping>): EditablePortRow {
  return {
    label: ep.label || '',
    proto: ep.proto || 'tcp',
    wan_port: ep.wan_port && ep.wan_port > 0 ? ep.wan_port : '',
    upstream_host: ep.upstream_host || '',
    upstream_port: ep.upstream_port && ep.upstream_port > 0 ? ep.upstream_port : '',
  }
}

export function makeBlankPortRow(): EditablePortRow {
  return {
    label: '',
    proto: 'tcp',
    wan_port: '',
    upstream_host: '',
    upstream_port: '',
  }
}

export function toEditablePathRow(pr: Partial<ServicePathRoute>): EditablePathRow {
  return {
    label: pr.label || '',
    path: pr.path || '',
    match_type: pr.match_type || 'prefix',
    upstream_scheme: pr.upstream_scheme || '',
    upstream_host: pr.upstream_host || '',
    upstream_port: pr.upstream_port && pr.upstream_port > 0 ? pr.upstream_port : '',
    strip_prefix: Boolean(pr.strip_prefix),
    websocket_enabled: pr.websocket_enabled ?? true,
    read_timeout_sec: pr.read_timeout_sec && pr.read_timeout_sec > 0 ? pr.read_timeout_sec : '',
  }
}

export function makeBlankPathRow(): EditablePathRow {
  return {
    label: '',
    path: '',
    match_type: 'prefix',
    upstream_scheme: '',
    upstream_host: '',
    upstream_port: '',
    strip_prefix: false,
    websocket_enabled: true,
    read_timeout_sec: '',
  }
}

export function createBlankL7Endpoint(
  settings: SystemSettings | null,
  routers: RouterConfig[],
  fallbackHost = '',
  opts?: Partial<Pick<EditableEndpoint, 'name' | 'domain' | 'wan_port' | 'upstream_port' | 'is_primary'>>
): EditableEndpoint {
  const defPort = opts?.wan_port ?? (settings?.default_wan_https_port || 8443)
  const defDomain = opts?.domain ?? (settings?.ddns_domain ? `app.${settings.ddns_domain}` : '')
  return {
    uid: nextEndpointUID('l7'),
    id: nextEndpointUID('ep'),
    name: opts?.name || '',
    is_primary: Boolean(opts?.is_primary),
    protocol: 'l7',
    router_id: defaultEnabledRouterId(routers),
    domain: defDomain,
    wan_port: defPort,
    listen_port: '',
    upstream_scheme: 'http',
    upstream_host: fallbackHost,
    upstream_port: opts?.upstream_port ?? 8080,
    cert_id: 0,
    force_https: true,
    websocket_enabled: true,
    real_ip_enabled: true,
    auto_issue_cert: true,
    client_max_body_size: '100m',
    custom_nginx_config: '',
    path_routes: [],
    show_path_routes: false,
    l4_direct_forward: false,
    port_rows: [],
    show_extra_ports: false,
    range_open: false,
    range_text: '',
    range_proto: 'tcp',
    range_hint: '',
    expanded: true,
  }
}

export function createBlankL4Endpoint(
  routers: RouterConfig[],
  fallbackHost = '',
  opts?: {
    name?: string
    port_rows?: EditablePortRow[]
    direct?: boolean
  }
): EditableEndpoint {
  const rows = opts?.port_rows && opts.port_rows.length > 0 ? opts.port_rows : [makeBlankPortRow()]
  return {
    uid: nextEndpointUID('l4'),
    id: nextEndpointUID('ep'),
    name: opts?.name || '',
    is_primary: false,
    protocol: 'l4',
    router_id: defaultEnabledRouterId(routers),
    domain: '',
    wan_port: '',
    listen_port: '',
    upstream_scheme: 'http',
    upstream_host: fallbackHost,
    upstream_port: '',
    cert_id: 0,
    force_https: false,
    websocket_enabled: false,
    real_ip_enabled: false,
    auto_issue_cert: false,
    client_max_body_size: '100m',
    custom_nginx_config: '',
    path_routes: [],
    show_path_routes: false,
    l4_direct_forward: Boolean(opts?.direct),
    port_rows: rows,
    show_extra_ports: true,
    range_open: false,
    range_text: '',
    range_proto: 'tcp',
    range_hint: '',
    expanded: true,
  }
}

export function createMailSuitePresets(
  settings: SystemSettings | null,
  routers: RouterConfig[],
  defaultHost = ''
): EditableEndpoint[] {
  const baseDomain = settings?.ddns_domain || 'home.example.com'
  const defPort = settings?.default_wan_https_port || 443
  return [
    createBlankL7Endpoint(settings, routers, defaultHost, {
      name: L('Webmail 网页端', 'Webmail Portal'),
      domain: `mail.${baseDomain}`,
      wan_port: defPort,
      upstream_port: 8080,
      is_primary: true,
    }),
    createBlankL7Endpoint(settings, routers, defaultHost, {
      name: L('Mail 管理控制台', 'Mail Admin Console'),
      domain: `mail-admin.${baseDomain}`,
      wan_port: defPort,
      upstream_port: 8443,
      is_primary: false,
    }),
    createBlankL4Endpoint(routers, defaultHost, {
      name: L('邮件收发协议端口 (SMTP/IMAP/POP3)', 'Mail Ports (SMTP/IMAP/POP3)'),
      direct: false,
      port_rows: [
        { label: 'SMTP', proto: 'tcp', wan_port: 25, upstream_host: '', upstream_port: 25 },
        { label: 'SMTPS', proto: 'tcp', wan_port: 465, upstream_host: '', upstream_port: 465 },
        { label: 'Submission', proto: 'tcp', wan_port: 587, upstream_host: '', upstream_port: 587 },
        { label: 'IMAPS', proto: 'tcp', wan_port: 993, upstream_host: '', upstream_port: 993 },
        { label: 'POP3S', proto: 'tcp', wan_port: 995, upstream_host: '', upstream_port: 995 },
      ],
    }),
  ]
}

export function cloneEditableEndpoint(src: EditableEndpoint): EditableEndpoint {
  return {
    ...src,
    uid: nextEndpointUID(src.protocol),
    id: nextEndpointUID('ep'),
    name: src.name ? `${src.name} (${L('副本', 'Copy')})` : '',
    is_primary: false,
    path_routes: src.path_routes.map((r) => ({ ...r })),
    port_rows: src.port_rows.map((p) => ({ ...p })),
    expanded: true,
  }
}

export function endpointsFromService(
  svc: Partial<ServiceModel> | null | undefined,
  settings: SystemSettings | null,
  routers: RouterConfig[]
): EditableEndpoint[] {
  const defRouter = defaultEnabledRouterId(routers)
  if (!svc) {
    return [createBlankL7Endpoint(settings, routers, '', { is_primary: true })]
  }

  const fromRecord = (ep: Partial<ServiceEndpoint>, idx: number): EditableEndpoint => {
    const proto: 'l7' | 'l4' = ep.protocol === 'l4' ? 'l4' : 'l7'
    const wanPort = ep.wan_port && ep.wan_port > 0 ? ep.wan_port : ''
    const listenPort =
      proto === 'l7' && ep.listen_port && ep.listen_port > 0 && ep.listen_port !== ep.wan_port
        ? ep.listen_port
        : ''
    const rows: EditablePortRow[] = []
    if (proto === 'l4') {
      if ((ep.wan_port || 0) > 0 || (ep.upstream_port || 0) > 0) {
        rows.push({
          label: '',
          proto: ep.l4_proto || 'tcp',
          wan_port: ep.wan_port && ep.wan_port > 0 ? ep.wan_port : '',
          upstream_host: '',
          upstream_port: ep.upstream_port && ep.upstream_port > 0 ? ep.upstream_port : '',
        })
      }
      for (const extra of ep.extra_ports || []) {
        rows.push(toEditablePortRow(extra))
      }
      if (rows.length === 0) rows.push(makeBlankPortRow())
    } else {
      for (const extra of ep.extra_ports || []) {
        rows.push(toEditablePortRow(extra))
      }
    }
    const pathRows = (ep.path_routes || []).map(toEditablePathRow)
    return {
      uid: nextEndpointUID(proto),
      id: ep.id || nextEndpointUID('ep'),
      name: ep.name || '',
      is_primary: Boolean(ep.is_primary) || idx === 0,
      protocol: proto,
      router_id: ep.router_id && ep.router_id > 0 ? ep.router_id : svc.router_id && svc.router_id > 0 ? svc.router_id : defRouter,
      domain: ep.domain || '',
      wan_port: wanPort,
      listen_port: listenPort,
      upstream_scheme: ep.upstream_scheme === 'https' ? 'https' : 'http',
      upstream_host: ep.upstream_host || '',
      upstream_port: ep.upstream_port && ep.upstream_port > 0 ? ep.upstream_port : '',
      cert_id: ep.cert_id || 0,
      force_https: ep.force_https ?? proto === 'l7',
      websocket_enabled: ep.websocket_enabled ?? proto === 'l7',
      real_ip_enabled: ep.real_ip_enabled ?? proto === 'l7',
      auto_issue_cert: ep.auto_issue_cert ?? true,
      client_max_body_size: ep.client_max_body_size || '100m',
      custom_nginx_config: ep.custom_nginx_config || '',
      path_routes: pathRows,
      show_path_routes: pathRows.length > 0,
      l4_direct_forward: Boolean(ep.l4_direct_forward),
      port_rows: rows,
      show_extra_ports: proto === 'l4' || rows.length > 0,
      range_open: false,
      range_text: '',
      range_proto: 'tcp',
      range_hint: '',
      expanded: idx === 0,
    }
  }

  if (svc.endpoints && svc.endpoints.length > 0) {
    return svc.endpoints.map((ep, i) => fromRecord(ep, i))
  }

  if (!svc.expose_wan && !svc.domain && !svc.upstream_host) {
    return [createBlankL7Endpoint(settings, routers, '', { is_primary: true })]
  }

  return [
    fromRecord(
      {
        id: 'primary',
        name: svc.name || '',
        is_primary: true,
        protocol: svc.protocol || 'l7',
        router_id: svc.router_id || defRouter,
        domain: svc.domain,
        wan_port: svc.wan_port,
        listen_port: svc.listen_port,
        upstream_scheme: svc.upstream_scheme,
        upstream_host: svc.upstream_host,
        upstream_port: svc.upstream_port,
        cert_id: svc.cert_id,
        force_https: svc.force_https,
        websocket_enabled: svc.websocket_enabled,
        real_ip_enabled: svc.real_ip_enabled,
        auto_issue_cert: svc.auto_issue_cert,
        client_max_body_size: svc.client_max_body_size,
        custom_nginx_config: svc.custom_nginx_config,
        path_routes: svc.path_routes,
        l4_proto: svc.l4_proto,
        l4_direct_forward: svc.l4_direct_forward,
        extra_ports: svc.extra_ports,
      },
      0
    ),
  ]
}

export function validateAndBuildEndpoints(
  list: EditableEndpoint[],
  settings: SystemSettings | null,
  routers: RouterConfig[]
): {
  endpoints: ServiceEndpoint[]
  legacyFields: Partial<ServiceModel>
  error?: string
} {
  if (!list || list.length === 0) {
    return {
      endpoints: [],
      legacyFields: {},
      error: L('请至少添加 1 条外网反代或端口转发业务', 'Please add at least 1 reverse proxy or port forwarding endpoint'),
    }
  }

  const defRouter = defaultEnabledRouterId(routers)
  const built: ServiceEndpoint[] = []

  const hasExplicitPrimary = list.some((e) => e.is_primary)
  const firstL7Idx = list.findIndex((e) => e.protocol === 'l7')

  for (let i = 0; i < list.length; i++) {
    const ep = list[i]
    const label = ep.name.trim() || `${ep.protocol === 'l7' ? 'L7' : 'L4'} #${i + 1}`
    const rid = Number(ep.router_id) || defRouter

    const validPortRows = ep.port_rows.filter((r) => Number(r.wan_port) > 0)
    for (const r of validPortRows) {
      const wp = Number(r.wan_port)
      if (!Number.isInteger(wp) || wp <= 0 || wp > 65535) {
        return {
          endpoints: [],
          legacyFields: {},
          error: L(`「${label}」外网端口 (${r.wan_port}) 必须在 1-65535 之间`, `"${label}" WAN port (${r.wan_port}) must be between 1 and 65535`),
        }
      }
      if (r.upstream_port !== '' && (!Number.isInteger(Number(r.upstream_port)) || Number(r.upstream_port) <= 0 || Number(r.upstream_port) > 65535)) {
        return {
          endpoints: [],
          legacyFields: {},
          error: L(`「${label}」上游端口 (${r.upstream_port}) 必须在 1-65535 之间`, `"${label}" upstream port (${r.upstream_port}) must be between 1 and 65535`),
        }
      }
    }

    const isPrimary = hasExplicitPrimary ? Boolean(ep.is_primary) : firstL7Idx >= 0 ? i === firstL7Idx : i === 0

    if (ep.protocol === 'l4') {
      if (validPortRows.length === 0) {
        return {
          endpoints: [],
          legacyFields: {},
          error: L(`「${label}」L4 模式下请至少配置 1 条有效的外网端口映射`, `"${label}" requires at least 1 valid WAN port mapping in L4 mode`),
        }
      }
      const defaultHost = ep.upstream_host.trim()
      const first = validPortRows[0]
      const firstHost = first.upstream_host.trim()
      const mainHost = firstHost || defaultHost
      if (!mainHost) {
        return {
          endpoints: [],
          legacyFields: {},
          error: L(`「${label}」请填写默认上游内网 IP`, `"${label}" requires a default upstream LAN IP`),
        }
      }
      const firstWan = Number(first.wan_port)
      const firstUp = Number(first.upstream_port) > 0 ? Number(first.upstream_port) : firstWan
      const extraPorts: ServicePortMapping[] = validPortRows.slice(1).map((r) => {
        const wp = Number(r.wan_port)
        const up = Number(r.upstream_port) > 0 ? Number(r.upstream_port) : wp
        let host = r.upstream_host.trim()
        if (!host && firstHost && firstHost !== defaultHost) {
          host = defaultHost
        }
        return {
          label: r.label.trim(),
          proto: r.proto || 'tcp',
          wan_port: wp,
          listen_port: wp,
          upstream_host: host,
          upstream_port: up,
        }
      })
      built.push({
        id: ep.id || nextEndpointUID('ep'),
        name: ep.name.trim(),
        is_primary: isPrimary,
        protocol: 'l4',
        router_id: rid,
        wan_port: firstWan,
        listen_port: firstWan,
        upstream_host: mainHost,
        upstream_port: firstUp,
        force_https: false,
        websocket_enabled: false,
        real_ip_enabled: false,
        l4_proto: first.proto || 'tcp',
        l4_direct_forward: Boolean(ep.l4_direct_forward),
        extra_ports: extraPorts,
      })
      continue
    }

    const domain = ep.domain.trim()
    if (!domain) {
      return {
        endpoints: [],
        legacyFields: {},
        error: L(`「${label}」请填写外网反代域名`, `"${label}" requires a public domain`),
      }
    }
    const wanPort = Number(ep.wan_port) || settings?.default_wan_https_port || 8443
    if (!Number.isInteger(wanPort) || wanPort <= 0 || wanPort > 65535) {
      return {
        endpoints: [],
        legacyFields: {},
        error: L(`「${label}」L7 外网入口端口必须在 1-65535 之间`, `"${label}" L7 WAN port must be between 1 and 65535`),
      }
    }
    let listenPort = 0
    if (ep.listen_port !== '' && ep.listen_port !== null && ep.listen_port !== undefined) {
      const lp = Number(ep.listen_port)
      if (!Number.isInteger(lp) || lp <= 0 || lp > 65535) {
        return {
          endpoints: [],
          legacyFields: {},
          error: L(`「${label}」本机 Nginx 监听端口 (${ep.listen_port}) 必须在 1-65535 之间`, `"${label}" local Nginx listen port (${ep.listen_port}) must be between 1 and 65535`),
        }
      }
      listenPort = lp
    }
    const upHost = ep.upstream_host.trim()
    const upPort = Number(ep.upstream_port) || 0
    if (!upHost) {
      return {
        endpoints: [],
        legacyFields: {},
        error: L(`「${label}」请填写上游内网 IP`, `"${label}" requires an upstream LAN IP`),
      }
    }
    if (!Number.isInteger(upPort) || upPort <= 0 || upPort > 65535) {
      return {
        endpoints: [],
        legacyFields: {},
        error: L(`「${label}」上游端口必须在 1-65535 之间`, `"${label}" upstream port must be between 1 and 65535`),
      }
    }

    const activePathRows = ep.path_routes.filter((r) => r.path.trim() !== '' || Number(r.upstream_port) > 0)
    const builtRoutes: ServicePathRoute[] = []
    for (const r of activePathRows) {
      const p = r.path.trim()
      if (!p.startsWith('/') || p === '/') {
        return {
          endpoints: [],
          legacyFields: {},
          error: L(`「${label}」子路径「${r.path || '(空)'}」必须以 / 开头且不能为根路径 /`, `"${label}" sub-path "${r.path || '(empty)'}" must start with / and cannot be /`),
        }
      }
      const rUp = Number(r.upstream_port)
      if (!rUp || rUp <= 0 || rUp > 65535) {
        return {
          endpoints: [],
          legacyFields: {},
          error: L(`「${label}」子路径「${p}」的上游端口必须在 1-65535 之间`, `"${label}" upstream port for sub-path "${p}" must be between 1 and 65535`),
        }
      }
      const timeout = r.read_timeout_sec !== '' ? Number(r.read_timeout_sec) : 0
      if (timeout !== 0 && (timeout < 5 || timeout > 86400)) {
        return {
          endpoints: [],
          legacyFields: {},
          error: L(`「${label}」子路径「${p}」的读取超时需留空（默认 300s）或在 5-86400 秒之间`, `"${label}" read timeout for "${p}" must be empty or between 5 and 86400s`),
        }
      }
      builtRoutes.push({
        label: r.label.trim(),
        path: p,
        match_type: r.match_type || 'prefix',
        upstream_scheme: r.upstream_scheme || '',
        upstream_host: r.upstream_host.trim(),
        upstream_port: rUp,
        strip_prefix: r.match_type === 'exact' ? false : Boolean(r.strip_prefix),
        websocket_enabled: Boolean(r.websocket_enabled),
        read_timeout_sec: timeout > 0 ? timeout : undefined,
      })
    }

    built.push({
      id: ep.id || nextEndpointUID('ep'),
      name: ep.name.trim(),
      is_primary: isPrimary,
      protocol: 'l7',
      router_id: rid,
      domain,
      wan_port: wanPort,
      listen_port: listenPort,
      upstream_scheme: ep.upstream_scheme || 'http',
      upstream_host: upHost,
      upstream_port: upPort,
      cert_id: Number(ep.cert_id) || 0,
      force_https: Boolean(ep.force_https),
      websocket_enabled: Boolean(ep.websocket_enabled),
      real_ip_enabled: Boolean(ep.real_ip_enabled),
      auto_issue_cert: Boolean(ep.auto_issue_cert),
      client_max_body_size: (ep.client_max_body_size || '').trim() || '100m',
      custom_nginx_config: ep.custom_nginx_config || '',
      path_routes: builtRoutes,
      l4_direct_forward: Boolean(ep.l4_direct_forward),
      extra_ports: validPortRows.map((r) => {
        const wp = Number(r.wan_port)
        const up = Number(r.upstream_port) > 0 ? Number(r.upstream_port) : wp
        return {
          label: r.label.trim(),
          proto: r.proto || 'tcp',
          wan_port: wp,
          listen_port: wp,
          upstream_host: r.upstream_host.trim(),
          upstream_port: up,
        }
      }),
    })
  }

  const primary = built.find((e) => e.is_primary && e.protocol === 'l7') || built.find((e) => e.protocol === 'l7') || built[0]
  return {
    endpoints: built,
    legacyFields: {
      protocol: primary.protocol,
      router_id: primary.router_id,
      domain: primary.domain || '',
      wan_port: primary.wan_port || 8443,
      listen_port: primary.listen_port || 0,
      upstream_scheme: primary.upstream_scheme || 'http',
      upstream_host: primary.upstream_host || '',
      upstream_port: primary.upstream_port || 0,
      cert_id: primary.cert_id || 0,
      force_https: primary.force_https,
      websocket_enabled: primary.websocket_enabled,
      real_ip_enabled: primary.real_ip_enabled,
      auto_issue_cert: primary.auto_issue_cert ?? true,
      client_max_body_size: primary.client_max_body_size || '100m',
      custom_nginx_config: primary.custom_nginx_config || '',
      path_routes: primary.path_routes || [],
      l4_proto: primary.l4_proto || 'tcp',
      l4_direct_forward: Boolean(primary.l4_direct_forward),
      extra_ports: primary.extra_ports || [],
    },
  }
}
