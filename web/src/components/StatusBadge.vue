<script setup lang="ts">
import { computed } from 'vue'
import { L } from '@/i18n'

const props = defineProps<{
  status: string
}>()

const labelMap = computed<Record<string, string>>(() => ({
  running: L('运行中', 'Running'),
  online: L('在线', 'Online'),
  offline: L('离线', 'Offline'),
  unknown: L('待检测', 'Unknown'),
  issued: L('已签发', 'Issued'),
  pending: L('处理中', 'Pending'),
  synced: L('已同步', 'Synced'),
  drift: L('配置漂移', 'Drift'),
  pending_cleanup: L('待清理', 'Pending Cleanup'),
  error: L('异常', 'Error'),
  draft: L('草稿', 'Draft'),
  success: L('成功', 'Success'),
  failed: L('失败', 'Failed'),
  disabled: L('仅内网', 'LAN Only'),
}))

const meta = computed(() => {
  const text = labelMap.value[props.status] || props.status
  switch (props.status) {
    case 'running':
    case 'online':
    case 'issued':
    case 'synced':
    case 'success':
      return { text, cls: 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30' }
    case 'error':
    case 'offline':
    case 'failed':
      return { text, cls: 'bg-rose-500/15 text-rose-300 border-rose-500/30' }
    case 'drift':
    case 'pending':
    case 'pending_cleanup':
      return { text, cls: 'bg-amber-500/15 text-amber-300 border-amber-500/30' }
    case 'disabled':
      return { text, cls: 'bg-slate-700/50 text-slate-300 border-slate-600/50' }
    default:
      return { text, cls: 'bg-slate-800 text-slate-400 border-slate-700' }
  }
})
</script>

<template>
  <span :class="['inline-flex items-center whitespace-nowrap rounded-full border px-2.5 py-0.5 text-xs font-medium', meta.cls]">
    {{ meta.text }}
  </span>
</template>
