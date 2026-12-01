<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { Server, Globe, ShieldAlert, Router as RouterIcon, ArrowRight, Plus, ShieldCheck, Layers } from 'lucide-vue-next'
import { api, type AuditLog } from '@/api/client'
import StatusBadge from '@/components/StatusBadge.vue'
import { L, formatDateTime } from '@/i18n'

const loading = ref(true)
const errMsg = ref('')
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

const uptimePercent = computed(() => {
  if (!stats.value.total_services) return 0
  return Math.round((stats.value.online_services / stats.value.total_services) * 100)
})

onMounted(async () => {
  try {
    const res = await api.dashboard()
    stats.value = res.stats
    recentAudits.value = res.recent_audits || []
  } catch (e: any) {
    errMsg.value = e?.message || L('加载概览数据失败', 'Failed to load dashboard data')
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div class="space-y-6">
    <!-- 顶部页头 -->
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-xl font-bold tracking-tight text-zinc-100">{{ L('基础设施概览', 'Infrastructure Overview') }}</h1>
        <p class="mt-1 text-[13px] text-zinc-400">
          {{ L('集中监控家庭应用在线率、外网反代、SSL 证书与 OPNsense 防火墙对账状态', 'Monitor service uptime, WAN reverse proxy, SSL certificates, and OPNsense firewall sync status') }}
        </p>
      </div>
      <div class="flex items-center gap-2.5">
        <RouterLink to="/admin/services" class="hl-btn hl-btn-primary">
          <Plus class="h-4 w-4" aria-hidden="true" />
          <span>{{ L('编排服务', 'Manage Services') }}</span>
        </RouterLink>
      </div>
    </div>

    <div v-if="errMsg" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 px-4 py-3 text-[13px] text-rose-200">
      {{ errMsg }}
    </div>

    <!-- 4 项核心指标卡片 -->
    <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
      <div class="hl-card p-5 flex flex-col justify-between">
        <div>
          <div class="flex items-center justify-between text-[13px] text-zinc-400">
            <span>{{ L('应用与在线探测', 'Services & Health') }}</span>
            <div class="flex h-8 w-8 items-center justify-center rounded-lg bg-sky-400/12 text-sky-300">
              <Server class="h-4 w-4" aria-hidden="true" />
            </div>
          </div>
          <div class="mt-3 text-3xl font-bold tracking-tight tabular-nums text-zinc-100">
            {{ stats.online_services }}
            <span class="text-sm font-normal text-zinc-500">/ {{ stats.total_services }}</span>
          </div>
          <div class="mt-3 h-1.5 w-full overflow-hidden rounded-full bg-white/[0.06]">
            <div
              class="h-full rounded-full bg-emerald-400 transition-[width] duration-300"
              :style="{ width: `${uptimePercent}%` }"
            />
          </div>
        </div>
        <RouterLink to="/admin/services" class="mt-4 inline-flex items-center gap-1 text-[13px] font-medium text-sky-400 hover:text-sky-300 group">
          <span>{{ L('管理应用', 'Manage Services') }}</span>
          <ArrowRight class="h-3.5 w-3.5 transition-transform duration-150 group-hover:translate-x-0.5" aria-hidden="true" />
        </RouterLink>
      </div>

      <div class="hl-card p-5 flex flex-col justify-between">
        <div>
          <div class="flex items-center justify-between text-[13px] text-zinc-400">
            <span>{{ L('外网已发布服务', 'WAN Published') }}</span>
            <div class="flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-400/12 text-emerald-300">
              <Globe class="h-4 w-4" aria-hidden="true" />
            </div>
          </div>
          <div class="mt-3 text-3xl font-bold tracking-tight tabular-nums text-zinc-100">
            {{ stats.wan_services }}
          </div>
          <p class="mt-2 text-[13px] text-zinc-400">{{ L('由托管 Nginx 提供 L7/L4 转发', 'Served via managed Nginx L7/L4 proxy') }}</p>
        </div>
        <RouterLink to="/admin/nginx" class="mt-4 inline-flex items-center gap-1 text-[13px] font-medium text-sky-400 hover:text-sky-300 group">
          <span>{{ L('查看 Nginx 配置', 'Inspect Nginx') }}</span>
          <ArrowRight class="h-3.5 w-3.5 transition-transform duration-150 group-hover:translate-x-0.5" aria-hidden="true" />
        </RouterLink>
      </div>

      <div class="hl-card p-5 flex flex-col justify-between">
        <div>
          <div class="flex items-center justify-between text-[13px] text-zinc-400">
            <span>{{ L('SSL 证书预警 (30天内)', 'Expiring Certs (30d)') }}</span>
            <div :class="['flex h-8 w-8 items-center justify-center rounded-lg', stats.expiring_certs > 0 ? 'bg-amber-400/15 text-amber-300' : 'bg-emerald-400/12 text-emerald-300']">
              <ShieldAlert class="h-4 w-4" aria-hidden="true" />
            </div>
          </div>
          <div class="mt-3 text-3xl font-bold tracking-tight tabular-nums text-zinc-100">
            {{ stats.expiring_certs }}
            <span class="text-sm font-normal text-zinc-500">/ {{ stats.total_certs }} {{ L('张', '') }}</span>
          </div>
          <p class="mt-2 text-[13px] text-zinc-400">
            {{ stats.expiring_certs > 0 ? L('存在即将到期证书，请检查续期任务', 'Expiring certificates detected') : L('全部托管证书有效期状态健康', 'All managed certificates are healthy') }}
          </p>
        </div>
        <RouterLink to="/admin/certificates" class="mt-4 inline-flex items-center gap-1 text-[13px] font-medium text-sky-400 hover:text-sky-300 group">
          <span>{{ L('证书中心', 'Certificates') }}</span>
          <ArrowRight class="h-3.5 w-3.5 transition-transform duration-150 group-hover:translate-x-0.5" aria-hidden="true" />
        </RouterLink>
      </div>

      <div class="hl-card p-5 flex flex-col justify-between">
        <div>
          <div class="flex items-center justify-between text-[13px] text-zinc-400">
            <span>{{ L('路由托管规则漂移', 'Router Rule Drift') }}</span>
            <div :class="['flex h-8 w-8 items-center justify-center rounded-lg', stats.drift_rules_count > 0 ? 'bg-rose-400/15 text-rose-300' : 'bg-emerald-400/12 text-emerald-300']">
              <RouterIcon class="h-4 w-4" aria-hidden="true" />
            </div>
          </div>
          <div class="mt-3 text-3xl font-bold tracking-tight tabular-nums text-zinc-100">
            {{ stats.drift_rules_count }}
            <span class="text-sm font-normal text-zinc-500">/ {{ stats.total_rules }} {{ L('条', '') }}</span>
          </div>
          <p class="mt-2 text-[13px] text-zinc-400">
            {{ stats.drift_rules_count > 0 ? L('检测到规则不一致，建议执行一键对账', 'Rule drift detected; reconcile recommended') : L('路由器与本地端口账本一致', 'Router rules match local ledger') }}
          </p>
        </div>
        <RouterLink to="/admin/router" class="mt-4 inline-flex items-center gap-1 text-[13px] font-medium text-sky-400 hover:text-sky-300 group">
          <span>{{ L('执行对账', 'Reconcile Rules') }}</span>
          <ArrowRight class="h-3.5 w-3.5 transition-transform duration-150 group-hover:translate-x-0.5" aria-hidden="true" />
        </RouterLink>
      </div>
    </div>

    <!-- 下半区：近期操作审计 + 快速工作流入口 -->
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-3">
      <div class="hl-card lg:col-span-2 p-5 sm:p-6">
        <div class="flex items-center justify-between mb-4">
          <h2 class="text-base font-semibold tracking-tight text-zinc-100">{{ L('近期操作审计', 'Recent Audit Logs') }}</h2>
          <RouterLink to="/admin/audit" class="text-[13px] font-medium text-sky-400 hover:text-sky-300">
            {{ L('查看全部', 'View All') }}
          </RouterLink>
        </div>
        <div v-if="!loading && recentAudits.length === 0" class="py-10 text-center text-[13px] text-zinc-500">
          {{ L('暂无审计记录', 'No audit logs yet') }}
        </div>
        <div class="divide-y divide-white/[0.06]">
          <div v-for="log in recentAudits" :key="log.id" class="flex flex-wrap items-center justify-between gap-2 py-3 text-[13px]">
            <div class="flex flex-wrap items-center gap-2.5 min-w-0">
              <StatusBadge :status="log.status" />
              <span class="font-mono text-xs text-sky-300">{{ log.action }}</span>
              <span class="text-zinc-200">{{ log.username || 'system' }}</span>
              <span class="font-mono text-xs text-zinc-500">{{ log.target_type }}#{{ log.target_id }}</span>
            </div>
            <div class="font-mono text-xs tabular-nums text-zinc-500">
              {{ log.client_ip }} · {{ formatDateTime(log.created_at) }}
            </div>
          </div>
        </div>
      </div>

      <div class="hl-card p-5 sm:p-6 space-y-4">
        <h2 class="text-base font-semibold tracking-tight text-zinc-100">{{ L('常用运维入口', 'Quick Operations') }}</h2>
        <div class="space-y-2.5">
          <RouterLink to="/admin/services" class="hl-card-subtle flex items-center gap-3 p-3.5 hover:bg-white/[0.05] transition-colors duration-150">
            <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-sky-400/12 text-sky-300">
              <Layers class="h-4 w-4" aria-hidden="true" />
            </div>
            <div class="min-w-0 flex-1">
              <div class="text-[13px] font-semibold text-zinc-100">{{ L('发布新应用到外网', 'Publish App to WAN') }}</div>
              <div class="truncate text-xs text-zinc-400">{{ L('串联证书、Nginx 与端口转发', 'Automate SSL, Nginx & DNAT') }}</div>
            </div>
            <ArrowRight class="h-4 w-4 text-zinc-500" aria-hidden="true" />
          </RouterLink>

          <RouterLink to="/admin/certificates" class="hl-card-subtle flex items-center gap-3 p-3.5 hover:bg-white/[0.05] transition-colors duration-150">
            <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-emerald-400/12 text-emerald-300">
              <ShieldCheck class="h-4 w-4" aria-hidden="true" />
            </div>
            <div class="min-w-0 flex-1">
              <div class="text-[13px] font-semibold text-zinc-100">{{ L('泛域名 DNS-01 证书', 'Wildcard DNS-01 Certs') }}</div>
              <div class="truncate text-xs text-zinc-400">{{ L('无 80/443 端口自动签发与续期', 'Zero-port ACME issuance & renewal') }}</div>
            </div>
            <ArrowRight class="h-4 w-4 text-zinc-500" aria-hidden="true" />
          </RouterLink>

          <RouterLink to="/admin/backup" class="hl-card-subtle flex items-center gap-3 p-3.5 hover:bg-white/[0.05] transition-colors duration-150">
            <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-violet-400/12 text-violet-300">
              <RouterIcon class="h-4 w-4" aria-hidden="true" />
            </div>
            <div class="min-w-0 flex-1">
              <div class="text-[13px] font-semibold text-zinc-100">{{ L('全量加密快照与迁移', 'Encrypted Snapshots') }}</div>
              <div class="truncate text-xs text-zinc-400">{{ L('Argon2id 导出与本机一键回滚', 'Portable backup & instant rollback') }}</div>
            </div>
            <ArrowRight class="h-4 w-4 text-zinc-500" aria-hidden="true" />
          </RouterLink>
        </div>
      </div>
    </div>
  </div>
</template>
