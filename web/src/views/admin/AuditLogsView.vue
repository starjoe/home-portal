<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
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
  <div class="space-y-5">
    <div>
      <h1 class="text-xl font-bold text-white">{{ L('安全审计日志', 'Security Audit Logs') }}</h1>
      <p class="mt-1 text-xs text-slate-400">{{ L('记录登录、服务编排、Nginx 重载、路由变更与证书续期操作轨迹', 'Tracks sign-ins, service orchestration, Nginx reloads, router changes, and cert renewals') }}</p>
    </div>

    <div class="flex flex-wrap gap-3">
      <label for="audit-keyword" class="visually-hidden">{{ L('搜索操作人、IP 或详情', 'Search actor, IP, or details') }}</label>
      <input
        id="audit-keyword"
        v-model="filter.keyword"
        type="search"
        enterkeyhint="search"
        @keydown.enter="onSearchKeydown"
        :placeholder="L('搜索操作人、IP 或详情...', 'Search actor, IP, or details...')"
        class="w-64 rounded-xl border border-slate-800 bg-slate-900 px-3 py-2 text-xs text-white"
      />
      <label for="audit-status" class="visually-hidden">{{ L('筛选执行状态', 'Filter by status') }}</label>
      <select id="audit-status" v-model="filter.status" @change="search" class="rounded-xl border border-slate-800 bg-slate-900 px-3 py-2 text-xs text-white">
        <option value="">{{ L('全部状态', 'All Statuses') }}</option>
        <option value="success">{{ L('成功', 'Success') }}</option>
        <option value="failed">{{ L('失败', 'Failed') }}</option>
      </select>
      <button type="button" @click="search" class="rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-white hover:bg-sky-400">{{ L('查询', 'Search') }}</button>
    </div>

    <div tabindex="0" role="region" :aria-label="L('安全审计日志列表', 'Security audit logs')" class="mwg-table-wrap rounded-2xl border border-slate-800 bg-slate-900/70">
      <table class="w-full text-left text-xs">
        <thead class="border-b border-slate-800 text-slate-400 whitespace-nowrap">
          <tr>
            <th scope="col" class="px-4 py-3">{{ L('时间', 'Time') }}</th>
            <th scope="col" class="px-4 py-3">{{ L('操作人', 'Actor') }}</th>
            <th scope="col" class="px-4 py-3">{{ L('动作', 'Action') }}</th>
            <th scope="col" class="px-4 py-3">{{ L('目标', 'Target') }}</th>
            <th scope="col" class="px-4 py-3">{{ L('来源 IP', 'Client IP') }}</th>
            <th scope="col" class="px-4 py-3">{{ L('结果', 'Result') }}</th>
            <th scope="col" class="px-4 py-3">{{ L('详情', 'Details') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-800/80">
          <tr v-if="logs.length === 0">
            <td colspan="7" class="px-4 py-8 text-center text-slate-500">{{ L('暂无匹配的审计记录', 'No matching audit logs') }}</td>
          </tr>
          <tr v-for="l in logs" :key="l.id">
            <td class="px-4 py-2.5 text-slate-400 whitespace-nowrap">{{ formatDateTime(l.created_at) }}</td>
            <td class="px-4 py-2.5 text-slate-200">{{ l.username || 'system' }}</td>
            <td class="px-4 py-2.5 font-mono text-sky-300">{{ l.action }}</td>
            <td class="px-4 py-2.5 text-slate-300">{{ l.target_type }}#{{ l.target_id }}</td>
            <td class="px-4 py-2.5 font-mono text-slate-400">{{ l.client_ip }}</td>
            <td class="px-4 py-2.5"><StatusBadge :status="l.status" /></td>
            <td class="px-4 py-2.5 font-mono text-[11px] text-slate-400 max-w-xs truncate" :title="l.detail_json">{{ l.detail_json }}</td>
          </tr>
        </tbody>
      </table>
    </div>

    <div class="flex items-center justify-between text-xs text-slate-400">
      <span>{{ L(`共 ${total} 条记录`, `${total} records total`) }}</span>
      <div class="flex gap-2">
        <button type="button" :disabled="filter.page <= 1" @click="filter.page--; loadLogs()" class="rounded-lg border border-slate-800 px-3 py-1 disabled:opacity-40">{{ L('上一页', 'Previous') }}</button>
        <span class="px-2 py-1">{{ L(`第 ${filter.page} 页`, `Page ${filter.page}`) }}</span>
        <button type="button" :disabled="filter.page * filter.page_size >= total" @click="filter.page++; loadLogs()" class="rounded-lg border border-slate-800 px-3 py-1 disabled:opacity-40">{{ L('下一页', 'Next') }}</button>
      </div>
    </div>
  </div>
</template>
