<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, useId, watch } from 'vue'
import {
  Palette, Image as ImageIcon, Sparkles, Globe, Upload, Check,
  Trash2, AlertCircle, RefreshCw, LayoutGrid, Rows3, Monitor, X, Languages
} from 'lucide-vue-next'
import { attachDialogClosedByFallback, closeTopLayerDialog } from '@/utils/modernWeb'
import { api, type BingWallpaperItem, type OnlineWallpaperItem, type OnlineWallpaperSource } from '@/api/client'
import {
  PORTAL_THEMES,
  getThemeLabel,
  getThemeSubtitle,
  type PortalColumnSetting,
  type PortalPrefs,
  type PortalViewMode,
} from '@/utils/portalTheme'
import {
  BUILTIN_TRANSLATE_PROVIDERS,
  BUILTIN_WALLPAPERS,
  getWallpaperName,
  getWallpaperSubtitle,
  normalizeHttpUrl,
  type TranslateProviderId,
  type WallpaperConfig,
  type WallpaperMode,
} from '@/utils/portalNav'
import { L, localePreference, setLocale, type LocalePreference } from '@/i18n'

const props = withDefaults(
  defineProps<{
    open: boolean
    initialTab?: 'theme' | 'wallpaper'
    prefs: PortalPrefs
    showClock: boolean
    showGroupBar?: boolean
    translateProvider?: TranslateProviderId
    densityHint: string
    wallpaper: WallpaperConfig
    localBlobUrl: string
  }>(),
  {
    initialTab: 'theme',
    showGroupBar: true,
    translateProvider: 'bing',
  }
)

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'update:theme', id: string): void
  (e: 'update:viewMode', mode: PortalViewMode): void
  (e: 'update:columns', cols: PortalColumnSetting): void
  (e: 'update:enableLiveIframe', val: boolean): void
  (e: 'update:surfaceOpacity', val: number): void
  (e: 'update:showClock', val: boolean): void
  (e: 'update:showGroupBar', val: boolean): void
  (e: 'update:translateProvider', val: TranslateProviderId): void
  (e: 'update:wallpaper', next: WallpaperConfig): void
  (e: 'bing-updated', items: BingWallpaperItem[]): void
  (e: 'upload-local', file: File): void
  (e: 'clear-local'): void
}>()

const dialogEl = ref<HTMLDialogElement | null>(null)
const titleId = `appearance-drawer-title-${useId()}`
let cleanupFallback: (() => void) | null = null

async function syncOpenState(shouldOpen: boolean) {
  const el = dialogEl.value
  if (!el) return
  if (shouldOpen) {
    el.removeAttribute('data-closing')
    if (!el.open) {
      el.showModal()
    }
  } else if (el.open) {
    await closeTopLayerDialog(el)
  }
}

function handleCancel(e: Event) {
  e.preventDefault()
  void closeTopLayerDialog(dialogEl.value)
}

function handleClose() {
  const el = dialogEl.value
  if (el) {
    el.removeAttribute('data-closing')
    el.returnValue = ''
  }
  if (props.open) {
    emit('close')
  }
}

function requestClose() {
  void closeTopLayerDialog(dialogEl.value)
}

const languageOptions = computed<{ key: LocalePreference; label: string }[]>(() => [
  { key: 'auto', label: L('跟随浏览器', 'Auto') },
  { key: 'zh-CN', label: '简体中文' },
  { key: 'en-US', label: 'English' },
])

const mainTab = ref<'theme' | 'wallpaper'>(props.initialTab)
const wpSourceTab = ref<WallpaperMode>(props.wallpaper.mode)
type CuratedWallpaperSource = 'bing' | OnlineWallpaperSource
const curatedSource = ref<CuratedWallpaperSource>(
  props.wallpaper.mode === 'online' ? (props.wallpaper.onlineSource || 'wallhaven') : 'bing'
)
const bingItems = ref<BingWallpaperItem[]>([])
const bingPage = ref<0 | 1>(0)
const bingLoading = ref(false)
const bingOffline = ref(false)
const onlineItems = ref<Record<OnlineWallpaperSource, OnlineWallpaperItem[]>>({
  wallhaven: [],
  picsum: [],
})
const onlineLoading = ref<Record<OnlineWallpaperSource, boolean>>({
  wallhaven: false,
  picsum: false,
})
const onlineOffline = ref<Record<OnlineWallpaperSource, boolean>>({
  wallhaven: false,
  picsum: false,
})
const bingRefreshHint = ref('')
const bingRefreshIsError = ref(false)
let bingHintTimer: ReturnType<typeof setTimeout> | null = null
const customUrlInput = ref(props.wallpaper.customUrl || '')
const urlError = ref('')
const uploadError = ref('')
const fileInputEl = ref<HTMLInputElement | null>(null)

function clearRefreshHintTimer() {
  if (bingHintTimer !== null) {
    clearTimeout(bingHintTimer)
    bingHintTimer = null
  }
}

function setBingRefreshHint(text: string, isError = false) {
  clearRefreshHintTimer()
  bingRefreshHint.value = text
  bingRefreshIsError.value = isError
  if (!isError && text) {
    bingHintTimer = setTimeout(() => {
      bingRefreshHint.value = ''
      bingHintTimer = null
    }, 3500)
  }
}

