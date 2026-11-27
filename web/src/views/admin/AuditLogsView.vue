<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { api, type AuditLog } from '@/api/client'
import StatusBadge from '@/components/StatusBadge.vue'
import { isImeEnter } from '@/utils/modernWeb'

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
      <h1 class="text-xl font-bold text-white">安全审计日志</h1>
      <p class="mt-1 text-xs text-slate-400">记录登录、服务编排、Nginx 重载、路由变更与证书续期操作轨迹</p>
    </div>

    <div class="flex flex-wrap gap-3">
      <label for="audit-keyword" class="visually-hidden">搜索操作人、IP 或详情</label>
      <input
        id="audit-keyword"
        v-model="filter.keyword"
        type="search"
        enterkeyhint="search"
        @keydown.enter="onSearchKeydown"
        placeholder="搜索操作人、IP 或详情..."
        class="w-64 rounded-xl border border-slate-800 bg-slate-900 px-3 py-2 text-xs text-white"
      />
      <label for="audit-status" class="visually-hidden">筛选执行状态</label>
      <select id="audit-status" v-model="filter.status" @change="search" class="rounded-xl border border-slate-800 bg-slate-900 px-3 py-2 text-xs text-white">
        <option value="">全部状态</option>
        <option value="success">成功</option>
        <option value="failed">失败</option>
      </select>
      <button type="button" @click="search" class="rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-white hover:bg-sky-400">查询</button>
    </div>

    <div tabindex="0" role="region" aria-label="安全审计日志列表" class="mwg-table-wrap rounded-2xl border border-slate-800 bg-slate-900/70">
      <table class="w-full text-left text-xs">
        <thead class="border-b border-slate-800 text-slate-400 whitespace-nowrap">
          <tr>
            <th scope="col" class="px-4 py-3">时间</th>
            <th scope="col" class="px-4 py-3">操作人</th>
            <th scope="col" class="px-4 py-3">动作</th>
            <th scope="col" class="px-4 py-3">目标</th>
            <th scope="col" class="px-4 py-3">来源 IP</th>
            <th scope="col" class="px-4 py-3">结果</th>
            <th scope="col" class="px-4 py-3">详情</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-800/80">
          <tr v-if="logs.length === 0">
            <td colspan="7" class="px-4 py-8 text-center text-slate-500">暂无匹配的审计记录</td>
          </tr>
          <tr v-for="l in logs" :key="l.id">
            <td class="px-4 py-2.5 text-slate-400 whitespace-nowrap">{{ new Date(l.created_at).toLocaleString() }}</td>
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
      <span>共 {{ total }} 条记录</span>
      <div class="flex gap-2">
        <button type="button" :disabled="filter.page <= 1" @click="filter.page--; loadLogs()" class="rounded-lg border border-slate-800 px-3 py-1 disabled:opacity-40">上一页</button>
        <span class="px-2 py-1">第 {{ filter.page }} 页</span>
        <button type="button" :disabled="filter.page * filter.page_size >= total" @click="filter.page++; loadLogs()" class="rounded-lg border border-slate-800 px-3 py-1 disabled:opacity-40">下一页</button>
      </div>
    </div>
  </div>
</template>
