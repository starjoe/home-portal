<script setup lang="ts">
import { Languages } from 'lucide-vue-next'
import { useI18n } from '@/i18n'

withDefaults(
  defineProps<{
    variant?: 'dark' | 'adaptive'
    compact?: boolean
  }>(),
  {
    variant: 'dark',
    compact: false,
  }
)

const { isEn, toggleLocale, L } = useI18n()
</script>

<template>
  <button
    type="button"
    @click="toggleLocale"
    :aria-label="L('切换为英文界面 (Switch to English)', 'Switch to Chinese (切换为中文界面)')"
    :title="L('切换为英文界面 (Switch to English)', 'Switch to Chinese (切换为中文界面)')"
    :class="[
      'inline-flex items-center gap-1.5 rounded-xl border transition font-medium cursor-pointer',
      compact ? 'px-2.5 py-1.5 text-xs' : 'px-3 py-1.5 text-xs',
      variant === 'adaptive'
        ? 'portal-btn backdrop-blur'
        : 'border-slate-700/80 bg-slate-900/80 text-slate-200 hover:bg-slate-800 hover:text-white'
    ]"
  >
    <Languages class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
    <span>{{ isEn ? '中文' : 'EN' }}</span>
  </button>
</template>