watch(
  () => [props.open, props.initialTab] as const,
  ([isOpen, tab]) => {
    if (!isOpen) return
    mainTab.value = tab || 'theme'
    wpSourceTab.value = props.wallpaper.mode
    if (props.wallpaper.mode === 'online') {
      curatedSource.value = props.wallpaper.onlineSource || 'wallhaven'
    } else if (props.wallpaper.mode === 'bing') {
      curatedSource.value = 'bing'
      bingPage.value = props.wallpaper.bingIdx >= 8 ? 1 : 0
    }
    customUrlInput.value = props.wallpaper.customUrl || ''
    urlError.value = ''
    uploadError.value = ''
    clearRefreshHintTimer()
    bingRefreshHint.value = ''
    bingRefreshIsError.value = false
    if (bingItems.value.length === 0) {
      void fetchBingList(false)
    }
    if (curatedSource.value !== 'bing' && onlineItems.value[curatedSource.value].length === 0) {
      void fetchOnlineList(curatedSource.value, false)
    }
  }
)

const viewModeOptions = computed<{ key: PortalViewMode; label: string; icon: any }[]>(() => [
  { key: 'compact', label: L('紧凑', 'Compact'), icon: LayoutGrid },
  { key: 'standard', label: L('卡片', 'Cards'), icon: Rows3 },
  { key: 'preview', label: L('预览', 'Preview'), icon: Monitor },
])

const columnOptions = computed<{ value: PortalColumnSetting; label: string }[]>(() => [
  { value: 0, label: L('自动', 'Auto') },
  { value: 2, label: '2' },
  { value: 3, label: '3' },
  { value: 4, label: '4' },
  { value: 5, label: '5' },
  { value: 6, label: '6' },
])

const opacityPresets = computed<{ label: string; value: number }[]>(() => [
  { label: L('通透', 'Sheer'), value: 35 },
  { label: L('磨砂', 'Frosted'), value: 60 },
  { label: L('均衡', 'Balanced'), value: 78 },
  { label: L('实色', 'Solid'), value: 95 },
])

const wpTabs = computed<{ key: WallpaperMode; label: string; icon: any }[]>(() => [
  { key: 'none', label: L('主题默认', 'Theme Default'), icon: Sparkles },
  { key: 'bing', label: L('每日与精选', 'Daily & Picks'), icon: Globe },
  { key: 'preset', label: L('内置精选', 'Built-in'), icon: ImageIcon },
  { key: 'url', label: L('自定义与本地', 'Custom & Local'), icon: Upload },
])

const isCuratedTab = computed(() => wpSourceTab.value === 'bing' || wpSourceTab.value === 'online')
const isCustomOrLocalTab = computed(() => wpSourceTab.value === 'url' || wpSourceTab.value === 'local')

const curatedSourceTabs = computed<{ key: CuratedWallpaperSource; label: string; hint: string }[]>(() => [
  {
    key: 'bing',
    label: L('必应每日', 'Bing Daily'),
    hint: L('来自 Bing 中国近 15 天每日精选（2 批切换，绝不干扰当前已设壁纸）', 'Last 15 days from Bing Daily (2 batches; never alters active wallpaper)'),
  },
  {
    key: 'wallhaven',
    label: L('Wallhaven 精选', 'Wallhaven Picks'),
    hint: L('来自 Wallhaven 16:9 高清精选（每次换一批随机 8 张，选中后生效）', '16:9 HD picks from Wallhaven (8 random wallpapers per batch)'),
  },
  {
    key: 'picsum',
    label: L('Unsplash 摄影', 'Unsplash Photos'),
    hint: L('来自 Unsplash / Picsum 高清摄影集（每次换一批随机 8 张，选中后生效）', 'Curated photography via Picsum (8 random wallpapers per batch)'),
  },
])

const visibleBingItems = computed(() => {
  if (bingItems.value.length <= 8) return bingItems.value
  const start = bingPage.value === 1 ? 8 : 0
  const sliced = bingItems.value.slice(start, start + 8)
  return sliced.length > 0 ? sliced : bingItems.value.slice(0, 8)
})

const currentCuratedHint = computed(
  () => curatedSourceTabs.value.find((t) => t.key === curatedSource.value)?.hint || ''
)

const isCurrentCuratedLoading = computed(() =>
  curatedSource.value === 'bing'
    ? bingLoading.value
    : onlineLoading.value[curatedSource.value]
)

async function fetchBingList(force = false) {
  if (bingLoading.value) return
  bingLoading.value = true
  if (force) {
    clearRefreshHintTimer()
    bingRefreshHint.value = ''
    bingRefreshIsError.value = false
  }
  const prevSig = bingItems.value.map((i) => `${i.startdate}:${i.title}`).join('|')
  try {
    const res = await api.portalBingWallpapers(force ? { refresh: true } : undefined)
    const nextItems = res.items || []
    if (nextItems.length > 0) {
      bingItems.value = nextItems
      emit('bing-updated', nextItems)
      if (bingPage.value === 1 && nextItems.length <= 8) {
        bingPage.value = 0
      }
    }
    if (res.offline) {
      if (bingItems.value.length > 0) {
        bingOffline.value = false
        setBingRefreshHint(L('刷新失败，已保留缓存', 'Refresh failed; showing cache'), true)
      } else {
        bingItems.value = []
        bingOffline.value = true
      }
    } else {
      bingOffline.value = false
      if (nextItems.length === 0) {
        bingItems.value = []
      }
      if (force) {
        const nextSig = nextItems.map((i) => `${i.startdate}:${i.title}`).join('|')
        if (nextSig !== prevSig) {
          setBingRefreshHint(L('已更新至最新列表', 'Updated to latest'))
        } else {
          setBingRefreshHint(L('已是最新列表', 'Already up to date'))
        }
      }
    }
  } catch {
    if (force && bingItems.value.length > 0) {
      setBingRefreshHint(L('刷新失败，请稍后重试', 'Refresh failed, try again later'), true)
    } else {
      bingItems.value = []
      bingOffline.value = true
    }
  } finally {
    bingLoading.value = false
  }
}

