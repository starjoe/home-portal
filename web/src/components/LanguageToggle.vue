<script setup lang="ts">
import { Languages } from 'lucide-vue-next'
import { useI18n } from '@/i18n'

withDefaults(
  defineProps<{
    variant?: 'dark' | 'adaptive'
    compact?: boolean
    btnClass?: string
  }>(),
  {
    variant: 'dark',
    compact: false,
    btnClass: '',
  }
)

const { isEn, isAutoLocale, toggleLocale, L } = useI18n()
</script>

<template>
  <button
    type="button"
    @click="toggleLocale"
    :aria-label="L('切换为英文界面 (Switch to English)', 'Switch to Chinese (切换为中文界面)')"
    :title="isAutoLocale
      ? L('当前跟随浏览器语言，点击切换为英文', 'Following browser language; click to switch to Chinese')
      : L('当前为手动语言设置，点击切换为英文/跟随浏览器', 'Manual language override; click to switch language')"
    :class="[
      'inline-flex items-center gap-1.5 rounded-xl border font-medium cursor-pointer transition-[background-color,border-color,color] duration-150',
      compact ? 'px-2.5 py-1.5 text-[13px]' : 'px-3 py-1.5 text-[13px]',
      btnClass
        ? btnClass
        : variant === 'adaptive'
          ? 'border-white/15 bg-white/10 text-current hover:bg-white/15 backdrop-blur-md'
          : 'border-white/10 bg-white/[0.04] text-zinc-200 hover:bg-white/[0.09] hover:text-white'
    ]"
  >
    <Languages class="h-3.5 w-3.5 shrink-0 opacity-80" aria-hidden="true" />
    <span>{{ isEn ? '中文' : 'EN' }}</span>
  </button>
</template>
