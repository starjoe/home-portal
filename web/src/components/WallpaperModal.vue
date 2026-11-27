<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { Image as ImageIcon, Sparkles, Globe, Upload, Check, Trash2, AlertCircle, RefreshCw } from 'lucide-vue-next'
import BaseDialog from '@/components/BaseDialog.vue'
import { api, type BingWallpaperItem } from '@/api/client'
import {
  BUILTIN_WALLPAPERS,
  getWallpaperName,
  getWallpaperSubtitle,
  normalizeHttpUrl,
  type WallpaperConfig,
  type WallpaperMode,
} from '@/utils/portalNav'
import { L } from '@/i18n'

const props = defineProps<{
  open: boolean
  wallpaper: WallpaperConfig
  localBlobUrl: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'update:wallpaper', next: WallpaperConfig): void
  (e: 'upload-local', file: File): void
  (e: 'clear-local'): void
}>()

const activeTab = ref<WallpaperMode>(props.wallpaper.mode)
const bingItems = ref<BingWallpaperItem[]>([])
const bingLoading = ref(false)
const bingOffline = ref(false)
const customUrlInput = ref(props.wallpaper.customUrl || '')
const urlError = ref('')
const uploadError = ref('')
const fileInputEl = ref<HTMLInputElement | null>(null)

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      activeTab.value = props.wallpaper.mode
      customUrlInput.value = props.wallpaper.customUrl || ''
      urlError.value = ''
      uploadError.value = ''
      if (bingItems.value.length === 0) {
        void fetchBingList()
      }
    }
  }
)

async function fetchBingList() {
  bingLoading.value = true
  try {
    const res = await api.portalBingWallpapers()
    bingItems.value = res.items || []
    bingOffline.value = Boolean(res.offline)
  } catch {
    bingItems.value = []
    bingOffline.value = true
  } finally {
    bingLoading.value = false
  }
}

function patchWallpaper(patch: Partial<WallpaperConfig>) {
  emit('update:wallpaper', {
    ...props.wallpaper,
    ...patch,
  })
}

function selectModeNone() {
  activeTab.value = 'none'
  patchWallpaper({ mode: 'none' })
}

function selectPreset(id: string) {
  activeTab.value = 'preset'
  patchWallpaper({ mode: 'preset', presetId: id })
}

function selectBing(idx: number) {
  activeTab.value = 'bing'
  patchWallpaper({ mode: 'bing', bingIdx: idx })
}

function applyCustomUrl() {
  const normalized = normalizeHttpUrl(customUrlInput.value)
  if (!normalized) {
    urlError.value = L('请输入合法的 http:// 或 https:// 图片地址', 'Please enter a valid http:// or https:// image URL')
    return
  }
  urlError.value = ''
  customUrlInput.value = normalized
  activeTab.value = 'url'
  patchWallpaper({ mode: 'url', customUrl: normalized })
}

function triggerLocalFilePick() {
  uploadError.value = ''
  fileInputEl.value?.click()
}

function handleFileChange(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  if (!file.type.startsWith('image/')) {
    uploadError.value = L('请选择有效的图片文件（PNG / JPG / WebP 等）', 'Please select a valid image file (PNG / JPG / WebP, etc.)')
    return
  }
  if (file.size > 15 * 1024 * 1024) {
    uploadError.value = L('图片大小不能超过 15MB', 'Image size cannot exceed 15MB')
    return
  }
  uploadError.value = ''
  activeTab.value = 'local'
  emit('upload-local', file)
}

const tabs = computed<{ key: WallpaperMode; label: string; icon: any }[]>(() => [
  { key: 'none', label: L('主题默认', 'Theme Default'), icon: Sparkles },
  { key: 'bing', label: L('必应每日一图', 'Bing Daily'), icon: Globe },
  { key: 'preset', label: L('内置精选', 'Built-in'), icon: ImageIcon },
  { key: 'url', label: L('自定义与本地', 'Custom & Local'), icon: Upload },
])

const isCustomOrLocalTab = computed(() => activeTab.value === 'url' || activeTab.value === 'local')