async function fetchOnlineList(source: OnlineWallpaperSource, force = false) {
  if (onlineLoading.value[source]) return
  onlineLoading.value[source] = true
  if (force) {
    clearRefreshHintTimer()
    bingRefreshHint.value = ''
    bingRefreshIsError.value = false
  }
  try {
    const res = await api.portalDiscoverWallpapers({ source, refresh: force })
    const nextItems = res.items || []
    if (nextItems.length > 0) {
      onlineItems.value[source] = nextItems
    }
    if (res.offline) {
      if (onlineItems.value[source].length > 0) {
        onlineOffline.value[source] = false
        setBingRefreshHint(L('换一批失败，已保留当前列表', 'Failed to refresh; keeping current batch'), true)
      } else {
        onlineItems.value[source] = []
        onlineOffline.value[source] = true
      }
    } else {
      onlineOffline.value[source] = false
      if (nextItems.length === 0) {
        onlineItems.value[source] = []
      } else if (force) {
        setBingRefreshHint(L('已换新一批壁纸', 'Loaded a fresh batch'))
      }
    }
  } catch {
    if (force && onlineItems.value[source].length > 0) {
      setBingRefreshHint(L('换一批失败，请稍后重试', 'Refresh failed, try again later'), true)
    } else {
      onlineItems.value[source] = []
      onlineOffline.value[source] = true
    }
  } finally {
    onlineLoading.value[source] = false
  }
}

function selectCuratedSource(src: CuratedWallpaperSource) {
  curatedSource.value = src
  clearRefreshHintTimer()
  bingRefreshHint.value = ''
  bingRefreshIsError.value = false
  if (src === 'bing') {
    if (bingItems.value.length === 0) {
      void fetchBingList(false)
    }
  } else if (onlineItems.value[src].length === 0) {
    void fetchOnlineList(src, false)
  }
}

async function handleCuratedRefresh() {
  if (curatedSource.value !== 'bing') {
    await fetchOnlineList(curatedSource.value, true)
    return
  }
  if (bingItems.value.length > 8) {
    if (bingPage.value === 0) {
      bingPage.value = 1
      setBingRefreshHint(L('已切换到第 2 批历史壁纸', 'Showing older batch'))
    } else {
      bingPage.value = 0
      await fetchBingList(true)
    }
    return
  }
  await fetchBingList(true)
}

function patchWallpaper(patch: Partial<WallpaperConfig>) {
  emit('update:wallpaper', {
    ...props.wallpaper,
    ...patch,
  })
}

function selectModeNone() {
  wpSourceTab.value = 'none'
  patchWallpaper({ mode: 'none' })
}

function selectPreset(id: string) {
  wpSourceTab.value = 'preset'
  patchWallpaper({ mode: 'preset', presetId: id })
}

function selectBing(idx: number) {
  wpSourceTab.value = 'bing'
  patchWallpaper({ mode: 'bing', bingIdx: idx })
}

function selectOnlineWallpaper(item: OnlineWallpaperItem) {
  wpSourceTab.value = 'online'
  patchWallpaper({
    mode: 'online',
    onlineUrl: item.image_url,
    onlineTitle: item.title,
    onlineSource: item.source,
  })
}

function applyCustomUrl() {
  const normalized = normalizeHttpUrl(customUrlInput.value)
  if (!normalized) {
    urlError.value = L('请输入合法的 http:// 或 https:// 图片地址', 'Please enter a valid http:// or https:// image URL')
    return
  }
  urlError.value = ''
  customUrlInput.value = normalized
  wpSourceTab.value = 'url'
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
  wpSourceTab.value = 'local'
  emit('upload-local', file)
}

watch(
  () => props.open,
  (val) => {
    void syncOpenState(val)
  }
)

onMounted(() => {
  const el = dialogEl.value
  if (el) {
    cleanupFallback = attachDialogClosedByFallback(
      el,
      () => true,
      () => void closeTopLayerDialog(el)
    )
  }
  if (props.open) {
    void syncOpenState(true)
    if (bingItems.value.length === 0) {
      void fetchBingList(false)
    }
  }
})

onUnmounted(() => {
  clearRefreshHintTimer()
  cleanupFallback?.()
  if (dialogEl.value?.open) {
    dialogEl.value.close()
  }
})
</script>

