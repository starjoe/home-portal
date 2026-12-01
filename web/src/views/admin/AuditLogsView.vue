<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { Search } from 'lucide-vue-next'
import { api, type AuditLog } from '@/api/client'
import StatusBadge from '@/components/StatusBadge.vue'
import { isImeEnter } from '@/utils/modernWeb'
import { L, formatDateTime } from '@/i18n'

const logs = ref<AuditLog[]>([])
const total = ref(0)
const filter = reactive({
  action: '',
  status: '',
  keyword: '',
  page: 1,
  page_size: 20,
})

async function loadLogs() {
  const res = await api.listAuditLogs(filter)
  logs.value = res.logs || []
  total.value = res.total || 0
}

function search() {
  filter.page = 1
  loadLogs()
}

function onSearchKeydown(e: KeyboardEvent) {
  if (isImeEnter(e)) return
  e.preventDefault()
  search()
}

onMounted(loadLogs)
</script>

<template>
  <div class="space-y-6">
    <div>
      <h1 class="text-xl font-bold tracking-tight text-zinc-100">{{ L('安全审计日志', 'Security Audit Logs') }}</h1>
      <p class="mt-1 text-[13px] text-zinc-400">{{ L('记录登录、服务编排、Nginx 重载、路由变更与证书续期操作轨迹', 'Tracks sign-ins, service orchestration, Nginx reloads, router changes, and cert renewals') }}</p>
    </div>

    <div class="flex flex-wrap items-center gap-3">
      <div class="relative w-full sm:w-72">
        <label for="audit-keyword" class="visually-hidden">{{ L('搜索操作人、IP 或详情', 'Search actor, IP, or details') }}</label>
        <Search class="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-zinc-500" aria-hidden="true" />
        <input
          id="audit-keyword"
          v-model="filter.keyword"
          type="search"
          enterkeyhint="search"
          @keydown.enter="onSearchKeydown"
          :placeholder="L('搜索操作人、IP 或详情...', 'Search actor, IP, or details...')"
          class="hl-input pl-9"
        />
      </div>
      <div>
        <label for="audit-status" class="visually-hidden">{{ L('筛选执行状态', 'Filter by status') }}</label>
        <select id="audit-status" v-model="filter.status" @change="search" class="hl-select w-auto min-w-[8.5rem]">
          <option value="">{{ L('全部状态', 'All Statuses') }}</option>
          <option value="success">{{ L('成功', 'Success') }}</option>
          <option value="failed">{{ L('失败', 'Failed') }}</option>
        </select>
      </div>
      <button type="button" @click="search" class="hl-btn hl-btn-primary">{{ L('查询', 'Search') }}</button>
    </div>

    <div tabindex="0" role="region" :aria-label="L('安全审计日志列表', 'Security audit logs')" class="hl-card mwg-table-wrap overflow-hidden">
      <table class="hl-table w-full text-left">
        <thead class="whitespace-nowrap">
          <tr>
            <th scope="col">{{ L('时间', 'Time') }}</th>
            <th scope="col">{{ L('操作人', 'Actor') }}</th>
            <th scope="col">{{ L('动作', 'Action') }}</th>
            <th scope="col">{{ L('目标', 'Target') }}</th>
            <th scope="col">{{ L('来源 IP', 'Client IP') }}</th>
            <th scope="col">{{ L('结果', 'Result') }}</th>
            <th scope="col">{{ L('详情', 'Details') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-white/[0.06]">
          <tr v-if="logs.length === 0">
            <td colspan="7" class="py-10 text-center text-[13px] text-zinc-500">{{ L('暂无匹配的审计记录', 'No matching audit logs') }}</td>
          </tr>
          <tr v-for="l in logs" :key="l.id">
            <td class="text-zinc-400 whitespace-nowrap font-mono text-xs tabular-nums">{{ formatDateTime(l.created_at) }}</td>
            <td class="text-zinc-200 whitespace-nowrap">{{ l.username || 'system' }}</td>
            <td class="font-mono text-xs text-sky-300 whitespace-nowrap">{{ l.action }}</td>
            <td class="font-mono text-xs text-zinc-300 whitespace-nowrap">{{ l.target_type }}#{{ l.target_id }}</td>
            <td class="font-mono text-xs text-zinc-400 whitespace-nowrap">{{ l.client_ip }}</td>
            <td class="whitespace-nowrap"><StatusBadge :status="l.status" /></td>
            <td class="font-mono text-xs text-zinc-400 max-w-xs truncate" :title="l.detail_json">{{ l.detail_json }}</td>
          </tr>
        </tbody>
      </table>
    </div>

    <div class="flex items-center justify-between text-[13px] text-zinc-400">
      <span class="tabular-nums">{{ L(`共 ${total} 条记录`, `${total} records total`) }}</span>
      <div class="flex items-center gap-2">
        <button type="button" :disabled="filter.page <= 1" @click="filter.page--; loadLogs()" class="hl-btn hl-btn-secondary py-1.5 px-3 text-xs">
          {{ L('上一页', 'Previous') }}
        </button>
        <span class="px-2 tabular-nums text-xs">{{ L(`第 ${filter.page} 页`, `Page ${filter.page}`) }}</span>
        <button type="button" :disabled="filter.page * filter.page_size >= total" @click="filter.page++; loadLogs()" class="hl-btn hl-btn-secondary py-1.5 px-3 text-xs">
          {{ L('下一页', 'Next') }}
        </button>
      </div>
    </div>
  </div>
</template>
