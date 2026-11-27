<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { Eye, Loader2, Plus, Trash2 } from 'lucide-vue-next'
import { api, type ServiceModel, type ServicePortMapping, type ServicePathRoute, type Certificate, type RouterConfig, type SystemSettings } from '@/api/client'
import BaseDialog from '@/components/BaseDialog.vue'
import { L } from '@/i18n'

const props = defineProps<{
  open: boolean
  initial?: ServiceModel | null
  services?: ServiceModel[]
  certs: Certificate[]
  routers: RouterConfig[]
  settings: SystemSettings | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'saved', svc: ServiceModel): void
}>()

const saving = ref(false)
const previewing = ref(false)
const previewText = ref('')
const errorMsg = ref('')
const rangeOpen = ref(false)
const rangeText = ref('')
const rangeProto = ref<'tcp' | 'udp' | 'tcp/udp'>('tcp')
const rangeHint = ref('')
const showL7ExtraPorts = ref(false)
const showPathRoutes = ref(false)
const listenPortInput = ref<number | ''>('')

interface EditablePortRow {
  label: string
  proto: 'tcp' | 'udp' | 'tcp/udp'
  wan_port: number | ''
  upstream_host: string
  upstream_port: number | ''
}

interface EditablePathRow {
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

const portRows = ref<EditablePortRow[]>([])
const pathRows = ref<EditablePathRow[]>([])

const iconOptions = computed(() => [
  { value: 'globe', label: L('默认网页', 'Default Web') },
  { value: 'film', label: L('影音媒体', 'Media & Video') },
  { value: 'hard-drive', label: L('NAS / 存储', 'NAS / Storage') },
  { value: 'home', label: L('智能家居', 'Smart Home') },
  { value: 'terminal', label: L('SSH / 终端', 'SSH / Terminal') },
  { value: 'shield', label: L('安全 / 路由', 'Security / Router') },
  { value: 'gamepad', label: L('游戏联机', 'Gaming') },
  { value: 'database', label: L('数据库', 'Database') },
  { value: 'cloud', label: L('网盘 / 云服务', 'Cloud / Drive') },
  { value: 'download', label: L('下载器', 'Downloader') },
  { value: 'camera', label: L('监控 / 相册', 'Camera / Photos') },
  { value: 'server', label: L('运维面板', 'Ops Panel') },
])

const form = reactive<Partial<ServiceModel>>({
  id: 0,
  name: '',
  group_name: '常用服务',
  description: '',
  icon: 'globe',
  sort_order: 100,
  visibility: 'member',
  lan_url: '',
  external_url: '',
  expose_wan: false,
  protocol: 'l7',
  l4_proto: 'tcp',
  l4_direct_forward: false,
  domain: '',
  wan_port: 8443,
  listen_port: 8443,
  upstream_host: '',
  upstream_port: 8080,
  upstream_scheme: 'http',
  extra_ports: [] as ServicePortMapping[],
  path_routes: [] as ServicePathRoute[],
  cert_id: 0,
  force_https: true,
  websocket_enabled: true,
  real_ip_enabled: true,
  client_max_body_size: '100m',
  custom_nginx_config: '',
  router_id: 0,
  auto_issue_cert: true,
})

function toEditableRow(ep: Partial<ServicePortMapping>): EditablePortRow {
  return {
    label: ep.label || '',
    proto: ep.proto || 'tcp',
    wan_port: ep.wan_port && ep.wan_port > 0 ? ep.wan_port : '',
    upstream_host: ep.upstream_host || '',
    upstream_port: ep.upstream_port && ep.upstream_port > 0 ? ep.upstream_port : '',
  }
}

function makeBlankPortRow(): EditablePortRow {
  return {
    label: '',
    proto: 'tcp',
    wan_port: '',
    upstream_host: '',
    upstream_port: '',
  }
}

function toEditablePathRow(pr: Partial<ServicePathRoute>): EditablePathRow {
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

function makeBlankPathRow(): EditablePathRow {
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

watch(
  () => [props.open, props.initial],
  () => {
    errorMsg.value = ''
    previewText.value = ''
    rangeOpen.value = false
    rangeText.value = ''
    rangeHint.value = ''
    if (props.initial) {
      Object.assign(form, {
        ...props.initial,
        l4_direct_forward: Boolean(props.initial.l4_direct_forward),
        extra_ports: (props.initial.extra_ports || []).map((ep) => ({ ...ep })),
        path_routes: (props.initial.path_routes || []).map((pr) => ({ ...pr })),
        auto_issue_cert: true,
      })
      if (props.initial.protocol === 'l4') {
        listenPortInput.value = ''
        const rows: EditablePortRow[] = []
        if ((props.initial.wan_port || 0) > 0 || (props.initial.upstream_port || 0) > 0) {
          rows.push({
            label: '',
            proto: props.initial.l4_proto || 'tcp',
            wan_port: props.initial.wan_port || '',
            upstream_host: '',
            upstream_port: props.initial.upstream_port || '',
          })
        }
        for (const ep of props.initial.extra_ports || []) {
          rows.push(toEditableRow(ep))
        }
        if (rows.length === 0) rows.push(makeBlankPortRow())
        portRows.value = rows
        showL7ExtraPorts.value = false
        pathRows.value = []
        showPathRoutes.value = false
      } else {
        listenPortInput.value =
          props.initial.listen_port > 0 && props.initial.listen_port !== props.initial.wan_port
            ? props.initial.listen_port
            : ''
        portRows.value = (props.initial.extra_ports || []).map(toEditableRow)
        showL7ExtraPorts.value = portRows.value.length > 0
        pathRows.value = (props.initial.path_routes || []).map(toEditablePathRow)
        showPathRoutes.value = pathRows.value.length > 0
      }
    } else {
      const defPort = props.settings?.default_wan_https_port || 8443
      const defRouter = props.routers.find((r) => r.enabled && r.is_default)?.id || props.routers.find((r) => r.enabled)?.id || 0
      Object.assign(form, {
        id: 0,
        name: '',
        group_name: '常用服务',
        description: '',
        icon: 'globe',
        sort_order: 100,
        visibility: 'member',
        lan_url: '',
        external_url: '',
        expose_wan: false,
        protocol: 'l7',
        l4_proto: 'tcp',
        l4_direct_forward: false,
        domain: props.settings?.ddns_domain ? `app.${props.settings.ddns_domain}` : '',
        wan_port: defPort,
        listen_port: 0,
        upstream_host: '',
        upstream_port: 8080,
        upstream_scheme: 'http',
        extra_ports: [],
        path_routes: [],
        cert_id: 0,
        force_https: true,
        websocket_enabled: true,
        real_ip_enabled: true,
        client_max_body_size: '100m',
        custom_nginx_config: '',
        router_id: defRouter,
        auto_issue_cert: true,
      })
      portRows.value = []
      showL7ExtraPorts.value = false
      pathRows.value = []
      showPathRoutes.value = false
      listenPortInput.value = ''
    }
  },
  { immediate: true }
)

watch(
  () => form.protocol,
  (nextProto) => {
    rangeOpen.value = false
    rangeHint.value = ''
    if (nextProto === 'l4') {
      if (portRows.value.length === 0) {
        portRows.value = [makeBlankPortRow()]
      }
    } else {
      if (portRows.value.every((r) => !r.wan_port && !r.upstream_port && !r.label && !r.upstream_host)) {
        portRows.value = []
        showL7ExtraPorts.value = false
      } else {
        showL7ExtraPorts.value = portRows.value.length > 0
      }
    }
  }
)

const effectiveRouterId = computed(() => {
  const rid = Number(form.router_id) || 0
  if (rid > 0) return rid
  return (
    props.routers.find((r) => r.enabled && r.is_default)?.id ||
    props.routers.find((r) => r.enabled)?.id ||
    0
  )
})

const sharedWanListenPort = computed(() => {
  const wanPort = Number(form.wan_port) || 0
  if (form.protocol !== 'l7' || wanPort <= 0) return 0
  const rid = effectiveRouterId.value
  const matched = (props.services || []).find(
    (s) =>
      s.id !== (form.id || 0) &&
      s.expose_wan &&
      (s.status === 'running' || s.status === 'drift') &&
      s.protocol === 'l7' &&
      s.wan_port === wanPort &&
      (rid === 0 || s.router_id === rid) &&
      s.listen_port > 0 &&
      s.listen_port !== s.wan_port
  )
  return matched?.listen_port || 0
})

const effectiveL7ListenPort = computed(() => {
  const explicit = Number(listenPortInput.value) || 0
  if (explicit > 0) return explicit
  if (sharedWanListenPort.value > 0) return sharedWanListenPort.value
  return Number(form.wan_port) || props.settings?.default_wan_https_port || 8443
})

const computedWanPreview = computed(() => {
  if (!form.expose_wan || form.protocol !== 'l7') return ''
  const domain = (form.domain || '').trim()
  if (!domain) return ''
  const scheme = form.force_https ? 'https' : 'http'
  const port = Number(form.wan_port) || props.settings?.default_wan_https_port || 8443
  const baseURL =
    (scheme === 'https' && port === 443) || (scheme === 'http' && port === 80) || port <= 0
      ? `${scheme}://${domain}`
      : `${scheme}://${domain}:${port}`

  const ext = (form.external_url || '').trim()
  if (ext) {
    if (ext.startsWith('http://') || ext.startsWith('https://') || ext.includes('://')) {
      return ext
    }
    if (ext === '/') return baseURL
    return ext.startsWith('/') ? `${baseURL}${ext}` : `${baseURL}/${ext}`
  }

  const lan = (form.lan_url || '').trim()
  if (lan.startsWith('http://') || lan.startsWith('https://')) {
    try {
      const u = new URL(lan)
      const suffix = `${u.pathname}${u.search}${u.hash}`
      if (suffix && suffix !== '/') {
        return `${baseURL}${suffix}`
      }
    } catch {
      // ignore invalid URL
    }
  }
  return baseURL
})

function addExtraPort() {
  if (form.protocol === 'l7') {
    showL7ExtraPorts.value = true
  }
  portRows.value.push(makeBlankPortRow())
}

function removeExtraPort(idx: number) {
  portRows.value.splice(idx, 1)
  if (form.protocol === 'l4' && portRows.value.length === 0) {
    portRows.value.push(makeBlankPortRow())
  } else if (form.protocol === 'l7' && portRows.value.length === 0) {
    showL7ExtraPorts.value = false
  }
}

function addPathRoute() {
  showPathRoutes.value = true
  pathRows.value.push(makeBlankPathRow())
}

function removePathRoute(idx: number) {
  pathRows.value.splice(idx, 1)
  if (pathRows.value.length === 0) {
    showPathRoutes.value = false
  }
}

function applyRustDeskWSPreset() {
  showPathRoutes.value = true
  pathRows.value = pathRows.value.filter((r) => Boolean(r.path.trim() || r.upstream_port || r.label.trim() || r.upstream_host.trim()))
  const existing = new Set(pathRows.value.map((r) => r.path.trim()))
  const presets: EditablePathRow[] = [
    {
      label: 'RustDesk ID WS',
      path: '/ws/id',
      match_type: 'prefix',
      upstream_scheme: '',
      upstream_host: '',
      upstream_port: 21118,
      strip_prefix: false,
      websocket_enabled: true,
      read_timeout_sec: 120,
    },
    {
      label: 'RustDesk Relay WS',
      path: '/ws/relay',
      match_type: 'prefix',
      upstream_scheme: '',
      upstream_host: '',
      upstream_port: 21119,
      strip_prefix: false,
      websocket_enabled: true,
      read_timeout_sec: 120,
    },
  ]
  for (const item of presets) {
    if (!existing.has(item.path)) {
      pathRows.value.push(item)
    }
  }
}

function applyPortRange() {
  rangeHint.value = ''
  const raw = rangeText.value.trim()
  if (!raw) {
    rangeHint.value = L('请输入端口范围（如 21115-21119）或逗号分隔端口', 'Enter a port range (e.g. 21115-21119) or comma-separated ports')
    return
  }
  const ports: number[] = []
  for (const part of raw.split(/[,，\s]+/).filter(Boolean)) {
    const m = part.match(/^(\d+)-(\d+)$/)
    if (m) {
      const start = Number(m[1])
      const end = Number(m[2])
      if (start <= 0 || end > 65535 || start > end) {
        rangeHint.value = L(`端口段「${part}」不合法`, `Invalid port range "${part}"`)
        return
      }
      if (end - start + 1 > 50) {
        rangeHint.value = L('单次批量添加最多支持 50 个连续端口', 'At most 50 consecutive ports can be added at once')
        return
      }
      for (let p = start; p <= end; p++) ports.push(p)
    } else if (/^\d+$/.test(part)) {
      const p = Number(part)
      if (p <= 0 || p > 65535) {
        rangeHint.value = L(`端口「${part}」必须在 1-65535 之间`, `Port "${part}" must be between 1 and 65535`)
        return
      }
      ports.push(p)
    } else {
      rangeHint.value = L(`无法识别端口格式「${part}」`, `Unrecognized port format "${part}"`)
      return
    }
  }

  // 移除全空占位行，避免批量生成后留出无效空白行
  portRows.value = portRows.value.filter((r) => Boolean(r.wan_port || r.upstream_port || r.label || r.upstream_host))

  const existing = new Set<number>(
    [
      ...(form.protocol === 'l7' ? [Number(form.wan_port) || 0] : []),
      ...portRows.value.map((e) => Number(e.wan_port) || 0),
    ].filter((p) => p > 0)
  )
  let added = 0
  for (const p of ports) {
    if (existing.has(p)) continue
    existing.add(p)
    portRows.value.push({
      label: '',
      proto: rangeProto.value,
      wan_port: p,
      upstream_host: '',
      upstream_port: p,
    })
    added++
  }
  if (added === 0) {
    if (form.protocol === 'l4' && portRows.value.length === 0) {
      portRows.value.push(makeBlankPortRow())
    }
    rangeHint.value = L('所选端口均已存在，未新增重复项', 'All selected ports already exist; no duplicates added')
    return
  }
  if (form.protocol === 'l7') {
    showL7ExtraPorts.value = true
  }
  rangeText.value = ''
  rangeOpen.value = false
}

function buildOrchestrationPayload(): { payload: Partial<ServiceModel> | null; error?: string } {
  const lan = (form.lan_url || '').trim()
  const ext = (form.external_url || '').trim()
  const payload: Partial<ServiceModel> = {
    ...form,
    l4_direct_forward: Boolean(form.l4_direct_forward),
    lan_url: lan,
    external_url: ext,
    extra_ports: [],
    path_routes: [],
  }

  if (!payload.expose_wan) {
    payload.upstream_host = ''
    payload.upstream_port = 0
    return { payload }
  }

  const validRows = portRows.value.filter((r) => Number(r.wan_port) > 0)
  for (const r of validRows) {
    const wp = Number(r.wan_port)
    if (wp <= 0 || wp > 65535) {
      return { payload: null, error: L(`外网端口 (${wp}) 必须在 1-65535 之间`, `WAN port (${wp}) must be between 1 and 65535`) }
    }
    if (r.upstream_port !== '' && Number(r.upstream_port) > 65535) {
      return { payload: null, error: L(`上游端口 (${r.upstream_port}) 必须在 1-65535 之间`, `Upstream port (${r.upstream_port}) must be between 1 and 65535`) }
    }
  }

  if (payload.protocol === 'l4') {
    if (validRows.length === 0) {
      return { payload: null, error: L('L4 模式下请至少配置 1 条有效的外网端口映射', 'Configure at least 1 valid WAN port mapping in L4 mode') }
    }
    const defaultHost = (form.upstream_host || '').trim()
    const first = validRows[0]
    const firstHost = (first.upstream_host || '').trim()
    const mainHost = firstHost || defaultHost
    if (!mainHost) {
      return { payload: null, error: L('请填写默认上游内网 IP', 'Please enter the default upstream LAN IP') }
    }
    const firstWan = Number(first.wan_port)
    const firstUp = Number(first.upstream_port) > 0 ? Number(first.upstream_port) : firstWan

    payload.l4_proto = first.proto || 'tcp'
    payload.wan_port = firstWan
    payload.listen_port = firstWan
    payload.upstream_host = mainHost
    payload.upstream_port = firstUp
    payload.extra_ports = validRows.slice(1).map((r) => {
      const wp = Number(r.wan_port)
      const up = Number(r.upstream_port) > 0 ? Number(r.upstream_port) : wp
      let host = (r.upstream_host || '').trim()
      if (!host && firstHost && firstHost !== defaultHost) {
        host = defaultHost
      }
      return {
        label: (r.label || '').trim(),
        proto: r.proto || 'tcp',
        wan_port: wp,
        listen_port: wp,
        upstream_host: host,
        upstream_port: up,
      }
    })
    return { payload }
  }

  const wanPort = Number(payload.wan_port) || 0
  if (wanPort <= 0 || wanPort > 65535) {
    return { payload: null, error: L('L7 外网入口端口必须在 1-65535 之间', 'L7 WAN entry port must be between 1 and 65535') }
  }
  if (listenPortInput.value !== '' && listenPortInput.value !== null && listenPortInput.value !== undefined) {
    const lp = Number(listenPortInput.value)
    if (!Number.isInteger(lp) || lp <= 0 || lp > 65535) {
      return { payload: null, error: L(`本机 Nginx 监听端口 (${listenPortInput.value}) 必须在 1-65535 之间`, `Local Nginx listen port (${listenPortInput.value}) must be between 1 and 65535`) }
    }
    payload.listen_port = lp
  } else {
    payload.listen_port = 0
  }
  payload.extra_ports = validRows.map((r) => {
    const wp = Number(r.wan_port)
    const up = Number(r.upstream_port) > 0 ? Number(r.upstream_port) : wp
    return {
      label: (r.label || '').trim(),
      proto: r.proto || 'tcp',
      wan_port: wp,
      listen_port: wp,
      upstream_host: (r.upstream_host || '').trim(),
      upstream_port: up,
    }
  })

  const activePathRows = pathRows.value.filter((r) => r.path.trim() !== '' || Number(r.upstream_port) > 0)
  const builtRoutes: ServicePathRoute[] = []
  for (const r of activePathRows) {
    const p = r.path.trim()
    if (!p.startsWith('/') || p === '/') {
      return { payload: null, error: L(`子路径「${r.path || '(空)'}」必须以 / 开头且不能为根路径 /`, `Sub-path "${r.path || '(empty)'}" must start with / and cannot be root /`) }
    }
    const up = Number(r.upstream_port)
    if (!up || up <= 0 || up > 65535) {
      return { payload: null, error: L(`子路径「${p}」的上游端口必须在 1-65535 之间`, `Upstream port for sub-path "${p}" must be between 1 and 65535`) }
    }
    const timeout = r.read_timeout_sec !== '' ? Number(r.read_timeout_sec) : 0
    if (timeout !== 0 && (timeout < 5 || timeout > 86400)) {
      return { payload: null, error: L(`子路径「${p}」的读取超时需留空（默认 300s）或在 5-86400 秒之间`, `Read timeout for sub-path "${p}" must be empty (default 300s) or between 5 and 86400s`) }
    }
    builtRoutes.push({
      label: (r.label || '').trim(),
      path: p,
      match_type: r.match_type || 'prefix',
      upstream_scheme: r.upstream_scheme || '',
      upstream_host: (r.upstream_host || '').trim(),
      upstream_port: up,
      strip_prefix: r.match_type === 'exact' ? false : Boolean(r.strip_prefix),
      websocket_enabled: Boolean(r.websocket_enabled),
      read_timeout_sec: timeout > 0 ? timeout : undefined,
    })
  }
  payload.path_routes = builtRoutes
  return { payload }
}

async function handlePreview() {
  previewing.value = true
  errorMsg.value = ''
  try {
    const { payload, error } = buildOrchestrationPayload()
    if (error || !payload) {
      errorMsg.value = error || L('参数不完整', 'Incomplete parameters')
      return
    }
    const res = await api.previewNginx(payload)
    previewText.value = res.config
  } catch (e: any) {
    errorMsg.value = e.message || L('预览配置失败', 'Failed to preview configuration')
  } finally {
    previewing.value = false
  }
}

async function handleSubmit() {
  errorMsg.value = ''
  const lan = (form.lan_url || '').trim()
  const ext = (form.external_url || '').trim()
  if (!lan && !ext && !form.expose_wan) {
    errorMsg.value = L('请至少填写「内网地址」、「外部网络地址」之一，或开启外网反代联动', 'Please provide at least one of LAN URL, External URL, or enable WAN reverse proxy')
    return
  }

  const { payload, error } = buildOrchestrationPayload()
  if (error || !payload) {
    errorMsg.value = error || L('参数不完整', 'Incomplete parameters')
    return
  }

  saving.value = true
  try {
    const res = form.id && form.id > 0
      ? await api.updateService(form.id, payload)
      : await api.createService(payload)
    emit('saved', res.service)
    emit('close')
  } catch (e: any) {
    errorMsg.value = e.message || L('保存并编排失败（已自动回滚底层变更）', 'Save and orchestration failed (underlying changes automatically rolled back)')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <BaseDialog
    :open="open"
    :title="form.id ? L('编辑应用与联动编排', 'Edit Service & Orchestration') : L('新增应用服务', 'Add Service')"
    :subtitle="L('以应用为中心配置引导页卡片，并可选一键打通证书、Nginx 与路由器端口', 'Configure portal cards per application and optionally automate certs, Nginx, and router ports')"
    max-width-class="max-w-3xl"
    closed-by="closerequest"
    @close="emit('close')"
  >
    <form @submit.prevent="handleSubmit" class="p-6 space-y-6">
      <div v-if="errorMsg" role="alert" class="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200">
        {{ errorMsg }}
      </div>

      <!-- 基础信息 -->
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <label for="svc-name" class="block text-xs font-medium text-slate-300 mb-1">{{ L('应用名称 *', 'Service Name *') }}</label>
          <input id="svc-name" v-model="form.name" required autofocus class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-sky-500 focus:outline-none" :placeholder="L('如 Jellyfin / Synology NAS', 'e.g. Jellyfin / Synology NAS')" />
        </div>
        <div>
          <label for="svc-group" class="block text-xs font-medium text-slate-300 mb-1">{{ L('分组', 'Group') }}</label>
          <input id="svc-group" v-model="form.group_name" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-sky-500 focus:outline-none" :placeholder="L('影音 / 存储 / 网络工具', 'Media / Storage / Network')" />
        </div>
        <div>
          <label for="svc-icon-select" class="block text-xs font-medium text-slate-300 mb-1">{{ L('图标（内置名称或图片 URL）', 'Icon (preset key or image URL)') }}</label>
          <div class="flex gap-2">
            <select id="svc-icon-select" v-model="form.icon" :aria-label="L('预设图标', 'Preset icon')" class="rounded-xl border border-slate-700 bg-slate-950 px-2.5 py-2 text-sm text-white focus:border-sky-500 focus:outline-none">
              <option v-for="opt in iconOptions" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
            </select>
            <input v-model="form.icon" :aria-label="L('图标 key 或自定义图片 URL', 'Icon key or custom image URL')" class="flex-1 rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-sky-500 focus:outline-none" :placeholder="L('图标 key 或 URL', 'Icon key or URL')" />
          </div>
        </div>
        <div>
          <label for="svc-visibility" class="block text-xs font-medium text-slate-300 mb-1">{{ L('角色可见性', 'Visibility') }}</label>
          <select id="svc-visibility" v-model="form.visibility" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-sky-500 focus:outline-none">
            <option value="public">{{ L('公开可见（免登录）', 'Public (no login required)') }}</option>
            <option value="member">{{ L('家庭成员可见', 'Members only') }}</option>
            <option value="admin">{{ L('仅管理员可见（高敏服务）', 'Admins only (sensitive)') }}</option>
          </select>
        </div>
        <div>
          <label for="svc-lan-url" class="block text-xs font-medium text-slate-300 mb-1">{{ L('内网直连地址（可选）', 'LAN Direct URL (optional)') }}</label>
          <input id="svc-lan-url" v-model="form.lan_url" type="url" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-sky-500 focus:outline-none" placeholder="http://192.168.10.10:8096" />
        </div>
        <div>
          <label for="svc-ext-url" class="block text-xs font-medium text-slate-300 mb-1">{{ L('外部网络地址 / 外网路径 URI（可选）', 'External URL / WAN Path URI (optional)') }}</label>
          <input id="svc-ext-url" v-model="form.external_url" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-sky-500 focus:outline-none" :placeholder="L('https://google.com 或 /249973839/admin', 'https://example.com or /249973839/admin')" />
        </div>
        <div class="sm:col-span-2 text-[11px] text-slate-400 -mt-2">
          {{ L('提示：添加外部书签可直接填完整 URL；若下方开启自动 Nginx/路由反代联动，此栏留空会自动继承「内网直连地址」中的 URI 路径（如 ', 'Tip: Enter a full URL for external links. When WAN orchestration is enabled below, leaving this empty inherits the URI path from LAN URL (e.g. ') }}<span class="font-mono text-slate-300">/249973839/admin</span>{{ L('），也可填写相对路径或完整地址覆盖（填 ', '), or enter a relative path / full URL to override (enter ') }}<span class="font-mono text-slate-300">/</span>{{ L(' 则强制仅访问根路径）。', ' to force root path only).') }}
        </div>
        <div>
          <label for="svc-desc" class="block text-xs font-medium text-slate-300 mb-1">{{ L('描述备注', 'Description') }}</label>
          <input id="svc-desc" v-model="form.description" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-sky-500 focus:outline-none" :placeholder="L('家庭影院服务', 'Home media server')" />
        </div>
        <div>
          <label for="svc-sort" class="block text-xs font-medium text-slate-300 mb-1">{{ L('排序权重（越小越靠前）', 'Sort Order (lower first)') }}</label>
          <input id="svc-sort" v-model.number="form.sort_order" type="number" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-sky-500 focus:outline-none" />
        </div>
      </div>

        <!-- 一键外网联动开关 -->
        <div class="rounded-2xl border border-slate-800 bg-slate-950/70 p-4 space-y-4">
          <div class="flex items-center justify-between">
            <div>
              <div class="text-sm font-semibold text-white">{{ L('开启外网访问与基础设施联动', 'Enable WAN Access & Infra Orchestration') }}</div>
              <div class="text-xs text-slate-400">{{ L('自动匹配/签发 SSL 证书 → 生成 Nginx 配置并重载 → 联动 OPNsense 放行端口', 'Auto match/issue SSL cert -> generate & reload Nginx -> sync OPNsense port forwards') }}</div>
            </div>
            <label class="relative inline-flex cursor-pointer items-center">
              <input v-model="form.expose_wan" type="checkbox" class="peer sr-only" />
              <div class="h-6 w-11 rounded-full bg-slate-700 peer-checked:bg-sky-500 after:content-[''] after:absolute after:top-0.5 after:left-[2px] after:h-5 after:w-5 after:rounded-full after:bg-white after:transition-all peer-checked:after:translate-x-full"></div>
            </label>
          </div>

          <div v-if="form.expose_wan" class="space-y-4 border-t border-slate-800 pt-4">
            <!-- L7 模式顶部主入口配置 -->
            <template v-if="form.protocol === 'l7'">
              <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div>
                  <label for="svc-protocol-l7" class="block text-xs font-medium text-slate-300 mb-1">{{ L('代理协议层级', 'Proxy Protocol Layer') }}</label>
                  <select id="svc-protocol-l7" v-model="form.protocol" class="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white">
                    <option value="l7">{{ L('L7 HTTP / HTTPS 反代', 'L7 HTTP / HTTPS Reverse Proxy') }}</option>
                    <option value="l4">L4 Stream (TCP/UDP)</option>
                  </select>
                </div>
                <div>
                  <label for="svc-domain" class="block text-xs font-medium text-slate-300 mb-1">{{ L('外网反代域名 *', 'Public Domain *') }}</label>
                  <input id="svc-domain" v-model="form.domain" required spellcheck="false" autocapitalize="none" class="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white" placeholder="jellyfin.home.example.com" />
                </div>
              </div>

              <div class="space-y-1.5">
                <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
                  <div>
                    <label for="svc-wan-port" class="block text-xs font-medium text-slate-300 mb-1">{{ L('外网入口端口 (WAN) *', 'WAN Entry Port *') }}</label>
                    <input
                      id="svc-wan-port"
                      v-model.number="form.wan_port"
                      type="number"
                      min="1"
                      max="65535"
                      inputmode="numeric"
                      required
                      aria-describedby="svc-port-mapping-hint"
                      class="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white"
                    />
                  </div>
                  <div>
                    <label for="svc-listen-port" class="block text-xs font-medium text-slate-300 mb-1">{{ L('本机 Nginx 监听端口（可选）', 'Local Nginx Listen Port (optional)') }}</label>
                    <input
                      id="svc-listen-port"
                      v-model.number="listenPortInput"
                      type="number"
                      min="1"
                      max="65535"
                      inputmode="numeric"
                      aria-describedby="svc-port-mapping-hint"
                      :placeholder="sharedWanListenPort ? L(`留空自动复用 ${sharedWanListenPort}`, `Leave blank to reuse ${sharedWanListenPort}`) : L(`留空同外网端口 (${form.wan_port || '如 8443'})`, `Leave blank to match WAN port (${form.wan_port || 'e.g. 8443'})`)"
                      class="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white"
                    />
                  </div>
                </div>
                <p id="svc-port-mapping-hint" class="text-[11px] text-slate-400">
                  <template v-if="effectiveL7ListenPort !== (Number(form.wan_port) || 0)">
                    <span class="text-amber-300 font-medium">{{ L('跨端口映射：', 'Cross-port mapping: ') }}</span>
                    {{ L('路由器', 'Router') }} <span class="font-mono text-slate-200">WAN :{{ form.wan_port }}</span> → {{ L('本机 Nginx', 'Local Nginx') }} <span class="font-mono text-amber-300">:{{ effectiveL7ListenPort }}</span> → {{ L('上游', 'Upstream') }} <span class="font-mono text-slate-200">{{ form.upstream_host || L('内网 IP', 'LAN IP') }}:{{ form.upstream_port || L('端口', 'Port') }}</span>
                    <span v-if="!listenPortInput && sharedWanListenPort" class="text-sky-300">{{ L('（留空已自动继承同 WAN 端口既有映射）', ' (inherited existing mapping for this WAN port)') }}</span>
                  </template>
                  <template v-else>
                    {{ L('如需将路由器 ', 'To forward router ') }}<span class="font-mono text-slate-300">WAN :{{ form.wan_port || 443 }}</span>{{ L(' 转发至本机程序的 ', ' to a non-standard local port such as ') }}<span class="font-mono text-slate-300">8443</span>{{ L(' 等非标端口，在右侧填写 ', ', enter ') }}<span class="font-mono text-slate-300">8443</span>{{ L(' 即可；留空默认与外网入口端口一致。', ' on the right; leave blank to match the WAN port.') }}
                  </template>
                </p>
              </div>

              <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
                <div>
                  <label class="block text-xs font-medium text-slate-300 mb-1">{{ L('上游协议', 'Upstream Scheme') }}</label>
                  <select v-model="form.upstream_scheme" class="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white">
                    <option value="http">http://</option>
                    <option value="https">https://</option>
                  </select>
                </div>
                <div>
                  <label class="block text-xs font-medium text-slate-300 mb-1">{{ L('上游内网 IP *', 'Upstream LAN IP *') }}</label>
                  <input v-model="form.upstream_host" required class="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white" placeholder="192.168.1.10" />
                </div>
                <div>
                  <label class="block text-xs font-medium text-slate-300 mb-1">{{ L('上游端口 *', 'Upstream Port *') }}</label>
                  <input v-model.number="form.upstream_port" type="number" min="1" max="65535" required class="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white" />
                </div>
              </div>

              <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div>
                  <label class="block text-xs font-medium text-slate-300 mb-1">{{ L('联动路由器实例', 'Router Instance') }}</label>
                  <select v-model.number="form.router_id" class="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white">
                    <option :value="0">{{ L('自动选择默认启用路由器（或仅配置 Nginx）', 'Auto-select default enabled router (or Nginx only)') }}</option>
                    <option v-for="r in routers" :key="r.id" :value="r.id">{{ r.name }} ({{ r.type }})</option>
                  </select>
                </div>
                <div>
                  <label class="block text-xs font-medium text-slate-300 mb-1">{{ L('SSL 证书选择', 'SSL Certificate') }}</label>
                  <select v-model.number="form.cert_id" class="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white">
                    <option :value="0">{{ L('自动复用泛域名证书（无匹配则按需申请）', 'Auto-reuse wildcard cert (issue if unmatched)') }}</option>
                    <option v-for="c in certs" :key="c.id" :value="c.id">{{ c.name }} ({{ c.domains.join(', ') }})</option>
                  </select>
                </div>
              </div>

              <div class="grid grid-cols-2 sm:grid-cols-4 gap-3 pt-1">
                <label class="flex items-center gap-2 text-xs text-slate-300">
                  <input v-model="form.force_https" type="checkbox" class="rounded border-slate-600 bg-slate-900 text-sky-500" />
                  {{ L('启用 TLS/HTTPS', 'Enable TLS/HTTPS') }}
                </label>
                <label class="flex items-center gap-2 text-xs text-slate-300">
                  <input v-model="form.websocket_enabled" type="checkbox" class="rounded border-slate-600 bg-slate-900 text-sky-500" />
                  {{ L('WebSocket 支持', 'WebSocket Support') }}
                </label>
                <label class="flex items-center gap-2 text-xs text-slate-300">
                  <input v-model="form.real_ip_enabled" type="checkbox" class="rounded border-slate-600 bg-slate-900 text-sky-500" />
                  {{ L('透传真实 IP', 'Forward Real IP') }}
                </label>
                <label class="flex items-center gap-2 text-xs text-slate-300">
                  <input v-model="form.auto_issue_cert" type="checkbox" class="rounded border-slate-600 bg-slate-900 text-sky-500" />
                  {{ L('无证书自动签发', 'Auto-issue Certificate') }}
                </label>
              </div>

              <!-- 多路径反代规则（Path 路由表，可选） -->
              <div class="rounded-xl border border-slate-800 bg-slate-900/60 p-3.5 space-y-3">
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <div class="text-xs font-semibold text-slate-200">{{ L('多路径反代规则（Path 路由表，可选）', 'Sub-path Routing Rules (optional)') }}</div>
                    <div class="text-[11px] text-slate-400">
                      {{ L('为同域名下不同子路径分发到不同内网端口（如 ', 'Route sub-paths under the same domain to different LAN ports (e.g. ') }}<span class="font-mono text-slate-300">/ws/id → :21118</span>{{ L('、', ', ') }}<span class="font-mono text-slate-300">/ws/relay → :21119</span>{{ L('），其余路径默认走主上游', '); other paths use the main upstream') }}
                    </div>
                  </div>
                  <div class="flex items-center gap-2">
                    <button type="button" @click="applyRustDeskWSPreset" class="rounded-lg border border-violet-500/35 bg-violet-500/10 px-2.5 py-1 text-[11px] font-medium text-violet-300 hover:bg-violet-500/20">
                      {{ L('+ RustDesk WS 预设', '+ RustDesk WS Preset') }}
                    </button>
                    <button type="button" @click="addPathRoute" class="inline-flex items-center gap-1 rounded-lg bg-sky-500/15 border border-sky-500/30 px-2.5 py-1 text-[11px] font-medium text-sky-300 hover:bg-sky-500/25">
                      <Plus class="h-3.5 w-3.5" />
                      <span>{{ L('添加路径规则', 'Add Path Rule') }}</span>
                    </button>
                  </div>
                </div>

                <div v-if="showPathRoutes && pathRows.length > 0" class="space-y-2">
                  <div class="hidden sm:grid grid-cols-12 gap-2 px-2 text-[11px] font-medium text-slate-400">
                    <div class="col-span-2">{{ L('匹配方式', 'Match') }}</div>
                    <div class="col-span-3">{{ L('请求路径 *', 'Path *') }}</div>
                    <div class="col-span-2">{{ L('上游端口 *', 'Upstream Port *') }}</div>
                    <div class="col-span-3">{{ L('上游 IP（可选）', 'Upstream IP (optional)') }}</div>
                    <div class="col-span-2">{{ L('备注', 'Label') }}</div>
                  </div>

                  <div v-for="(pr, idx) in pathRows" :key="idx" class="rounded-lg border border-slate-800/80 bg-slate-950/60 p-2.5 space-y-2">
                    <div class="grid grid-cols-12 gap-2 items-center">
                      <div class="col-span-5 sm:col-span-2">
                        <select v-model="pr.match_type" class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2 py-1.5 text-xs text-white">
                          <option value="prefix">{{ L('前缀匹配', 'Prefix') }}</option>
                          <option value="prefer_prefix">{{ L('优先前缀 ^~', 'Prefer Prefix ^~') }}</option>
                          <option value="exact">{{ L('精确匹配 =', 'Exact =') }}</option>
                        </select>
                      </div>
                      <div class="col-span-7 sm:col-span-3">
                        <input v-model="pr.path" class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2 py-1.5 text-xs font-mono text-white" placeholder="/ws/id" />
                      </div>
                      <div class="col-span-4 sm:col-span-2">
                        <input v-model.number="pr.upstream_port" type="number" min="1" max="65535" class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2 py-1.5 text-xs text-white" placeholder="21118" />
                      </div>
                      <div class="col-span-8 sm:col-span-3">
                        <input v-model="pr.upstream_host" class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2 py-1.5 text-xs text-white" :placeholder="L('留空沿用主上游 IP', 'Blank = main upstream IP')" />
                      </div>
                      <div class="col-span-12 sm:col-span-2">
                        <input v-model="pr.label" class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2 py-1.5 text-xs text-white" :placeholder="L('如 ID WS', 'e.g. ID WS')" />
                      </div>
                    </div>

                    <div class="flex flex-wrap items-center justify-between gap-3 border-t border-slate-800/60 pt-2 text-[11px] text-slate-300">
                      <div class="flex flex-wrap items-center gap-3">
                        <label class="flex items-center gap-1.5">
                          <span class="text-slate-400">{{ L('协议', 'Scheme') }}</span>
                          <select v-model="pr.upstream_scheme" class="rounded border border-slate-700 bg-slate-900 px-1.5 py-0.5 text-[11px] text-white">
                            <option value="">{{ L('继承主服务', 'Inherit main') }}</option>
                            <option value="http">http://</option>
                            <option value="https">https://</option>
                          </select>
                        </label>
                        <label class="flex items-center gap-1.5 cursor-pointer">
                          <input v-model="pr.websocket_enabled" type="checkbox" class="rounded border-slate-600 bg-slate-900 text-sky-500" />
                          <span>WebSocket</span>
                        </label>
                        <label :class="['flex items-center gap-1.5', pr.match_type === 'exact' ? 'opacity-40 cursor-not-allowed' : 'cursor-pointer']" :title="L('开启后将去除匹配前缀后再转发至上游（如 /api/foo -> /foo）', 'Strip the matched prefix before forwarding upstream (e.g. /api/foo -> /foo)')">
                          <input v-model="pr.strip_prefix" :disabled="pr.match_type === 'exact'" type="checkbox" class="rounded border-slate-600 bg-slate-900 text-sky-500" />
                          <span>{{ L('剥离前缀', 'Strip Prefix') }}</span>
                        </label>
                        <label class="flex items-center gap-1.5">
                          <span class="text-slate-400">{{ L('超时(s)', 'Timeout(s)') }}</span>
                          <input v-model.number="pr.read_timeout_sec" type="number" min="5" max="86400" class="w-20 rounded border border-slate-700 bg-slate-900 px-2 py-0.5 text-[11px] text-white" :placeholder="L('默认 300', 'Default 300')" />
                        </label>
                      </div>
                      <button type="button" @click="removePathRoute(idx)" class="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-[11px] text-slate-400 hover:bg-slate-800 hover:text-rose-400" :title="L('移除此路径规则', 'Remove path rule')">
                        <Trash2 class="h-3.5 w-3.5" />
                        <span>{{ L('删除', 'Delete') }}</span>
                      </button>
                    </div>
                  </div>
                </div>
              </div>

              <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
                <div>
                  <label class="block text-xs font-medium text-slate-300 mb-1">{{ L('最大上传大小', 'Max Upload Size') }}</label>
                  <input v-model="form.client_max_body_size" class="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white" placeholder="100m / 2g" />
                </div>
                <div class="sm:col-span-2">
                  <label class="block text-xs font-medium text-slate-300 mb-1">{{ L('自定义 Nginx Server 指令（可选）', 'Custom Nginx Server Directives (optional)') }}</label>
                  <textarea v-model="form.custom_nginx_config" rows="2" class="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-mono text-slate-200" placeholder="proxy_buffering off;"></textarea>
                </div>
              </div>
            </template>

            <!-- L4 模式顶部精简共享字段（避免与下方端口映射清单重复） -->
            <template v-else>
              <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
                <div>
                  <label class="block text-xs font-medium text-slate-300 mb-1">{{ L('代理协议层级', 'Proxy Protocol Layer') }}</label>
                  <select v-model="form.protocol" class="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white">
                    <option value="l7">{{ L('L7 HTTP / HTTPS 反代', 'L7 HTTP / HTTPS Reverse Proxy') }}</option>
                    <option value="l4">L4 Stream (TCP/UDP)</option>
                  </select>
                </div>
                <div>
                  <label class="block text-xs font-medium text-slate-300 mb-1">{{ L('默认上游内网 IP *', 'Default Upstream LAN IP *') }}</label>
                  <input v-model="form.upstream_host" required class="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white" placeholder="192.168.10.186" />
                </div>
                <div>
                  <label class="block text-xs font-medium text-slate-300 mb-1">{{ L('联动路由器实例', 'Router Instance') }}</label>
                  <select v-model.number="form.router_id" class="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white">
                    <option :value="0">{{ L('自动选择默认启用路由器（或仅配置 Nginx）', 'Auto-select default enabled router (or Nginx only)') }}</option>
                    <option v-for="r in routers" :key="r.id" :value="r.id">{{ r.name }} ({{ r.type }})</option>
                  </select>
                </div>
              </div>
            </template>

            <!-- 统一多端口映射表：L4 为必填主清单，L7 为可选折叠附加区 -->
            <div class="rounded-xl border border-slate-800 bg-slate-900/60 p-3.5 space-y-3">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <div class="text-xs font-semibold text-slate-200">
                    {{ form.protocol === 'l4' ? L('L4 对外端口映射列表 *', 'L4 Public Port Mappings *') : L('附加 L4 端口映射（可选）', 'Extra L4 Port Mappings (optional)') }}
                  </div>
                  <div class="text-[11px] text-slate-400">
                    <template v-if="form.l4_direct_forward && (form.protocol === 'l4' || showL7ExtraPorts)">
                      {{ L('已启用路由器直通上游：由路由器直接 DNAT 到上游内网 IP:端口，跳过 Nginx Stream（不生成 stream.d 配置，上游主机需填写内网 IP）', 'Direct router-to-upstream enabled: router DNATs straight to LAN IP:port, skipping Nginx Stream (no stream.d generated; upstream must be a LAN IP)') }}
                    </template>
                    <template v-else>
                      {{
                        form.protocol === 'l4'
                          ? L('支持配置单个或多个端口（如 RustDesk 21115–21119），统一生成 Nginx Stream 与 OPNsense 放行规则', 'Supports single or multiple ports (e.g. RustDesk 21115-21119), generating both Nginx Stream and OPNsense rules')
                          : L('除上述 HTTP/HTTPS 主域名入口外，若该应用还需额外暴露 TCP/UDP 端口可在此附加', 'Attach additional TCP/UDP ports if the app needs raw ports beyond its HTTP/HTTPS domain')
                      }}
                    </template>
                  </div>
                </div>
                <div class="flex items-center gap-2">
                  <button type="button" @click="rangeOpen = !rangeOpen" class="rounded-lg border border-slate-700 px-2.5 py-1 text-[11px] text-slate-300 hover:bg-slate-800">
                    {{ L('+ 批量端口段', '+ Port Range') }}
                  </button>
                  <button type="button" @click="addExtraPort" class="inline-flex items-center gap-1 rounded-lg bg-sky-500/15 border border-sky-500/30 px-2.5 py-1 text-[11px] font-medium text-sky-300 hover:bg-sky-500/25">
                    <Plus class="h-3.5 w-3.5" />
                    <span>{{ form.protocol === 'l7' && !showL7ExtraPorts ? L('添加附加端口', 'Add Extra Port') : L('添加端口', 'Add Port') }}</span>
                  </button>
                </div>
              </div>

              <!-- L4 流量转发方式切换 -->
              <div v-if="form.protocol === 'l4' || showL7ExtraPorts" class="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                <button
                  type="button"
                  @click="form.l4_direct_forward = false"
                  :class="[
                    'text-left rounded-xl border px-3 py-2 transition',
                    !form.l4_direct_forward
                      ? 'border-sky-500/60 bg-sky-500/10 text-slate-100'
                      : 'border-slate-800 bg-slate-950/60 text-slate-400 hover:border-slate-700 hover:text-slate-200'
                  ]"
                >
                  <div class="flex items-center justify-between gap-2 text-xs font-medium">
                    <span>{{ L('经由 Nginx Stream 中转', 'Via Nginx Stream Relay') }}</span>
                    <span v-if="!form.l4_direct_forward" class="rounded bg-sky-500/20 px-1.5 py-0.5 text-[10px] text-sky-300">{{ L('当前', 'Active') }}</span>
                  </div>
                  <div class="mt-0.5 text-[11px] opacity-80">{{ L('路由器 → 本机 Nginx → 上游', 'Router -> Local Nginx -> Upstream') }}</div>
                </button>
                <button
                  type="button"
                  @click="form.l4_direct_forward = true"
                  :class="[
                    'text-left rounded-xl border px-3 py-2 transition',
                    form.l4_direct_forward
                      ? 'border-teal-500/60 bg-teal-500/10 text-slate-100'
                      : 'border-slate-800 bg-slate-950/60 text-slate-400 hover:border-slate-700 hover:text-slate-200'
                  ]"
                >
                  <div class="flex items-center justify-between gap-2 text-xs font-medium">
                    <span>{{ L('路由器直通上游（跳过 Nginx）', 'Direct Router DNAT (Skip Nginx)') }}</span>
                    <span v-if="form.l4_direct_forward" class="rounded bg-teal-500/20 px-1.5 py-0.5 text-[10px] text-teal-300">{{ L('当前', 'Active') }}</span>
                  </div>
                  <div class="mt-0.5 text-[11px] opacity-80">{{ L('路由器直接 DNAT → 上游 IP:端口（推荐 RustDesk / UDP / P2P 打洞，保留真实源 IP）', 'Direct router DNAT -> upstream IP:port (best for RustDesk / UDP / P2P; preserves client IP)') }}</div>
                </button>
              </div>

              <div v-if="rangeOpen" class="rounded-lg border border-slate-800 bg-slate-950/70 p-2.5 space-y-2">
                <div class="flex flex-wrap items-center gap-2">
                  <input v-model="rangeText" class="flex-1 min-w-[160px] rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white" :placeholder="L('输入端口段或列表，如 21115-21119', 'Enter range or list, e.g. 21115-21119')" />
                  <select v-model="rangeProto" class="rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white">
                    <option value="tcp">TCP</option>
                    <option value="udp">UDP</option>
                    <option value="tcp/udp">TCP + UDP</option>
                  </select>
                  <button type="button" @click="applyPortRange" class="rounded-lg bg-sky-500 px-3 py-1.5 text-xs font-medium text-white hover:bg-sky-400">
                    {{ L('一键生成', 'Generate') }}
                  </button>
                </div>
                <div v-if="rangeHint" class="text-[11px] text-amber-300">{{ rangeHint }}</div>
              </div>

              <div v-if="(form.protocol === 'l4' || showL7ExtraPorts) && portRows.length > 0" class="space-y-2">
                <div class="hidden sm:grid grid-cols-12 gap-2 px-2 text-[11px] font-medium text-slate-400">
                  <div class="col-span-2">{{ L('协议', 'Protocol') }}</div>
                  <div class="col-span-2">{{ L('外网端口 *', 'WAN Port *') }}</div>
                  <div class="col-span-2">{{ L('上游端口', 'Upstream Port') }}</div>
                  <div class="col-span-3">{{ L('上游 IP（可选）', 'Upstream IP (opt.)') }}</div>
                  <div class="col-span-2">{{ L('备注', 'Label') }}</div>
                  <div class="col-span-1 text-right">{{ L('操作', 'Action') }}</div>
                </div>

                <div v-for="(ep, idx) in portRows" :key="idx" class="grid grid-cols-12 gap-2 items-center rounded-lg border border-slate-800/80 bg-slate-950/60 p-2">
                  <div class="col-span-4 sm:col-span-2">
                    <select v-model="ep.proto" class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2 py-1.5 text-xs text-white">
                      <option value="tcp">TCP</option>
                      <option value="udp">UDP</option>
                      <option value="tcp/udp">TCP+UDP</option>
                    </select>
                  </div>
                  <div class="col-span-4 sm:col-span-2">
                    <input v-model.number="ep.wan_port" type="number" min="1" max="65535" class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2 py-1.5 text-xs text-white" :placeholder="L('如 21115', 'e.g. 21115')" />
                  </div>
                  <div class="col-span-4 sm:col-span-2">
                    <input v-model.number="ep.upstream_port" type="number" min="1" max="65535" class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2 py-1.5 text-xs text-white" :placeholder="ep.wan_port ? String(ep.wan_port) : L('同外网端口', 'Same as WAN')" />
                  </div>
                  <div class="col-span-6 sm:col-span-3">
                    <input v-model="ep.upstream_host" class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2 py-1.5 text-xs text-white" :placeholder="L('留空沿用默认 IP', 'Blank = default IP')" />
                  </div>
                  <div class="col-span-5 sm:col-span-2">
                    <input v-model="ep.label" class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2 py-1.5 text-xs text-white" :placeholder="L('如 Relay', 'e.g. Relay')" />
                  </div>
                  <div class="col-span-1 flex justify-end">
                    <button type="button" @click="removeExtraPort(idx)" class="rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-rose-400" :title="L('移除此端口', 'Remove port')">
                      <Trash2 class="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
              </div>
            </div>

            <div v-if="form.protocol === 'l7' && computedWanPreview" class="rounded-xl border border-sky-500/25 bg-sky-500/5 px-3 py-2 text-xs text-slate-300 flex items-center justify-between gap-2">
              <span class="shrink-0 text-slate-400">{{ L('外网最终访问地址预览', 'Public Access URL Preview') }}</span>
              <span class="font-mono text-sky-300 truncate" :title="computedWanPreview">{{ computedWanPreview }}</span>
            </div>

            <div class="flex items-center justify-between pt-1">
              <button type="button" @click="handlePreview" :disabled="previewing" class="inline-flex items-center gap-1.5 rounded-xl border border-slate-700 px-3 py-1.5 text-xs text-slate-200 hover:bg-slate-800">
                <Eye class="h-3.5 w-3.5" />
                <span>{{ previewing ? L('生成中...', 'Generating...') : L('预览 Nginx 配置', 'Preview Nginx Config') }}</span>
              </button>
            </div>

            <pre v-if="previewText" class="max-h-48 overflow-auto rounded-xl border border-slate-800 bg-slate-950 p-3 text-xs font-mono text-sky-200">{{ previewText }}</pre>
          </div>
        </div>

        <div class="flex justify-end gap-3 border-t border-slate-800 pt-4">
          <button type="button" @click="emit('close')" class="rounded-xl border border-slate-700 px-4 py-2 text-sm text-slate-300 hover:bg-slate-800">{{ L('取消', 'Cancel') }}</button>
          <button type="submit" :disabled="saving" class="inline-flex items-center gap-2 rounded-xl bg-sky-500 px-5 py-2 text-sm font-medium text-white hover:bg-sky-400 disabled:opacity-50">
            <Loader2 v-if="saving" class="h-4 w-4 animate-spin" aria-hidden="true" />
            <span>{{ saving ? L('正在编排执行...', 'Orchestrating...') : (form.expose_wan ? L('保存并一键联动生效', 'Save & Apply Orchestration') : L('仅保存内网服务', 'Save LAN Service Only')) }}</span>
          </button>
        </div>
      </form>
  </BaseDialog>
</template>
