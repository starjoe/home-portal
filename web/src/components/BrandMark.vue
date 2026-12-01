<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    size?: 'sm' | 'md' | 'lg'
  }>(),
  {
    size: 'md',
  }
)

const sizeCls = computed(() => {
  switch (props.size) {
    case 'sm':
      return 'h-8 w-8 rounded-xl'
    case 'lg':
      return 'h-12 w-12 rounded-2xl'
    default:
      return 'h-9 w-9 rounded-xl'
  }
})

const iconCls = computed(() => {
  switch (props.size) {
    case 'sm':
      return 'h-4 w-4'
    case 'lg':
      return 'h-6 w-6'
    default:
      return 'h-[1.125rem] w-[1.125rem]'
  }
})
</script>

<template>
  <div
    :class="[
      'relative inline-flex shrink-0 items-center justify-center overflow-hidden border border-white/15 text-white shadow-[0_1px_2px_rgba(0,0,0,0.4),inset_0_1px_0_rgba(255,255,255,0.22)]',
      sizeCls
    ]"
    :style="{
      background: 'linear-gradient(135deg, var(--brand-accent, #38bdf8) 0%, color-mix(in oklab, var(--brand-accent, #38bdf8), #1e1b4b 58%) 100%)'
    }"
    aria-hidden="true"
  >
    <svg viewBox="0 0 24 24" fill="none" :class="iconCls" xmlns="http://www.w3.org/2000/svg">
      <rect x="3.5" y="4" width="17" height="6.2" rx="1.6" stroke="currentColor" stroke-width="1.75" />
      <rect x="3.5" y="13.8" width="17" height="6.2" rx="1.6" stroke="currentColor" stroke-width="1.75" />
      <circle cx="7" cy="7.1" r="1.05" fill="currentColor" />
      <circle cx="7" cy="16.9" r="1.05" fill="currentColor" />
      <path d="M12.5 7.1H17M12.5 16.9H17" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" />
    </svg>
  </div>
</template>