<template>
  <dialog
    ref="dialogEl"
    class="mwg-drawer"
    :aria-labelledby="titleId"
    closedby="any"
    @cancel="handleCancel"
    @close="handleClose"
  >
    <div class="flex h-full w-full flex-col p-2 sm:p-3">
      <div
        class="flex h-full w-full flex-col overflow-hidden rounded-2xl border backdrop-blur-2xl shadow-[0_24px_70px_-15px_rgba(0,0,0,0.65)]"
        style="background-color: color-mix(in oklab, var(--hl-dialog-bg), transparent 8%); border-color: var(--hl-dialog-border); color: var(--hl-text);"
      >
        <div
          class="flex items-center justify-between gap-3 border-b px-4 py-3.5"
          style="border-color: var(--hl-border); background-color: var(--hl-dialog-header-bg);"
        >
          <div class="flex items-center gap-2.5 min-w-0">
            <div
              class="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl border"
              style="background-color: var(--brand-accent-soft); border-color: var(--brand-accent-border); color: var(--brand-accent);"
            >
              <Palette class="h-4 w-4" aria-hidden="true" />
            </div>
            <div class="min-w-0">
              <h1 :id="titleId" class="truncate text-sm font-semibold tracking-tight" style="color: var(--hl-text);">
                {{ L('外观与偏好', 'Appearance & Preferences') }}
              </h1>
              <p class="truncate text-xs leading-snug" style="color: var(--hl-text-secondary);">
                {{ L('实时预览主题、布局、壁纸与语言', 'Live preview theme, layout, wallpaper & language') }}
              </p>
            </div>
          </div>
          <button
            type="button"
            :aria-label="L('关闭抽屉', 'Close drawer')"
            @click="requestClose"
            class="shrink-0 rounded-xl p-1.5 transition-[background-color,color] duration-150 hover:bg-white/10 cursor-pointer"
            style="color: var(--hl-text-secondary);"
          >
            <X class="h-4 w-4" aria-hidden="true" />
          </button>
        </div>

        <div class="mwg-scroller flex-1 overflow-y-auto p-4 space-y-4">
          <!-- 顶部主分段切换：主题与布局 / 背景壁纸 -->
          <div role="tablist" :aria-label="L('外观设置分类', 'Appearance sections')" class="hl-segmented grid grid-cols-2 w-full">
            <button
              type="button"
              role="tab"
              :aria-selected="mainTab === 'theme'"
              @click="mainTab = 'theme'"
              class="flex items-center justify-center gap-2 rounded-[10px] px-3 py-1.5 text-[13px] font-medium transition-[background-color,color,box-shadow] duration-150 cursor-pointer"
              :style="mainTab === 'theme'
                ? { backgroundColor: 'var(--hl-surface)', color: 'var(--hl-text)', boxShadow: '0 1px 3px rgba(0,0,0,0.18)' }
                : { color: 'var(--hl-text-secondary)' }"
            >
              <Palette class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('主题与偏好', 'Theme & Prefs') }}</span>
            </button>
            <button
              type="button"
              role="tab"
              :aria-selected="mainTab === 'wallpaper'"
              @click="mainTab = 'wallpaper'"
              class="flex items-center justify-center gap-2 rounded-[10px] px-3 py-1.5 text-[13px] font-medium transition-[background-color,color,box-shadow] duration-150 cursor-pointer"
              :style="mainTab === 'wallpaper'
                ? { backgroundColor: 'var(--hl-surface)', color: 'var(--hl-text)', boxShadow: '0 1px 3px rgba(0,0,0,0.18)' }
                : { color: 'var(--hl-text-secondary)' }"
            >
              <ImageIcon class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('背景壁纸', 'Wallpaper') }}</span>
            </button>
          </div>

          <!-- Tab 1: 主题与偏好 -->
          <div v-if="mainTab === 'theme'" class="space-y-4">
            <div>
              <div class="mb-2 text-[13px] font-semibold" style="color: var(--hl-text);">{{ L('主题风格', 'Theme Style') }}</div>
              <div class="grid grid-cols-2 gap-2">
                <button
                  v-for="t in PORTAL_THEMES"
                  :key="t.id"
                  type="button"
                  :aria-pressed="prefs.theme === t.id"
                  @click="emit('update:theme', t.id)"
                  class="min-w-0 overflow-hidden flex items-center justify-between gap-2 rounded-xl border p-2.5 text-left transition-[background-color,border-color,box-shadow] duration-150 cursor-pointer"
                  :style="prefs.theme === t.id
                    ? { borderColor: 'var(--brand-accent)', backgroundColor: 'var(--brand-accent-soft)', color: 'var(--hl-text)' }
                    : { borderColor: 'var(--hl-border)', backgroundColor: 'var(--hl-surface-2)', color: 'var(--hl-text)' }"
                >
                  <div class="flex items-center gap-2 min-w-0 flex-1">
                    <span
                      class="h-6 w-6 shrink-0 rounded-full border border-white/20 shadow-inner"
                      :style="{ background: `linear-gradient(135deg, ${t.swatch[0]} 0%, ${t.swatch[1]} 52%, ${t.swatch[2]} 100%)` }"
                    />
                    <div class="min-w-0 flex-1">
                      <div class="truncate text-xs font-semibold">{{ getThemeLabel(t) }}</div>
                      <div class="truncate text-[11px]" style="color: var(--hl-text-secondary);">{{ getThemeSubtitle(t) }}</div>
                    </div>
                  </div>
                  <Check
                    v-if="prefs.theme === t.id"
                    class="h-3.5 w-3.5 shrink-0"
                    style="color: var(--brand-accent);"
                    aria-hidden="true"
                  />
                </button>
              </div>
            </div>

            <div class="space-y-3.5">
              <div>
                <div class="mb-1.5 text-[13px] font-semibold" style="color: var(--hl-text);">{{ L('卡片显示样式', 'Card Style') }}</div>
                <div class="hl-segmented grid grid-cols-3 w-full">
                  <button
                    v-for="vm in viewModeOptions"
                    :key="vm.key"
                    type="button"
                    :aria-pressed="prefs.viewMode === vm.key"
                    @click="emit('update:viewMode', vm.key)"
                    class="flex items-center justify-center gap-1.5 rounded-[9px] py-1.5 text-xs font-medium transition-[background-color,color] duration-150 cursor-pointer"
                    :style="prefs.viewMode === vm.key
                      ? { backgroundColor: 'var(--hl-surface)', color: 'var(--hl-text)', boxShadow: '0 1px 2px rgba(0,0,0,0.16)' }
                      : { color: 'var(--hl-text-secondary)' }"
                  >
                    <component :is="vm.icon" class="h-3.5 w-3.5" aria-hidden="true" />
                    <span>{{ vm.label }}</span>
                  </button>
                </div>
              </div>

              <div>
                <div class="mb-1.5 flex items-center justify-between gap-2 text-[13px]">
                  <span class="font-semibold" style="color: var(--hl-text);">{{ L('每行列数', 'Columns') }}</span>
                  <span class="text-xs font-medium" style="color: var(--brand-accent);">{{ densityHint }}</span>
                </div>
                <div class="hl-segmented grid grid-cols-6 w-full">
                  <button
                    v-for="col in columnOptions"
                    :key="col.value"
                    type="button"
                    :aria-pressed="prefs.columns === col.value"
                    @click="emit('update:columns', col.value)"
                    class="rounded-[9px] py-1.5 text-xs font-medium tabular-nums transition-[background-color,color] duration-150 cursor-pointer"
                    :style="prefs.columns === col.value
                      ? { backgroundColor: 'var(--hl-surface)', color: 'var(--hl-text)', boxShadow: '0 1px 2px rgba(0,0,0,0.16)' }
                      : { color: 'var(--hl-text-secondary)' }"
                  >
                    {{ col.label }}
                  </button>
                </div>
              </div>
            </div>

            <div class="hl-card-subtle p-3.5 space-y-2.5">
              <div class="flex flex-wrap items-center justify-between gap-2 text-[13px]">
                <label for="appearance-surface-opacity" class="font-semibold" style="color: var(--hl-text);">
                  {{ L('表面不透明度', 'Surface Opacity') }}
                </label>
                <div class="flex items-center gap-1">
                  <button
                    v-for="preset in opacityPresets"
                    :key="preset.value"
                    type="button"
                    @click="emit('update:surfaceOpacity', preset.value)"
                    class="rounded-md border px-1.5 py-0.5 text-[11px] font-medium transition-colors cursor-pointer"
                    :style="Math.abs(prefs.surfaceOpacity - preset.value) <= 3
                      ? { borderColor: 'var(--brand-accent)', backgroundColor: 'var(--brand-accent-soft)', color: 'var(--brand-accent)' }
                      : { borderColor: 'var(--hl-border)', color: 'var(--hl-text-secondary)' }"
                  >
                    {{ preset.label }}
                  </button>
                  <span class="ml-1 font-mono text-xs font-medium tabular-nums" style="color: var(--brand-accent);">
                    {{ prefs.surfaceOpacity }}%
                  </span>
                </div>
              </div>
              <input
                id="appearance-surface-opacity"
                type="range"
                min="15"
                max="100"
                step="1"
                :value="prefs.surfaceOpacity"
                @input="emit('update:surfaceOpacity', Number(($event.target as HTMLInputElement).value))"
                class="w-full"
              />
              <p class="text-[11px] leading-relaxed" style="color: var(--hl-text-muted);">
                {{ L('调低数值可透出更多背景壁纸；调高数值可提升卡片与文字对比度。', 'Lower values reveal more wallpaper; higher values improve card and text contrast.') }}
              </p>
            </div>

            <div class="space-y-2.5">
              <label class="hl-choice-card items-center justify-between">
                <span class="text-[13px] font-medium" style="color: var(--hl-text);">{{ L('显示顶部时间与日期', 'Show clock & date') }}</span>
                <input
                  :checked="showClock"
                  type="checkbox"
                  class="h-4 w-4 rounded"
                  @change="emit('update:showClock', ($event.target as HTMLInputElement).checked)"
                />
              </label>

              <label class="hl-choice-card items-center justify-between">
                <span class="text-[13px] font-medium" style="color: var(--hl-text);">{{ L('显示分组标签栏', 'Show group filter bar') }}</span>
                <input
                  :checked="showGroupBar"
                  type="checkbox"
                  class="h-4 w-4 rounded"
                  @change="emit('update:showGroupBar', ($event.target as HTMLInputElement).checked)"
                />
              </label>

              <label v-if="prefs.viewMode === 'preview'" class="hl-choice-card items-center justify-between">
                <span class="text-[13px] font-medium" style="color: var(--hl-text);">{{ L('允许实时网页嵌入 (iframe)', 'Allow live iframe previews') }}</span>
                <input
                  :checked="prefs.enableLiveIframe"
                  type="checkbox"
                  class="h-4 w-4 rounded"
                  @change="emit('update:enableLiveIframe', ($event.target as HTMLInputElement).checked)"
                />
              </label>

              <div>
                <label for="appearance-translate-provider" class="mb-1.5 block text-[13px] font-semibold" style="color: var(--hl-text);">
                  {{ L('搜索快捷翻译服务', 'Quick Search Translator') }}
                </label>
                <select
                  id="appearance-translate-provider"
                  :value="translateProvider"
                  @change="emit('update:translateProvider', ($event.target as HTMLSelectElement).value as TranslateProviderId)"
                  class="hl-select"
                >
                  <option v-for="tp in BUILTIN_TRANSLATE_PROVIDERS" :key="tp.id" :value="tp.id">
                    {{ L(tp.nameZh, tp.nameEn) }}
                  </option>
                </select>
              </div>

              <div>
                <div class="mb-1.5 flex items-center gap-1.5 text-[13px] font-semibold" style="color: var(--hl-text);">
                  <Languages class="h-3.5 w-3.5" style="color: var(--brand-accent);" aria-hidden="true" />
                  <span>{{ L('界面语言', 'Interface Language') }}</span>
                </div>
                <div role="group" :aria-label="L('界面语言', 'Interface Language')" class="hl-segmented grid grid-cols-3 w-full">
                  <button
                    v-for="lang in languageOptions"
                    :key="lang.key"
                    type="button"
                    :aria-pressed="localePreference === lang.key"
                    @click="setLocale(lang.key)"
                    class="rounded-[9px] py-1.5 text-xs font-medium transition-[background-color,color] duration-150 cursor-pointer"
                    :style="localePreference === lang.key
                      ? { backgroundColor: 'var(--hl-surface)', color: 'var(--hl-text)', boxShadow: '0 1px 2px rgba(0,0,0,0.16)' }
                      : { color: 'var(--hl-text-secondary)' }"
                  >
                    {{ lang.label }}
                  </button>
                </div>
              </div>
            </div>
          </div>

          <!-- Tab 2: 背景壁纸 -->
          <div v-else class="space-y-4">
            <div role="tablist" :aria-label="L('壁纸来源', 'Wallpaper source')" class="hl-segmented grid grid-cols-2 gap-1 w-full">
              <button
                v-for="tab in wpTabs"
                :key="tab.key"
                type="button"
                role="tab"
                :aria-selected="tab.key === 'url' ? isCustomOrLocalTab : (tab.key === 'bing' ? isCuratedTab : wpSourceTab === tab.key)"
                @click="tab.key === 'none' ? selectModeNone() : (wpSourceTab = tab.key)"
                class="flex items-center justify-center gap-1.5 rounded-[10px] px-2.5 py-1.5 text-xs font-medium transition-[background-color,color] duration-150 cursor-pointer"
                :style="(tab.key === 'url' ? isCustomOrLocalTab : (tab.key === 'bing' ? isCuratedTab : wpSourceTab === tab.key))
                  ? { backgroundColor: 'var(--hl-surface)', color: 'var(--hl-text)', boxShadow: '0 1px 2px rgba(0,0,0,0.16)' }
                  : { color: 'var(--hl-text-secondary)' }"
              >
                <component :is="tab.icon" class="h-3.5 w-3.5" aria-hidden="true" />
                <span>{{ tab.label }}</span>
              </button>
            </div>

            <!-- 主题默认 -->
            <div v-if="wpSourceTab === 'none'" class="hl-card-subtle p-6 text-center space-y-2">
              <Sparkles class="mx-auto h-7 w-7" style="color: var(--brand-accent);" aria-hidden="true" />
              <h3 class="text-sm font-semibold" style="color: var(--hl-text);">{{ L('已启用主题原生渐变背景', 'Theme Native Gradient Enabled') }}</h3>
              <p class="text-xs leading-relaxed" style="color: var(--hl-text-secondary);">
                {{ L('当前使用「主题与偏好」中选中的背景风格，零额外图片加载开销。您也可以切换到上方其他选项卡启用高清壁纸。', 'Using the gradient style from "Theme & Prefs" with zero extra image overhead. Switch tabs above to enable wallpapers.') }}
              </p>
            </div>

            <!-- 每日与精选壁纸（必应每日 / Wallhaven / Unsplash） -->
            <div v-else-if="isCuratedTab" class="space-y-3">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="flex flex-wrap items-center gap-1.5">
                  <button
                    v-for="src in curatedSourceTabs"
                    :key="src.key"
                    type="button"
                    @click="selectCuratedSource(src.key)"
                    class="rounded-lg border px-2 py-1 text-xs font-medium transition-colors cursor-pointer"
                    :style="curatedSource === src.key
                      ? { borderColor: 'var(--brand-accent)', backgroundColor: 'var(--brand-accent-soft)', color: 'var(--brand-accent)' }
                      : { borderColor: 'var(--hl-border)', color: 'var(--hl-text-secondary)' }"
                  >
                    {{ src.label }}
                  </button>
                </div>
                <div class="flex items-center gap-2">
                  <span
                    v-if="bingRefreshHint"
                    aria-live="polite"
                    :class="['text-xs font-medium', bingRefreshIsError ? 'text-amber-400' : 'text-emerald-400']"
                  >
                    {{ bingRefreshHint }}
                  </span>
                  <button
                    type="button"
                    :disabled="isCurrentCuratedLoading"
                    @click="handleCuratedRefresh"
                    class="inline-flex items-center gap-1 text-xs font-medium hover:underline cursor-pointer disabled:opacity-60 disabled:cursor-not-allowed"
                    style="color: var(--brand-accent);"
                  >
                    <RefreshCw :class="['h-3.5 w-3.5', isCurrentCuratedLoading ? 'animate-spin' : '']" aria-hidden="true" />
                    <span>{{ isCurrentCuratedLoading ? L('刷新中...', 'Refreshing...') : L('换一批', 'Next Batch') }}</span>
                  </button>
                </div>
              </div>

              <p class="text-[11px] leading-relaxed" style="color: var(--hl-text-muted);">{{ currentCuratedHint }}</p>

              <!-- 子来源 1: Bing 每日一图 -->
              <template v-if="curatedSource === 'bing'">
                <div v-if="bingLoading && bingItems.length === 0" class="grid grid-cols-2 gap-2.5">
                  <div v-for="i in 4" :key="i" class="h-20 animate-pulse rounded-xl" style="background-color: var(--hl-surface-2);" />
                </div>

                <div v-else-if="bingOffline || bingItems.length === 0" class="rounded-2xl border border-amber-500/30 bg-amber-500/10 p-3.5 flex items-start gap-2.5 text-xs" style="color: var(--hl-text);">
                  <AlertCircle class="h-4 w-4 shrink-0 mt-0.5 text-amber-400" aria-hidden="true" />
                  <div>
                    <p class="font-medium">{{ L('当前无法连接到必应壁纸服务', 'Unable to reach Bing Wallpaper service') }}</p>
                    <p class="mt-1 opacity-80">{{ L('如处于离线局域网，可改用「内置精选」或上传本地图片。', 'If offline, try "Built-in" presets or upload a local image.') }}</p>
                  </div>
                </div>

                <div v-else class="grid grid-cols-2 gap-2.5">
                  <button
                    v-for="item in visibleBingItems"
                    :key="item.idx"
                    type="button"
                    @click="selectBing(item.idx)"
                    class="group relative overflow-hidden rounded-xl border text-left transition-[border-color,box-shadow] duration-150 cursor-pointer"
                    :style="wallpaper.mode === 'bing' && wallpaper.bingIdx === item.idx
                      ? { borderColor: 'var(--brand-accent)', boxShadow: '0 0 0 2px var(--brand-accent-soft)' }
                      : { borderColor: 'var(--hl-border)' }"
                  >
                    <div class="relative aspect-video w-full overflow-hidden" style="background-color: var(--hl-bg);">
                      <img
                        :src="item.image_url"
                        :alt="item.title"
                        loading="lazy"
                        fetchpriority="low"
                        class="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
                      />
                      <span
                        v-if="wallpaper.mode === 'bing' && wallpaper.bingIdx === item.idx"
                        class="absolute top-1.5 right-1.5 flex h-5 w-5 items-center justify-center rounded-full text-white shadow"
                        style="background-color: var(--brand-accent);"
                      >
                        <Check class="h-3 w-3" aria-hidden="true" />
                      </span>
                    </div>
                    <div class="px-2 py-1.5" style="background-color: var(--hl-surface-2);">
                      <div class="truncate text-xs font-medium" style="color: var(--hl-text);">{{ item.title }}</div>
                      <div class="text-[11px] tabular-nums" style="color: var(--hl-text-muted);">{{ item.idx === 0 ? (item.startdate ? `${L('今日', 'Today')} (${item.startdate})` : L('今日', 'Today')) : item.startdate }}</div>
                    </div>
                  </button>
                </div>
              </template>

              <!-- 子来源 2/3: Wallhaven 精选 / Unsplash 摄影 -->
              <template v-else>
                <div v-if="onlineLoading[curatedSource] && onlineItems[curatedSource].length === 0" class="grid grid-cols-2 gap-2.5">
                  <div v-for="i in 4" :key="i" class="h-20 animate-pulse rounded-xl" style="background-color: var(--hl-surface-2);" />
                </div>

                <div v-else-if="onlineOffline[curatedSource] || onlineItems[curatedSource].length === 0" class="rounded-2xl border border-amber-500/30 bg-amber-500/10 p-3.5 flex items-start gap-2.5 text-xs" style="color: var(--hl-text);">
                  <AlertCircle class="h-4 w-4 shrink-0 mt-0.5 text-amber-400" aria-hidden="true" />
                  <div>
                    <p class="font-medium">{{ L('暂时无法加载该在线壁纸源', 'Unable to load this wallpaper source') }}</p>
                    <p class="mt-1 opacity-80">{{ L('请检查服务器外网连通性，或切换至「必应每日」「内置精选」壁纸。', 'Check server network access or switch to "Bing Daily" or "Built-in" wallpapers.') }}</p>
                  </div>
                </div>

                <div v-else class="grid grid-cols-2 gap-2.5">
                  <button
                    v-for="item in onlineItems[curatedSource]"
                    :key="item.id"
                    type="button"
                    @click="selectOnlineWallpaper(item)"
                    class="group relative overflow-hidden rounded-xl border text-left transition-[border-color,box-shadow] duration-150 cursor-pointer"
                    :style="wallpaper.mode === 'online' && wallpaper.onlineUrl === item.image_url
                      ? { borderColor: 'var(--brand-accent)', boxShadow: '0 0 0 2px var(--brand-accent-soft)' }
                      : { borderColor: 'var(--hl-border)' }"
                  >
                    <div class="relative aspect-video w-full overflow-hidden" style="background-color: var(--hl-bg);">
                      <img
                        :src="item.thumb_url"
                        :alt="item.title"
                        loading="lazy"
                        fetchpriority="low"
                        class="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
                      />
                      <span
                        v-if="wallpaper.mode === 'online' && wallpaper.onlineUrl === item.image_url"
                        class="absolute top-1.5 right-1.5 flex h-5 w-5 items-center justify-center rounded-full text-white shadow"
                        style="background-color: var(--brand-accent);"
                      >
                        <Check class="h-3 w-3" aria-hidden="true" />
                      </span>
                    </div>
                    <div class="px-2 py-1.5" style="background-color: var(--hl-surface-2);">
                      <div class="truncate text-xs font-medium" style="color: var(--hl-text);">{{ item.title }}</div>
                      <div class="text-[11px] tabular-nums" style="color: var(--hl-text-muted);">{{ item.subtitle }}</div>
                    </div>
                  </button>
                </div>
              </template>
            </div>

            <!-- 内置精选 -->
            <div v-else-if="wpSourceTab === 'preset'" class="grid grid-cols-2 gap-2.5">
              <button
                v-for="preset in BUILTIN_WALLPAPERS"
                :key="preset.id"
                type="button"
                @click="selectPreset(preset.id)"
                class="group relative overflow-hidden rounded-xl border text-left transition-[border-color,box-shadow] duration-150 cursor-pointer"
                :style="wallpaper.mode === 'preset' && wallpaper.presetId === preset.id
                  ? { borderColor: 'var(--brand-accent)', boxShadow: '0 0 0 2px var(--brand-accent-soft)' }
                  : { borderColor: 'var(--hl-border)' }"
              >
                <div class="relative aspect-video w-full overflow-hidden" style="background-color: var(--hl-bg);">
                  <img
                    :src="preset.dataUrl"
                    :alt="getWallpaperName(preset)"
                    loading="lazy"
                    fetchpriority="low"
                    class="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
                  />
                  <span
                    v-if="wallpaper.mode === 'preset' && wallpaper.presetId === preset.id"
                    class="absolute top-1.5 right-1.5 flex h-5 w-5 items-center justify-center rounded-full text-white shadow"
                    style="background-color: var(--brand-accent);"
                  >
                    <Check class="h-3 w-3" aria-hidden="true" />
                  </span>
                </div>
                <div class="px-2.5 py-1.5" style="background-color: var(--hl-surface-2);">
                  <div class="text-xs font-medium" style="color: var(--hl-text);">{{ getWallpaperName(preset) }}</div>
                  <div class="truncate text-[11px]" style="color: var(--hl-text-muted);">{{ getWallpaperSubtitle(preset) }}</div>
                </div>
              </button>
            </div>

            <!-- 自定义网络 URL 与本地图片上传 -->
            <div v-else class="space-y-3.5">
              <div class="hl-card-subtle p-3.5 space-y-2">
                <label for="wallpaper-custom-url" class="hl-label mb-0">
                  {{ L('网络图片直链 (URL)', 'Image URL') }}
                </label>
                <div class="flex flex-col gap-2">
                  <input
                    id="wallpaper-custom-url"
                    v-model="customUrlInput"
                    type="url"
                    placeholder="https://example.com/wallpaper.jpg"
                    class="hl-input flex-1"
                    @keydown.enter.prevent="applyCustomUrl"
                  />
                  <button type="button" @click="applyCustomUrl" class="hl-btn hl-btn-primary w-full">
                    {{ L('应用网络壁纸', 'Apply URL') }}
                  </button>
                </div>
                <p v-if="urlError" class="text-xs text-rose-400">{{ urlError }}</p>
              </div>

              <div class="hl-card-subtle p-3.5 space-y-3">
                <div>
                  <div class="text-[13px] font-semibold" style="color: var(--hl-text);">{{ L('本地上传壁纸', 'Local Wallpaper Upload') }}</div>
                  <div class="mt-0.5 text-[11px] leading-relaxed" style="color: var(--hl-text-muted);">{{ L('图片仅保存在当前浏览器 IndexedDB 本地存储中，支持高清大图（≤ 15MB）', 'Stored locally in browser IndexedDB (max 15MB)') }}</div>
                  <input
                    ref="fileInputEl"
                    type="file"
                    accept="image/*"
                    class="hidden"
                    @change="handleFileChange"
                  />
                </div>

                <div class="flex flex-wrap items-center gap-2">
                  <button type="button" @click="triggerLocalFilePick" class="hl-btn hl-btn-secondary">
                    <Upload class="h-4 w-4" style="color: var(--brand-accent);" aria-hidden="true" />
                    <span>{{ localBlobUrl ? L('更换本地图片', 'Replace Local Image') : L('选择本地图片', 'Choose Local Image') }}</span>
                  </button>

                  <button
                    v-if="localBlobUrl && wallpaper.mode !== 'local'"
                    type="button"
                    @click="patchWallpaper({ mode: 'local', hasLocalBlob: true })"
                    class="hl-btn border"
                    style="background-color: var(--brand-accent-soft); border-color: var(--brand-accent-border); color: var(--brand-accent);"
                  >
                    <Check class="h-4 w-4" aria-hidden="true" />
                    <span>{{ L('使用已上传图片', 'Use Uploaded Image') }}</span>
                  </button>

                  <button v-if="localBlobUrl" type="button" @click="emit('clear-local')" class="hl-btn hl-btn-danger">
                    <Trash2 class="h-4 w-4" aria-hidden="true" />
                    <span>{{ L('清除本地图片', 'Clear Local Image') }}</span>
                  </button>
                </div>

                <div v-if="localBlobUrl" class="overflow-hidden rounded-xl border max-h-32" style="border-color: var(--hl-border);">
                  <img :src="localBlobUrl" :alt="L('已上传本地壁纸预览', 'Uploaded local wallpaper preview')" class="h-32 w-full object-cover" />
                </div>
                <p v-if="uploadError" class="text-xs text-rose-400">{{ uploadError }}</p>
              </div>
            </div>

            <!-- 公共视觉调节（当启用壁纸时） -->
            <div v-if="wallpaper.mode !== 'none'" class="hl-card-subtle p-3.5 grid grid-cols-1 gap-3.5">
              <div>
                <div class="mb-1.5 flex items-center justify-between text-xs">
                  <label for="wp-blur-range" style="color: var(--hl-text-secondary);">{{ L('背景模糊度', 'Backdrop Blur') }}</label>
                  <span class="font-mono tabular-nums font-medium" style="color: var(--brand-accent);">{{ wallpaper.blur }}px</span>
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
                  <label for="wp-dim-range" style="color: var(--hl-text-secondary);">{{ L('壁纸遮罩强度（提升对比度）', 'Wallpaper Overlay') }}</label>
                  <span class="font-mono tabular-nums font-medium" style="color: var(--brand-accent);">{{ wallpaper.dim }}%</span>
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
        </div>
      </div>
    </div>
  </dialog>
</template>
