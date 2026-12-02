<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { Search, RefreshCw, Trash2, BarChart3, RotateCcw, Eye, ShieldBan } from 'lucide-vue-next'
import { api, type AccessLog } from '@/api/client'
import PaginationBar from '@/components/PaginationBar.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import { confirmAction } from '@/composables/useConfirm'
import { isImeEnter } from '@/utils/modernWeb'
import { L, formatDateTime } from '@/i18n'

const route = useRoute()
const loading = ref(false)
const errMsg = ref('')
const noticeMsg = ref('')
const logs = ref<AccessLog[]>([])
const total = ref(0)
const hosts = ref<string[]>([])
const selectedLog = ref<AccessLog | null>(null)

const filter = reactive({
  range: '24h',
  source: '',
  status_class: '',
  network: '',
  method: '',
  host: '',
  client_ip: '',
  keyword: '',
  page: 1,
  page_size: 20,
})

function applyRouteQuery() {
  const q = route.query
  if (typeof q.range === 'string' && q.range) filter.range = q.range
  if (typeof q.source === 'string') filter.source = q.source
  if (typeof q.status_class === 'string') filter.status_class = q.status_class
  if (typeof q.network === 'string') filter.network = q.network
  if (typeof q.method === 'string') filter.method = q.method
  if (typeof q.host === 'string') filter.host = q.host
  if (typeof q.client_ip === 'string') filter.client_ip = q.client_ip
  if (typeof q.keyword === 'string') filter.keyword = q.keyword
}

async function loadLogs() {
  loading.value = true
  errMsg.value = ''
  try {
    const res = await api.listAccessLogs({
      range: filter.range === 'all' ? '' : filter.range,
      source: filter.source,
      status_class: filter.status_class,
      network: filter.network,
      method: filter.method,
      host: filter.host,
      client_ip: filter.client_ip,
      keyword: filter.keyword,
      page: filter.page,
      page_size: filter.page_size,
    })
    logs.value = res.logs || []
    total.value = res.total || 0
    hosts.value = res.hosts || []
  } catch (e: any) {
    errMsg.value = e?.message || L('加载访问日志失败', 'Failed to load access logs')
  } finally {
    loading.value = false
  }
}

function search() {
  filter.page = 1
  loadLogs()
}

function resetFilters() {
  filter.range = '24h'
  filter.source = ''
  filter.status_class = ''
  filter.network = ''
  filter.method = ''
  filter.host = ''
  filter.client_ip = ''
  filter.keyword = ''
  filter.page = 1
  loadLogs()
}

function onSearchKeydown(e: KeyboardEvent) {
  if (isImeEnter(e)) return
  e.preventDefault()
  search()
}

function onPageChange(nextPage: number) {
  filter.page = nextPage
  loadLogs()
}

function onPageSizeChange(nextSize: number) {
  filter.page_size = nextSize
  filter.page = 1
  loadLogs()
}

function filterByIP(ip: string) {
  selectedLog.value = null
  filter.client_ip = ip
  filter.page = 1
  loadLogs()
}

async function blockSelectedLogIP(log: AccessLog) {
  if (!log.client_ip || log.is_lan) return
  const ok = await confirmAction({
    title: L('拉黑来源 IP', 'Block Client IP'),
    message: L(
      `确认将公网来源 IP ${log.client_ip} 拉黑 24 小时并同步至防火墙吗？（访问路径：${log.path}）`,
      `Block public IP ${log.client_ip} for 24 hours? (Path: ${log.path})`
    ),
    confirmText: L('确认拉黑 (24h)', 'Block 24h'),
    danger: true,
  })
  if (!ok) return
  errMsg.value = ''
  noticeMsg.value = ''
  try {
    await api.createManualBan({
      ip: log.client_ip,
      duration_minutes: 1440,
      reason_detail: L(`从访问日志手动拉黑 (${log.method} ${log.path})`, `Blocked from access logs (${log.method} ${log.path})`),
      sample_path: log.path,
      source: log.source || 'manual',
    })
    selectedLog.value = null
    noticeMsg.value = L(`已拉黑 ${log.client_ip} (24 小时) 并同步生效`, `Blocked ${log.client_ip} for 24 hours`)
  } catch (e: any) {
    errMsg.value = e?.message || L('拉黑 IP 失败', 'Failed to block IP')
  }
}

