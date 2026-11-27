<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { Plus, Pencil, Trash2, PowerOff, Activity, AlertTriangle } from 'lucide-vue-next'
import { api, type ServiceModel, type Certificate, type RouterConfig, type SystemSettings } from '@/api/client'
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
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-bold text-white">{{ L('应用与一键联动编排', 'Services & One-Click Orchestration') }}</h1>
        <p class="mt-1 text-xs text-slate-400">{{ L('新增/编辑服务即可自动串联证书、Nginx 反代与 OPNsense 端口转发，失败自动逆序回滚', 'Create or edit a service to automate SSL certs, Nginx reverse proxy, and OPNsense port forwarding with rollback') }}</p>
      </div>
      <button type="button" @click="openCreate" class="inline-flex items-center gap-2 rounded-xl bg-sky-500 px-4 py-2 text-sm font-medium text-white hover:bg-sky-400">
        <Plus class="h-4 w-4" aria-hidden="true" />
        <span>{{ L('新增服务', 'Add Service') }}</span>
      </button>
    </div>

    <div v-if="msg" role="status" class="rounded-xl border border-sky-500/30 bg-sky-500/10 px-4 py-2.5 text-xs text-sky-200">{{ msg }}</div>

    <div tabindex="0" role="region" :aria-label="L('应用与编排列表', 'Services list')" class="mwg-table-wrap rounded-2xl border border-slate-800 bg-slate-900/70">
      <table class="w-full text-left text-xs">
        <thead class="border-b border-slate-800 text-slate-400 whitespace-nowrap">
          <tr>
            <th scope="col" class="px-4 py-3 font-medium">{{ L('应用名称', 'Service') }}</th>
            <th scope="col" class="px-4 py-3 font-medium">{{ L('可见性', 'Visibility') }}</th>
            <th scope="col" class="px-4 py-3 font-medium">{{ L('外网入口 / 联动', 'WAN Entry / Routing') }}</th>
            <th scope="col" class="px-4 py-3 font-medium">{{ L('反代上游', 'Upstream') }}</th>
            <th scope="col" class="px-4 py-3 font-medium">{{ L('状态', 'Status') }}</th>
            <th scope="col" class="px-4 py-3 font-medium">{{ L('健康状态', 'Health') }}</th>
            <th scope="col" class="px-4 py-3 font-medium text-right">{{ L('操作', 'Actions') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-800/80">
          <tr v-if="!loading && services.length === 0">
            <td colspan="7" class="px-4 py-10 text-center text-slate-500">{{ L('尚未添加任何应用服务，点击右上角「新增服务」开始配置。', 'No services configured yet. Click "Add Service" to get started.') }}</td>
          </tr>
          <tr v-for="s in services" :key="s.id" class="hover:bg-slate-800/40">
            <td class="px-4 py-3">
              <div class="font-semibold text-slate-100">{{ s.name }}</div>
              <div class="text-[11px] text-slate-400">
                {{ displayGroupName(s.group_name) }} · {{ s.lan_url || s.external_url || L('未填访问地址', 'No URL set') }}
              </div>
              <div v-if="s.last_error" class="mt-1 flex items-center gap-1 text-[11px] text-rose-300">
                <AlertTriangle class="h-3 w-3 shrink-0" />
                <span class="truncate max-w-xs" :title="s.last_error">{{ s.last_error }}</span>
              </div>
            </td>
            <td class="px-4 py-3 whitespace-nowrap text-slate-300">
              {{ s.visibility === 'public' ? L('公开', 'Public') : s.visibility === 'admin' ? L('仅管理员', 'Admin Only') : L('家庭成员', 'Member') }}
            </td>
            <td class="px-4 py-3 whitespace-nowrap">
              <div v-if="s.expose_wan" class="space-y-0.5">
                <div class="flex items-center gap-1.5">
                  <span class="rounded bg-sky-500/15 px-1.5 py-0.5 text-[11px] text-sky-300 uppercase">
                    {{ s.protocol === 'l4' ? `L4 ${s.l4_proto}` : (s.force_https ? 'L7 HTTPS' : 'L7 HTTP') }}
                  </span>
                  <span
                    v-if="s.protocol === 'l7' && s.listen_port > 0 && s.listen_port !== s.wan_port"
                    class="rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-mono text-amber-300"
                    :title="L(`路由器 WAN :${s.wan_port} 映射至本机 Nginx :${s.listen_port}`, `Router WAN :${s.wan_port} mapped to local Nginx :${s.listen_port}`)"
                  >
                    WAN :{{ s.wan_port }} → :{{ s.listen_port }}
                  </span>
                  <span
                    v-if="s.protocol === 'l7' && s.path_routes && s.path_routes.length > 0"
                    class="rounded bg-violet-500/15 px-1.5 py-0.5 text-[10px] text-violet-300"
                    :title="pathRoutesTooltip(s)"
                  >
                    +{{ s.path_routes.length }} {{ L('路径', 'paths') }}
                  </span>
                  <span
                    v-if="s.extra_ports && s.extra_ports.length > 0"
                    class="rounded bg-indigo-500/15 px-1.5 py-0.5 text-[10px] text-indigo-300"
                    :title="extraPortsTooltip(s)"
                  >
                    +{{ s.extra_ports.length }} {{ L('端口', 'ports') }}
                  </span>
                  <span
                    v-if="s.l4_direct_forward && (s.protocol === 'l4' || (s.extra_ports && s.extra_ports.length > 0))"
                    class="rounded bg-teal-500/15 px-1.5 py-0.5 text-[10px] text-teal-300"
                    :title="L('L4 端口由路由器直接 DNAT 至上游内网 IP，跳过 Nginx Stream', 'L4 ports forwarded directly via router DNAT, bypassing Nginx Stream')"
                  >
                    {{ L('直通上游', 'Direct DNAT') }}
                  </span>
                </div>
                <div class="font-mono text-[11px] text-slate-300 max-w-[240px] truncate" :title="serviceWanDisplay(s)">
                  {{ serviceWanDisplay(s) }}
                </div>
              </div>
              <div v-else-if="s.external_url" class="space-y-0.5">
                <span class="rounded bg-indigo-500/15 px-1.5 py-0.5 text-[11px] text-indigo-300">{{ L('外部直链', 'External URL') }}</span>
                <div class="font-mono text-[11px] text-slate-300 max-w-[200px] truncate" :title="s.external_url">{{ s.external_url }}</div>
              </div>
              <span v-else class="text-slate-500">{{ L('未暴露外网', 'LAN Only') }}</span>
            </td>
            <td class="px-4 py-3 whitespace-nowrap font-mono text-slate-300">
              {{ s.expose_wan && s.upstream_host ? `${s.upstream_host}:${s.upstream_port}` : '-' }}
            </td>
            <td class="px-4 py-3 whitespace-nowrap">
              <span
                v-if="!s.expose_wan && s.external_url"
                class="inline-flex items-center whitespace-nowrap rounded-full border border-sky-500/30 bg-sky-500/15 px-2.5 py-0.5 text-xs font-medium text-sky-300"
              >
                {{ L('外链直达', 'Direct Link') }}
              </span>
              <StatusBadge v-else :status="s.status" />
            </td>
            <td class="px-4 py-3 whitespace-nowrap">
              <div class="flex items-center gap-1.5">
                <StatusBadge :status="s.health_status" />
                <span v-if="s.health_status === 'online'" class="text-slate-400">{{ s.health_latency_ms }}ms</span>
              </div>
            </td>
            <td class="px-4 py-3 whitespace-nowrap">
              <div class="flex items-center justify-end gap-1.5">
                <button type="button" @click="handleProbe(s)" class="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-emerald-300" :aria-label="L(`立即探测 ${s.name}`, `Probe ${s.name}`)" :title="L('立即健康探测', 'Run health check')">
                  <Activity class="h-4 w-4" aria-hidden="true" />
                </button>
                <button type="button" @click="openEdit(s)" class="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-sky-300" :aria-label="L(`编辑 ${s.name}`, `Edit ${s.name}`)" :title="L('编辑与编排', 'Edit & Orchestrate')">
                  <Pencil class="h-4 w-4" aria-hidden="true" />
                </button>
                <button v-if="s.expose_wan" type="button" @click="handleDisableWAN(s)" class="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-amber-300" :aria-label="L(`停用 ${s.name} 外网`, `Disable WAN for ${s.name}`)" :title="L('停用外网访问', 'Disable WAN access')">
                  <PowerOff class="h-4 w-4" aria-hidden="true" />
                </button>
                <button type="button" @click="handleDelete(s)" class="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-rose-300" :aria-label="L(`删除 ${s.name}`, `Delete ${s.name}`)" :title="L('删除服务', 'Delete service')">
                  <Trash2 class="h-4 w-4" aria-hidden="true" />
                </button>
              </div>
            </td>
          </tr>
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
