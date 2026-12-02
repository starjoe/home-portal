<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import {
  ShieldBan,
  ShieldCheck,
  RefreshCw,
  Plus,
  Search,
  Trash2,
  Unlock,
  RotateCcw,
  Save,
  Router as RouterIcon,
  Server,
  GlobeLock,
  CheckCircle2,
  AlertTriangle,
} from 'lucide-vue-next'
import {
  api,
  type AutoBanPolicy,
  type BannedIP,
  type BlacklistStats,
  type RouterConfig,
} from '@/api/client'
import BaseDialog from '@/components/BaseDialog.vue'
import PaginationBar from '@/components/PaginationBar.vue'
import { confirmAction } from '@/composables/useConfirm'
import { isImeEnter } from '@/utils/modernWeb'
import { L, formatDateTime } from '@/i18n'

const activeTab = ref<'bans' | 'policy'>('bans')
const loading = ref(false)
const savingPolicy = ref(false)
const syncing = ref(false)
const testingRouter = ref(false)
const msg = ref('')
const errMsg = ref('')

const stats = ref<BlacklistStats>({
  active_count: 0,
  permanent_count: 0,
  total_count: 0,
  today_bans_count: 0,
  auto_bans_count: 0,
  manual_bans_count: 0,
  router_error_count: 0,
})
const routers = ref<RouterConfig[]>([])

const policy = reactive<AutoBanPolicy>({
  enabled: true,
  enforce_portal: true,
  enforce_nginx: true,
  enforce_router: false,
  router_id: 0,
  router_alias_name: 'HomePortal_Blacklist',
  protect_lan: true,
  whitelist_cidrs: '',
  default_ban_minutes: 60,
  escalation_enabled: true,
  auth_brute_enabled: true,
  auth_brute_window_sec: 300,
  auth_brute_threshold: 8,
  auth_brute_ban_minutes: 60,
  admin_probe_enabled: true,
  admin_probe_window_sec: 300,
  admin_probe_threshold: 5,
  admin_probe_ban_minutes: 180,
  vuln_scan_enabled: true,
  vuln_scan_window_sec: 300,
  vuln_scan_threshold: 5,
  vuln_scan_ban_minutes: 720,
  vuln_scan_patterns: '',
  error_burst_enabled: true,
  error_burst_window_sec: 60,
  error_burst_threshold: 40,
  error_burst_ban_minutes: 60,
})

const bans = ref<BannedIP[]>([])
const bansTotal = ref(0)
const filter = reactive({
  status: 'active',
  reason_type: '',
  keyword: '',
  page: 1,
  page_size: 20,
})

const banModalOpen = ref(false)
const banBusy = ref(false)
const banModalErr = ref('')
const banForm = reactive({
  ip: '',
  preset: '60', // '60' | '360' | '1440' | '10080' | 'permanent' | 'custom'
  custom_minutes: 120,
  reason_detail: '',
})

const enabledRouters = computed(() => routers.value.filter((r) => r.enabled))

async function loadOverview() {
  try {
    const res = await api.getAutoBanOverview()
    Object.assign(policy, res.policy)
    stats.value = res.stats
    routers.value = res.routers || []
  } catch (e: any) {
    errMsg.value = e?.message || L('加载自动拉黑总览失败', 'Failed to load auto-ban overview')
  }
}

async function loadBans() {
  loading.value = true
  errMsg.value = ''
  try {
    const res = await api.listBannedIPs({
      status: filter.status,
      reason_type: filter.reason_type,
      keyword: filter.keyword,
      page: filter.page,
      page_size: filter.page_size,
    })
    bans.value = res.items || []
    bansTotal.value = res.total || 0
    if (res.stats) stats.value = res.stats
  } catch (e: any) {
    errMsg.value = e?.message || L('加载黑名单失败', 'Failed to load blacklist')
  } finally {
    loading.value = false
  }
}

async function refreshAll() {
  msg.value = ''
  errMsg.value = ''
  await Promise.all([loadOverview(), loadBans()])
}

function searchBans() {
  filter.page = 1
  loadBans()
}

function resetBanFilters() {
  filter.status = 'active'
  filter.reason_type = ''
  filter.keyword = ''
  filter.page = 1
  loadBans()
}

function onSearchKeydown(e: KeyboardEvent) {
  if (isImeEnter(e)) return
  e.preventDefault()
  searchBans()
}

function openCreateBanModal(prefillIP = '') {
  banForm.ip = prefillIP
  banForm.preset = '60'
  banForm.custom_minutes = 120
  banForm.reason_detail = ''
  banModalErr.value = ''
  banModalOpen.value = true
}

async function submitManualBan() {
  banModalErr.value = ''
  const ip = banForm.ip.trim()
  if (!ip) {
    banModalErr.value = L('请输入要拉黑的 IP 或 CIDR 网段', 'Please enter an IP or CIDR')
    return
  }
  const permanent = banForm.preset === 'permanent'
  const duration_minutes =
    banForm.preset === 'custom'
      ? Math.max(1, Number(banForm.custom_minutes || 60))
      : permanent
      ? 0
      : Number(banForm.preset || 60)

  banBusy.value = true
  try {
    await api.createManualBan({
      ip,
      permanent,
      duration_minutes,
      reason_detail: banForm.reason_detail.trim(),
    })
    banModalOpen.value = false
    msg.value = L(`已拉黑 ${ip} 并下发防火墙规则`, `Blocked ${ip} and synced firewall`)
    await Promise.all([loadOverview(), loadBans()])
  } catch (e: any) {
    banModalErr.value = e?.message || L('拉黑失败', 'Failed to block IP')
  } finally {
    banBusy.value = false
  }
}

