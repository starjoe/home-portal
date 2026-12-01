<script setup lang="ts">
import { Globe, SlidersHorizontal } from 'lucide-vue-next'

withDefaults(
  defineProps<{
    engineId: string
    sizeClass?: string
  }>(),
  {
    sizeClass: 'h-4 w-4',
  }
)
</script>

<template>
  <!-- 百度熊掌 -->
  <svg
    v-if="engineId === 'baidu'"
    viewBox="0 0 24 24"
    fill="currentColor"
    :class="[sizeClass, 'shrink-0']"
    aria-hidden="true"
  >
    <ellipse cx="6.2" cy="8.4" rx="2.1" ry="2.7" transform="rotate(-18 6.2 8.4)" />
    <ellipse cx="10.2" cy="5.2" rx="2" ry="2.6" transform="rotate(-6 10.2 5.2)" />
    <ellipse cx="14.5" cy="5.4" rx="2" ry="2.6" transform="rotate(8 14.5 5.4)" />
    <ellipse cx="18.2" cy="8.8" rx="2.1" ry="2.7" transform="rotate(20 18.2 8.8)" />
    <path d="M12 10.2c-3.5 0-6.2 3.1-6.2 6.2 0 2.1 1.6 3.5 3.6 3.5 1.1 0 1.8-.3 2.6-.3s1.5.3 2.6.3c2 0 3.6-1.4 3.6-3.5 0-3.1-2.7-6.2-6.2-6.2z" />
  </svg>

  <!-- 必应 Bing -->
  <svg
    v-else-if="engineId === 'bing'"
    viewBox="0 0 24 24"
    fill="currentColor"
    :class="[sizeClass, 'shrink-0']"
    aria-hidden="true"
  >
    <path d="M5 3v15.4l4.4 2.6L19 15.6v-4.2l-6.6-2.4 2 4.6-4.1 1.8V5.5L5 3z" />
  </svg>

  <!-- Google -->
  <svg
    v-else-if="engineId === 'google'"
    viewBox="0 0 24 24"
    fill="currentColor"
    :class="[sizeClass, 'shrink-0']"
    aria-hidden="true"
  >
    <path d="M21.35 11.1h-9.17v3.73h5.27c-.24 1.38-1.5 4.04-5.27 4.04-3.18 0-5.77-2.63-5.77-5.87s2.59-5.87 5.77-5.87c1.81 0 3.02.77 3.71 1.43l2.53-2.44C16.8 4.6 14.7 3.7 12.18 3.7 7.12 3.7 3 7.82 3 13s4.12 9.3 9.18 9.3c5.3 0 8.82-3.73 8.82-8.98 0-.6-.06-1.06-.15-2.22z" />
  </svg>

  <!-- DuckDuckGo -->
  <svg
    v-else-if="engineId === 'duckduckgo'"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.8"
    stroke-linecap="round"
    stroke-linejoin="round"
    :class="[sizeClass, 'shrink-0']"
    aria-hidden="true"
  >
    <circle cx="12" cy="12" r="9" />
    <path d="M9.5 14.5c0-2.5 1-5 2.5-5s2 1.3 2 2.5c0 1.4 2.8 1.2 2.8 2.2 0 .8-1.8 1.2-3 1.2" />
    <circle cx="11.4" cy="9.5" r="0.7" fill="currentColor" stroke="none" />
  </svg>

  <!-- GitHub -->
  <svg
    v-else-if="engineId === 'github'"
    viewBox="0 0 24 24"
    fill="currentColor"
    :class="[sizeClass, 'shrink-0']"
    aria-hidden="true"
  >
    <path fill-rule="evenodd" clip-rule="evenodd" d="M12 2C6.48 2 2 6.58 2 12.23c0 4.52 2.87 8.35 6.84 9.7.5.1.68-.22.68-.49 0-.24-.01-.88-.01-1.73-2.78.62-3.37-1.37-3.37-1.37-.45-1.18-1.11-1.5-1.11-1.5-.91-.64.07-.62.07-.62 1 .07 1.53 1.05 1.53 1.05.89 1.56 2.34 1.11 2.91.85.09-.66.35-1.11.63-1.37-2.22-.26-4.56-1.14-4.56-5.06 0-1.12.39-2.03 1.03-2.75-.1-.26-.45-1.3.1-2.71 0 0 .84-.27 2.75 1.05a9.3 9.3 0 0 1 5 0c1.91-1.32 2.75-1.05 2.75-1.05.55 1.41.2 2.45.1 2.71.64.72 1.03 1.63 1.03 2.75 0 3.93-2.34 4.8-4.57 5.05.36.32.68.94.68 1.9 0 1.37-.01 2.48-.01 2.82 0 .27.18.6.69.49A10.22 10.22 0 0 0 22 12.23C22 6.58 17.52 2 12 2z" />
  </svg>

  <!-- 哔哩哔哩 Bilibili -->
  <svg
    v-else-if="engineId === 'bilibili'"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.8"
    stroke-linecap="round"
    stroke-linejoin="round"
    :class="[sizeClass, 'shrink-0']"
    aria-hidden="true"
  >
    <path d="M8 4l3 3M16 4l-3 3" />
    <rect x="4" y="7" width="16" height="12" rx="3.5" />
    <path d="M9 12v1.5M15 12v1.5" />
  </svg>

  <!-- 知乎 -->
  <svg
    v-else-if="engineId === 'zhihu'"
    viewBox="0 0 24 24"
    fill="currentColor"
    :class="[sizeClass, 'shrink-0']"
    aria-hidden="true"
  >
    <path d="M6.8 5.2H4.9c.3-.9.5-1.8.6-2.7l1.8.3c-.1.8-.3 1.6-.5 2.4zm.6 2.1v2.9h2.2V12H7.4c-.1 2.4-.9 4.8-2.6 6.7l-1.5-1.3c1.3-1.4 2-3.2 2.2-5.4H3.2v-1.8h2.4V7.3H4.1V5.5h5.2v1.8H7.4zm.4 5.8l2.2 2.7-1.5 1.2-2-2.7 1.3-1.2zm12.9-7.9v12.2h-3.9l-2.3 1.7-.7-1.7h-2.1V5.2h9zm-1.9 1.8h-5.2v8.6h1.5l.6 1.2 1.6-1.2h1.5V7z" />
  </svg>

  <!-- 站内筛选 -->
  <SlidersHorizontal
    v-else-if="engineId === 'local'"
    :class="[sizeClass, 'shrink-0']"
    aria-hidden="true"
  />

  <!-- 自定义及其他引擎 -->
  <Globe
    v-else
    :class="[sizeClass, 'shrink-0']"
    aria-hidden="true"
  />
</template>
