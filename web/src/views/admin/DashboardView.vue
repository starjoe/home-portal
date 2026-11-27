<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { Server, Globe, ShieldAlert, Router as RouterIcon, ArrowRight } from 'lucide-vue-next'
import { api, type AuditLog } from '@/api/client'
import StatusBadge from '@/components/StatusBadge.vue'

const loading = ref(true)
const stats = ref<any>({
  total_services: 0,
  online_services: 0,
  wan_services: 0,
  total_certs: 0,
  expiring_certs: 0,
  total_rules: 0,
  drift_rules_count: 0,
})
const recentAudits = ref<AuditLog[]>([])

onMounted(async () => {
  try {
    const res = await api.dashboard()
    stats.value = res.stats
    recentAudits.value = res.recent_audits || []
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div class="space-y-6">
    <div>
      <h1 class="text-xl font-bold text-white">基础设施概览</h1>
      <p class="mt-1 text-xs text-slate-400">集中监控家庭应用在线率、外网反代、SSL 证书与 OPNsense 防火墙对账状态</p>
    </div>

    <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
      <div class="rounded-2xl border border-slate-800 bg-slate-900/70 p-5">
        <div class="flex items-center justify-between text-slate-400 text-xs">
          <span>应用与在线探测</span>
          <Server class="h-4 w-4 text-sky-400" aria-hidden="true" />
        </div>
        <div class="mt-3 text-2xl font-bold text-white">
          {{ stats.online_services }} <span class="text-sm font-normal text-slate-400">/ {{ stats.total_services }}</span>
        </div>
        <RouterLink to="/admin/services" class="mt-3 inline-flex items-center gap-1 text-xs text-sky-400 hover:text-sky-300">
          管理应用 <ArrowRight class="h-3 w-3" aria-hidden="true" />
        </RouterLink>
      </div>

      <div class="rounded-2xl border border-slate-800 bg-slate-900/70 p-5">
        <div class="flex items-center justify-between text-slate-400 text-xs">
          <span>外网已发布服务</span>
          <Globe class="h-4 w-4 text-emerald-400" aria-hidden="true" />
        </div>
        <div class="mt-3 text-2xl font-bold text-white">{{ stats.wan_services }}</div>
        <div class="mt-3 text-xs text-slate-400">由托管 Nginx 提供 L7/L4 转发</div>
      </div>

      <div class="rounded-2xl border border-slate-800 bg-slate-900/70 p-5">
        <div class="flex items-center justify-between text-slate-400 text-xs">
          <span>SSL 证书预警 (30天内)</span>
          <ShieldAlert :class="['h-4 w-4', stats.expiring_certs > 0 ? 'text-amber-400' : 'text-emerald-400']" aria-hidden="true" />
        </div>
        <div class="mt-3 text-2xl font-bold text-white">
          {{ stats.expiring_certs }} <span class="text-sm font-normal text-slate-400">/ {{ stats.total_certs }} 张</span>
        </div>
        <RouterLink to="/admin/certificates" class="mt-3 inline-flex items-center gap-1 text-xs text-sky-400 hover:text-sky-300">
          证书中心 <ArrowRight class="h-3 w-3" aria-hidden="true" />
        </RouterLink>
      </div>

      <div class="rounded-2xl border border-slate-800 bg-slate-900/70 p-5">
        <div class="flex items-center justify-between text-slate-400 text-xs">
          <span>路由托管规则漂移</span>
          <RouterIcon :class="['h-4 w-4', stats.drift_rules_count > 0 ? 'text-rose-400' : 'text-emerald-400']" aria-hidden="true" />
        </div>
        <div class="mt-3 text-2xl font-bold text-white">
          {{ stats.drift_rules_count }} <span class="text-sm font-normal text-slate-400">/ {{ stats.total_rules }} 条</span>
        </div>
        <RouterLink to="/admin/router" class="mt-3 inline-flex items-center gap-1 text-xs text-sky-400 hover:text-sky-300">
          执行对账 <ArrowRight class="h-3 w-3" aria-hidden="true" />
        </RouterLink>
      </div>
    </div>

    <div class="rounded-2xl border border-slate-800 bg-slate-900/70 p-5">
      <div class="flex items-center justify-between mb-4">
        <h2 class="text-sm font-semibold text-white">近期操作审计</h2>
        <RouterLink to="/admin/audit" class="text-xs text-sky-400 hover:text-sky-300">查看全部</RouterLink>
      </div>
      <div v-if="!loading && recentAudits.length === 0" class="text-xs text-slate-500 py-6 text-center">暂无审计记录</div>
      <div class="divide-y divide-slate-800/80">
        <div v-for="log in recentAudits" :key="log.id" class="flex flex-wrap items-center justify-between gap-2 py-2.5 text-xs">
          <div class="flex items-center gap-2.5">
            <StatusBadge :status="log.status" />
            <span class="font-mono text-sky-300">{{ log.action }}</span>
            <span class="text-slate-300">{{ log.username || 'system' }}</span>
            <span class="text-slate-500">{{ log.target_type }}#{{ log.target_id }}</span>
          </div>
          <div class="text-slate-500">
            {{ log.client_ip }} · {{ new Date(log.created_at).toLocaleString() }}
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
