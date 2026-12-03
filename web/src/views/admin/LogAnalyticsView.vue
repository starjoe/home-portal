<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { Activity, AlertTriangle, Clock, Globe, RefreshCw, ScrollText, Users, ArrowUpRight, ShieldBan, ShieldAlert } from 'lucide-vue-next'
import { api, type AccessLogAnalytics, type AccessLogRankingItem } from '@/api/client'
import PaginationBar from '@/components/PaginationBar.vue'
import { confirmAction } from '@/composables/useConfirm'
import { L, formatDateTime, isEn } from '@/i18n'

type RankDimension = 'hosts' | 'paths' | 'ips' | 'referers' | 'countries' | 'risks' | 'errors'

const loading = ref(false)
const rankLoading = ref(false)
const errMsg = ref('')
const noticeMsg = ref('')

const filters = reactive({
  range: '24h' as '1h' | '24h' | '7d' | '30d',
  source: '',
  network: '',
})

const analytics = ref<AccessLogAnalytics>({
  range: '24h',
  summary: {
    total_requests: 0,
    unique_ips: 0,
    error_requests: 0,
    error_rate: 0,
    total_bytes: 0,
    avg_latency_ms: 0,
    lan_requests: 0,
    wan_requests: 0,
    nginx_requests: 0,
    portal_requests: 0,
    risk_requests: 0,
    high_risk_requests: 0,
    referer_requests: 0,
  },
  status_breakdown: [
    { class: '2xx', count: 0 },
    { class: '3xx', count: 0 },
    { class: '4xx', count: 0 },
    { class: '5xx', count: 0 },
  ],
  risk_breakdown: [
    { level: 'high', count: 0 },
    { level: 'medium', count: 0 },
    { level: 'low', count: 0 },
    { level: 'none', count: 0 },
  ],
  method_breakdown: [],
  timeline: [],
  nginx_log_active: false,
})

const activeTab = ref<RankDimension>('hosts')
const rankPage = ref(1)
const rankPageSize = ref(10)
const rankTotal = ref(0)
const rankItems = ref<AccessLogRankingItem[]>([])
const hoveredIndex = ref<number | null>(null)

const rangeOptions = computed(() => [
  { key: '1h' as const, label: L('近 1 小时', '1 Hour') },
  { key: '24h' as const, label: L('近 24 小时', '24 Hours') },
  { key: '7d' as const, label: L('近 7 天', '7 Days') },
  { key: '30d' as const, label: L('近 30 天', '30 Days') },
])

const rankTabs = computed(() => [
  { key: 'hosts' as const, label: L('热门域名 / 服务', 'Top Hosts') },
  { key: 'paths' as const, label: L('热门请求路径', 'Top Paths') },
  { key: 'ips' as const, label: L('活跃访客 IP', 'Top Visitor IPs') },
  { key: 'referers' as const, label: L('引荐来源 (Ref)', 'Top Referers') },
  { key: 'countries' as const, label: L('访客地区', 'Visitor Regions') },
  { key: 'risks' as const, label: L('安全风险', 'Security Risks') },
  { key: 'errors' as const, label: L('异常请求排行', 'Top Errors') },
])

const maxTimelineCount = computed(() => {
  const maxVal = analytics.value.timeline.reduce((m, p) => Math.max(m, p.total), 0)
  return maxVal > 0 ? maxVal : 1
})

const maxRankRequests = computed(() => {
  const maxVal = rankItems.value.reduce((m, item) => Math.max(m, item.requests), 0)
  return maxVal > 0 ? maxVal : 1
})

const wanPercent = computed(() => {
  const total = analytics.value.summary.wan_requests + analytics.value.summary.lan_requests
  if (total === 0) return 0
  return Math.round((analytics.value.summary.wan_requests / total) * 100)
})

const hoveredPoint = computed(() => {
  if (hoveredIndex.value === null) return null
  return analytics.value.timeline[hoveredIndex.value] || null
})

