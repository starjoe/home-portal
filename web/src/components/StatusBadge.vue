<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{
  status: string
}>()

const meta = computed(() => {
  switch (props.status) {
    case 'running':
    case 'online':
    case 'issued':
    case 'synced':
    case 'success':
      return { text: labelMap[props.status] || props.status, cls: 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30' }
    case 'error':
    case 'offline':
    case 'failed':
      return { text: labelMap[props.status] || props.status, cls: 'bg-rose-500/15 text-rose-300 border-rose-500/30' }
    case 'drift':
    case 'pending':
    case 'pending_cleanup':
      return { text: labelMap[props.status] || props.status, cls: 'bg-amber-500/15 text-amber-300 border-amber-500/30' }
    case 'disabled':
      return { text: '仅内网', cls: 'bg-slate-700/50 text-slate-300 border-slate-600/50' }
    default:
      return { text: labelMap[props.status] || props.status, cls: 'bg-slate-800 text-slate-400 border-slate-700' }
  }
})

const labelMap: Record<string, string> = {
  running: '运行中',
  online: '在线',
  offline: '离线',
  unknown: '待检测',
  issued: '已签发',
  pending: '处理中',
  synced: '已同步',
  drift: '配置漂移',
  pending_cleanup: '待清理',
  error: '异常',
  draft: '草稿',
  success: '成功',
  failed: '失败',
}
</script>

<template>
  <span :class="['inline-flex items-center whitespace-nowrap rounded-full border px-2.5 py-0.5 text-xs font-medium', meta.cls]">
    {{ meta.text }}
  </span>
</template>