async function handleClearOld() {
  const ok = await confirmAction({
    title: L('清理访问日志', 'Clear Access Logs'),
    message: L('确定清空全部历史访问日志记录吗？此操作不可撤销。', 'Are you sure you want to clear all stored access logs? This action cannot be undone.'),
    confirmText: L('确认清空', 'Clear All'),
    danger: true,
  })
  if (!ok) return
  errMsg.value = ''
  noticeMsg.value = ''
  try {
    const res = await api.clearAccessLogs(0)
    noticeMsg.value = L(`已清理 ${res.deleted} 条访问日志`, `Cleared ${res.deleted} access logs`)
    filter.page = 1
    await loadLogs()
  } catch (e: any) {
    errMsg.value = e?.message || L('清理访问日志失败', 'Failed to clear access logs')
  }
}

function statusClassBadge(code: number): string {
  if (code >= 500) return 'bg-rose-500/15 text-rose-300 border-rose-500/30'
  if (code >= 400) return 'bg-amber-500/15 text-amber-300 border-amber-500/30'
  if (code >= 300) return 'bg-sky-500/15 text-sky-300 border-sky-500/30'
  if (code >= 200) return 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30'
  return 'bg-white/[0.06] text-zinc-300 border-white/10'
}

function methodBadgeClass(method: string): string {
  switch (method.toUpperCase()) {
    case 'GET':
    case 'HEAD':
      return 'bg-sky-500/12 text-sky-300 border-sky-500/25'
    case 'POST':
      return 'bg-emerald-500/12 text-emerald-300 border-emerald-500/25'
    case 'PUT':
    case 'PATCH':
      return 'bg-amber-500/12 text-amber-300 border-amber-500/25'
    case 'DELETE':
      return 'bg-rose-500/12 text-rose-300 border-rose-500/25'
    default:
      return 'bg-white/[0.05] text-zinc-300 border-white/10'
  }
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

watch(() => route.query, () => {
  applyRouteQuery()
  filter.page = 1
  loadLogs()
})

onMounted(() => {
  applyRouteQuery()
  loadLogs()
})
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-xl font-bold tracking-tight text-zinc-100">{{ L('访问日志', 'Access Logs') }}</h1>
        <p class="mt-1 text-[13px] text-zinc-400">
          {{ L('统一记录并检索门户与托管 Nginx 反向代理的 HTTP 请求轨迹、来源 IP 与状态码', 'Search HTTP requests, client IPs, latency, and status codes across Portal and managed Nginx') }}
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-2.5">
        <RouterLink to="/admin/log-analytics" class="hl-btn hl-btn-secondary">
          <BarChart3 class="h-4 w-4 text-sky-400" aria-hidden="true" />
          <span>{{ L('日志分析', 'Log Analytics') }}</span>
        </RouterLink>
        <button type="button" @click="loadLogs" :disabled="loading" class="hl-btn hl-btn-secondary">
          <RefreshCw :class="['h-4 w-4', loading ? 'animate-spin' : '']" aria-hidden="true" />
          <span>{{ L('刷新', 'Refresh') }}</span>
        </button>
        <button type="button" @click="handleClearOld" class="hl-btn hl-btn-danger">
          <Trash2 class="h-4 w-4" aria-hidden="true" />
          <span>{{ L('清空日志', 'Clear') }}</span>
        </button>
      </div>
    </div>

    <div v-if="errMsg" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 px-4 py-3 text-[13px] text-rose-200">
      {{ errMsg }}
    </div>
    <div v-if="noticeMsg" role="status" class="rounded-xl border border-emerald-500/35 bg-emerald-500/10 px-4 py-3 text-[13px] text-emerald-200">
      {{ noticeMsg }}
    </div>

    <!-- 筛选栏 -->
    <div class="hl-card p-4 space-y-3">
      <div class="flex flex-wrap items-center gap-2.5">
        <div class="relative w-full sm:w-64">
          <label for="access-keyword" class="visually-hidden">{{ L('搜索路径、域名、IP 或 User-Agent', 'Search path, host, IP, or UA') }}</label>
          <Search class="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-zinc-500" aria-hidden="true" />
          <input
            id="access-keyword"
            v-model="filter.keyword"
            type="search"
            enterkeyhint="search"
            @keydown.enter="onSearchKeydown"
            :placeholder="L('搜索路径、域名、IP、UA...', 'Search path, host, IP, UA...')"
            class="hl-input pl-9"
          />
        </div>

        <select v-model="filter.range" @change="search" :aria-label="L('时间范围', 'Time range')" class="hl-select w-auto min-w-[7.5rem]">
          <option value="1h">{{ L('近 1 小时', 'Last 1h') }}</option>
          <option value="24h">{{ L('近 24 小时', 'Last 24h') }}</option>
          <option value="7d">{{ L('近 7 天', 'Last 7d') }}</option>
          <option value="30d">{{ L('近 30 天', 'Last 30d') }}</option>
          <option value="all">{{ L('全部时间', 'All Time') }}</option>
        </select>

        <select v-model="filter.source" @change="search" :aria-label="L('日志来源', 'Source')" class="hl-select w-auto min-w-[7.5rem]">
          <option value="">{{ L('全部来源', 'All Sources') }}</option>
          <option value="nginx">Nginx</option>
          <option value="portal">Portal</option>
        </select>

        <select v-model="filter.network" @change="search" :aria-label="L('网络边界', 'Network')" class="hl-select w-auto min-w-[7.5rem]">
          <option value="">{{ L('公网 + 内网', 'WAN & LAN') }}</option>
          <option value="wan">{{ L('仅公网 (WAN)', 'WAN Only') }}</option>
          <option value="lan">{{ L('仅内网 (LAN)', 'LAN Only') }}</option>
        </select>

        <select v-model="filter.status_class" @change="search" :aria-label="L('状态码分类', 'Status class')" class="hl-select w-auto min-w-[7.5rem]">
          <option value="">{{ L('全部状态码', 'All Status') }}</option>
          <option value="2xx">2xx</option>
          <option value="3xx">3xx</option>
          <option value="4xx">4xx</option>
          <option value="5xx">5xx</option>
          <option value="error">{{ L('异常 (4xx/5xx)', 'Errors (4xx/5xx)') }}</option>
        </select>

        <select v-model="filter.method" @change="search" :aria-label="L('请求方法', 'Method')" class="hl-select w-auto min-w-[6.5rem]">
          <option value="">{{ L('全部方法', 'Methods') }}</option>
          <option value="GET">GET</option>
          <option value="POST">POST</option>
          <option value="PUT">PUT</option>
          <option value="DELETE">DELETE</option>
          <option value="HEAD">HEAD</option>
        </select>

        <select v-if="hosts.length > 0" v-model="filter.host" @change="search" :aria-label="L('域名筛选', 'Filter by host')" class="hl-select w-auto min-w-[9.5rem] max-w-[14rem]">
          <option value="">{{ L('全部域名', 'All Hosts') }}</option>
          <option v-for="h in hosts" :key="h" :value="h">{{ h }}</option>
        </select>

        <div class="flex items-center gap-2 ml-auto">
          <button type="button" @click="search" class="hl-btn hl-btn-primary">{{ L('查询', 'Search') }}</button>
          <button type="button" @click="resetFilters" class="hl-btn hl-btn-ghost">
            <RotateCcw class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ L('重置', 'Reset') }}</span>
          </button>
        </div>
      </div>

      <div v-if="filter.client_ip || filter.host" class="flex flex-wrap items-center gap-2 text-xs text-zinc-400">
        <span class="text-zinc-500">{{ L('当前精确筛选:', 'Active filters:') }}</span>
        <span v-if="filter.client_ip" class="inline-flex items-center gap-1.5 rounded-full border border-sky-400/25 bg-sky-400/10 px-2.5 py-0.5 font-mono text-sky-300">
          IP: {{ filter.client_ip }}
          <button type="button" @click="filter.client_ip = ''; search()" class="hover:text-white cursor-pointer" :aria-label="L('清除 IP 筛选', 'Clear IP filter')">×</button>
        </span>
        <span v-if="filter.host" class="inline-flex items-center gap-1.5 rounded-full border border-emerald-400/25 bg-emerald-400/10 px-2.5 py-0.5 font-mono text-emerald-300">
          Host: {{ filter.host }}
          <button type="button" @click="filter.host = ''; search()" class="hover:text-white cursor-pointer" :aria-label="L('清除域名筛选', 'Clear host filter')">×</button>
        </span>
      </div>
    </div>

    <!-- 响应式访问日志表 -->
    <div tabindex="0" role="region" :aria-label="L('访问日志列表', 'Access logs table')" class="hl-card mwg-table-wrap overflow-x-auto max-h-[640px]">
      <table class="hl-table w-full text-left">
        <thead class="whitespace-nowrap">
          <tr>
            <th scope="col">{{ L('时间', 'Time') }}</th>
            <th scope="col">{{ L('来源 / 网络', 'Source / Net') }}</th>
            <th scope="col">{{ L('客户端 IP', 'Client IP') }}</th>
            <th scope="col">{{ L('域名 / 服务', 'Host / Service') }}</th>
            <th scope="col">{{ L('请求路径', 'Request') }}</th>
            <th scope="col">{{ L('状态', 'Status') }}</th>
            <th scope="col" class="text-right">{{ L('耗时', 'Latency') }}</th>
            <th scope="col" class="text-right">{{ L('流量', 'Bytes') }}</th>
            <th scope="col" class="text-right">{{ L('详情', 'Info') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-white/[0.06]">
          <tr v-if="logs.length === 0">
            <td colspan="9" class="py-12 text-center text-[13px] text-zinc-500">
              {{ loading ? L('正在加载访问日志...', 'Loading access logs...') : L('暂无匹配的访问日志记录', 'No matching access logs') }}
            </td>
          </tr>
          <tr v-for="item in logs" :key="item.id">
            <td class="whitespace-nowrap font-mono text-xs tabular-nums text-zinc-400">
              {{ formatDateTime(item.created_at) }}
            </td>
            <td class="whitespace-nowrap">
              <div class="inline-flex items-center gap-1.5">
                <span :class="[
                  'inline-flex items-center rounded-md border px-1.5 py-0.5 text-[11px] font-medium uppercase',
                  item.source === 'nginx' ? 'border-emerald-500/25 bg-emerald-500/10 text-emerald-300' : 'border-sky-500/25 bg-sky-500/10 text-sky-300'
                ]">
                  {{ item.source }}
                </span>
                <span :class="[
                  'inline-flex items-center rounded-md border px-1.5 py-0.5 text-[11px] font-medium',
                  item.is_lan ? 'border-zinc-500/25 bg-zinc-500/10 text-zinc-300' : 'border-violet-500/25 bg-violet-500/10 text-violet-300'
                ]">
                  {{ item.is_lan ? 'LAN' : 'WAN' }}
                </span>
              </div>
            </td>
            <td class="whitespace-nowrap font-mono text-xs text-zinc-200">
              <button
                v-if="item.client_ip"
                type="button"
                @click="filterByIP(item.client_ip)"
                class="hover:text-sky-300 transition-colors cursor-pointer"
                :title="L('点击按此 IP 筛选', 'Filter by this IP')"
              >
                {{ item.client_ip }}
              </button>
              <span v-else>-</span>
              <span v-if="item.username" class="ml-1.5 text-[11px] text-zinc-500">({{ item.username }})</span>
            </td>
            <td class="max-w-[14rem]">
              <div class="truncate font-mono text-xs text-zinc-200" :title="item.host">{{ item.host || '-' }}</div>
              <div v-if="item.service_name" class="truncate text-[11px] text-zinc-500">{{ item.service_name }}</div>
            </td>
            <td class="max-w-[18rem]">
              <div class="flex items-center gap-2 min-w-0">
                <span :class="['shrink-0 rounded border px-1.5 py-0.5 font-mono text-[11px] font-semibold', methodBadgeClass(item.method)]">
                  {{ item.method }}
                </span>
                <span class="truncate font-mono text-xs text-zinc-300" :title="item.path">{{ item.path }}</span>
              </div>
            </td>
            <td class="whitespace-nowrap">
              <span :class="['inline-flex items-center rounded-full border px-2 py-0.5 font-mono text-xs font-semibold tabular-nums', statusClassBadge(item.status_code)]">
                {{ item.status_code }}
              </span>
            </td>
            <td class="whitespace-nowrap text-right font-mono text-xs tabular-nums text-zinc-400">
              {{ item.latency_ms }} ms
            </td>
            <td class="whitespace-nowrap text-right font-mono text-xs tabular-nums text-zinc-400">
              {{ formatBytes(item.bytes_sent) }}
            </td>
            <td class="whitespace-nowrap text-right">
              <button
                type="button"
                @click="selectedLog = item"
                class="hl-btn hl-btn-ghost px-2 py-1 text-xs"
                :aria-label="L('查看请求详情', 'Inspect request')"
              >
                <Eye class="h-3.5 w-3.5" aria-hidden="true" />
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <PaginationBar
      :page="filter.page"
      :page-size="filter.page_size"
      :total="total"
      @update:page="onPageChange"
      @update:page-size="onPageSizeChange"
    />

    <!-- 单条访问详情弹窗 -->
    <BaseDialog
      :open="!!selectedLog"
      :title="L('访问请求详情', 'Access Request Details')"
      :subtitle="selectedLog ? `${selectedLog.method} ${selectedLog.path}` : ''"
      max-width-class="max-w-xl"
      @close="selectedLog = null"
    >
      <div v-if="selectedLog" class="p-6 space-y-4 text-[13px]">
        <div class="grid grid-cols-2 gap-3">
          <div class="hl-card-subtle p-3">
            <div class="text-xs text-zinc-500">{{ L('记录时间', 'Timestamp') }}</div>
            <div class="mt-1 font-mono text-xs text-zinc-200">{{ formatDateTime(selectedLog.created_at) }}</div>
          </div>
          <div class="hl-card-subtle p-3">
            <div class="text-xs text-zinc-500">{{ L('来源 / 网络', 'Source / Network') }}</div>
            <div class="mt-1 font-mono text-xs text-zinc-200 uppercase">{{ selectedLog.source }} · {{ selectedLog.is_lan ? 'LAN' : 'WAN' }}</div>
          </div>
          <div class="hl-card-subtle p-3">
            <div class="text-xs text-zinc-500">{{ L('客户端 IP', 'Client IP') }}</div>
            <div class="mt-1 font-mono text-xs text-zinc-200">{{ selectedLog.client_ip || '-' }}</div>
          </div>
          <div class="hl-card-subtle p-3">
            <div class="text-xs text-zinc-500">{{ L('状态码 / 耗时 / 流量', 'Status / Latency / Bytes') }}</div>
            <div class="mt-1 font-mono text-xs text-zinc-200 tabular-nums">
              {{ selectedLog.status_code }} · {{ selectedLog.latency_ms }} ms · {{ formatBytes(selectedLog.bytes_sent) }}
            </div>
          </div>
          <div class="hl-card-subtle p-3">
            <div class="text-xs text-zinc-500">{{ L('域名 / 服务', 'Host / Service') }}</div>
            <div class="mt-1 font-mono text-xs text-zinc-200 break-all">{{ selectedLog.host || '-' }} {{ selectedLog.service_name ? `(${selectedLog.service_name})` : '' }}</div>
          </div>
          <div class="hl-card-subtle p-3">
            <div class="text-xs text-zinc-500">{{ L('上游地址 / 用户', 'Upstream / User') }}</div>
            <div class="mt-1 font-mono text-xs text-zinc-200 break-all">{{ selectedLog.upstream_addr || selectedLog.username || '-' }}</div>
          </div>
        </div>

        <div class="hl-card-subtle p-3 space-y-1">
          <div class="text-xs text-zinc-500">{{ L('完整路径', 'Request Path') }}</div>
          <div class="font-mono text-xs text-sky-300 break-all">{{ selectedLog.method }} {{ selectedLog.path }}</div>
        </div>

        <div v-if="selectedLog.referer" class="hl-card-subtle p-3 space-y-1">
          <div class="text-xs text-zinc-500">Referer</div>
          <div class="font-mono text-xs text-zinc-300 break-all">{{ selectedLog.referer }}</div>
        </div>

        <div class="hl-card-subtle p-3 space-y-1">
          <div class="text-xs text-zinc-500">User-Agent</div>
          <div class="font-mono text-xs text-zinc-300 break-all">{{ selectedLog.user_agent || '-' }}</div>
        </div>

        <div class="flex justify-end gap-2 pt-2">
          <button
            v-if="selectedLog.client_ip && !selectedLog.is_lan"
            type="button"
            @click="blockSelectedLogIP(selectedLog)"
            class="hl-btn hl-btn-danger"
          >
            <ShieldBan class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ L('拉黑此 IP', 'Block IP') }}</span>
          </button>
          <button
            v-if="selectedLog.client_ip"
            type="button"
            @click="filterByIP(selectedLog.client_ip)"
            class="hl-btn hl-btn-secondary"
          >
            {{ L('按此 IP 筛选', 'Filter by IP') }}
          </button>
          <button type="button" @click="selectedLog = null" class="hl-btn hl-btn-primary">
            {{ L('关闭', 'Close') }}
          </button>
        </div>
      </div>
    </BaseDialog>
  </div>
</template>