async function loadAnalytics() {
  loading.value = true
  errMsg.value = ''
  try {
    analytics.value = await api.getAccessLogAnalytics({
      range: filters.range,
      source: filters.source,
      network: filters.network,
    })
  } catch (e: any) {
    errMsg.value = e?.message || L('加载日志分析失败', 'Failed to load log analytics')
  } finally {
    loading.value = false
  }
}

async function loadRankings() {
  rankLoading.value = true
  try {
    const res = await api.getAccessLogRankings({
      dimension: activeTab.value,
      range: filters.range,
      source: filters.source,
      network: filters.network,
      page: rankPage.value,
      page_size: rankPageSize.value,
    })
    rankItems.value = res.items || []
    rankTotal.value = res.total || 0
  } catch (e: any) {
    errMsg.value = e?.message || L('加载排行榜失败', 'Failed to load rankings')
  } finally {
    rankLoading.value = false
  }
}

async function reloadAll() {
  await Promise.all([loadAnalytics(), loadRankings()])
}

function setRange(r: '1h' | '24h' | '7d' | '30d') {
  filters.range = r
  rankPage.value = 1
  reloadAll()
}

function onFilterChange() {
  rankPage.value = 1
  reloadAll()
}

function selectTab(dim: RankDimension) {
  if (activeTab.value === dim) return
  activeTab.value = dim
  rankPage.value = 1
  loadRankings()
}

function onRankPageChange(nextPage: number) {
  rankPage.value = nextPage
  loadRankings()
}

function onRankPageSizeChange(nextSize: number) {
  rankPageSize.value = nextSize
  rankPage.value = 1
  loadRankings()
}

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let idx = 0
  let val = bytes
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024
    idx++
  }
  return `${val >= 10 || idx === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[idx]}`
}

function formatBucketLabel(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  const loc = isEn.value ? 'en-US' : 'zh-CN'
  if (filters.range === '1h' || filters.range === '24h') {
    return d.toLocaleTimeString(loc, { hour: '2-digit', minute: '2-digit', hour12: false })
  }
  return d.toLocaleDateString(loc, { month: '2-digit', day: '2-digit' })
}

function statusBarColor(cls: string): string {
  switch (cls) {
    case '2xx':
      return 'bg-emerald-400'
    case '3xx':
      return 'bg-sky-400'
    case '4xx':
      return 'bg-amber-400'
    case '5xx':
      return 'bg-rose-400'
    default:
      return 'bg-zinc-500'
  }
}

function riskBarColor(level: string): string {
  switch (level) {
    case 'high':
      return 'bg-rose-400'
    case 'medium':
      return 'bg-amber-400'
    case 'low':
      return 'bg-sky-400'
    default:
      return 'bg-zinc-600'
  }
}

function riskLevelLabel(level: string): string {
  switch (level) {
    case 'high':
      return L('高危 (High)', 'High')
    case 'medium':
      return L('中危 (Medium)', 'Medium')
    case 'low':
      return L('低危 (Low)', 'Low')
    default:
      return L('无风险 (Clean)', 'Clean')
  }
}

function rankSubText(item: AccessLogRankingItem): string {
  if (activeTab.value === 'ips') {
    return [item.location, item.isp, item.asn, item.sub_label].filter(Boolean).join(' · ')
  }
  if (activeTab.value === 'countries') {
    return [item.country, item.sub_label].filter(Boolean).join(' · ')
  }
  if (activeTab.value === 'risks') {
    return [item.country ? `Risk: ${item.country}` : '', item.isp, item.sub_label].filter(Boolean).join(' · ')
  }
  return item.sub_label
}

function buildDrilldownQuery(item: AccessLogRankingItem) {
  const query: Record<string, string> = {
    range: filters.range,
  }
  if (filters.source) query.source = filters.source
  if (filters.network) query.network = filters.network
  if (activeTab.value === 'hosts' && item.key !== '(direct)') {
    query.host = item.key
  } else if (activeTab.value === 'paths') {
    query.keyword = item.key
  } else if (activeTab.value === 'ips' && item.key !== '-') {
    query.client_ip = item.key
  } else if (activeTab.value === 'referers') {
    query.referer = item.key
  } else if (activeTab.value === 'countries') {
    query.country = item.key
  } else if (activeTab.value === 'risks') {
    query.risk_level = 'any'
    const firstFlag = item.key.split(',')[0]?.trim()
    if (firstFlag && !['high', 'medium', 'low'].includes(firstFlag)) {
      query.security_flag = firstFlag
    }
    if (item.sub_label) {
      query.keyword = item.sub_label
    }
  } else if (activeTab.value === 'errors') {
    query.status_class = 'error'
    query.keyword = item.key
    if (item.sub_label && item.sub_label !== '(direct)') {
      query.host = item.sub_label
    }
  }
  return { path: '/admin/access-logs', query }
}

