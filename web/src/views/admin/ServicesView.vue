<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { Plus, Pencil, Trash2, PowerOff, Activity, AlertTriangle, ChevronDown, ChevronRight } from 'lucide-vue-next'
import { api, type ServiceModel, type ServiceEndpoint, type Certificate, type RouterConfig, type SystemSettings } from '@/api/client'
import StatusBadge from '@/components/StatusBadge.vue'
import ServiceModal from '@/components/ServiceModal.vue'
import { confirmAction } from '@/composables/useConfirm'
import { L, displayGroupName } from '@/i18n'

const loading = ref(true)
const services = ref<ServiceModel[]>([])
const certs = ref<Certificate[]>([])
const routers = ref<RouterConfig[]>([])
const settings = ref<SystemSettings | null>(null)
const modalOpen = ref(false)
const editing = ref<ServiceModel | null>(null)
const msg = ref('')
const expandedIds = ref<Record<number, boolean>>({})

async function loadAll() {
  loading.value = true
  try {
    const [svcRes, certRes, rRes, setRes] = await Promise.all([
      api.listServices(),
      api.listCertificates(),
      api.listRouters(),
      api.getSettings(),
    ])
    services.value = svcRes.services || []
    certs.value = certRes.certificates || []
    routers.value = rRes.routers || []
    settings.value = setRes.settings
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editing.value = null
  modalOpen.value = true
}

function openEdit(s: ServiceModel) {
  editing.value = s
  modalOpen.value = true
}

async function handleDisableWAN(s: ServiceModel) {
  const ok = await confirmAction({
    title: L('关闭外网访问', 'Disable WAN Access'),
    message: L(`确认关闭「${s.name}」的外网访问？将同步清理 Nginx 配置及无人共用的路由端口规则。`, `Disable WAN access for "${s.name}"? This removes its Nginx config and any unshared router port-forward rules.`),
    confirmText: L('确认关闭', 'Disable'),
    danger: true,
  })
  if (!ok) return
  const res = await api.disableServiceWAN(s.id)
  msg.value = res.warning
    ? L(`已停用外网，但路由清理出现告警：${res.warning}`, `WAN disabled with router cleanup warning: ${res.warning}`)
    : L(`已关闭「${s.name}」的外网访问`, `Disabled WAN access for "${s.name}"`)
  await loadAll()
}

async function handleDelete(s: ServiceModel) {
  const ok = await confirmAction({
    title: L('永久删除应用服务', 'Delete Service Permanently'),
    message: L(`确认永久删除「${s.name}」？该操作不可撤销，同时会清理关联 Nginx 与路由器托管规则。`, `Permanently delete "${s.name}"? This cannot be undone and will remove associated Nginx and managed router rules.`),
    confirmText: L('确认删除', 'Delete'),
    danger: true,
  })
  if (!ok) return
  await api.deleteService(s.id)
  msg.value = L(`已删除服务「${s.name}」`, `Deleted service "${s.name}"`)
  await loadAll()
}

async function handleProbe(s: ServiceModel) {
  await api.checkServiceHealth(s.id)
  await loadAll()
}

function serviceWanDisplay(s: ServiceModel): string {
  if (s.protocol !== 'l7') return `WAN:${s.wan_port}`
  const base = `${s.domain}:${s.wan_port}`
  const ext = (s.external_url || '').trim()
  if (ext) {
    if (ext.startsWith('http://') || ext.startsWith('https://') || ext.includes('://')) return ext
    if (ext === '/') return base
    return ext.startsWith('/') ? `${base}${ext}` : `${base}/${ext}`
  }
  const lan = (s.lan_url || '').trim()
  if (lan.startsWith('http://') || lan.startsWith('https://')) {
    try {
      const u = new URL(lan)
      const suffix = `${u.pathname}${u.search}${u.hash}`
      if (suffix && suffix !== '/') return `${base}${suffix}`
    } catch {
      // ignore
    }
  }
  return base
}

function serviceEndpointsList(s: ServiceModel): ServiceEndpoint[] {
  if (s.endpoints && s.endpoints.length > 0) return s.endpoints
  if (!s.expose_wan) return []
  return [
    {
      protocol: s.protocol,
      router_id: s.router_id,
      domain: s.domain,
      wan_port: s.wan_port,
      listen_port: s.listen_port,
      upstream_scheme: s.upstream_scheme,
      upstream_host: s.upstream_host,
      upstream_port: s.upstream_port,
      force_https: s.force_https,
      websocket_enabled: s.websocket_enabled,
      real_ip_enabled: s.real_ip_enabled,
      l4_proto: s.l4_proto,
      l4_direct_forward: s.l4_direct_forward,
      extra_ports: s.extra_ports,
      path_routes: s.path_routes,
    },
  ]
}

function toggleExpand(id: number) {
  expandedIds.value[id] = !expandedIds.value[id]
}

function routingSummary(s: ServiceModel): string {
  const eps = serviceEndpointsList(s)
  if (eps.length > 1) {
    let l7Count = 0
    let l4Ports = 0
    for (const ep of eps) {
      if (ep.protocol === 'l7') {
        l7Count++
        l4Ports += (ep.extra_ports || []).length
      } else {
        l4Ports += 1 + (ep.extra_ports || []).length
      }
    }
    const parts: string[] = [`${eps.length} ${L('项业务', 'endpoints')}`]
    if (l7Count > 0) parts.push(`${l7Count}×L7`)
    if (l4Ports > 0) parts.push(`${l4Ports}×L4`)
    return parts.join(' · ')
  }
  const parts = [s.protocol === 'l4' ? `L4 ${s.l4_proto.toUpperCase()}` : (s.force_https ? 'L7 HTTPS' : 'L7 HTTP')]
  if (s.protocol === 'l7' && s.listen_port > 0 && s.listen_port !== s.wan_port) {
    parts.push(`WAN:${s.wan_port}→:${s.listen_port}`)
  }
  if (s.protocol === 'l7' && s.path_routes && s.path_routes.length > 0) {
    parts.push(`+${s.path_routes.length} ${L('路径', 'paths')}`)
  }
  if (s.extra_ports && s.extra_ports.length > 0) {
    parts.push(`+${s.extra_ports.length} ${L('端口', 'ports')}`)
  }
  if (s.l4_direct_forward && (s.protocol === 'l4' || (s.extra_ports && s.extra_ports.length > 0))) {
    parts.push(L('直通上游', 'Direct DNAT'))
  }
  return parts.join(' · ')
}

function endpointPortsText(ep: ServiceEndpoint): string {
  const list: string[] = []
  if (ep.wan_port) {
    list.push(`${ep.wan_port}/${(ep.l4_proto || 'tcp').toUpperCase()}→${ep.upstream_port || ep.wan_port}`)
  }
  for (const extra of ep.extra_ports || []) {
    list.push(`${extra.wan_port}/${(extra.proto || 'tcp').toUpperCase()}→${extra.upstream_port || extra.wan_port}`)
  }
  return list.join(', ')
}

function extraPortsTooltip(s: ServiceModel): string {
  return (s.extra_ports || [])
    .map((ep) => `${ep.wan_port}/${ep.proto}${ep.label ? ` (${ep.label})` : ''}`)
    .join(', ')
}

function pathRoutesTooltip(s: ServiceModel): string {
  return (s.path_routes || [])
    .map((pr) => `${pr.path} -> ${pr.upstream_host || s.upstream_host}:${pr.upstream_port}`)
    .join(', ')
}

onMounted(loadAll)
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-xl font-bold tracking-tight text-zinc-100">{{ L('应用与一键联动编排', 'Services & One-Click Orchestration') }}</h1>
        <p class="mt-1 text-[13px] text-zinc-400">
          {{ L('新增/编辑服务即可自动串联证书、Nginx 反代与 OPNsense 端口转发，失败自动逆序回滚', 'Create or edit a service to automate SSL certs, Nginx reverse proxy, and OPNsense port forwarding with rollback') }}
        </p>
      </div>
      <button type="button" @click="openCreate" class="hl-btn hl-btn-primary">
        <Plus class="h-4 w-4" aria-hidden="true" />
        <span>{{ L('新增服务', 'Add Service') }}</span>
      </button>
    </div>

    <div v-if="msg" role="status" class="rounded-xl border border-sky-400/30 bg-sky-400/10 px-4 py-3 text-[13px] text-sky-200">{{ msg }}</div>

    <div tabindex="0" role="region" :aria-label="L('应用与编排列表', 'Services list')" class="hl-card mwg-table-wrap overflow-hidden">
      <table class="hl-table w-full text-left">
        <thead class="whitespace-nowrap">
          <tr>
            <th scope="col">{{ L('应用名称', 'Service') }}</th>
            <th scope="col">{{ L('可见性', 'Visibility') }}</th>
            <th scope="col">{{ L('外网入口 / 联动', 'WAN Entry / Routing') }}</th>
            <th scope="col">{{ L('反代上游', 'Upstream') }}</th>
            <th scope="col">{{ L('状态', 'Status') }}</th>
            <th scope="col">{{ L('健康状态', 'Health') }}</th>
            <th scope="col" class="text-right">{{ L('操作', 'Actions') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-white/[0.06]">
          <tr v-if="!loading && services.length === 0">
            <td colspan="7" class="py-12 text-center text-[13px] text-zinc-500">
              {{ L('尚未添加任何应用服务，点击右上角「新增服务」开始配置。', 'No services configured yet. Click "Add Service" to get started.') }}
            </td>
          </tr>
          <template v-for="s in services" :key="s.id">
          <tr>
            <td>
              <div class="flex items-center gap-1.5">
                <button
                  v-if="s.expose_wan && serviceEndpointsList(s).length > 1"
                  type="button"
                  @click="toggleExpand(s.id)"
                  class="rounded p-0.5 text-zinc-400 hover:bg-white/[0.06] hover:text-zinc-200 cursor-pointer"
                  :title="L('展开/收起业务组明细', 'Toggle endpoint details')"
                >
                  <component :is="expandedIds[s.id] ? ChevronDown : ChevronRight" class="h-3.5 w-3.5" aria-hidden="true" />
                </button>
                <span class="font-semibold text-zinc-100">{{ s.name }}</span>
              </div>
              <div class="mt-0.5 text-xs text-zinc-400">
                {{ displayGroupName(s.group_name) }} · <span class="font-mono">{{ s.lan_url || s.external_url || L('未填访问地址', 'No URL set') }}</span>
              </div>
              <div v-if="s.last_error" class="mt-1 flex items-center gap-1 text-xs text-rose-300">
                <AlertTriangle class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                <span class="truncate max-w-xs" :title="s.last_error">{{ s.last_error }}</span>
              </div>
            </td>
            <td class="whitespace-nowrap text-zinc-300">
              {{ s.visibility === 'public' ? L('公开', 'Public') : s.visibility === 'admin' ? L('仅管理员', 'Admin Only') : L('家庭成员', 'Member') }}
            </td>
            <td class="whitespace-nowrap">
              <div v-if="s.expose_wan" class="space-y-0.5">
                <div class="text-xs font-medium text-sky-300" :title="[pathRoutesTooltip(s), extraPortsTooltip(s)].filter(Boolean).join(' | ') || undefined">
                  {{ routingSummary(s) }}
                </div>
                <div class="font-mono text-xs text-zinc-300 max-w-[240px] truncate" :title="serviceWanDisplay(s)">
                  {{ serviceWanDisplay(s) }}
                </div>
              </div>
              <div v-else-if="s.external_url" class="space-y-0.5">
                <div class="text-xs font-medium text-indigo-300">{{ L('外部直链', 'External URL') }}</div>
                <div class="font-mono text-xs text-zinc-300 max-w-[200px] truncate" :title="s.external_url">{{ s.external_url }}</div>
              </div>
              <span v-else class="text-zinc-500">{{ L('未暴露外网', 'LAN Only') }}</span>
            </td>
            <td class="whitespace-nowrap font-mono text-xs tabular-nums text-zinc-300">
              {{ s.expose_wan && s.upstream_host ? `${s.upstream_host}:${s.upstream_port}` : '-' }}
            </td>
            <td class="whitespace-nowrap">
              <span
                v-if="!s.expose_wan && s.external_url"
                class="inline-flex items-center whitespace-nowrap rounded-full border border-sky-400/25 bg-sky-400/10 px-2.5 py-0.5 text-xs font-medium text-sky-300"
              >
                {{ L('外链直达', 'Direct Link') }}
              </span>
              <StatusBadge v-else :status="s.status" />
            </td>
            <td class="whitespace-nowrap">
              <div class="flex items-center gap-2">
                <StatusBadge :status="s.health_status" />
                <span v-if="s.health_status === 'online'" class="font-mono text-xs tabular-nums text-zinc-400">{{ s.health_latency_ms }}ms</span>
              </div>
            </td>
            <td class="whitespace-nowrap text-right">
              <div class="inline-flex items-center justify-end gap-1">
                <button type="button" @click="handleProbe(s)" class="rounded-lg p-1.5 text-zinc-400 hover:bg-white/[0.06] hover:text-emerald-300 transition-colors duration-150 cursor-pointer" :aria-label="L(`立即探测 ${s.name}`, `Probe ${s.name}`)" :title="L('立即健康探测', 'Run health check')">
                  <Activity class="h-4 w-4" aria-hidden="true" />
                </button>
                <button type="button" @click="openEdit(s)" class="rounded-lg p-1.5 text-zinc-400 hover:bg-white/[0.06] hover:text-sky-300 transition-colors duration-150 cursor-pointer" :aria-label="L(`编辑 ${s.name}`, `Edit ${s.name}`)" :title="L('编辑与编排', 'Edit & Orchestrate')">
                  <Pencil class="h-4 w-4" aria-hidden="true" />
                </button>
                <button v-if="s.expose_wan" type="button" @click="handleDisableWAN(s)" class="rounded-lg p-1.5 text-zinc-400 hover:bg-white/[0.06] hover:text-amber-300 transition-colors duration-150 cursor-pointer" :aria-label="L(`停用 ${s.name} 外网`, `Disable WAN for ${s.name}`)" :title="L('停用外网访问', 'Disable WAN access')">
                  <PowerOff class="h-4 w-4" aria-hidden="true" />
                </button>
                <button type="button" @click="handleDelete(s)" class="rounded-lg p-1.5 text-zinc-400 hover:bg-rose-500/15 hover:text-rose-300 transition-colors duration-150 cursor-pointer" :aria-label="L(`删除 ${s.name}`, `Delete ${s.name}`)" :title="L('删除服务', 'Delete service')">
                  <Trash2 class="h-4 w-4" aria-hidden="true" />
                </button>
              </div>
            </td>
          </tr>
          <tr v-if="s.expose_wan && serviceEndpointsList(s).length > 1 && expandedIds[s.id]" class="bg-white/[0.015]">
            <td colspan="7" class="px-6 py-3">
              <div class="grid grid-cols-1 md:grid-cols-2 gap-2">
                <div
                  v-for="(ep, epIdx) in serviceEndpointsList(s)"
                  :key="ep.id || epIdx"
                  class="flex items-center justify-between gap-3 rounded-lg border border-white/[0.07] bg-[#0b0b0f]/75 px-3 py-2 text-xs"
                >
                  <div class="min-w-0">
                    <div class="flex items-center gap-2">
                      <span
                        :class="[
                          'rounded px-1.5 py-0.5 font-mono text-[10px] font-semibold uppercase',
                          ep.protocol === 'l7' ? 'bg-sky-400/15 text-sky-300' : 'bg-teal-400/15 text-teal-300'
                        ]"
                      >
                        {{ ep.protocol }}
                      </span>
                      <span class="font-medium text-zinc-200 truncate">
                        {{ ep.name || (ep.protocol === 'l7' ? ep.domain : L(`L4 端口组 #${epIdx + 1}`, `L4 Ports #${epIdx + 1}`)) }}
                      </span>
                    </div>
                    <div class="mt-1 font-mono text-[11px] text-zinc-400 truncate">
                      <template v-if="ep.protocol === 'l7'">
                        {{ ep.domain }}:{{ ep.wan_port }}
                        <span v-if="ep.listen_port && ep.listen_port !== ep.wan_port" class="text-amber-300">(→:{{ ep.listen_port }})</span>
                        → {{ ep.upstream_scheme || 'http' }}://{{ ep.upstream_host }}:{{ ep.upstream_port }}
                      </template>
                      <template v-else>
                        {{ ep.l4_direct_forward ? L('直通', 'Direct') : 'Stream' }}: {{ endpointPortsText(ep) }} ({{ ep.upstream_host }})
                      </template>
                    </div>
                  </div>
                </div>
              </div>
            </td>
          </tr>
          </template>
        </tbody>
      </table>
    </div>

    <ServiceModal
      :open="modalOpen"
      :initial="editing"
      :services="services"
      :certs="certs"
      :routers="routers"
      :settings="settings"
      @close="modalOpen = false"
      @saved="loadAll"
    />
  </div>
</template>
