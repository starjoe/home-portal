<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ChevronDown, ChevronRight, Copy, Eye, Plus, Star, Trash2 } from 'lucide-vue-next'
import { api, type Certificate, type RouterConfig, type ServiceModel, type SystemSettings } from '@/api/client'
import { L } from '@/i18n'
import {
  cloneEditableEndpoint,
  createBlankL4Endpoint,
  createBlankL7Endpoint,
  createMailSuitePresets,
  makeBlankPathRow,
  makeBlankPortRow,
  validateAndBuildEndpoints,
  type EditableEndpoint,
} from '@/utils/serviceEndpoints'

const props = withDefaults(
  defineProps<{
    modelValue: EditableEndpoint[]
    serviceId?: number
    services?: ServiceModel[]
    certs: Certificate[]
    routers: RouterConfig[]
    settings: SystemSettings | null
    lanUrl?: string
    externalUrl?: string
    preferredLayer?: 'l7' | 'l4'
    showPreviewButton?: boolean
    previewContext?: Partial<ServiceModel>
  }>(),
  {
    serviceId: 0,
    services: () => [],
    lanUrl: '',
    externalUrl: '',
    showPreviewButton: true,
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', next: EditableEndpoint[]): void
}>()

const previewing = ref(false)
const previewText = ref('')
const previewError = ref('')

watch(
  () => [props.serviceId, props.preferredLayer],
  () => {
    previewText.value = ''
    previewError.value = ''
  }
)

const summaryStats = computed(() => {
  let l7 = 0
  let l4 = 0
  for (const ep of props.modelValue) {
    if (ep.protocol === 'l4') l4++
    else l7++
  }
  return { total: props.modelValue.length, l7, l4 }
})

function guessDefaultUpstreamHost(): string {
  for (const ep of props.modelValue) {
    if (ep.upstream_host.trim()) return ep.upstream_host.trim()
  }
  return ''
}

function addL7Endpoint() {
  const host = guessDefaultUpstreamHost()
  const nextItem = createBlankL7Endpoint(props.settings, props.routers, host, {
    is_primary: props.modelValue.length === 0,
  })
  const next = props.modelValue.map((item) => ({ ...item }))
  next.push(nextItem)
  emit('update:modelValue', next)
}

function addL4Endpoint() {
  const host = guessDefaultUpstreamHost()
  const nextItem = createBlankL4Endpoint(props.routers, host)
  const next = props.modelValue.map((item) => ({ ...item }))
  next.push(nextItem)
  emit('update:modelValue', next)
}

function applyMailPreset() {
  const host = guessDefaultUpstreamHost()
  const presets = createMailSuitePresets(props.settings, props.routers, host)
  const existingDomains = new Set(
    props.modelValue
      .filter((e) => e.protocol === 'l7')
      .map((e) => e.domain.trim().toLowerCase())
      .filter(Boolean)
  )
  const hasAnyValid = props.modelValue.some(
    (e) =>
      (e.protocol === 'l7' && (e.domain.trim() || e.upstream_host.trim())) ||
      (e.protocol === 'l4' && e.port_rows.some((r) => Number(r.wan_port) > 0))
  )
  const next: EditableEndpoint[] = hasAnyValid ? [...props.modelValue] : []
  for (const preset of presets) {
    if (preset.protocol === 'l7' && existingDomains.has(preset.domain.trim().toLowerCase())) {
      continue
    }
    if (next.length > 0) {
      preset.is_primary = false
    }
    next.push(preset)
  }
  if (next.length > 0 && !next.some((e) => e.is_primary)) {
    const firstL7 = next.find((e) => e.protocol === 'l7') || next[0]
    firstL7.is_primary = true
  }
  emit('update:modelValue', next)
}

function removeEndpoint(idx: number) {
  if (props.modelValue.length <= 1) return
  const next = props.modelValue.filter((_, i) => i !== idx)
  if (!next.some((e) => e.is_primary) && next.length > 0) {
    const firstL7 = next.find((e) => e.protocol === 'l7') || next[0]
    firstL7.is_primary = true
  }
  emit('update:modelValue', next)
}

function duplicateEndpoint(idx: number) {
  const src = props.modelValue[idx]
  if (!src) return
  const copy = cloneEditableEndpoint(src)
  const next = [...props.modelValue]
  next.splice(idx + 1, 0, copy)
  emit('update:modelValue', next)
}

function setPrimaryEndpoint(idx: number) {
  const next = props.modelValue.map((ep, i) => ({
    ...ep,
    is_primary: i === idx,
  }))
  emit('update:modelValue', next)
}

function onProtocolChange(ep: EditableEndpoint) {
  ep.range_open = false
  ep.range_hint = ''
  if (ep.protocol === 'l4') {
    if (ep.port_rows.length === 0) {
      ep.port_rows.push(makeBlankPortRow())
    }
    ep.show_extra_ports = true
  } else {
    if (ep.port_rows.every((r) => !r.wan_port && !r.upstream_port && !r.label && !r.upstream_host)) {
      ep.port_rows = []
      ep.show_extra_ports = false
    } else {
      ep.show_extra_ports = ep.port_rows.length > 0
    }
    if (!ep.wan_port) {
      ep.wan_port = props.settings?.default_wan_https_port || 8443
    }
    if (!ep.upstream_port) {
      ep.upstream_port = 8080
    }
  }
}

function effectiveRouterId(ep: EditableEndpoint): number {
  const rid = Number(ep.router_id) || 0
  if (rid > 0) return rid
  return (
    props.routers.find((r) => r.enabled && r.is_default)?.id ||
    props.routers.find((r) => r.enabled)?.id ||
    0
  )
}

function sharedWanListenPortFor(ep: EditableEndpoint): number {
  const wanPort = Number(ep.wan_port) || 0
  if (ep.protocol !== 'l7' || wanPort <= 0) return 0
  const rid = effectiveRouterId(ep)

  const peer = props.modelValue.find(
    (other) =>
      other.uid !== ep.uid &&
      other.protocol === 'l7' &&
      Number(other.wan_port) === wanPort &&
      (rid === 0 || effectiveRouterId(other) === rid) &&
      Number(other.listen_port) > 0 &&
      Number(other.listen_port) !== wanPort
  )
  if (peer && Number(peer.listen_port) > 0) {
    return Number(peer.listen_port)
  }

  const matched = (props.services || []).find((s) => {
    if (s.id === (props.serviceId || 0) || !s.expose_wan) return false
    if (s.status !== 'running' && s.status !== 'drift') return false
    const list = s.endpoints && s.endpoints.length > 0 ? s.endpoints : [s]
    return list.some(
      (item: any) =>
        item.protocol === 'l7' &&
        item.wan_port === wanPort &&
        (rid === 0 || (item.router_id || s.router_id) === rid) &&
        item.listen_port > 0 &&
        item.listen_port !== item.wan_port
    )
  })
  if (!matched) return 0
  const matchedList = matched.endpoints && matched.endpoints.length > 0 ? matched.endpoints : [matched]
  const found: any = matchedList.find(
    (item: any) =>
      item.protocol === 'l7' &&
      item.wan_port === wanPort &&
      (rid === 0 || (item.router_id || matched.router_id) === rid) &&
      item.listen_port > 0 &&
      item.listen_port !== item.wan_port
  )
  return found?.listen_port || 0
}

function effectiveL7ListenPortFor(ep: EditableEndpoint): number {
  const explicit = Number(ep.listen_port) || 0
  if (explicit > 0) return explicit
  const shared = sharedWanListenPortFor(ep)
  if (shared > 0) return shared
  return Number(ep.wan_port) || props.settings?.default_wan_https_port || 8443
}

function computedWanPreviewFor(ep: EditableEndpoint): string {
  if (ep.protocol !== 'l7') return ''
  const domain = ep.domain.trim()
  if (!domain) return ''
  const scheme = ep.force_https ? 'https' : 'http'
  const port = Number(ep.wan_port) || props.settings?.default_wan_https_port || 8443
  const baseURL =
    (scheme === 'https' && port === 443) || (scheme === 'http' && port === 80) || port <= 0
      ? `${scheme}://${domain}`
      : `${scheme}://${domain}:${port}`

  if (ep.is_primary) {
    const ext = (props.externalUrl || '').trim()
    if (ext) {
      if (ext.startsWith('http://') || ext.startsWith('https://') || ext.includes('://')) return ext
      if (ext === '/') return baseURL
      return ext.startsWith('/') ? `${baseURL}${ext}` : `${baseURL}/${ext}`
    }
    const lan = (props.lanUrl || '').trim()
    if (lan.startsWith('http://') || lan.startsWith('https://')) {
      try {
        const u = new URL(lan)
        const suffix = `${u.pathname}${u.search}${u.hash}`
        if (suffix && suffix !== '/') return `${baseURL}${suffix}`
      } catch {
        // ignore invalid URL
      }
    }
  }
  return baseURL
}

function endpointSummaryText(ep: EditableEndpoint): string {
  if (ep.protocol === 'l7') {
    const dom = ep.domain.trim() || L('未填域名', 'No domain')
    const wan = ep.wan_port || props.settings?.default_wan_https_port || 8443
    const listen = effectiveL7ListenPortFor(ep)
    const up = ep.upstream_host.trim() ? `${ep.upstream_host.trim()}:${ep.upstream_port || 8080}` : L('未填上游', 'No upstream')
    const portTag = listen !== Number(wan) ? `:${wan}→:${listen}` : `:${wan}`
    return `${dom}${portTag} → ${up}`
  }
  const ports = ep.port_rows
    .filter((r) => Number(r.wan_port) > 0)
    .map((r) => `${r.wan_port}/${r.proto.toUpperCase()}`)
  const portSummary = ports.length > 0 ? ports.slice(0, 4).join(', ') + (ports.length > 4 ? ` (+${ports.length - 4})` : '') : L('未配置端口', 'No ports')
  return `${ep.l4_direct_forward ? L('直通 DNAT', 'Direct DNAT') : 'Stream'} · ${portSummary}`
}

function addExtraPort(ep: EditableEndpoint) {
  if (ep.protocol === 'l7') {
    ep.show_extra_ports = true
  }
  ep.port_rows.push(makeBlankPortRow())
}

function removeExtraPort(ep: EditableEndpoint, idx: number) {
  ep.port_rows.splice(idx, 1)
  if (ep.protocol === 'l4' && ep.port_rows.length === 0) {
    ep.port_rows.push(makeBlankPortRow())
  } else if (ep.protocol === 'l7' && ep.port_rows.length === 0) {
    ep.show_extra_ports = false
  }
}

function addPathRoute(ep: EditableEndpoint) {
  ep.show_path_routes = true
  ep.path_routes.push(makeBlankPathRow())
}

function removePathRoute(ep: EditableEndpoint, idx: number) {
  ep.path_routes.splice(idx, 1)
  if (ep.path_routes.length === 0) {
    ep.show_path_routes = false
  }
}

function applyRustDeskWSPreset(ep: EditableEndpoint) {
  ep.show_path_routes = true
  ep.path_routes = ep.path_routes.filter((r) => Boolean(r.path.trim() || r.upstream_port || r.label.trim() || r.upstream_host.trim()))
  const existing = new Set(ep.path_routes.map((r) => r.path.trim()))
  const presets = [
    {
      label: 'RustDesk ID WS',
      path: '/ws/id',
      match_type: 'prefix' as const,
      upstream_scheme: '' as const,
      upstream_host: '',
      upstream_port: 21118,
      strip_prefix: false,
      websocket_enabled: true,
      read_timeout_sec: 120,
    },
    {
      label: 'RustDesk Relay WS',
      path: '/ws/relay',
      match_type: 'prefix' as const,
      upstream_scheme: '' as const,
      upstream_host: '',
      upstream_port: 21119,
      strip_prefix: false,
      websocket_enabled: true,
      read_timeout_sec: 120,
    },
  ]
  for (const item of presets) {
    if (!existing.has(item.path)) {
      ep.path_routes.push(item)
    }
  }
}

function applyPortRange(ep: EditableEndpoint) {
  ep.range_hint = ''
  const raw = ep.range_text.trim()
  if (!raw) {
    ep.range_hint = L('请输入端口范围（如 21115-21119）或逗号分隔端口', 'Enter a port range (e.g. 21115-21119) or comma-separated ports')
    return
  }
  const ports: number[] = []
  for (const part of raw.split(/[,，\s]+/).filter(Boolean)) {
    const m = part.match(/^(\d+)-(\d+)$/)
    if (m) {
      const start = Number(m[1])
      const end = Number(m[2])
      if (start <= 0 || end > 65535 || start > end) {
        ep.range_hint = L(`端口段「${part}」不合法`, `Invalid port range "${part}"`)
        return
      }
      if (end - start + 1 > 50) {
        ep.range_hint = L('单次批量添加最多支持 50 个连续端口', 'At most 50 consecutive ports can be added at once')
        return
      }
      for (let p = start; p <= end; p++) ports.push(p)
    } else if (/^\d+$/.test(part)) {
      const p = Number(part)
      if (p <= 0 || p > 65535) {
        ep.range_hint = L(`端口「${part}」必须在 1-65535 之间`, `Port "${part}" must be between 1 and 65535`)
        return
      }
      ports.push(p)
    } else {
      ep.range_hint = L(`无法识别端口格式「${part}」`, `Unrecognized port format "${part}"`)
      return
    }
  }

  ep.port_rows = ep.port_rows.filter((r) => Boolean(r.wan_port || r.upstream_port || r.label || r.upstream_host))

  const existing = new Set<number>(
    [
      ...(ep.protocol === 'l7' ? [Number(ep.wan_port) || 0] : []),
      ...ep.port_rows.map((e) => Number(e.wan_port) || 0),
    ].filter((p) => p > 0)
  )
  let added = 0
  for (const p of ports) {
    if (existing.has(p)) continue
    existing.add(p)
    ep.port_rows.push({
      label: '',
      proto: ep.range_proto,
      wan_port: p,
      upstream_host: '',
      upstream_port: p,
    })
    added++
  }
  if (added === 0) {
    if (ep.protocol === 'l4' && ep.port_rows.length === 0) {
      ep.port_rows.push(makeBlankPortRow())
    }
    ep.range_hint = L('所选端口均已存在，未新增重复项', 'All selected ports already exist; no duplicates added')
    return
  }
  if (ep.protocol === 'l7') {
    ep.show_extra_ports = true
  }
  ep.range_text = ''
  ep.range_open = false
}

async function handlePreview() {
  previewing.value = true
  previewError.value = ''
  try {
    const { endpoints, legacyFields, error } = validateAndBuildEndpoints(props.modelValue, props.settings, props.routers)
    if (error) {
      previewError.value = error
      return
    }
    const payload: Partial<ServiceModel> = {
      ...(props.previewContext || {}),
      id: props.serviceId || props.previewContext?.id || 0,
      name: props.previewContext?.name || 'Service',
      expose_wan: true,
      ...legacyFields,
      endpoints,
    }
    const res = await api.previewNginx(payload)
    previewText.value = res.config
  } catch (e: any) {
    previewError.value = e.message || L('预览配置失败', 'Failed to preview configuration')
  } finally {
    previewing.value = false
  }
}
</script>

<template>
  <div class="space-y-4">
    <!-- 业务组顶部工具栏 -->
    <div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-white/[0.08] bg-white/[0.02] px-3.5 py-2.5">
      <div class="text-xs text-zinc-300">
        <span class="font-semibold text-zinc-100">{{ L('外网业务编排组', 'External Business Group') }}</span>
        <span class="ml-2 text-zinc-400">
          {{ L(`共 ${summaryStats.total} 项`, `${summaryStats.total} total`) }} ·
          <span class="text-sky-300 font-medium">{{ summaryStats.l7 }}×L7</span> ·
          <span class="text-teal-300 font-medium">{{ summaryStats.l4 }}×L4</span>
        </span>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button type="button" @click="applyMailPreset" class="hl-btn border border-violet-400/30 bg-violet-400/10 px-2.5 py-1 text-xs text-violet-300 hover:bg-violet-400/20">
          {{ L('+ 邮件套件预设', '+ Mail Suite Preset') }}
        </button>
        <button type="button" @click="addL7Endpoint" class="hl-btn border border-sky-400/30 bg-sky-400/12 px-2.5 py-1 text-xs text-sky-300 hover:bg-sky-400/20">
          <Plus class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ L('添加 L7 反代', 'Add L7 Proxy') }}</span>
        </button>
        <button type="button" @click="addL4Endpoint" class="hl-btn border border-teal-400/30 bg-teal-400/12 px-2.5 py-1 text-xs text-teal-300 hover:bg-teal-400/20">
          <Plus class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ L('添加 L4 转发', 'Add L4 Forward') }}</span>
        </button>
      </div>
    </div>

    <!-- 业务卡片列表 -->
    <div class="space-y-3">
      <div
        v-for="(ep, idx) in modelValue"
        :key="ep.uid"
        class="rounded-xl border border-white/[0.09] bg-[#0b0b0f]/75 overflow-hidden"
      >
        <!-- 卡片头部栏 -->
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-white/[0.06] bg-white/[0.02] px-3.5 py-2.5">
          <button
            type="button"
            @click="ep.expanded = !ep.expanded"
            class="flex items-center gap-2 min-w-0 text-left cursor-pointer"
          >
            <component :is="ep.expanded ? ChevronDown : ChevronRight" class="h-4 w-4 text-zinc-400 shrink-0" aria-hidden="true" />
            <span
              :class="[
                'inline-flex items-center rounded-md px-1.5 py-0.5 font-mono text-[11px] font-semibold uppercase shrink-0',
                ep.protocol === 'l7' ? 'bg-sky-400/15 text-sky-300' : 'bg-teal-400/15 text-teal-300'
              ]"
            >
              {{ ep.protocol }}
            </span>
            <span class="font-semibold text-[13px] text-zinc-100 truncate">
              {{ ep.name.trim() || (ep.protocol === 'l7' ? L(`L7 反代业务 #${idx + 1}`, `L7 Proxy #${idx + 1}`) : L(`L4 端口转发 #${idx + 1}`, `L4 Forward #${idx + 1}`)) }}
            </span>
            <span v-if="ep.is_primary" class="inline-flex items-center gap-1 rounded-full border border-amber-400/30 bg-amber-400/10 px-2 py-0.5 text-[11px] font-medium text-amber-300 shrink-0">
              <Star class="h-3 w-3" aria-hidden="true" />
              <span>{{ L('主入口', 'Primary') }}</span>
            </span>
            <span class="hidden sm:inline truncate font-mono text-xs text-zinc-400">
              · {{ endpointSummaryText(ep) }}
            </span>
          </button>

          <div class="flex items-center gap-1 shrink-0">
            <button
              v-if="!ep.is_primary"
              type="button"
              @click="setPrimaryEndpoint(idx)"
              class="rounded-lg px-2 py-1 text-xs text-zinc-400 hover:bg-amber-400/15 hover:text-amber-300 transition-colors cursor-pointer"
              :title="L('设为主入口（用于门户卡片跳转）', 'Set as primary entry (used for portal card link)')"
            >
              {{ L('设为主入口', 'Set Primary') }}
            </button>
            <button
              type="button"
              @click="duplicateEndpoint(idx)"
              class="rounded-lg p-1.5 text-zinc-400 hover:bg-white/[0.06] hover:text-sky-300 transition-colors cursor-pointer"
              :title="L('复制此业务', 'Duplicate endpoint')"
            >
              <Copy class="h-3.5 w-3.5" aria-hidden="true" />
            </button>
            <button
              v-if="modelValue.length > 1"
              type="button"
              @click="removeEndpoint(idx)"
              class="rounded-lg p-1.5 text-zinc-400 hover:bg-rose-500/15 hover:text-rose-300 transition-colors cursor-pointer"
              :title="L('移除此业务', 'Remove endpoint')"
            >
              <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
            </button>
          </div>
        </div>

        <!-- 卡片内容区（与图一布局保持一致） -->
        <div v-show="ep.expanded" class="p-4 space-y-4">
          <div v-if="modelValue.length > 1" class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label class="hl-label">{{ L('业务名称 / 备注', 'Endpoint Name / Note') }}</label>
              <input v-model="ep.name" class="hl-input" :placeholder="ep.protocol === 'l7' ? L('如 Webmail / 管理后台', 'e.g. Webmail / Admin') : L('如 SMTP / IMAP 端口组', 'e.g. SMTP / IMAP Ports')" />
            </div>
            <div class="flex items-end pb-1 text-xs text-zinc-400">
              {{ L('同应用内多条 L7 共用同一外网端口时将自动合并端口转发规则；所有业务统一联动签发/Nginx/路由器并在失败时整体回滚。', 'Multiple L7 endpoints sharing the same WAN port reuse one router forward rule; all endpoints orchestrate atomically with rollback.') }}
            </div>
          </div>

          <!-- L7 模式 -->
          <template v-if="ep.protocol === 'l7'">
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div>
                <label class="hl-label">{{ L('代理协议层级', 'Proxy Protocol Layer') }}</label>
                <select v-model="ep.protocol" @change="onProtocolChange(ep)" class="hl-select">
                  <option value="l7">{{ L('L7 HTTP / HTTPS 反代', 'L7 HTTP / HTTPS Reverse Proxy') }}</option>
                  <option value="l4">L4 Stream (TCP/UDP)</option>
                </select>
              </div>
              <div>
                <label class="hl-label">{{ L('外网反代域名 *', 'Public Domain *') }}</label>
                <input v-model="ep.domain" spellcheck="false" autocapitalize="none" class="hl-input font-mono text-[13px]" placeholder="jellyfin.home.example.com" />
              </div>
            </div>

            <div class="space-y-1.5">
              <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div>
                  <label class="hl-label">{{ L('外网入口端口 (WAN) *', 'WAN Entry Port *') }}</label>
                  <input
                    v-model.number="ep.wan_port"
                    type="number"
                    min="1"
                    max="65535"
                    inputmode="numeric"
                    class="hl-input tabular-nums"
                  />
                </div>
                <div>
                  <label class="hl-label">{{ L('本机 Nginx 监听端口（可选）', 'Local Nginx Listen Port (optional)') }}</label>
                  <input
                    v-model.number="ep.listen_port"
                    type="number"
                    min="1"
                    max="65535"
                    inputmode="numeric"
                    :placeholder="sharedWanListenPortFor(ep) ? L(`留空自动复用 ${sharedWanListenPortFor(ep)}`, `Leave blank to reuse ${sharedWanListenPortFor(ep)}`) : L(`留空同外网端口 (${ep.wan_port || '如 8443'})`, `Leave blank to match WAN port (${ep.wan_port || 'e.g. 8443'})`)"
                    class="hl-input tabular-nums"
                  />
                </div>
              </div>
              <p class="text-xs text-zinc-400">
                <template v-if="effectiveL7ListenPortFor(ep) !== (Number(ep.wan_port) || 0)">
                  <span class="text-amber-300 font-medium">{{ L('跨端口映射：', 'Cross-port mapping: ') }}</span>
                  {{ L('路由器', 'Router') }} <span class="font-mono text-zinc-200">WAN :{{ ep.wan_port }}</span> → {{ L('本机 Nginx', 'Local Nginx') }} <span class="font-mono text-amber-300">:{{ effectiveL7ListenPortFor(ep) }}</span> → {{ L('上游', 'Upstream') }} <span class="font-mono text-zinc-200">{{ ep.upstream_host || L('内网 IP', 'LAN IP') }}:{{ ep.upstream_port || L('端口', 'Port') }}</span>
                  <span v-if="!ep.listen_port && sharedWanListenPortFor(ep)" class="text-sky-300">{{ L('（留空已自动继承同 WAN 端口既有映射）', ' (inherited existing mapping for this WAN port)') }}</span>
                </template>
                <template v-else>
                  {{ L('如需将路由器 ', 'To forward router ') }}<span class="font-mono text-zinc-300">WAN :{{ ep.wan_port || 443 }}</span>{{ L(' 转发至本机程序的 ', ' to a non-standard local port such as ') }}<span class="font-mono text-zinc-300">8443</span>{{ L(' 等非标端口，在右侧填写 ', ', enter ') }}<span class="font-mono text-zinc-300">8443</span>{{ L(' 即可；留空默认与外网入口端口一致。', ' on the right; leave blank to match the WAN port.') }}
                </template>
              </p>
            </div>

            <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
              <div>
                <label class="hl-label">{{ L('上游协议', 'Upstream Scheme') }}</label>
                <select v-model="ep.upstream_scheme" class="hl-select">
                  <option value="http">http://</option>
                  <option value="https">https://</option>
                </select>
              </div>
              <div>
                <label class="hl-label">{{ L('上游内网 IP *', 'Upstream LAN IP *') }}</label>
                <input v-model="ep.upstream_host" class="hl-input font-mono text-[13px]" placeholder="192.168.1.10" />
              </div>
              <div>
                <label class="hl-label">{{ L('上游端口 *', 'Upstream Port *') }}</label>
                <input v-model.number="ep.upstream_port" type="number" min="1" max="65535" class="hl-input tabular-nums" />
              </div>
            </div>

            <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div>
                <label class="hl-label">{{ L('联动路由器实例', 'Router Instance') }}</label>
                <select v-model.number="ep.router_id" class="hl-select">
                  <option :value="0">{{ L('自动选择默认启用路由器（或仅配置 Nginx）', 'Auto-select default enabled router (or Nginx only)') }}</option>
                  <option v-for="r in routers" :key="r.id" :value="r.id">{{ r.name }} ({{ r.type }})</option>
                </select>
              </div>
              <div>
                <label class="hl-label">{{ L('SSL 证书选择', 'SSL Certificate') }}</label>
                <select v-model.number="ep.cert_id" class="hl-select">
                  <option :value="0">{{ L('自动复用泛域名证书（无匹配则按需申请）', 'Auto-reuse wildcard cert (issue if unmatched)') }}</option>
                  <option v-for="c in certs" :key="c.id" :value="c.id">{{ c.name }} ({{ c.domains.join(', ') }})</option>
                </select>
              </div>
            </div>

            <div class="grid grid-cols-2 sm:grid-cols-4 gap-3 pt-1">
              <label class="flex items-center gap-2 text-[13px] text-zinc-300 cursor-pointer">
                <input v-model="ep.force_https" type="checkbox" class="h-4 w-4 rounded" />
                <span>{{ L('启用 TLS/HTTPS', 'Enable TLS/HTTPS') }}</span>
              </label>
              <label class="flex items-center gap-2 text-[13px] text-zinc-300 cursor-pointer">
                <input v-model="ep.websocket_enabled" type="checkbox" class="h-4 w-4 rounded" />
                <span>{{ L('WebSocket 支持', 'WebSocket Support') }}</span>
              </label>
              <label class="flex items-center gap-2 text-[13px] text-zinc-300 cursor-pointer">
                <input v-model="ep.real_ip_enabled" type="checkbox" class="h-4 w-4 rounded" />
                <span>{{ L('透传真实 IP', 'Forward Real IP') }}</span>
              </label>
              <label class="flex items-center gap-2 text-[13px] text-zinc-300 cursor-pointer">
                <input v-model="ep.auto_issue_cert" type="checkbox" class="h-4 w-4 rounded" />
                <span>{{ L('无证书自动签发', 'Auto-issue Certificate') }}</span>
              </label>
            </div>

            <!-- 多路径反代规则 -->
            <div class="rounded-xl border border-white/[0.08] bg-white/[0.02] p-3.5 space-y-3">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <div class="text-[13px] font-semibold text-zinc-200">{{ L('多路径反代规则（Path 路由表，可选）', 'Sub-path Routing Rules (optional)') }}</div>
                  <div class="text-xs text-zinc-400">
                    {{ L('为同域名下不同子路径分发到不同内网端口（如 ', 'Route sub-paths under the same domain to different LAN ports (e.g. ') }}<span class="font-mono text-zinc-300">/ws/id → :21118</span>{{ L('、', ', ') }}<span class="font-mono text-zinc-300">/ws/relay → :21119</span>{{ L('），其余路径默认走主上游', '); other paths use the main upstream') }}
                  </div>
                </div>
                <div class="flex items-center gap-2">
                  <button type="button" @click="applyRustDeskWSPreset(ep)" class="hl-btn border border-violet-400/30 bg-violet-400/10 px-2.5 py-1 text-xs text-violet-300 hover:bg-violet-400/20">
                    {{ L('+ RustDesk WS 预设', '+ RustDesk WS Preset') }}
                  </button>
                  <button type="button" @click="addPathRoute(ep)" class="hl-btn border border-sky-400/30 bg-sky-400/12 px-2.5 py-1 text-xs text-sky-300 hover:bg-sky-400/20">
                    <Plus class="h-3.5 w-3.5" aria-hidden="true" />
                    <span>{{ L('添加路径规则', 'Add Path Rule') }}</span>
                  </button>
                </div>
              </div>

              <div v-if="ep.show_path_routes && ep.path_routes.length > 0" class="space-y-2">
                <div class="hidden sm:grid grid-cols-12 gap-2 px-2 text-xs font-medium text-zinc-400">
                  <div class="col-span-2">{{ L('匹配方式', 'Match') }}</div>
                  <div class="col-span-3">{{ L('请求路径 *', 'Path *') }}</div>
                  <div class="col-span-2">{{ L('上游端口 *', 'Upstream Port *') }}</div>
                  <div class="col-span-3">{{ L('上游 IP（可选）', 'Upstream IP (optional)') }}</div>
                  <div class="col-span-2">{{ L('备注', 'Label') }}</div>
                </div>

                <div v-for="(pr, pIdx) in ep.path_routes" :key="pIdx" class="rounded-xl border border-white/[0.07] bg-[#09090b]/70 p-2.5 space-y-2">
                  <div class="grid grid-cols-12 gap-2 items-center">
                    <div class="col-span-5 sm:col-span-2">
                      <select v-model="pr.match_type" class="hl-select min-block-size-0 py-1.5 px-2 text-xs">
                        <option value="prefix">{{ L('前缀匹配', 'Prefix') }}</option>
                        <option value="prefer_prefix">{{ L('优先前缀 ^~', 'Prefer Prefix ^~') }}</option>
                        <option value="exact">{{ L('精确匹配 =', 'Exact =') }}</option>
                      </select>
                    </div>
                    <div class="col-span-7 sm:col-span-3">
                      <input v-model="pr.path" class="hl-input min-block-size-0 py-1.5 px-2 text-xs font-mono" placeholder="/ws/id" />
                    </div>
                    <div class="col-span-4 sm:col-span-2">
                      <input v-model.number="pr.upstream_port" type="number" min="1" max="65535" class="hl-input min-block-size-0 py-1.5 px-2 text-xs tabular-nums" placeholder="21118" />
                    </div>
                    <div class="col-span-8 sm:col-span-3">
                      <input v-model="pr.upstream_host" class="hl-input min-block-size-0 py-1.5 px-2 text-xs" :placeholder="L('留空沿用主上游 IP', 'Blank = main upstream IP')" />
                    </div>
                    <div class="col-span-12 sm:col-span-2">
                      <input v-model="pr.label" class="hl-input min-block-size-0 py-1.5 px-2 text-xs" :placeholder="L('如 ID WS', 'e.g. ID WS')" />
                    </div>
                  </div>

                  <div class="flex flex-wrap items-center justify-between gap-3 border-t border-white/[0.06] pt-2 text-xs text-zinc-300">
                    <div class="flex flex-wrap items-center gap-3">
                      <label class="flex items-center gap-1.5">
                        <span class="text-zinc-400">{{ L('协议', 'Scheme') }}</span>
                        <select v-model="pr.upstream_scheme" class="hl-select min-block-size-0 w-auto py-1 px-1.5 text-xs">
                          <option value="">{{ L('继承主服务', 'Inherit main') }}</option>
                          <option value="http">http://</option>
                          <option value="https">https://</option>
                        </select>
                      </label>
                      <label class="flex items-center gap-1.5 cursor-pointer">
                        <input v-model="pr.websocket_enabled" type="checkbox" class="rounded" />
                        <span>WebSocket</span>
                      </label>
                      <label :class="['flex items-center gap-1.5', pr.match_type === 'exact' ? 'opacity-40 cursor-not-allowed' : 'cursor-pointer']" :title="L('开启后将去除匹配前缀后再转发至上游（如 /api/foo -> /foo）', 'Strip the matched prefix before forwarding upstream (e.g. /api/foo -> /foo)')">
                        <input v-model="pr.strip_prefix" :disabled="pr.match_type === 'exact'" type="checkbox" class="rounded" />
                        <span>{{ L('剥离前缀', 'Strip Prefix') }}</span>
                      </label>
                      <label class="flex items-center gap-1.5">
                        <span class="text-zinc-400">{{ L('超时(s)', 'Timeout(s)') }}</span>
                        <input v-model.number="pr.read_timeout_sec" type="number" min="5" max="86400" class="hl-input min-block-size-0 w-20 py-1 px-2 text-xs tabular-nums" :placeholder="L('默认 300', 'Default 300')" />
                      </label>
                    </div>
                    <button type="button" @click="removePathRoute(ep, pIdx)" class="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-xs text-zinc-400 hover:bg-rose-500/15 hover:text-rose-300 transition-colors duration-150 cursor-pointer" :title="L('移除此路径规则', 'Remove path rule')">
                      <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{{ L('删除', 'Delete') }}</span>
                    </button>
                  </div>
                </div>
              </div>
            </div>

            <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
              <div>
                <label class="hl-label">{{ L('最大上传大小', 'Max Upload Size') }}</label>
                <input v-model="ep.client_max_body_size" class="hl-input font-mono text-[13px]" placeholder="100m / 2g" />
              </div>
              <div class="sm:col-span-2">
                <label class="hl-label">{{ L('自定义 Nginx Server 指令（可选）', 'Custom Nginx Server Directives (optional)') }}</label>
                <textarea v-model="ep.custom_nginx_config" rows="2" class="hl-textarea font-mono text-xs" placeholder="proxy_buffering off;"></textarea>
              </div>
            </div>
          </template>

          <!-- L4 模式 -->
          <template v-else>
            <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
              <div>
                <label class="hl-label">{{ L('代理协议层级', 'Proxy Protocol Layer') }}</label>
                <select v-model="ep.protocol" @change="onProtocolChange(ep)" class="hl-select">
                  <option value="l7">{{ L('L7 HTTP / HTTPS 反代', 'L7 HTTP / HTTPS Reverse Proxy') }}</option>
                  <option value="l4">L4 Stream (TCP/UDP)</option>
                </select>
              </div>
              <div>
                <label class="hl-label">{{ L('默认上游内网 IP *', 'Default Upstream LAN IP *') }}</label>
                <input v-model="ep.upstream_host" class="hl-input font-mono text-[13px]" placeholder="192.168.10.186" />
              </div>
              <div>
                <label class="hl-label">{{ L('联动路由器实例', 'Router Instance') }}</label>
                <select v-model.number="ep.router_id" class="hl-select">
                  <option :value="0">{{ L('自动选择默认启用路由器（或仅配置 Nginx）', 'Auto-select default enabled router (or Nginx only)') }}</option>
                  <option v-for="r in routers" :key="r.id" :value="r.id">{{ r.name }} ({{ r.type }})</option>
                </select>
              </div>
            </div>
          </template>

          <!-- 统一多端口映射表 -->
          <div class="rounded-xl border border-white/[0.08] bg-white/[0.02] p-3.5 space-y-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div>
                <div class="text-[13px] font-semibold text-zinc-200">
                  {{ ep.protocol === 'l4' ? L('L4 对外端口映射列表 *', 'L4 Public Port Mappings *') : L('附加 L4 端口映射（可选）', 'Extra L4 Port Mappings (optional)') }}
                </div>
                <div class="text-xs text-zinc-400">
                  <template v-if="ep.l4_direct_forward && (ep.protocol === 'l4' || ep.show_extra_ports)">
                    {{ L('已启用路由器直通上游：由路由器直接 DNAT 到上游内网 IP:端口，跳过 Nginx Stream（不生成 stream.d 配置，上游主机需填写内网 IP）', 'Direct router-to-upstream enabled: router DNATs straight to LAN IP:port, skipping Nginx Stream (no stream.d generated; upstream must be a LAN IP)') }}
                  </template>
                  <template v-else>
                    {{
                      ep.protocol === 'l4'
                        ? L('支持配置单个或多个端口（如 Mail 25/465/587/993 或 RustDesk 21115–21119），统一生成 Nginx Stream 与 OPNsense 放行规则', 'Supports single or multiple ports (e.g. Mail 25/465/587/993 or RustDesk 21115-21119), generating both Nginx Stream and OPNsense rules')
                        : L('除上述 HTTP/HTTPS 主域名入口外，若此业务还需附带 TCP/UDP 端口可在此附加（或上方直接添加独立 L4 业务）', 'Attach extra TCP/UDP ports here if needed, or add a standalone L4 endpoint above')
                    }}
                  </template>
                </div>
              </div>
              <div class="flex items-center gap-2">
                <button type="button" @click="ep.range_open = !ep.range_open" class="hl-btn hl-btn-secondary py-1 px-2.5 text-xs">
                  {{ L('+ 批量端口段', '+ Port Range') }}
                </button>
                <button type="button" @click="addExtraPort(ep)" class="hl-btn border border-sky-400/30 bg-sky-400/12 px-2.5 py-1 text-xs text-sky-300 hover:bg-sky-400/20">
                  <Plus class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ ep.protocol === 'l7' && !ep.show_extra_ports ? L('添加附加端口', 'Add Extra Port') : L('添加端口', 'Add Port') }}</span>
                </button>
              </div>
            </div>

            <!-- L4 流量转发方式切换 -->
            <div v-if="ep.protocol === 'l4' || ep.show_extra_ports" class="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <button
                type="button"
                @click="ep.l4_direct_forward = false"
                :class="[
                  'text-left rounded-xl border px-3.5 py-2.5 transition-[background-color,border-color] duration-150 cursor-pointer',
                  !ep.l4_direct_forward
                    ? 'border-sky-400/55 bg-sky-400/10 text-zinc-100'
                    : 'border-white/[0.07] bg-[#09090b]/60 text-zinc-400 hover:border-white/15 hover:text-zinc-200'
                ]"
              >
                <div class="flex items-center justify-between gap-2 text-[13px] font-medium">
                  <span>{{ L('经由 Nginx Stream 中转', 'Via Nginx Stream Relay') }}</span>
                  <span v-if="!ep.l4_direct_forward" class="text-xs font-semibold text-sky-300">{{ L('当前', 'Active') }}</span>
                </div>
                <div class="mt-0.5 text-xs opacity-80">{{ L('路由器 → 本机 Nginx → 上游', 'Router -> Local Nginx -> Upstream') }}</div>
              </button>
              <button
                type="button"
                @click="ep.l4_direct_forward = true"
                :class="[
                  'text-left rounded-xl border px-3.5 py-2.5 transition-[background-color,border-color] duration-150 cursor-pointer',
                  ep.l4_direct_forward
                    ? 'border-teal-400/55 bg-teal-400/10 text-zinc-100'
                    : 'border-white/[0.07] bg-[#09090b]/60 text-zinc-400 hover:border-white/15 hover:text-zinc-200'
                ]"
              >
                <div class="flex items-center justify-between gap-2 text-[13px] font-medium">
                  <span>{{ L('路由器直通上游（跳过 Nginx）', 'Direct Router DNAT (Skip Nginx)') }}</span>
                  <span v-if="ep.l4_direct_forward" class="text-xs font-semibold text-teal-300">{{ L('当前', 'Active') }}</span>
                </div>
                <div class="mt-0.5 text-xs opacity-80">{{ L('路由器直接 DNAT → 上游 IP:端口（推荐 RustDesk / UDP / P2P 打洞，保留真实源 IP）', 'Direct router DNAT -> upstream IP:port (best for RustDesk / UDP / P2P; preserves client IP)') }}</div>
              </button>
            </div>

            <div v-if="ep.range_open" class="rounded-xl border border-white/[0.07] bg-[#09090b]/70 p-3 space-y-2">
              <div class="flex flex-wrap items-center gap-2">
                <input v-model="ep.range_text" class="hl-input min-block-size-0 flex-1 min-w-[160px] py-1.5 text-xs font-mono" :placeholder="L('输入端口段或列表，如 25,465,587,993 或 21115-21119', 'Enter range or list, e.g. 25,465,587,993 or 21115-21119')" />
                <select v-model="ep.range_proto" class="hl-select min-block-size-0 w-auto py-1.5 text-xs">
                  <option value="tcp">TCP</option>
                  <option value="udp">UDP</option>
                  <option value="tcp/udp">TCP + UDP</option>
                </select>
                <button type="button" @click="applyPortRange(ep)" class="hl-btn hl-btn-primary py-1.5 px-3 text-xs">
                  {{ L('一键生成', 'Generate') }}
                </button>
              </div>
              <div v-if="ep.range_hint" class="text-xs text-amber-300">{{ ep.range_hint }}</div>
            </div>

            <div v-if="(ep.protocol === 'l4' || ep.show_extra_ports) && ep.port_rows.length > 0" class="space-y-2">
              <div class="hidden sm:grid grid-cols-12 gap-2 px-2 text-xs font-medium text-zinc-400">
                <div class="col-span-2">{{ L('协议', 'Protocol') }}</div>
                <div class="col-span-2">{{ L('外网端口 *', 'WAN Port *') }}</div>
                <div class="col-span-2">{{ L('上游端口', 'Upstream Port') }}</div>
                <div class="col-span-3">{{ L('上游 IP（可选）', 'Upstream IP (opt.)') }}</div>
                <div class="col-span-2">{{ L('备注', 'Label') }}</div>
                <div class="col-span-1 text-right">{{ L('操作', 'Action') }}</div>
              </div>

              <div v-for="(row, rIdx) in ep.port_rows" :key="rIdx" class="grid grid-cols-12 gap-2 items-center rounded-xl border border-white/[0.07] bg-[#09090b]/70 p-2">
                <div class="col-span-4 sm:col-span-2">
                  <select v-model="row.proto" class="hl-select min-block-size-0 py-1.5 px-2 text-xs">
                    <option value="tcp">TCP</option>
                    <option value="udp">UDP</option>
                    <option value="tcp/udp">TCP+UDP</option>
                  </select>
                </div>
                <div class="col-span-4 sm:col-span-2">
                  <input v-model.number="row.wan_port" type="number" min="1" max="65535" class="hl-input min-block-size-0 py-1.5 px-2 text-xs tabular-nums" :placeholder="L('如 25', 'e.g. 25')" />
                </div>
                <div class="col-span-4 sm:col-span-2">
                  <input v-model.number="row.upstream_port" type="number" min="1" max="65535" class="hl-input min-block-size-0 py-1.5 px-2 text-xs tabular-nums" :placeholder="row.wan_port ? String(row.wan_port) : L('同外网端口', 'Same as WAN')" />
                </div>
                <div class="col-span-6 sm:col-span-3">
                  <input v-model="row.upstream_host" class="hl-input min-block-size-0 py-1.5 px-2 text-xs" :placeholder="L('留空沿用默认 IP', 'Blank = default IP')" />
                </div>
                <div class="col-span-5 sm:col-span-2">
                  <input v-model="row.label" class="hl-input min-block-size-0 py-1.5 px-2 text-xs" :placeholder="L('如 SMTP', 'e.g. SMTP')" />
                </div>
                <div class="col-span-1 flex justify-end">
                  <button type="button" @click="removeExtraPort(ep, rIdx)" class="rounded-lg p-1 text-zinc-400 hover:bg-rose-500/15 hover:text-rose-400 transition-colors duration-150 cursor-pointer" :title="L('移除此端口', 'Remove port')">
                    <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
                  </button>
                </div>
              </div>
            </div>
          </div>

          <div v-if="ep.protocol === 'l7' && computedWanPreviewFor(ep)" class="rounded-xl border border-sky-400/25 bg-sky-400/8 px-3.5 py-2.5 text-xs text-zinc-300 flex items-center justify-between gap-2">
            <span class="shrink-0 text-zinc-400">{{ L('外网最终访问地址预览', 'Public Access URL Preview') }}</span>
            <span class="font-mono text-sky-300 truncate" :title="computedWanPreviewFor(ep)">{{ computedWanPreviewFor(ep) }}</span>
          </div>
        </div>
      </div>
    </div>

    <!-- 底部预览区 -->
    <div v-if="showPreviewButton" class="space-y-3">
      <div class="flex items-center justify-between">
        <button type="button" @click="handlePreview" :disabled="previewing" class="hl-btn hl-btn-secondary py-1.5 px-3 text-xs">
          <Eye class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ previewing ? L('生成中...', 'Generating...') : L('预览完整 Nginx 配置', 'Preview Full Nginx Config') }}</span>
        </button>
      </div>
      <div v-if="previewError" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 px-3.5 py-2.5 text-xs text-rose-200">
        {{ previewError }}
      </div>
      <pre v-if="previewText" class="mwg-scroller max-h-60 overflow-auto rounded-xl border border-white/[0.08] bg-[#07070a] p-3.5 text-xs font-mono text-sky-200 leading-relaxed">{{ previewText }}</pre>
    </div>
  </div>
</template>