async function blockRankedIP(item: AccessLogRankingItem) {
  if (!item.key || item.key === '-' || item.is_lan) return
  const ok = await confirmAction({
    title: L('拉黑活跃来源 IP', 'Block Client IP'),
    message: L(
      `确认将公网 IP ${item.key} 拉黑 24 小时并同步至防火墙吗？（时段内请求 ${item.requests} 次，异常 ${item.error_count} 次）`,
      `Block public IP ${item.key} for 24 hours? (${item.requests} requests, ${item.error_count} errors)`
    ),
    confirmText: L('确认拉黑 (24h)', 'Block 24h'),
    danger: true,
  })
  if (!ok) return
  errMsg.value = ''
  noticeMsg.value = ''
  try {
    await api.createManualBan({
      ip: item.key,
      duration_minutes: 1440,
      reason_detail: L(
        `从日志分析排行手动拉黑（请求 ${item.requests} 次，异常 ${item.error_count} 次）`,
        `Blocked from log analytics (${item.requests} reqs, ${item.error_count} errors)`
      ),
      source: 'analytics',
    })
    noticeMsg.value = L(`已拉黑 ${item.key} (24 小时) 并同步生效`, `Blocked ${item.key} for 24 hours`)
  } catch (e: any) {
    errMsg.value = e?.message || L('拉黑 IP 失败', 'Failed to block IP')
  }
}

onMounted(reloadAll)
</script>