onMounted(() => {
  if (props.open && bingItems.value.length === 0) {
    void fetchBingList()
  }
})
</script>

<template>
  <BaseDialog
    :open="open"
    :title="L('壁纸与背景视觉设置', 'Wallpaper & Background Settings')"
    :subtitle="L('自由切换主题渐变、必应每日风景、离线精选或本地自定义图片', 'Switch between theme gradients, Bing daily wallpapers, offline presets, or custom images')"
    max-width-class="max-w-2xl"
    @close="emit('close')"
  >
    <template #icon>
      <div class="flex h-9 w-9 items-center justify-center rounded-xl bg-sky-500/15 text-sky-400">
        <ImageIcon class="h-5 w-5" aria-hidden="true" />
      </div>
    </template>

    <div class="p-6 space-y-5">
      <!-- 模式导航 -->
      <div role="tablist" :aria-label="L('壁纸来源', 'Wallpaper source')" class="grid grid-cols-2 sm:grid-cols-4 gap-2">
        <button
          v-for="tab in tabs"
          :key="tab.key"
          type="button"
          role="tab"
          :aria-selected="tab.key === 'url' ? isCustomOrLocalTab : activeTab === tab.key"
          @click="tab.key === 'none' ? selectModeNone() : (activeTab = tab.key)"
          :class="[
            'flex items-center justify-center gap-1.5 rounded-xl border px-3 py-2 text-xs font-medium transition',
            (tab.key === 'url' ? isCustomOrLocalTab : activeTab === tab.key)
              ? 'border-sky-500/60 bg-sky-500/15 text-sky-300'
              : 'border-slate-800 bg-slate-950/60 text-slate-400 hover:text-slate-200'
          ]"
        >
          <component :is="tab.icon" class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ tab.label }}</span>
        </button>
      </div>

      <!-- 主题默认 -->
      <div v-if="activeTab === 'none'" class="rounded-2xl border border-slate-800 bg-slate-950/60 p-6 text-center space-y-2">
        <Sparkles class="mx-auto h-8 w-8 text-sky-400" aria-hidden="true" />
        <h3 class="text-sm font-medium text-white">{{ L('已启用主题原生渐变背景', 'Theme Native Gradient Enabled') }}</h3>
        <p class="text-xs text-slate-400">
          {{ L('当前使用「主题与布局」中选中的背景风格，零额外图片加载开销。您也可以切换到上方其他选项卡启用高清壁纸。', 'Using the gradient style from "Theme & Layout" with zero extra image overhead. You can switch tabs above to enable wallpapers.') }}
        </p>
      </div>

      <!-- 必应每日一图 -->
      <div v-else-if="activeTab === 'bing'" class="space-y-3">
        <div class="flex items-center justify-between text-xs">
          <span class="text-slate-400">{{ L('来自 Bing 中国每日精选壁纸（自动服务端代理与缓存）', 'Daily wallpapers from Bing (proxied & cached by server)') }}</span>
          <button
            type="button"
            @click="fetchBingList"
            class="inline-flex items-center gap-1 text-sky-400 hover:text-sky-300"
          >
            <RefreshCw :class="['h-3.5 w-3.5', bingLoading ? 'animate-spin' : '']" aria-hidden="true" />
            <span>{{ L('刷新', 'Refresh') }}</span>
          </button>
        </div>

        <div v-if="bingLoading && bingItems.length === 0" class="grid grid-cols-2 sm:grid-cols-4 gap-3">
          <div v-for="i in 4" :key="i" class="h-24 animate-pulse rounded-xl bg-slate-800/70" />
        </div>

        <div v-else-if="bingOffline || bingItems.length === 0" class="rounded-2xl border border-amber-500/30 bg-amber-500/10 p-4 flex items-start gap-2.5 text-xs text-amber-200">
          <AlertCircle class="h-4 w-4 shrink-0 mt-0.5 text-amber-400" aria-hidden="true" />
          <div>
            <p class="font-medium">{{ L('当前无法连接到必应壁纸服务', 'Unable to reach Bing Wallpaper service') }}</p>
            <p class="mt-1 text-amber-200/80">{{ L('如果服务器处于纯离线局域网环境，您可以改用「内置精选」离线壁纸或「自定义与本地」上传本地图片。', 'If the server is offline, try the "Built-in" presets or upload a local image under "Custom & Local".') }}</p>
          </div>
        </div>

        <div v-else class="grid grid-cols-2 sm:grid-cols-4 gap-3">
          <button
            v-for="item in bingItems"
            :key="item.idx"
            type="button"
            @click="selectBing(item.idx)"
            :class="[
              'group relative overflow-hidden rounded-xl border text-left transition',
              wallpaper.mode === 'bing' && wallpaper.bingIdx === item.idx
                ? 'border-sky-400 ring-2 ring-sky-400/40'
                : 'border-slate-800 hover:border-slate-600'
            ]"
          >
            <div class="relative aspect-video w-full bg-slate-950 overflow-hidden">
              <img
                :src="item.image_url"
                :alt="item.title"
                loading="lazy"
                fetchpriority="low"
                class="h-full w-full object-cover transition duration-300 group-hover:scale-105"
              />
              <span
                v-if="wallpaper.mode === 'bing' && wallpaper.bingIdx === item.idx"
                class="absolute top-1.5 right-1.5 flex h-5 w-5 items-center justify-center rounded-full bg-sky-500 text-white shadow"
              >
                <Check class="h-3 w-3" aria-hidden="true" />
              </span>
            </div>
            <div class="bg-slate-950/90 px-2.5 py-1.5">
              <div class="truncate text-[11px] font-medium text-slate-200">{{ item.title }}</div>
              <div class="text-[10px] text-slate-500">{{ item.idx === 0 ? L('今日', 'Today') : item.startdate }}</div>
            </div>
          </button>
        </div>
      </div>

      <!-- 内置精选 -->
      <div v-else-if="activeTab === 'preset'" class="grid grid-cols-2 sm:grid-cols-3 gap-3">
        <button
          v-for="preset in BUILTIN_WALLPAPERS"
          :key="preset.id"
          type="button"
          @click="selectPreset(preset.id)"
          :class="[
            'group relative overflow-hidden rounded-xl border text-left transition',
            wallpaper.mode === 'preset' && wallpaper.presetId === preset.id
              ? 'border-sky-400 ring-2 ring-sky-400/40'
              : 'border-slate-800 hover:border-slate-600'
          ]"
        >
          <div class="relative aspect-video w-full overflow-hidden bg-slate-950">
            <img
              :src="preset.dataUrl"
              :alt="getWallpaperName(preset)"
              loading="lazy"
              fetchpriority="low"
              class="h-full w-full object-cover transition duration-300 group-hover:scale-105"
            />
            <span
              v-if="wallpaper.mode === 'preset' && wallpaper.presetId === preset.id"
              class="absolute top-1.5 right-1.5 flex h-5 w-5 items-center justify-center rounded-full bg-sky-500 text-white shadow"
            >
              <Check class="h-3 w-3" aria-hidden="true" />
            </span>
          </div>
          <div class="bg-slate-950/90 px-3 py-2">
            <div class="text-xs font-medium text-slate-100">{{ getWallpaperName(preset) }}</div>
            <div class="truncate text-[10px] text-slate-400">{{ getWallpaperSubtitle(preset) }}</div>
          </div>
        </button>
      </div>

      <!-- 自定义网络 URL 与本地图片上传 -->
      <div v-else class="space-y-4">
        <div class="rounded-2xl border border-slate-800 bg-slate-950/60 p-4 space-y-2.5">
          <label for="wallpaper-custom-url" class="block text-xs font-medium text-slate-200">
            {{ L('网络图片直链 (URL)', 'Image URL') }}
          </label>
          <div class="flex flex-col sm:flex-row gap-2">
            <input
              id="wallpaper-custom-url"
              v-model="customUrlInput"
              type="url"
              placeholder="https://example.com/wallpaper.jpg"
              class="flex-1 rounded-xl border border-slate-800 bg-slate-900 px-3 py-2 text-xs text-white placeholder:text-slate-500 focus:border-sky-500 focus:outline-none"
              @keydown.enter.prevent="applyCustomUrl"
            />
            <button
              type="button"
              @click="applyCustomUrl"
              class="rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-white hover:bg-sky-400 transition shrink-0"
            >
              {{ L('应用网络壁纸', 'Apply URL') }}
            </button>
          </div>
          <p v-if="urlError" class="text-xs text-rose-400">{{ urlError }}</p>
        </div>

        <div class="rounded-2xl border border-slate-800 bg-slate-950/60 p-4 space-y-3">
          <div class="flex items-center justify-between">
            <div>
              <div class="text-xs font-medium text-slate-200">{{ L('本地上传壁纸', 'Local Wallpaper Upload') }}</div>
              <div class="text-[11px] text-slate-400">{{ L('图片仅保存在当前浏览器 IndexedDB 本地存储中，支持高清大图（≤ 15MB）', 'Stored locally in browser IndexedDB (max 15MB)') }}</div>
            </div>
            <input
              ref="fileInputEl"
              type="file"
              accept="image/*"
              class="hidden"
              @change="handleFileChange"
            />
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              @click="triggerLocalFilePick"
              class="inline-flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-800 px-3.5 py-2 text-xs font-medium text-slate-200 hover:border-sky-500/50 hover:text-white transition"
            >
              <Upload class="h-3.5 w-3.5 text-sky-400" aria-hidden="true" />
              <span>{{ localBlobUrl ? L('更换本地图片', 'Replace Local Image') : L('选择本地图片', 'Choose Local Image') }}</span>
            </button>

            <button
              v-if="localBlobUrl && wallpaper.mode !== 'local'"
              type="button"
              @click="patchWallpaper({ mode: 'local', hasLocalBlob: true })"
              class="inline-flex items-center gap-1.5 rounded-xl border border-sky-500/40 bg-sky-500/15 px-3 py-2 text-xs font-medium text-sky-300 hover:bg-sky-500/25 transition"
            >
              <Check class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('使用已上传图片', 'Use Uploaded Image') }}</span>
            </button>

            <button
              v-if="localBlobUrl"
              type="button"
              @click="emit('clear-local')"
              class="inline-flex items-center gap-1 rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-300 hover:bg-rose-500/20 transition"
            >
              <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('清除本地图片', 'Clear Local Image') }}</span>
            </button>
          </div>

          <div v-if="localBlobUrl" class="overflow-hidden rounded-xl border border-slate-800 max-h-36">
            <img :src="localBlobUrl" :alt="L('已上传本地壁纸预览', 'Uploaded local wallpaper preview')" class="h-36 w-full object-cover" />
          </div>
          <p v-if="uploadError" class="text-xs text-rose-400">{{ uploadError }}</p>
        </div>
      </div>

      <!-- 公共视觉调节（当启用壁纸时） -->
      <div v-if="wallpaper.mode !== 'none'" class="rounded-2xl border border-slate-800 bg-slate-950/70 p-4 grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <div class="mb-1.5 flex items-center justify-between text-xs">
            <label for="wp-blur-range" class="text-slate-300">{{ L('背景模糊度', 'Backdrop Blur') }}</label>
            <span class="font-mono text-sky-400">{{ wallpaper.blur }}px</span>
          </div>
          <input
            id="wp-blur-range"
            type="range"
            min="0"
            max="24"
            step="1"
            :value="wallpaper.blur"
            @input="patchWallpaper({ blur: Number(($event.target as HTMLInputElement).value) })"
            class="w-full"
          />
        </div>
        <div>
          <div class="mb-1.5 flex items-center justify-between text-xs">
            <label for="wp-dim-range" class="text-slate-300">{{ L('背景遮罩浓度（提升文字清晰度）', 'Backdrop Dimming (Readability)') }}</label>
            <span class="font-mono text-sky-400">{{ wallpaper.dim }}%</span>
          </div>
          <input
            id="wp-dim-range"
            type="range"
            min="0"
            max="80"
            step="2"
            :value="wallpaper.dim"
            @input="patchWallpaper({ dim: Number(($event.target as HTMLInputElement).value) })"
            class="w-full"
          />
        </div>
      </div>
    </div>
  </BaseDialog>
</template>