async function handleUnban(item: BannedIP) {
  const ok = await confirmAction({
    title: L('解除 IP 封禁', 'Unban IP Address'),
    message: L(
      `确认立即解除对 ${item.ip} 的封禁并从 Nginx / 路由器黑名单移除吗？`,
      `Unban ${item.ip} immediately and remove it from Nginx / Router blacklists?`
    ),
    confirmText: L('确认解封', 'Unban'),
  })
  if (!ok) return
  errMsg.value = ''
  msg.value = ''
  try {
    await api.unbanIP(item.id)
    msg.value = L(`已解除对 ${item.ip} 的封禁`, `Unbanned ${item.ip}`)
    await Promise.all([loadOverview(), loadBans()])
  } catch (e: any) {
    errMsg.value = e?.message || L('解封失败', 'Failed to unban IP')
  }
}

async function handleReban(item: BannedIP) {
  openCreateBanModal(item.ip)
}

async function handleDeleteRecord(item: BannedIP) {
  const ok = await confirmAction({
    title: L('删除黑名单记录', 'Delete Blacklist Record'),
    message: L(`确认删除 ${item.ip} 的黑名单记录吗？`, `Delete blacklist record for ${item.ip}?`),
    confirmText: L('确认删除', 'Delete'),
    danger: true,
  })
  if (!ok) return
  errMsg.value = ''
  msg.value = ''
  try {
    await api.deleteBanRecord(item.id)
    msg.value = L(`已删除 ${item.ip} 的黑名单记录`, `Deleted record for ${item.ip}`)
    await Promise.all([loadOverview(), loadBans()])
  } catch (e: any) {
    errMsg.value = e?.message || L('删除失败', 'Failed to delete record')
  }
}

async function handleSyncAll() {
  syncing.value = true
  errMsg.value = ''
  msg.value = ''
  try {
    const { result } = await api.syncAutoBan()
    const parts: string[] = [L(`活跃黑名单 ${result.active_count} 条`, `${result.active_count} active bans`)]
    if (policy.enforce_nginx) {
      parts.push(
        result.nginx_synced
          ? L('Nginx 已同步', 'Nginx synced')
          : L(`Nginx 失败: ${result.nginx_error}`, `Nginx error: ${result.nginx_error}`)
      )
    }
    if (policy.enforce_router) {
      if (result.router_synced && result.router_report) {
        parts.push(
          L(
            `OPNsense 已对账（+${result.router_report.added} / -${result.router_report.removed}）`,
            `OPNsense synced (+${result.router_report.added} / -${result.router_report.removed})`
          )
        )
      } else if (result.router_error) {
        parts.push(L(`OPNsense 异常: ${result.router_error}`, `OPNsense error: ${result.router_error}`))
      }
    }
    msg.value = parts.join(' · ')
    await Promise.all([loadOverview(), loadBans()])
  } catch (e: any) {
    errMsg.value = e?.message || L('同步防火墙失败', 'Failed to sync firewalls')
  } finally {
    syncing.value = false
  }
}

async function handleSavePolicy() {
  savingPolicy.value = true
  errMsg.value = ''
  msg.value = ''
  try {
    const res = await api.saveAutoBanPolicy({ ...policy })
    Object.assign(policy, res.policy)
    msg.value = L('自动拉黑与双层联动策略已保存并生效', 'Auto-ban policy saved and applied')
    await loadOverview()
  } catch (e: any) {
    errMsg.value = e?.message || L('保存策略失败', 'Failed to save policy')
  } finally {
    savingPolicy.value = false
  }
}

async function handleTestRouter() {
  testingRouter.value = true
  errMsg.value = ''
  msg.value = ''
  try {
    const res = await api.testAutoBanRouter({
      router_id: policy.router_id,
      alias_name: policy.router_alias_name,
    })
    msg.value = L(
      `OPNsense 权限校验通过！已就绪托管 Alias (${res.alias_uuid || policy.router_alias_name}) 与顶部阻断规则 (${res.rule_uuid || 'ready'})`,
      `OPNsense ready! Alias (${res.alias_uuid || policy.router_alias_name}) and block rule (${res.rule_uuid || 'ready'}) verified`
    )
  } catch (e: any) {
    errMsg.value = e?.message || L('OPNsense 黑名单权限校验失败', 'OPNsense blacklist check failed')
  } finally {
    testingRouter.value = false
  }
}

function reasonLabel(reason: string): string {
  switch (reason) {
    case 'auth_bruteforce':
      return L('登录/2FA 爆破', 'Auth Brute-Force')
    case 'admin_probe':
      return L('管理面越权探测', 'Admin Probe')
    case 'vuln_scan':
      return L('漏洞路径扫描', 'Vuln Path Scan')
    case 'error_burst':
      return L('高频异常请求', 'Error Burst')
    default:
      return L('手动拉黑', 'Manual Ban')
  }
}

