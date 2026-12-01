<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { BUILTIN_WALLPAPERS, type WallpaperConfig } from '@/utils/portalNav'

const props = defineProps<{
  wallpaper: WallpaperConfig
  localBlobUrl: string
  bingImageUrl?: string
  isDark: boolean
}>()

const imgLoaded = ref(false)
const imgFailed = ref(false)

const imageSrc = computed(() => {
  switch (props.wallpaper.mode) {
    case 'preset': {
      const found = BUILTIN_WALLPAPERS.find((w) => w.id === props.wallpaper.presetId)
      return found ? found.dataUrl : BUILTIN_WALLPAPERS[0].dataUrl
    }
    case 'bing':
      return props.bingImageUrl || `/api/portal/wallpaper/bing/image?idx=${props.wallpaper.bingIdx}`
    case 'online':
      return props.wallpaper.onlineUrl || ''
    case 'url':
      return props.wallpaper.customUrl || ''
    case 'local':
      return props.localBlobUrl || ''
    default:
      return ''
  }
})

watch(imageSrc, (next, prev) => {
  if (next === prev) return
  imgLoaded.value = false
  imgFailed.value = false
})

const scrimColor = computed(() => {
  const alpha = Math.min(0.85, Math.max(0, props.wallpaper.dim / 100))
  return props.isDark
    ? `rgba(2, 6, 23, ${alpha})`
    : `rgba(248, 250, 252, ${alpha})`
})
</script>

<template>
  <div
    v-if="wallpaper.mode !== 'none' && imageSrc && !imgFailed"
    aria-hidden="true"
    class="pointer-events-none fixed inset-0 -z-10 overflow-hidden select-none"
  >
    <img
      :src="imageSrc"
      alt=""
      fetchpriority="high"
      decoding="async"
      :class="[
        'h-full w-full object-cover scale-105 transition-opacity duration-500',
        imgLoaded ? 'opacity-100' : 'opacity-0'
      ]"
      :style="wallpaper.blur > 0 ? { filter: `blur(${wallpaper.blur}px)` } : undefined"
      @load="imgLoaded = true"
      @error="imgFailed = true"
    />
    <div
      class="absolute inset-0 transition-colors duration-300"
      :style="{ backgroundColor: scrimColor }"
    />
  </div>
</template>