<template>
  <div class="space-y-6">
    <!-- 页头与全局维度控制 -->
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-xl font-bold tracking-tight text-zinc-100">{{ L('日志分析', 'Log Analytics') }}</h1>
        <p class="mt-1 text-[13px] text-zinc-400">
          {{ L('多维度聚合门户与 Nginx 反向代理流量趋势、访客地区、Ref 引荐来源及安全风险态势', 'Analyze traffic trends, visitor regions, referer sources, and security risk signals across Portal and Nginx') }}
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-2.5">
        <div class="hl-segmented" role="group" :aria-label="L('统计时间范围', 'Analytics time range')">
          <button
            v-for="opt in rangeOptions"
            :key="opt.key"
            type="button"
            @click="setRange(opt.key)"
            :class="[
              'rounded-lg px-3 py-1.5 text-xs font-medium transition-colors cursor-pointer',
              filters.range === opt.key ? 'bg-sky-400 text-zinc-950 font-semibold' : 'text-zinc-400 hover:text-zinc-100'
            ]"
          >
            {{ opt.label }}
          </button>
        </div>

        <select v-model="filters.source" @change="onFilterChange" :aria-label="L('来源筛选', 'Source filter')" class="hl-select w-auto min-w-[7rem]">
          <option value="">{{ L('全部来源', 'All Sources') }}</option>
          <option value="nginx">Nginx</option>
          <option value="portal">Portal</option>
        </select>

        <select v-model="filters.network" @change="onFilterChange" :aria-label="L('网络筛选', 'Network filter')" class="hl-select w-auto min-w-[7.5rem]">
          <option value="">{{ L('公网 + 内网', 'WAN & LAN') }}</option>
          <option value="wan">{{ L('仅公网 (WAN)', 'WAN Only') }}</option>
          <option value="lan">{{ L('仅内网 (LAN)', 'LAN Only') }}</option>
        </select>

        <RouterLink to="/admin/access-logs" class="hl-btn hl-btn-secondary">
          <ScrollText class="h-4 w-4 text-sky-400" aria-hidden="true" />
          <span>{{ L('查看明细', 'View Logs') }}</span>
        </RouterLink>

        <button type="button" @click="reloadAll" :disabled="loading" class="hl-btn hl-btn-secondary">
          <RefreshCw :class="['h-4 w-4', loading ? 'animate-spin' : '']" aria-hidden="true" />
          <span>{{ L('刷新', 'Refresh') }}</span>
        </button>
      </div>
    </div>

    <div v-if="noticeMsg" role="status" class="rounded-xl border border-emerald-500/35 bg-emerald-500/10 px-4 py-3 text-[13px] text-emerald-200">
      {{ noticeMsg }}
    </div>
    <div v-if="errMsg" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 px-4 py-3 text-[13px] text-rose-200">
      {{ errMsg }}
    </div>

    <!-- 5 个汇总 KPI 卡片 -->
    <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-5">
      <div class="hl-card p-5">
        <div class="flex items-center justify-between text-[13px] text-zinc-400">
          <span>{{ L('总请求数', 'Total Requests') }}</span>
          <div class="flex h-8 w-8 items-center justify-center rounded-lg bg-sky-400/12 text-sky-300">
            <Activity class="h-4 w-4" aria-hidden="true" />
          </div>
        </div>
        <div class="mt-3 text-3xl font-bold tracking-tight tabular-nums text-zinc-100">
          {{ analytics.summary.total_requests.toLocaleString() }}
        </div>
        <p class="mt-2 text-xs text-zinc-400 tabular-nums">
          Nginx {{ analytics.summary.nginx_requests.toLocaleString() }} · Portal {{ analytics.summary.portal_requests.toLocaleString() }}
        </p>
      </div>

      <div class="hl-card p-5">
        <div class="flex items-center justify-between text-[13px] text-zinc-400">
          <span>{{ L('独立访客 IP', 'Unique Client IPs') }}</span>
          <div class="flex h-8 w-8 items-center justify-center rounded-lg bg-violet-400/12 text-violet-300">
            <Users class="h-4 w-4" aria-hidden="true" />
          </div>
        </div>
        <div class="mt-3 text-3xl font-bold tracking-tight tabular-nums text-zinc-100">
          {{ analytics.summary.unique_ips.toLocaleString() }}
        </div>
        <p class="mt-2 text-xs text-zinc-400 tabular-nums">
          {{ L('公网', 'WAN') }} {{ analytics.summary.wan_requests.toLocaleString() }} · {{ L('内网', 'LAN') }} {{ analytics.summary.lan_requests.toLocaleString() }}
        </p>
      </div>

      <div class="hl-card p-5">
        <div class="flex items-center justify-between text-[13px] text-zinc-400">
          <span>{{ L('安全风险事件', 'Security Risks') }}</span>
          <div :class="['flex h-8 w-8 items-center justify-center rounded-lg', analytics.summary.high_risk_requests > 0 ? 'bg-rose-500/15 text-rose-300' : 'bg-sky-400/12 text-sky-300']">
            <ShieldAlert class="h-4 w-4" aria-hidden="true" />
          </div>
        </div>
        <div class="mt-3 flex items-baseline gap-2">
          <span class="text-3xl font-bold tracking-tight tabular-nums text-zinc-100">
            {{ (analytics.summary.risk_requests || 0).toLocaleString() }}
          </span>
          <span v-if="analytics.summary.high_risk_requests > 0" class="text-xs font-semibold tabular-nums text-rose-300">
            ({{ L('高危', 'High') }} {{ analytics.summary.high_risk_requests }})
          </span>
        </div>
        <p class="mt-2 text-xs text-zinc-400 tabular-nums">
          {{ L('含 Ref 引荐请求:', 'With Referer:') }} {{ (analytics.summary.referer_requests || 0).toLocaleString() }}
        </p>
      </div>

      <div class="hl-card p-5">
        <div class="flex items-center justify-between text-[13px] text-zinc-400">
          <span>{{ L('异常请求 (4xx/5xx)', 'Error Requests') }}</span>
          <div :class="['flex h-8 w-8 items-center justify-center rounded-lg', analytics.summary.error_requests > 0 ? 'bg-amber-400/15 text-amber-300' : 'bg-emerald-400/12 text-emerald-300']">
            <AlertTriangle class="h-4 w-4" aria-hidden="true" />
          </div>
        </div>
        <div class="mt-3 flex items-baseline gap-2">
          <span class="text-3xl font-bold tracking-tight tabular-nums text-zinc-100">
            {{ analytics.summary.error_requests.toLocaleString() }}
          </span>
          <span class="text-sm font-medium tabular-nums text-zinc-400">({{ analytics.summary.error_rate }}%)</span>
        </div>
        <p class="mt-2 text-xs text-zinc-400">
          {{ analytics.nginx_log_active ? L('Nginx 结构化日志采集已激活', 'Nginx log ingestion active') : L('当前仅采集门户自身请求日志', 'Collecting Portal requests only') }}
        </p>
      </div>

      <div class="hl-card p-5">
        <div class="flex items-center justify-between text-[13px] text-zinc-400">
          <span>{{ L('平均响应与总流量', 'Latency & Bandwidth') }}</span>
          <div class="flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-400/12 text-emerald-300">
            <Clock class="h-4 w-4" aria-hidden="true" />
          </div>
        </div>
        <div class="mt-3 text-3xl font-bold tracking-tight tabular-nums text-zinc-100">
          {{ analytics.summary.avg_latency_ms }} <span class="text-base font-normal text-zinc-400">ms</span>
        </div>
        <p class="mt-2 text-xs text-zinc-400 tabular-nums">
          {{ L('累计出向流量:', 'Total transferred:') }} {{ formatBytes(analytics.summary.total_bytes) }}
        </p>
      </div>
    </div>

    <!-- 请求趋势图与分布面板 -->
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-3">
      <div class="hl-card lg:col-span-2 p-5 sm:p-6 flex flex-col justify-between">
        <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
          <div>
            <h2 class="text-base font-semibold tracking-tight text-zinc-100">{{ L('请求量与异常趋势', 'Request & Error Trend') }}</h2>
            <p class="text-xs text-zinc-400 mt-0.5">
              {{ hoveredPoint ? `${formatDateTime(hoveredPoint.bucket)} · ${L('总计', 'Total')} ${hoveredPoint.total} · ${L('异常', 'Err')} ${hoveredPoint.error_count} · ${formatBytes(hoveredPoint.bytes_sent)}` : L('悬停柱条查看各时段详细请求数与流量', 'Hover bars to inspect per-bucket counts and traffic') }}
            </p>
          </div>
          <div class="flex items-center gap-4 text-xs text-zinc-400">
            <span class="inline-flex items-center gap-1.5"><span class="h-2.5 w-2.5 rounded-sm bg-sky-400" />{{ L('正常 (2xx/3xx)', 'Normal') }}</span>
            <span class="inline-flex items-center gap-1.5"><span class="h-2.5 w-2.5 rounded-sm bg-rose-400" />{{ L('异常 (4xx/5xx)', 'Error') }}</span>
          </div>
        </div>

        <div class="w-full overflow-x-auto">
          <div class="min-w-[420px]">
            <div class="h-48 flex items-end gap-1.5 border-b border-white/[0.08] pb-1">
              <div
                v-for="(pt, idx) in analytics.timeline"
                :key="pt.bucket"
                @mouseenter="hoveredIndex = idx"
                @mouseleave="hoveredIndex = null"
                class="group relative flex-1 h-full flex flex-col justify-end items-center cursor-pointer"
              >
                <div class="w-full max-w-[26px] flex flex-col justify-end rounded-t-sm overflow-hidden transition-opacity duration-150"
                  :style="{ height: pt.total > 0 ? `${Math.max(4, Math.round((pt.total / maxTimelineCount) * 100))}%` : '2px' }"
                  :class="pt.total === 0 ? 'bg-white/[0.06]' : ''"
                >
                  <div
                    v-if="pt.error_count > 0"
                    class="w-full bg-rose-400/90"
                    :style="{ height: `${Math.round((pt.error_count / Math.max(1, pt.total)) * 100)}%` }"
                  />
                  <div
                    v-if="pt.ok_count > 0"
                    class="w-full bg-sky-400/85 group-hover:bg-sky-300 transition-colors"
                    :style="{ height: `${Math.round((pt.ok_count / Math.max(1, pt.total)) * 100)}%` }"
                  />
                </div>
              </div>
            </div>
            <div class="mt-2 flex items-center justify-between text-[11px] font-mono tabular-nums text-zinc-500">
              <span>{{ analytics.timeline.length ? formatBucketLabel(analytics.timeline[0].bucket) : '-' }}</span>
              <span v-if="analytics.timeline.length > 2">{{ formatBucketLabel(analytics.timeline[Math.floor(analytics.timeline.length / 2)].bucket) }}</span>
              <span>{{ analytics.timeline.length ? formatBucketLabel(analytics.timeline[analytics.timeline.length - 1].bucket) : '-' }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- 状态码、安全风险 & 网络边界分布 -->
      <div class="hl-card p-5 sm:p-6 space-y-5">
        <div>
          <h2 class="text-base font-semibold tracking-tight text-zinc-100">{{ L('状态码与安全风险分布', 'Status & Risk Breakdown') }}</h2>
          <div class="mt-4 space-y-3">
            <div v-for="st in analytics.status_breakdown" :key="st.class" class="space-y-1">
              <div class="flex items-center justify-between text-xs">
                <span class="font-mono font-medium text-zinc-200">{{ st.class }}</span>
                <span class="font-mono tabular-nums text-zinc-400">
                  {{ st.count.toLocaleString() }}
                  <span class="text-zinc-500">
                    ({{ analytics.summary.total_requests > 0 ? Math.round((st.count / analytics.summary.total_requests) * 100) : 0 }}%)
                  </span>
                </span>
              </div>
              <div class="h-1.5 w-full overflow-hidden rounded-full bg-white/[0.06]">
                <div
                  :class="['h-full rounded-full transition-[width] duration-300', statusBarColor(st.class)]"
                  :style="{ width: analytics.summary.total_requests > 0 ? `${Math.round((st.count / analytics.summary.total_requests) * 100)}%` : '0%' }"
                />
              </div>
            </div>
          </div>
        </div>

        <div v-if="analytics.risk_breakdown && analytics.risk_breakdown.length > 0" class="border-t border-white/[0.07] pt-4 space-y-2.5">
          <div class="text-xs font-medium text-zinc-400">{{ L('安全风险分级', 'Security Risk Levels') }}</div>
          <div v-for="rk in analytics.risk_breakdown.filter((r) => r.level !== 'none')" :key="rk.level" class="space-y-1">
            <div class="flex items-center justify-between text-xs">
              <span class="font-medium text-zinc-300">{{ riskLevelLabel(rk.level) }}</span>
              <span class="font-mono tabular-nums text-zinc-400">{{ rk.count.toLocaleString() }}</span>
            </div>
            <div class="h-1.5 w-full overflow-hidden rounded-full bg-white/[0.06]">
              <div
                :class="['h-full rounded-full transition-[width] duration-300', riskBarColor(rk.level)]"
                :style="{ width: analytics.summary.total_requests > 0 ? `${Math.min(100, Math.round((rk.count / analytics.summary.total_requests) * 100))}%` : '0%' }"
              />
            </div>
          </div>
        </div>

        <div class="border-t border-white/[0.07] pt-4 space-y-2.5">
          <div class="flex items-center justify-between text-xs">
            <span class="inline-flex items-center gap-1.5 text-zinc-300">
              <Globe class="h-3.5 w-3.5 text-violet-400" aria-hidden="true" />
              {{ L('公网 (WAN) vs 内网 (LAN)', 'WAN vs LAN Share') }}
            </span>
            <span class="font-mono tabular-nums text-zinc-400">{{ wanPercent }}% / {{ 100 - wanPercent }}%</span>
          </div>
          <div class="h-2 w-full overflow-hidden rounded-full bg-zinc-700/60 flex">
            <div class="h-full bg-violet-400 transition-[width] duration-300" :style="{ width: `${wanPercent}%` }" />
            <div class="h-full bg-emerald-400 transition-[width] duration-300" :style="{ width: `${100 - wanPercent}%` }" />
          </div>
        </div>

        <div v-if="analytics.method_breakdown.length > 0" class="border-t border-white/[0.07] pt-4">
          <div class="text-xs font-medium text-zinc-400 mb-2">{{ L('HTTP 方法分布', 'HTTP Methods') }}</div>
          <div class="flex flex-wrap gap-1.5">
            <span
              v-for="m in analytics.method_breakdown"
              :key="m.method"
              class="inline-flex items-center gap-1.5 rounded-lg border border-white/[0.08] bg-white/[0.03] px-2.5 py-1 font-mono text-xs text-zinc-200 tabular-nums"
            >
              <span>{{ m.method }}</span>
              <span class="text-zinc-500">{{ m.count }}</span>
            </span>
          </div>
        </div>
      </div>
    </div>

    <!-- 分页多维度排行榜 -->
    <section class="hl-card overflow-hidden">
      <div class="border-b border-white/[0.07] px-5 pt-4 flex flex-wrap items-center justify-between gap-3">
        <div role="tablist" :aria-label="L('日志分析排行维度', 'Analytics ranking dimensions')" class="flex items-center gap-6 overflow-x-auto">
          <button
            v-for="tab in rankTabs"
            :key="tab.key"
            type="button"
            role="tab"
            :id="`rank-tab-${tab.key}`"
            :aria-selected="activeTab === tab.key ? 'true' : 'false'"
            @click="selectTab(tab.key)"
            :class="[
              'relative pb-3 text-[13px] font-medium whitespace-nowrap transition-colors cursor-pointer',
              activeTab === tab.key ? 'text-sky-300' : 'text-zinc-400 hover:text-zinc-100'
            ]"
          >
            <span>{{ tab.label }}</span>
            <span
              v-if="activeTab === tab.key"
              aria-hidden="true"
              class="absolute inset-x-0 bottom-0 h-[2.5px] rounded-full bg-sky-400"
            />
          </button>
        </div>
      </div>

      <div
        role="tabpanel"
        :aria-labelledby="`rank-tab-${activeTab}`"
        tabindex="0"
        class="mwg-table-wrap overflow-x-auto"
      >
        <table class="hl-table w-full text-left">
          <thead class="whitespace-nowrap">
            <tr>
              <th scope="col" class="w-12">#</th>
              <th scope="col">
                {{
                  activeTab === 'hosts'
                    ? L('域名 / 服务', 'Host / Service')
                    : activeTab === 'paths'
                    ? L('请求路径', 'Path')
                    : activeTab === 'ips'
                    ? L('访客 IP 与归属地', 'Visitor IP & Geo')
                    : activeTab === 'referers'
                    ? L('引荐来源 (Ref)', 'Referer Source')
                    : activeTab === 'countries'
                    ? L('访客地区', 'Visitor Region')
                    : activeTab === 'risks'
                    ? L('安全风险标签与路径', 'Security Flags & Path')
                    : L('异常路径与域名', 'Error Path & Host')
                }}
              </th>
              <th scope="col" class="text-right">{{ L('请求数', 'Requests') }}</th>
              <th scope="col" class="text-right">{{ L('独立 IP', 'Unique IPs') }}</th>
              <th scope="col" class="text-right">{{ L('异常 / 风险', 'Errors / Risks') }}</th>
              <th scope="col" class="text-right">{{ L('平均耗时', 'Avg Latency') }}</th>
              <th scope="col" class="text-right">{{ L('流量', 'Bytes') }}</th>
              <th scope="col">{{ L('最近活跃', 'Last Seen') }}</th>
              <th scope="col" class="text-right">{{ L('下钻', 'Logs') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-white/[0.06]">
            <tr v-if="rankItems.length === 0">
              <td colspan="9" class="py-10 text-center text-[13px] text-zinc-500">
                {{ rankLoading ? L('正在聚合排行数据...', 'Aggregating rankings...') : L('当前时段暂无统计数据', 'No ranking data in selected window') }}
              </td>
            </tr>
            <tr v-for="(item, idx) in rankItems" :key="`${item.key}-${item.sub_label}-${idx}`">
              <td class="font-mono text-xs tabular-nums text-zinc-500">
                {{ (rankPage - 1) * rankPageSize + idx + 1 }}
              </td>
              <td class="max-w-[22rem]">
                <div class="flex items-center gap-2 min-w-0">
                  <span class="truncate font-mono text-xs text-zinc-100" :title="item.key">{{ item.key }}</span>
                  <span
                    v-if="activeTab === 'ips' || activeTab === 'countries'"
                    :class="[
                      'shrink-0 rounded border px-1.5 py-0.5 text-[10px] font-medium',
                      item.is_lan ? 'border-zinc-500/25 bg-zinc-500/10 text-zinc-300' : 'border-violet-500/25 bg-violet-500/10 text-violet-300'
                    ]"
                  >
                    {{ item.is_lan ? 'LAN' : 'WAN' }}
                  </span>
                </div>
                <div v-if="rankSubText(item)" class="truncate text-[11px] text-zinc-500" :title="rankSubText(item)">{{ rankSubText(item) }}</div>
                <div class="mt-1.5 h-1 w-full max-w-[14rem] overflow-hidden rounded-full bg-white/[0.05]">
                  <div
                    class="h-full rounded-full bg-sky-400/75"
                    :style="{ width: `${Math.max(4, Math.round((item.requests / maxRankRequests) * 100))}%` }"
                  />
                </div>
              </td>
              <td class="whitespace-nowrap text-right font-mono text-xs font-semibold tabular-nums text-zinc-100">
                {{ item.requests.toLocaleString() }}
              </td>
              <td class="whitespace-nowrap text-right font-mono text-xs tabular-nums text-zinc-400">
                {{ item.unique_ips.toLocaleString() }}
              </td>
              <td class="whitespace-nowrap text-right font-mono text-xs tabular-nums">
                <span :class="item.error_count > 0 ? 'text-amber-300' : 'text-zinc-400'">
                  {{ item.error_count }} ({{ item.error_rate }}%)
                </span>
                <span v-if="item.risk_count > 0" class="ml-1.5 text-rose-300">
                  · {{ item.risk_count }} {{ L('风险', 'risk') }}
                </span>
              </td>
              <td class="whitespace-nowrap text-right font-mono text-xs tabular-nums text-zinc-400">
                {{ item.avg_latency_ms }} ms
              </td>
              <td class="whitespace-nowrap text-right font-mono text-xs tabular-nums text-zinc-400">
                {{ formatBytes(item.total_bytes) }}
              </td>
              <td class="whitespace-nowrap font-mono text-xs tabular-nums text-zinc-500">
                {{ formatDateTime(item.last_seen) }}
              </td>
              <td class="whitespace-nowrap text-right">
                <div class="inline-flex items-center gap-3">
                  <button
                    v-if="activeTab === 'ips' && !item.is_lan && item.key && item.key !== '-'"
                    type="button"
                    @click="blockRankedIP(item)"
                    class="inline-flex items-center gap-1 text-xs font-medium text-rose-400 hover:text-rose-300 cursor-pointer"
                  >
                    <ShieldBan class="h-3.5 w-3.5" aria-hidden="true" />
                    <span>{{ L('拉黑', 'Block') }}</span>
                  </button>
                  <RouterLink :to="buildDrilldownQuery(item)" class="inline-flex items-center gap-1 text-xs font-medium text-sky-400 hover:text-sky-300">
                    <span>{{ L('查看日志', 'Logs') }}</span>
                    <ArrowUpRight class="h-3.5 w-3.5" aria-hidden="true" />
                  </RouterLink>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div class="border-t border-white/[0.07] px-5 py-3.5">
        <PaginationBar
          :page="rankPage"
          :page-size="rankPageSize"
          :total="rankTotal"
          :page-sizes="[10, 20, 50]"
          @update:page="onRankPageChange"
          @update:page-size="onRankPageSizeChange"
        />
      </div>
    </section>
  </div>
</template>