function reasonBadgeClass(reason: string): string {
  switch (reason) {
    case 'auth_bruteforce':
      return 'border-rose-500/30 bg-rose-500/12 text-rose-300'
    case 'admin_probe':
      return 'border-amber-500/30 bg-amber-500/12 text-amber-300'
    case 'vuln_scan':
      return 'border-fuchsia-500/30 bg-fuchsia-500/12 text-fuchsia-300'
    case 'error_burst':
      return 'border-orange-500/30 bg-orange-500/12 text-orange-300'
    default:
      return 'border-sky-500/30 bg-sky-500/12 text-sky-300'
  }
}

function statusBadgeClass(status: string): string {
  if (status === 'active') return 'border-rose-500/30 bg-rose-500/15 text-rose-300'
  if (status === 'unbanned') return 'border-emerald-500/30 bg-emerald-500/12 text-emerald-300'
  return 'border-zinc-500/30 bg-zinc-500/12 text-zinc-400'
}

function statusLabel(status: string): string {
  if (status === 'active') return L('封禁中', 'Active')
  if (status === 'unbanned') return L('已解封', 'Unbanned')
  return L('已过期', 'Expired')
}

onMounted(refreshAll)
</script>

<template>
  <div class="space-y-6">
    <!-- 顶部栏 -->
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-xl font-bold tracking-tight text-zinc-100">{{ L('自动拉黑与防火墙联动', 'Auto-Ban & Firewall Protection') }}</h1>
        <p class="mt-1 text-[13px] text-zinc-400">
          {{ L('自动拦截登录爆破、公网探测与漏洞扫描流量，默认联动 Portal + Nginx 黑名单，可选叠加 OPNsense 路由器防线', 'Block brute-force, admin probes, and scanners via Portal + Nginx, with optional OPNsense firewall sync') }}
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button type="button" @click="handleSyncAll" :disabled="syncing" class="hl-btn hl-btn-secondary">
          <RefreshCw :class="['h-4 w-4', syncing ? 'animate-spin' : '']" aria-hidden="true" />
          <span>{{ L('立即全量对账同步', 'Sync Firewalls') }}</span>
        </button>
        <button type="button" @click="openCreateBanModal('')" class="hl-btn hl-btn-primary">
          <Plus class="h-4 w-4" aria-hidden="true" />
          <span>{{ L('手动拉黑 IP', 'Block IP') }}</span>
        </button>
      </div>
    </div>

    <div v-if="msg" role="status" class="rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-4 py-3 text-[13px] text-emerald-200 flex items-center gap-2">
      <CheckCircle2 class="h-4 w-4 shrink-0 text-emerald-400" aria-hidden="true" />
      <span>{{ msg }}</span>
    </div>
    <div v-if="errMsg" role="alert" class="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-[13px] text-rose-200 flex items-center gap-2">
      <AlertTriangle class="h-4 w-4 shrink-0 text-rose-400" aria-hidden="true" />
      <span>{{ errMsg }}</span>
    </div>

    <!-- 概览统计卡片 -->
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-4">
      <div class="hl-card p-4">
        <div class="flex items-center justify-between text-xs text-zinc-400">
          <span>{{ L('当前封禁 IP', 'Active Bans') }}</span>
          <ShieldBan class="h-4 w-4 text-rose-400" aria-hidden="true" />
        </div>
        <div class="mt-2 flex items-baseline gap-2">
          <span class="text-2xl font-bold tabular-nums text-zinc-100">{{ stats.active_count }}</span>
          <span class="text-xs text-zinc-500">{{ L(`永久 ${stats.permanent_count}`, `${stats.permanent_count} perm`) }}</span>
        </div>
      </div>

      <div class="hl-card p-4">
        <div class="flex items-center justify-between text-xs text-zinc-400">
          <span>{{ L('近 24h 新增封禁', 'Last 24h Bans') }}</span>
          <ShieldCheck class="h-4 w-4 text-amber-400" aria-hidden="true" />
        </div>
        <div class="mt-2 flex items-baseline gap-2">
          <span class="text-2xl font-bold tabular-nums text-zinc-100">{{ stats.today_bans_count }}</span>
          <span class="text-xs text-zinc-500">{{ L(`自动 ${stats.auto_bans_count} / 手动 ${stats.manual_bans_count}`, `${stats.auto_bans_count} auto / ${stats.manual_bans_count} manual`) }}</span>
        </div>
      </div>

      <div class="hl-card p-4">
        <div class="flex items-center justify-between text-xs text-zinc-400">
          <span>{{ L('Portal + Nginx 防线', 'Portal + Nginx') }}</span>
          <Server class="h-4 w-4 text-sky-400" aria-hidden="true" />
        </div>
        <div class="mt-2 flex flex-wrap items-center gap-1.5 text-xs">
          <span :class="['rounded-md border px-2 py-0.5 font-medium', policy.enabled && policy.enforce_portal ? 'border-emerald-500/30 bg-emerald-500/12 text-emerald-300' : 'border-zinc-600/40 bg-zinc-700/20 text-zinc-400']">
            Portal {{ policy.enabled && policy.enforce_portal ? 'ON' : 'OFF' }}
          </span>
          <span :class="['rounded-md border px-2 py-0.5 font-medium', policy.enabled && policy.enforce_nginx ? 'border-emerald-500/30 bg-emerald-500/12 text-emerald-300' : 'border-zinc-600/40 bg-zinc-700/20 text-zinc-400']">
            Nginx {{ policy.enabled && policy.enforce_nginx ? 'ON' : 'OFF' }}
          </span>
        </div>
      </div>

      <div class="hl-card p-4">
        <div class="flex items-center justify-between text-xs text-zinc-400">
          <span>{{ L('OPNsense 路由器联动', 'OPNsense Firewall') }}</span>
          <RouterIcon class="h-4 w-4 text-violet-400" aria-hidden="true" />
        </div>
        <div class="mt-2 flex flex-wrap items-center gap-2 text-xs">
          <span :class="['rounded-md border px-2 py-0.5 font-medium', policy.enabled && policy.enforce_router ? 'border-violet-500/30 bg-violet-500/15 text-violet-300' : 'border-zinc-600/40 bg-zinc-700/20 text-zinc-400']">
            {{ policy.enabled && policy.enforce_router ? L('已开启', 'Enabled') : L('未启用（可选）', 'Disabled (Opt)') }}
          </span>
          <span v-if="stats.router_error_count > 0" class="text-rose-300 tabular-nums">
            {{ L(`${stats.router_error_count} 条同步异常`, `${stats.router_error_count} sync errors`) }}
          </span>
        </div>
      </div>
    </div>

    <!-- Tab 切换 -->
    <div class="border-b border-white/[0.08] flex items-center gap-6">
      <button
        type="button"
        @click="activeTab = 'bans'"
        :class="['relative pb-3 text-[13px] font-medium transition-colors cursor-pointer', activeTab === 'bans' ? 'text-sky-300' : 'text-zinc-400 hover:text-zinc-100']"
      >
        <span>{{ L('IP 黑名单管理', 'Blocked IP List') }}</span>
        <span v-if="activeTab === 'bans'" class="absolute inset-x-0 bottom-0 h-[2.5px] rounded-full bg-sky-400" />
      </button>
      <button
        type="button"
        @click="activeTab = 'policy'"
        :class="['relative pb-3 text-[13px] font-medium transition-colors cursor-pointer', activeTab === 'policy' ? 'text-sky-300' : 'text-zinc-400 hover:text-zinc-100']"
      >
        <span>{{ L('自动检测与联动策略', 'Detection & Sync Policy') }}</span>
        <span v-if="activeTab === 'policy'" class="absolute inset-x-0 bottom-0 h-[2.5px] rounded-full bg-sky-400" />
      </button>
    </div>

    <!-- Tab 1: 黑名单列表 -->
    <div v-if="activeTab === 'bans'" class="space-y-4">
      <div class="hl-card p-4 flex flex-wrap items-center gap-3">
        <div class="relative flex-1 min-w-[200px]">
          <Search class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-zinc-500" aria-hidden="true" />
          <input
            v-model="filter.keyword"
            @keydown.enter="onSearchKeydown"
            type="text"
            class="hl-input pl-9"
            :placeholder="L('搜索 IP、路径或触发原因...', 'Search IP, path, or reason...')"
          />
        </div>
        <select v-model="filter.status" @change="searchBans" class="hl-select w-auto min-w-[7.5rem]">
          <option value="">{{ L('全部状态', 'All Status') }}</option>
          <option value="active">{{ L('封禁中', 'Active') }}</option>
          <option value="unbanned">{{ L('已解封', 'Unbanned') }}</option>
          <option value="expired">{{ L('已过期', 'Expired') }}</option>
        </select>
        <select v-model="filter.reason_type" @change="searchBans" class="hl-select w-auto min-w-[9rem]">
          <option value="">{{ L('全部触发原因', 'All Reasons') }}</option>
          <option value="auth_bruteforce">{{ L('登录/2FA 爆破', 'Auth Brute-Force') }}</option>
          <option value="admin_probe">{{ L('管理面探测', 'Admin Probe') }}</option>
          <option value="vuln_scan">{{ L('漏洞路径扫描', 'Vuln Path Scan') }}</option>
          <option value="error_burst">{{ L('高频异常请求', 'Error Burst') }}</option>
          <option value="manual">{{ L('手动拉黑', 'Manual Ban') }}</option>
        </select>
        <button type="button" @click="searchBans" class="hl-btn hl-btn-primary">{{ L('查询', 'Search') }}</button>
        <button type="button" @click="resetBanFilters" class="hl-btn hl-btn-ghost">
          <RotateCcw class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ L('重置', 'Reset') }}</span>
        </button>
      </div>

      <div class="hl-card mwg-table-wrap overflow-x-auto">
        <table class="hl-table w-full text-left">
          <thead class="whitespace-nowrap">
            <tr>
              <th scope="col">{{ L('目标 IP / CIDR', 'Target IP / CIDR') }}</th>
              <th scope="col">{{ L('状态', 'Status') }}</th>
              <th scope="col">{{ L('触发维度与详情', 'Reason & Evidence') }}</th>
              <th scope="col">{{ L('防线同步状态', 'Enforcement Sync') }}</th>
              <th scope="col">{{ L('解封时间', 'Expires At') }}</th>
              <th scope="col">{{ L('更新时间', 'Updated') }}</th>
              <th scope="col" class="text-right">{{ L('操作', 'Actions') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-white/[0.06]">
            <tr v-if="bans.length === 0">
              <td colspan="7" class="py-12 text-center text-[13px] text-zinc-500">
                {{ loading ? L('正在加载黑名单...', 'Loading blacklist...') : L('暂无匹配的 IP 黑名单记录', 'No matching blacklist records') }}
              </td>
            </tr>
            <tr v-for="item in bans" :key="item.id">
              <td class="whitespace-nowrap">
                <div class="font-mono text-xs font-semibold text-zinc-100">{{ item.ip }}</div>
                <div class="mt-0.5 text-[11px] text-zinc-500">
                  {{ item.banned_by }} · {{ L(`累计 ${item.offense_count} 次`, `offense #${item.offense_count}`) }}
                </div>
              </td>
              <td class="whitespace-nowrap">
                <span :class="['inline-flex items-center rounded-full border px-2 py-0.5 text-xs font-medium', statusBadgeClass(item.status)]">
                  {{ statusLabel(item.status) }}
                </span>
              </td>
              <td class="max-w-[20rem]">
                <div class="flex items-center gap-1.5">
                  <span :class="['inline-flex items-center rounded-md border px-1.5 py-0.5 text-[11px] font-medium', reasonBadgeClass(item.reason_type)]">
                    {{ reasonLabel(item.reason_type) }}
                  </span>
                  <span v-if="item.trigger_count > 1" class="text-[11px] font-mono text-zinc-400">×{{ item.trigger_count }}</span>
                </div>
                <div v-if="item.reason_detail" class="mt-1 truncate text-xs text-zinc-300" :title="item.reason_detail">{{ item.reason_detail }}</div>
                <div v-if="item.sample_path" class="mt-0.5 truncate font-mono text-[11px] text-zinc-500" :title="item.sample_path">{{ item.sample_path }}</div>
              </td>
              <td class="whitespace-nowrap text-xs">
                <div v-if="item.status === 'active'" class="flex flex-wrap items-center gap-1.5">
                  <span :class="['rounded border px-1.5 py-0.5 text-[11px]', policy.enforce_portal ? 'border-emerald-500/25 bg-emerald-500/10 text-emerald-300' : 'border-zinc-600/30 text-zinc-500']">
                    Portal
                  </span>
                  <span :class="['rounded border px-1.5 py-0.5 text-[11px]', item.nginx_synced ? 'border-emerald-500/25 bg-emerald-500/10 text-emerald-300' : 'border-zinc-600/30 text-zinc-500']">
                    Nginx
                  </span>
                  <span
                    v-if="policy.enforce_router || item.router_synced || item.router_sync_error"
                    :title="item.router_sync_error || ''"
                    :class="['rounded border px-1.5 py-0.5 text-[11px]', item.router_synced ? 'border-violet-500/30 bg-violet-500/12 text-violet-300' : item.router_sync_error ? 'border-rose-500/30 bg-rose-500/12 text-rose-300' : 'border-zinc-600/30 text-zinc-500']"
                  >
                    {{ item.router_sync_error ? L('路由异常', 'Router Err') : 'OPNsense' }}
                  </span>
                </div>
                <span v-else class="text-zinc-500">-</span>
              </td>
              <td class="whitespace-nowrap font-mono text-xs tabular-nums text-zinc-300">
                <span v-if="item.permanent" class="text-rose-300">{{ L('永久封禁', 'Permanent') }}</span>
                <span v-else-if="item.expires_at">{{ formatDateTime(item.expires_at) }}</span>
                <span v-else>-</span>
              </td>
              <td class="whitespace-nowrap font-mono text-xs tabular-nums text-zinc-500">
                {{ formatDateTime(item.updated_at) }}
              </td>
              <td class="whitespace-nowrap text-right">
                <div class="inline-flex items-center gap-1.5">
                  <button
                    v-if="item.status === 'active'"
                    type="button"
                    @click="handleUnban(item)"
                    class="hl-btn hl-btn-secondary py-1 px-2.5 text-xs text-emerald-300"
                  >
                    <Unlock class="h-3.5 w-3.5" aria-hidden="true" />
                    <span>{{ L('解封', 'Unban') }}</span>
                  </button>
                  <button
                    v-else
                    type="button"
                    @click="handleReban(item)"
                    class="hl-btn hl-btn-secondary py-1 px-2.5 text-xs text-amber-300"
                  >
                    <ShieldBan class="h-3.5 w-3.5" aria-hidden="true" />
                    <span>{{ L('重封', 'Re-ban') }}</span>
                  </button>
                  <button
                    type="button"
                    @click="handleDeleteRecord(item)"
                    class="rounded-lg p-1.5 text-zinc-500 hover:bg-rose-500/15 hover:text-rose-400 transition-colors cursor-pointer"
                    :aria-label="L('删除记录', 'Delete record')"
                    :title="L('删除记录', 'Delete record')"
                  >
                    <Trash2 class="h-4 w-4" aria-hidden="true" />
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <PaginationBar
        :page="filter.page"
        :page-size="filter.page_size"
        :total="bansTotal"
        @update:page="(p) => { filter.page = p; loadBans() }"
        @update:page-size="(s) => { filter.page_size = s; filter.page = 1; loadBans() }"
      />
    </div>

    <!-- Tab 2: 联动与检测策略配置 -->
    <form v-else @submit.prevent="handleSavePolicy" class="space-y-5">
      <!-- 执行防线与白名单保护 -->
      <div class="hl-card p-5 sm:p-6 space-y-5">
        <div class="flex flex-wrap items-center justify-between gap-3 border-b border-white/[0.07] pb-4">
          <div class="flex items-center gap-2.5">
            <GlobeLock class="h-5 w-5 text-sky-400" aria-hidden="true" />
            <div>
              <h2 class="text-base font-semibold text-zinc-100">{{ L('双层防火墙联动与防误封红线', 'Firewall Enforcement & Safelist Guard') }}</h2>
              <p class="text-xs text-zinc-400">{{ L('系统强制禁止拉黑回环地址、Cloudflare 回源节点与操作者自身 IP', 'Loopback, Cloudflare edge nodes, and operator IP are always protected') }}</p>
            </div>
          </div>
          <label class="inline-flex items-center gap-2 text-sm font-medium text-zinc-100 cursor-pointer">
            <input v-model="policy.enabled" type="checkbox" class="h-4 w-4 rounded" />
            <span>{{ L('启用自动拉黑总开关', 'Master Auto-Ban Switch') }}</span>
          </label>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
          <label class="hl-card-subtle p-4 flex items-start gap-3 cursor-pointer">
            <input v-model="policy.enforce_portal" type="checkbox" class="mt-0.5 h-4 w-4 rounded" />
            <div>
              <div class="text-sm font-medium text-zinc-100">{{ L('Portal 应用层实时拦截', 'Portal Middleware Guard') }}</div>
              <p class="mt-1 text-xs text-zinc-400">{{ L('毫秒级内存拦截，自动识别 CF-Connecting-IP 真实访客 IP', 'Instant in-memory 403 block with Cloudflare real-IP support') }}</p>
            </div>
          </label>

          <label class="hl-card-subtle p-4 flex items-start gap-3 cursor-pointer">
            <input v-model="policy.enforce_nginx" type="checkbox" class="mt-0.5 h-4 w-4 rounded" />
            <div>
              <div class="text-sm font-medium text-zinc-100">{{ L('Nginx L7/L4 黑名单联动', 'Managed Nginx Blacklist') }}</div>
              <p class="mt-1 text-xs text-zinc-400">{{ L('写入 00_homelab_blacklist.conf 并预检热重载，覆盖全部反代站', 'Syncs 00_homelab_blacklist.conf for all L7/L4 proxied services') }}</p>
            </div>
          </label>

          <label class="hl-card-subtle p-4 flex items-start gap-3 cursor-pointer">
            <input v-model="policy.enforce_router" type="checkbox" class="mt-0.5 h-4 w-4 rounded" />
            <div>
              <div class="text-sm font-medium text-zinc-100">{{ L('OPNsense 路由器防线（可选）', 'OPNsense Firewall Sync (Optional)') }}</div>
              <p class="mt-1 text-xs text-zinc-400">{{ L('在家庭网关 WAN 入口直接丢包（如走 CF 代理请注意避免误封节点）', 'Blocks at WAN gateway via External Alias (skip if behind CDN)') }}</p>
            </div>
          </label>
        </div>

        <!-- OPNsense 联动详情 -->
        <div v-if="policy.enforce_router" class="rounded-xl border border-violet-500/25 bg-violet-500/[0.06] p-4 space-y-3">
          <div class="grid grid-cols-1 md:grid-cols-3 gap-4 items-end">
            <div>
              <label class="hl-label">{{ L('联动 OPNsense 节点', 'Target OPNsense Router') }}</label>
              <select v-model.number="policy.router_id" class="hl-select">
                <option :value="0">{{ L('自动使用默认启用节点', 'Auto (Default Enabled Router)') }}</option>
                <option v-for="r in enabledRouters" :key="r.id" :value="r.id">{{ r.name }} ({{ r.wan_interface }})</option>
              </select>
            </div>
            <div>
              <label class="hl-label">{{ L('防火墙 Alias 表名', 'Firewall Alias Name') }}</label>
              <input v-model="policy.router_alias_name" class="hl-input font-mono text-[13px]" placeholder="HomePortal_Blacklist" />
            </div>
            <div>
              <button type="button" @click="handleTestRouter" :disabled="testingRouter" class="hl-btn hl-btn-secondary w-full justify-center">
                <RouterIcon class="h-4 w-4 text-violet-300" aria-hidden="true" />
                <span>{{ testingRouter ? L('检测中...', 'Testing...') : L('检测权限并初始化规则', 'Test & Init Alias/Rule') }}</span>
              </button>
            </div>
          </div>
          <p class="text-xs text-zinc-400">
            {{ L('需在 OPNsense API 用户权限中额外勾选 Firewall: Alias 与 Diagnostics: PF Table IP addresses；系统每 30 分钟自动对账防止路由器重启丢失内存表。', 'Requires "Firewall: Alias" and "Diagnostics: PF Table IP addresses" privileges in OPNsense. Auto-reconciled every 30 minutes.') }}
          </p>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div class="md:col-span-2">
            <label class="hl-label">{{ L('自定义永不拉黑 IP / CIDR 白名单（逗号分隔）', 'Custom Protected Whitelist CIDRs (comma-separated)') }}</label>
            <input v-model="policy.whitelist_cidrs" class="hl-input font-mono text-[13px]" placeholder="e.g. 203.0.113.10, 198.51.100.0/24" />
          </div>
          <div>
            <label class="hl-label">{{ L('默认封禁时长（分钟）', 'Default Ban Minutes') }}</label>
            <input v-model.number="policy.default_ban_minutes" type="number" min="1" max="10080" class="hl-input font-mono text-[13px]" />
          </div>
        </div>

        <div class="flex flex-wrap gap-6 text-[13px] text-zinc-200">
          <label class="inline-flex items-center gap-2 cursor-pointer">
            <input v-model="policy.protect_lan" type="checkbox" class="h-4 w-4 rounded" />
            <span>{{ L('严格保护私网 / CGNAT 与管理白名单网段（强烈建议保持开启）', 'Protect LAN, CGNAT, and admin allowlist CIDRs (Recommended)') }}</span>
          </label>
          <label class="inline-flex items-center gap-2 cursor-pointer">
            <input v-model="policy.escalation_enabled" type="checkbox" class="h-4 w-4 rounded" />
            <span>{{ L('24 小时内重复触发自动翻倍封禁时长（最高 7 天）', 'Double ban duration on repeat offenses within 24h (up to 7d)') }}</span>
          </label>
        </div>
      </div>

      <!-- 四大自动检测规则 -->
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <!-- 1. 登录/2FA 爆破 -->
        <div class="hl-card p-5 space-y-4">
          <div class="flex items-center justify-between">
            <div>
              <h3 class="text-sm font-semibold text-zinc-100">{{ L('1. Portal 登录 / 2FA 暴力破解', '1. Auth & 2FA Brute-Force') }}</h3>
              <p class="text-xs text-zinc-400">{{ L('连续密码错误或动态验证码失败达阈值自动拉黑', 'Blocks repeated failed login or TOTP attempts') }}</p>
            </div>
            <input v-model="policy.auth_brute_enabled" type="checkbox" class="h-4 w-4 rounded cursor-pointer" />
          </div>
          <div class="grid grid-cols-3 gap-3">
            <div>
              <label class="hl-label">{{ L('统计窗口(秒)', 'Window (s)') }}</label>
              <input v-model.number="policy.auth_brute_window_sec" type="number" min="10" class="hl-input font-mono text-xs" />
            </div>
            <div>
              <label class="hl-label">{{ L('失败次数阈值', 'Threshold') }}</label>
              <input v-model.number="policy.auth_brute_threshold" type="number" min="1" class="hl-input font-mono text-xs" />
            </div>
            <div>
              <label class="hl-label">{{ L('封禁(分钟)', 'Ban (min)') }}</label>
              <input v-model.number="policy.auth_brute_ban_minutes" type="number" min="1" class="hl-input font-mono text-xs" />
            </div>
          </div>
        </div>

        <!-- 2. 管理面公网探测 -->
        <div class="hl-card p-5 space-y-4">
          <div class="flex items-center justify-between">
            <div>
              <h3 class="text-sm font-semibold text-zinc-100">{{ L('2. 公网越权探测管理后台', '2. Public Admin Probe') }}</h3>
              <p class="text-xs text-zinc-400">{{ L('公网 IP 反复触发管理面 LAN Guard 403/404 拦截', 'Blocks WAN IPs repeatedly hitting LAN-guarded /admin endpoints') }}</p>
            </div>
            <input v-model="policy.admin_probe_enabled" type="checkbox" class="h-4 w-4 rounded cursor-pointer" />
          </div>
          <div class="grid grid-cols-3 gap-3">
            <div>
              <label class="hl-label">{{ L('统计窗口(秒)', 'Window (s)') }}</label>
              <input v-model.number="policy.admin_probe_window_sec" type="number" min="10" class="hl-input font-mono text-xs" />
            </div>
            <div>
              <label class="hl-label">{{ L('触发次数阈值', 'Threshold') }}</label>
              <input v-model.number="policy.admin_probe_threshold" type="number" min="1" class="hl-input font-mono text-xs" />
            </div>
            <div>
              <label class="hl-label">{{ L('封禁(分钟)', 'Ban (min)') }}</label>
              <input v-model.number="policy.admin_probe_ban_minutes" type="number" min="1" class="hl-input font-mono text-xs" />
            </div>
          </div>
        </div>

        <!-- 3. Nginx 漏洞路径扫描 -->
        <div class="hl-card p-5 space-y-4">
          <div class="flex items-center justify-between">
            <div>
              <h3 class="text-sm font-semibold text-zinc-100">{{ L('3. Nginx 高危漏洞路径扫描', '3. Nginx Vuln Path Scanner') }}</h3>
              <p class="text-xs text-zinc-400">{{ L('公网 4xx 命中敏感/漏洞探测特征路径达阈值自动拉黑', 'Blocks WAN 4xx requests matching scanner signatures') }}</p>
            </div>
            <input v-model="policy.vuln_scan_enabled" type="checkbox" class="h-4 w-4 rounded cursor-pointer" />
          </div>
          <div class="grid grid-cols-3 gap-3">
            <div>
              <label class="hl-label">{{ L('统计窗口(秒)', 'Window (s)') }}</label>
              <input v-model.number="policy.vuln_scan_window_sec" type="number" min="10" class="hl-input font-mono text-xs" />
            </div>
            <div>
              <label class="hl-label">{{ L('命中次数阈值', 'Threshold') }}</label>
              <input v-model.number="policy.vuln_scan_threshold" type="number" min="1" class="hl-input font-mono text-xs" />
            </div>
            <div>
              <label class="hl-label">{{ L('封禁(分钟)', 'Ban (min)') }}</label>
              <input v-model.number="policy.vuln_scan_ban_minutes" type="number" min="1" class="hl-input font-mono text-xs" />
            </div>
          </div>
          <div>
            <label class="hl-label">{{ L('漏洞路径特征关键词（逗号分隔，大小写不敏感）', 'Scanner Path Patterns (comma-separated)') }}</label>
            <textarea v-model="policy.vuln_scan_patterns" rows="2" class="hl-input font-mono text-xs leading-relaxed" />
          </div>
        </div>

        <!-- 4. 单 IP 高频异常请求 -->
        <div class="hl-card p-5 space-y-4">
          <div class="flex items-center justify-between">
            <div>
              <h3 class="text-sm font-semibold text-zinc-100">{{ L('4. 单 IP 高频 4xx/5xx 异常风暴', '4. High-Rate 4xx/5xx Error Burst') }}</h3>
              <p class="text-xs text-zinc-400">{{ L('公网单 IP 短时间内产生大量异常状态请求达阈值自动拉黑', 'Blocks WAN IPs flooding 4xx/5xx error responses') }}</p>
            </div>
            <input v-model="policy.error_burst_enabled" type="checkbox" class="h-4 w-4 rounded cursor-pointer" />
          </div>
          <div class="grid grid-cols-3 gap-3">
            <div>
              <label class="hl-label">{{ L('统计窗口(秒)', 'Window (s)') }}</label>
              <input v-model.number="policy.error_burst_window_sec" type="number" min="10" class="hl-input font-mono text-xs" />
            </div>
            <div>
              <label class="hl-label">{{ L('异常次数阈值', 'Threshold') }}</label>
              <input v-model.number="policy.error_burst_threshold" type="number" min="1" class="hl-input font-mono text-xs" />
            </div>
            <div>
              <label class="hl-label">{{ L('封禁(分钟)', 'Ban (min)') }}</label>
              <input v-model.number="policy.error_burst_ban_minutes" type="number" min="1" class="hl-input font-mono text-xs" />
            </div>
          </div>
        </div>
      </div>

      <div class="flex justify-end">
        <button type="submit" :disabled="savingPolicy" class="hl-btn hl-btn-primary">
          <Save class="h-4 w-4" aria-hidden="true" />
          <span>{{ savingPolicy ? L('保存中...', 'Saving...') : L('保存策略并生效', 'Save & Apply Policy') }}</span>
        </button>
      </div>
    </form>

    <!-- 手动拉黑弹窗 -->
    <BaseDialog
      :open="banModalOpen"
      :title="L('手动拉黑 IP / 网段', 'Block IP or CIDR')"
      :subtitle="L('系统会自动拦截内网、Cloudflare 边缘 IP 与当前操作者自身 IP', 'LAN, Cloudflare edge nodes, and your current IP are protected')"
      max-width-class="max-w-md"
      @close="banModalOpen = false"
    >
      <form @submit.prevent="submitManualBan" class="p-6 space-y-4">
        <div v-if="banModalErr" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 px-3.5 py-2.5 text-[13px] text-rose-200">
          {{ banModalErr }}
        </div>
        <div>
          <label for="ban-ip-input" class="hl-label">{{ L('目标 IP 或 CIDR（最宽 /16）', 'Target IP or CIDR (max /16)') }}</label>
          <input id="ban-ip-input" v-model="banForm.ip" required autofocus spellcheck="false" class="hl-input font-mono text-[13px]" placeholder="203.0.113.10 或 203.0.113.0/24" />
        </div>
        <div>
          <label for="ban-duration-preset" class="hl-label">{{ L('封禁时长', 'Duration') }}</label>
          <select id="ban-duration-preset" v-model="banForm.preset" class="hl-select">
            <option value="60">{{ L('1 小时', '1 Hour') }}</option>
            <option value="360">{{ L('6 小时', '6 Hours') }}</option>
            <option value="1440">{{ L('24 小时', '24 Hours') }}</option>
            <option value="10080">{{ L('7 天', '7 Days') }}</option>
            <option value="permanent">{{ L('永久封禁', 'Permanent') }}</option>
            <option value="custom">{{ L('自定义分钟数', 'Custom Minutes') }}</option>
          </select>
        </div>
        <div v-if="banForm.preset === 'custom'">
          <label for="ban-custom-min" class="hl-label">{{ L('自定义时长（分钟）', 'Custom Minutes') }}</label>
          <input id="ban-custom-min" v-model.number="banForm.custom_minutes" type="number" min="1" max="525600" class="hl-input font-mono text-[13px]" />
        </div>
        <div>
          <label for="ban-reason-input" class="hl-label">{{ L('封禁原因备注', 'Reason Note') }}</label>
          <input id="ban-reason-input" v-model="banForm.reason_detail" class="hl-input" :placeholder="L('例如：高频恶意爬虫扫描', 'e.g. Aggressive scanner')" />
        </div>
        <div class="flex justify-end gap-2.5 border-t pt-4" style="border-color: var(--hl-border);">
          <button type="button" @click="banModalOpen = false" class="hl-btn hl-btn-secondary">{{ L('取消', 'Cancel') }}</button>
          <button type="submit" :disabled="banBusy" class="hl-btn hl-btn-danger">
            <ShieldBan class="h-4 w-4" aria-hidden="true" />
            <span>{{ banBusy ? L('执行中...', 'Blocking...') : L('确认拉黑', 'Confirm Block') }}</span>
          </button>
        </div>
      </form>
    </BaseDialog>
  </div>
</template>
