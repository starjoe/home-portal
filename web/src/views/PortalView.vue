<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch, watchEffect } from 'vue'
import { RouterLink } from 'vue-router'
import {
  Search, Settings, LogIn, LogOut, Wifi, Globe, RefreshCw,
  Palette, LayoutGrid, Rows3, Monitor, Check, Image as ImageIcon,
  Plus, SlidersHorizontal, Download, Upload, RotateCcw, Cloud, HardDrive,
  ChevronLeft, ChevronRight
} from 'lucide-vue-next'
import { api, type BingWallpaperItem, type PortalService } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import { confirmAction } from '@/composables/useConfirm'
import ServiceCard from '@/components/ServiceCard.vue'
import BookmarkCard from '@/components/BookmarkCard.vue'
import BookmarkModal from '@/components/BookmarkModal.vue'
import PortalSearchBar from '@/components/PortalSearchBar.vue'
import WallpaperLayer from '@/components/WallpaperLayer.vue'
import WallpaperModal from '@/components/WallpaperModal.vue'
import LanguageToggle from '@/components/LanguageToggle.vue'
import { withViewTransition } from '@/utils/modernWeb'
import { L, displaySiteTitle, displayGroupName } from '@/i18n'
import {
  PORTAL_THEMES,
  computeCardDensity,
  computeGridClass,
  getThemeById,
  getThemeLabel,
  getThemeSubtitle,
  loadPortalPrefs,
  savePortalPrefs,
  type PortalColumnSetting,
  type PortalViewMode,
} from '@/utils/portalTheme'
import {
  BUILTIN_SEARCH_ENGINES,
  clearLocalWallpaperBlob,
  createBookmarkId,
  createDefaultBookmarks,
  displayBookmarkGroup,
  exportPortalNavJson,
  loadLocalWallpaperBlob,
  loadPortalNavState,
  parseImportedNavJson,
  sanitizePortalNavState,
  saveLocalWallpaperBlob,
  savePortalNavState,
  type NavBookmark,
  type PortalNavState,
  type SearchEngine,
  type WallpaperConfig,
} from '@/utils/portalNav'

const ALL_GROUP = '__ALL__'

const auth = useAuthStore()
const loading = ref(true)
const services = ref<PortalService[]>([])
const siteTitle = ref('家庭网络门户')
const keyword = ref('')
const activeServiceGroup = ref(ALL_GROUP)
const activeBookmarkGroup = ref(ALL_GROUP)
const sectionScope = ref<'all' | 'services' | 'bookmarks'>('all')
const detectedIsLAN = ref(true)
const clientIP = ref('')
const popoverEl = ref<HTMLElement | null>(null)
const hasNativePopover = typeof HTMLElement !== 'undefined' && Object.hasOwn(HTMLElement.prototype, 'popover')

const savedMode = localStorage.getItem('homelab_network_mode') as 'auto' | 'lan' | 'wan' | null
const networkMode = ref<'auto' | 'lan' | 'wan'>(savedMode || 'auto')

const prefs = reactive(loadPortalPrefs())
const navState = reactive<PortalNavState>(loadPortalNavState())

// 本地壁纸 ObjectURL（来自 IndexedDB）
const localBlobUrl = ref('')
const wallpaperModalOpen = ref(false)
const bingItems = ref<BingWallpaperItem[]>([])

// 网址添加/编辑与管理状态
const bookmarkModalOpen = ref(false)
const editingBookmark = ref<NavBookmark | null>(null)
const manageBookmarks = ref(false)
const importFileEl = ref<HTMLInputElement | null>(null)
const navNotice = ref('')

// 云同步状态
const cloudSyncState = ref<'local' | 'syncing' | 'synced' | 'error'>('local')
let cloudReady = false
let applyingCloud = false
let syncTimer: ReturnType<typeof setTimeout> | undefined

watch(
  () => ({ ...prefs }),
  (val) => savePortalPrefs(val),
  { deep: true }
)

watch(
  navState,
  (val) => {
    const snapshot = sanitizePortalNavState(val)
    savePortalNavState(snapshot)
    if (!applyingCloud && cloudReady && auth.authenticated) {
      scheduleCloudSave(snapshot)
    }
  },
  { deep: true }
)

const activeTheme = computed(() => getThemeById(prefs.theme))
const gridClass = computed(() => computeGridClass(prefs.columns, prefs.viewMode))
const cardDensity = computed(() => computeCardDensity(prefs.columns, prefs.viewMode))
const hasWallpaper = computed(() => navState.wallpaper.mode !== 'none')

const allEngines = computed<SearchEngine[]>(() => [
  ...BUILTIN_SEARCH_ENGINES,
  ...navState.customEngines,
])

watchEffect(() => {
  if (typeof document === 'undefined') return
  document.documentElement.dataset.colorScheme = activeTheme.value.isDark ? 'dark' : 'light'
})

onBeforeUnmount(() => {
  if (typeof document !== 'undefined') {
    document.documentElement.dataset.colorScheme = 'dark'
  }
  if (localBlobUrl.value) {
    URL.revokeObjectURL(localBlobUrl.value)
  }
  if (syncTimer) clearTimeout(syncTimer)
})

function showNotice(msg: string) {
  navNotice.value = msg
  setTimeout(() => {
    if (navNotice.value === msg) navNotice.value = ''
  }, 2600)
}

function scheduleCloudSave(snapshot: PortalNavState) {
  if (syncTimer) clearTimeout(syncTimer)
  cloudSyncState.value = 'syncing'
  syncTimer = setTimeout(async () => {
    try {
      const payload = {
        ...snapshot,
        wallpaper: {
          ...snapshot.wallpaper,
          mode: snapshot.wallpaper.mode === 'local' ? 'none' : snapshot.wallpaper.mode,
          hasLocalBlob: false,
        },
      }
      await api.savePortalPrefs(payload)
      cloudSyncState.value = 'synced'
    } catch {
      cloudSyncState.value = 'error'
    }
  }, 600)
}

async function syncWithCloudIfNeeded() {
  if (!auth.authenticated) {
    cloudReady = false
    cloudSyncState.value = 'local'
    return
  }
  cloudSyncState.value = 'syncing'
  try {
    const res = await api.getPortalPrefs()
    if (res.has_data && res.data) {
      const parsed = sanitizePortalNavState(res.data)
      applyingCloud = true
      const keepLocalWallpaper =
        navState.wallpaper.mode === 'local' && Boolean(localBlobUrl.value)
      navState.bookmarks = parsed.bookmarks
      navState.customEngines = parsed.customEngines
      navState.activeEngineId = parsed.activeEngineId
      navState.showClock = parsed.showClock
      if (keepLocalWallpaper) {
        navState.wallpaper = {
          ...parsed.wallpaper,
          mode: 'local',
          hasLocalBlob: true,
        }
      } else {
        navState.wallpaper =
          parsed.wallpaper.mode === 'local' && !localBlobUrl.value
            ? { ...parsed.wallpaper, mode: 'none', hasLocalBlob: false }
            : parsed.wallpaper
      }
      applyingCloud = false
      cloudSyncState.value = 'synced'
    } else {
      const snapshot = sanitizePortalNavState(navState)
      await api.savePortalPrefs({
        ...snapshot,
        wallpaper: {
          ...snapshot.wallpaper,
          mode: snapshot.wallpaper.mode === 'local' ? 'none' : snapshot.wallpaper.mode,
          hasLocalBlob: false,
        },
      })
      cloudSyncState.value = 'synced'
    }
    cloudReady = true
  } catch {
    cloudReady = true
    cloudSyncState.value = 'error'
  }
}

function toggleAppearancePopoverFallback() {
  if (hasNativePopover || !popoverEl.value) return
  popoverEl.value.classList.toggle(':popover-open')
}

function hideAppearancePopoverFallback() {
  if (hasNativePopover || !popoverEl.value) return
  popoverEl.value.classList.remove(':popover-open')
}

function setNetworkMode(mode: 'auto' | 'lan' | 'wan') {
  networkMode.value = mode
  localStorage.setItem('homelab_network_mode', mode)
}

function setActiveServiceGroup(group: string) {
  withViewTransition(() => {
    activeServiceGroup.value = group
  })
}

function setActiveBookmarkGroup(group: string) {
  withViewTransition(() => {
    activeBookmarkGroup.value = group
  })
}

function setTheme(themeId: string) {
  withViewTransition(() => {
    prefs.theme = themeId
  })
}

function setViewMode(mode: PortalViewMode) {
  withViewTransition(() => {
    prefs.viewMode = mode
  })
}

const serviceGroups = computed(() => {
  const set = new Set<string>([ALL_GROUP])
  for (const s of services.value) {
    if (s.group_name) set.add(s.group_name)
  }
  return Array.from(set)
})

const filteredServices = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  return services.value.filter((s) => {
    if (activeServiceGroup.value !== ALL_GROUP && s.group_name !== activeServiceGroup.value) return false
    if (!kw) return true
    return (
      s.name.toLowerCase().includes(kw) ||
      s.description.toLowerCase().includes(kw) ||
      s.group_name.toLowerCase().includes(kw)
    )
  })
})

const bookmarkGroups = computed(() => {
  const set = new Set<string>([ALL_GROUP])
  for (const bm of navState.bookmarks) {
    if (bm.group) set.add(bm.group)
  }
  return Array.from(set)
})

const editableBookmarkGroups = computed(() =>
  bookmarkGroups.value.filter((g) => g !== ALL_GROUP)
)

const filteredBookmarks = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  return navState.bookmarks.filter((bm) => {
    if (activeBookmarkGroup.value !== ALL_GROUP && bm.group !== activeBookmarkGroup.value) return false
    if (!kw) return true
    return (
      bm.name.toLowerCase().includes(kw) ||
      bm.url.toLowerCase().includes(kw) ||
      bm.description.toLowerCase().includes(kw) ||
      bm.group.toLowerCase().includes(kw)
    )
  })
})

const onlineCount = computed(() => services.value.filter((s) => s.health_status === 'online').length)

const viewModeOptions = computed<{ key: PortalViewMode; label: string; icon: any }[]>(() => [
  { key: 'compact', label: L('紧凑图标', 'Compact'), icon: LayoutGrid },
  { key: 'standard', label: L('标准卡片', 'Cards'), icon: Rows3 },
  { key: 'preview', label: L('页面预览', 'Preview'), icon: Monitor },
])

const columnOptions = computed<{ value: PortalColumnSetting; label: string }[]>(() => [
  { value: 0, label: L('自动', 'Auto') },
  { value: 2, label: L('2列', '2 Cols') },
  { value: 3, label: L('3列', '3 Cols') },
  { value: 4, label: L('4列', '4 Cols') },
  { value: 5, label: L('5列', '5 Cols') },
  { value: 6, label: L('6列', '6 Cols') },
])

const densityHint = computed(() => {
  if (cardDensity.value === 'lg') return L('大号舒展布局', 'Spacious layout')
  if (cardDensity.value === 'sm') return L('高密度紧凑自适应', 'High-density compact')
  return L('均衡标准布局', 'Balanced layout')
})

// 网址增删改与排序
function openAddBookmark() {
  editingBookmark.value = null
  bookmarkModalOpen.value = true
}

function openEditBookmark(bm: NavBookmark) {
  editingBookmark.value = bm
  bookmarkModalOpen.value = true
}

function handleSaveBookmark(payload: {
  id?: string
  name: string
  url: string
  group: string
  description: string
  icon?: string
}) {
  if (payload.id) {
    const idx = navState.bookmarks.findIndex((b) => b.id === payload.id)
    if (idx !== -1) {
      navState.bookmarks[idx] = {
        ...navState.bookmarks[idx],
        name: payload.name,
        url: payload.url,
        group: payload.group,
        description: payload.description,
        icon: payload.icon,
      }
      showNotice(L(`已更新「${payload.name}」`, `Updated "${payload.name}"`))
    }
  } else {
    navState.bookmarks.push({
      id: createBookmarkId(),
      name: payload.name,
      url: payload.url,
      group: payload.group,
      description: payload.description,
      icon: payload.icon,
      createdAt: Date.now(),
    })
    showNotice(L(`已添加「${payload.name}」`, `Added "${payload.name}"`))
  }
  bookmarkModalOpen.value = false
}

async function handleDeleteBookmark(bm: NavBookmark) {
  const ok = await confirmAction({
    title: L('删除导航网址', 'Delete Bookmark'),
    message: L(`确定从导航页移除「${bm.name}」(${bm.url}) 吗？`, `Remove "${bm.name}" (${bm.url}) from bookmarks?`),
    confirmText: L('确认删除', 'Delete'),
    danger: true,
  })
  if (!ok) return
  navState.bookmarks = navState.bookmarks.filter((b) => b.id !== bm.id)
  if (!bookmarkGroups.value.includes(activeBookmarkGroup.value)) {
    activeBookmarkGroup.value = ALL_GROUP
  }
  showNotice(L(`已移除「${bm.name}」`, `Removed "${bm.name}"`))
}

function moveBookmark(bm: NavBookmark, delta: -1 | 1) {
  const idx = navState.bookmarks.findIndex((b) => b.id === bm.id)
  const targetIdx = idx + delta
  if (idx < 0 || targetIdx < 0 || targetIdx >= navState.bookmarks.length) return
  const arr = [...navState.bookmarks]
  const [item] = arr.splice(idx, 1)
  arr.splice(targetIdx, 0, item)
  navState.bookmarks = arr
}

async function resetDefaultBookmarks() {
  const ok = await confirmAction({
    title: L('恢复默认推荐网址', 'Restore Default Bookmarks'),
    message: L('将把默认常用网站补充回导航列表（不会删除您已自定义的其他网址）。是否继续？', 'Add default recommended links back to your list without removing custom bookmarks?'),
    confirmText: L('确认恢复', 'Restore'),
    danger: false,
  })
  if (!ok) return
  const existingUrls = new Set(navState.bookmarks.map((b) => b.url))
  const defaults = createDefaultBookmarks().filter((b) => !existingUrls.has(b.url))
  navState.bookmarks = [...navState.bookmarks, ...defaults]
  showNotice(L(`已补充 ${defaults.length} 个默认推荐网址`, `Restored ${defaults.length} default bookmarks`))
}

function handleExportNav() {
  const content = exportPortalNavJson(navState)
  const blob = new Blob([content], { type: 'application/json;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `homelab-nav-${new Date().toISOString().slice(0, 10)}.json`
  a.click()
  URL.revokeObjectURL(url)
  showNotice(L('已导出导航配置 JSON', 'Exported navigation config JSON'))
}

function triggerImportNav() {
  importFileEl.value?.click()
}

async function handleImportNavFile(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  try {
    const text = await file.text()
    const imported = parseImportedNavJson(text)
    if (!imported) {
      showNotice(L('导入失败：JSON 格式无效', 'Import failed: invalid JSON format'))
      return
    }
    const ok = await confirmAction({
      title: L('导入导航配置', 'Import Navigation Config'),
      message: L(`解析成功：共包含 ${imported.bookmarks.length} 个网址和 ${imported.customEngines.length} 个自定义搜索引擎。导入将替换当前网址与自定义引擎列表，是否继续？`, `Parsed ${imported.bookmarks.length} bookmarks and ${imported.customEngines.length} custom search engines. This will replace your current bookmarks and custom engines. Continue?`),
      confirmText: L('确认导入', 'Import'),
      danger: false,
    })
    if (!ok) return
    navState.bookmarks = imported.bookmarks
    navState.customEngines = imported.customEngines
    navState.activeEngineId = imported.activeEngineId
    activeBookmarkGroup.value = ALL_GROUP
    showNotice(L('已导入导航配置', 'Imported navigation config'))
  } catch {
    showNotice(L('读取导入文件失败', 'Failed to read import file'))
  }
}

// 搜索引擎管理
function handleAddEngine(engine: SearchEngine) {
  navState.customEngines.push(engine)
  navState.activeEngineId = engine.id
  showNotice(L(`已添加搜索引擎「${engine.name}」`, `Added search engine "${engine.name}"`))
}

function handleDeleteEngine(id: string) {
  navState.customEngines = navState.customEngines.filter((e) => e.id !== id)
  if (navState.activeEngineId === id) {
    navState.activeEngineId = 'bing'
  }
}

// 壁纸控制
function updateWallpaper(next: WallpaperConfig) {
  navState.wallpaper = next
  if (next.mode === 'bing' && bingItems.value.length === 0) {
    void loadBingWallpaperMeta()
  }
}

async function handleUploadLocalWallpaper(file: File) {
  await saveLocalWallpaperBlob(file)
  if (localBlobUrl.value) {
    URL.revokeObjectURL(localBlobUrl.value)
  }
  localBlobUrl.value = URL.createObjectURL(file)
  navState.wallpaper = {
    ...navState.wallpaper,
    mode: 'local',
    hasLocalBlob: true,
  }
  showNotice(L('已应用本地壁纸', 'Applied local wallpaper'))
}

async function handleClearLocalWallpaper() {
  await clearLocalWallpaperBlob()
  if (localBlobUrl.value) {
    URL.revokeObjectURL(localBlobUrl.value)
    localBlobUrl.value = ''
  }
  navState.wallpaper = {
    ...navState.wallpaper,
    mode: navState.wallpaper.mode === 'local' ? 'none' : navState.wallpaper.mode,
    hasLocalBlob: false,
  }
  showNotice(L('已清除本地壁纸', 'Cleared local wallpaper'))
}

async function loadBingWallpaperMeta() {
  try {
    const res = await api.portalBingWallpapers()
    bingItems.value = res.items || []
  } catch {
    // ignore
  }
}

const currentBingItem = computed(() => {
  if (navState.wallpaper.mode !== 'bing') return null
  return bingItems.value.find((item) => item.idx === navState.wallpaper.bingIdx) || null
})

function stepBingWallpaper(delta: -1 | 1) {
  const maxIdx = Math.max(0, bingItems.value.length - 1 || 7)
  const next = Math.min(maxIdx, Math.max(0, navState.wallpaper.bingIdx + delta))
  navState.wallpaper.bingIdx = next
}

async function loadAll() {
  loading.value = true
  try {
    const [portalRes, probeRes] = await Promise.all([
      api.portalServices(),
      api.lanProbe().catch(() => ({ ok: false, is_lan: true, client_ip: '' })),
    ])
    services.value = portalRes.services || []
    siteTitle.value = portalRes.site_title || auth.siteTitle
    detectedIsLAN.value = probeRes.is_lan
    clientIP.value = probeRes.client_ip
    if (services.value.length === 0) {
      sectionScope.value = 'all'
    }
  } finally {
    loading.value = false
  }
}

async function handleLogout() {
  await auth.logout()
  cloudReady = false
  cloudSyncState.value = 'local'
  await loadAll()
}

onMounted(async () => {
  const blob = await loadLocalWallpaperBlob()
  if (blob) {
    localBlobUrl.value = URL.createObjectURL(blob)
  } else if (navState.wallpaper.mode === 'local') {
    navState.wallpaper.mode = 'none'
    navState.wallpaper.hasLocalBlob = false
  }

  if (navState.wallpaper.mode === 'bing') {
    void loadBingWallpaperMeta()
  }

  await Promise.all([loadAll(), syncWithCloudIfNeeded()])
})

const showServiceSection = computed(
  () => services.value.length > 0 && (sectionScope.value === 'all' || sectionScope.value === 'services')
)
const showBookmarkSection = computed(
  () => services.value.length === 0 || sectionScope.value === 'all' || sectionScope.value === 'bookmarks'
)
</script>

<template>
  <!-- 固定主题底板与高清壁纸层 -->
  <div :class="['fixed inset-0 -z-20 transition-colors duration-300', activeTheme.pageBg]" aria-hidden="true" />
  <WallpaperLayer
    :wallpaper="navState.wallpaper"
    :local-blob-url="localBlobUrl"
    :is-dark="activeTheme.isDark"
  />

  <div :class="['relative min-h-screen transition-colors duration-300', activeTheme.textPrimary]">
    <a href="#portal-main" class="skip-link">{{ L('跳至主页内容', 'Skip to main content') }}</a>

    <!-- 顶部导航栏 -->
    <header :class="['sticky top-0 z-30 border-b backdrop-blur-md transition-colors', activeTheme.headerBg]">
      <div class="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-3.5 sm:px-6">
        <div class="flex items-center gap-3">
          <div class="flex h-10 w-10 items-center justify-center rounded-2xl bg-gradient-to-br from-sky-500 to-indigo-600 text-white font-bold shadow-lg shadow-sky-500/20">
            HL
          </div>
          <div>
            <h1 :class="['text-base font-bold tracking-tight', activeTheme.textPrimary]">{{ displaySiteTitle(siteTitle) }}</h1>
            <div :class="['flex items-center gap-2 text-xs', activeTheme.textSecondary]">
              <span class="inline-flex items-center gap-1">
                <Wifi v-if="detectedIsLAN" class="h-3 w-3 text-emerald-400" aria-hidden="true" />
                <Globe v-else class="h-3 w-3 text-sky-400" aria-hidden="true" />
                {{ detectedIsLAN ? L('当前局域网接入', 'LAN Access') : L('当前公网接入', 'WAN Access') }}
              </span>
              <span v-if="clientIP" :class="['hidden sm:inline', activeTheme.textMuted]">({{ clientIP }})</span>
              <span v-if="services.length > 0">· {{ onlineCount }}/{{ services.length }} {{ L('在线', 'Online') }}</span>
              <span v-else>· {{ navState.bookmarks.length }} {{ L('个导航网址', 'bookmarks') }}</span>
            </div>
          </div>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <!-- 内外网路由切换（仅存在家庭服务时展示） -->
          <div
            v-if="services.length > 0"
            role="group"
            :aria-label="L('访问线路模式', 'Network route mode')"
            :class="['inline-flex rounded-xl border p-0.5 text-xs', activeTheme.cardBg]"
          >
            <button
              v-for="opt in [
                { key: 'auto', label: L('自动', 'Auto') },
                { key: 'lan', label: L('强制内网', 'Force LAN') },
                { key: 'wan', label: L('强制外网', 'Force WAN') }
              ]"
              :key="opt.key"
              type="button"
              :aria-pressed="networkMode === opt.key"
              @click="setNetworkMode(opt.key as any)"
              :class="[
                'rounded-lg px-2.5 py-1.5 font-medium transition',
                networkMode === opt.key ? 'bg-sky-500 text-white shadow' : activeTheme.textSecondary
              ]"
            >
              {{ opt.label }}
            </button>
          </div>

          <!-- 壁纸设置按钮 -->
          <button
            type="button"
            @click="wallpaperModalOpen = true"
            :class="['inline-flex items-center gap-1.5 rounded-xl border px-3 py-2 text-xs font-medium transition', activeTheme.subtleBtn]"
            :title="L('设置背景壁纸', 'Configure background wallpaper')"
          >
            <ImageIcon class="h-3.5 w-3.5 text-sky-400" aria-hidden="true" />
            <span>{{ L('壁纸', 'Wallpaper') }}</span>
          </button>

          <!-- 原生 Popover：主题与布局定制 -->
          <button
            type="button"
            popovertarget="portal-appearance-popover"
            @click="toggleAppearancePopoverFallback"
            :class="['inline-flex items-center gap-1.5 rounded-xl border px-3 py-2 text-xs font-medium transition', activeTheme.subtleBtn]"
          >
            <Palette class="h-3.5 w-3.5 text-sky-400" aria-hidden="true" />
            <span>{{ L('主题与布局', 'Theme & Layout') }}</span>
          </button>

          <div
            id="portal-appearance-popover"
            ref="popoverEl"
            popover="auto"
            :aria-label="L('引导页外观定制', 'Portal Appearance')"
            :class="['mwg-popover w-80 sm:w-96 rounded-2xl border p-4 space-y-4', activeTheme.panelBg]"
          >
            <div class="flex items-center justify-between">
              <span :class="['text-xs font-semibold', activeTheme.textPrimary]">{{ L('引导页外观定制', 'Portal Appearance') }}</span>
              <button
                type="button"
                popovertarget="portal-appearance-popover"
                popovertargetaction="hide"
                @click="hideAppearancePopoverFallback"
                :class="['text-xs hover:underline', activeTheme.textMuted]"
              >
                {{ L('收起', 'Close') }}
              </button>
            </div>

            <!-- 主题网格 -->
            <div>
              <div :class="['mb-2 text-[11px] font-medium', activeTheme.textSecondary]">{{ L('选择主题风格', 'Theme Style') }}</div>
              <div class="grid grid-cols-2 gap-2">
                <button
                  v-for="t in PORTAL_THEMES"
                  :key="t.id"
                  type="button"
                  :aria-pressed="prefs.theme === t.id"
                  @click="setTheme(t.id)"
                  :class="[
                    'flex items-center justify-between rounded-xl border p-2 text-left transition',
                    prefs.theme === t.id ? activeTheme.pillActive : activeTheme.pillIdle
                  ]"
                >
                  <div class="flex items-center gap-2 min-w-0">
                    <span
                      class="h-5 w-5 shrink-0 rounded-full border border-white/20"
                      :style="{ background: `linear-gradient(135deg, ${t.swatch[0]} 0%, ${t.swatch[1]} 55%, ${t.swatch[2]} 100%)` }"
                    />
                    <div class="min-w-0">
                      <div class="truncate text-xs font-medium">{{ getThemeLabel(t) }}</div>
                      <div class="truncate text-[10px] opacity-70">{{ getThemeSubtitle(t) }}</div>
                    </div>
                  </div>
                  <Check v-if="prefs.theme === t.id" class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                </button>
              </div>
            </div>

            <!-- 卡片展示样式 -->
            <div>
              <div :class="['mb-2 text-[11px] font-medium', activeTheme.textSecondary]">{{ L('卡片显示样式', 'Card Style') }}</div>
              <div class="grid grid-cols-3 gap-1.5">
                <button
                  v-for="vm in viewModeOptions"
                  :key="vm.key"
                  type="button"
                  :aria-pressed="prefs.viewMode === vm.key"
                  @click="setViewMode(vm.key)"
                  :class="[
                    'flex items-center justify-center gap-1.5 rounded-xl border py-2 text-xs font-medium transition',
                    prefs.viewMode === vm.key ? activeTheme.pillActive : activeTheme.pillIdle
                  ]"
                >
                  <component :is="vm.icon" class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ vm.label }}</span>
                </button>
              </div>
            </div>

            <!-- 每行列数 + 自适应密度提示 -->
            <div>
              <div class="mb-2 flex items-center justify-between text-[11px]">
                <span :class="activeTheme.textSecondary">{{ L('每行显示列数', 'Columns per Row') }}</span>
                <span class="text-sky-400">{{ densityHint }}</span>
              </div>
              <div class="grid grid-cols-6 gap-1">
                <button
                  v-for="col in columnOptions"
                  :key="col.value"
                  type="button"
                  :aria-pressed="prefs.columns === col.value"
                  @click="prefs.columns = col.value"
                  :class="[
                    'rounded-lg border py-1.5 text-xs font-medium transition',
                    prefs.columns === col.value ? activeTheme.pillActive : activeTheme.pillIdle
                  ]"
                >
                  {{ col.label }}
                </button>
              </div>
            </div>

            <div class="space-y-2">
              <label class="flex items-center justify-between rounded-xl border px-3 py-2 text-xs" :class="activeTheme.divider">
                <span :class="activeTheme.textSecondary">{{ L('显示顶部时间与日期', 'Show clock & date') }}</span>
                <input v-model="navState.showClock" type="checkbox" class="rounded border-slate-600 text-sky-500" />
              </label>

              <label v-if="prefs.viewMode === 'preview'" class="flex items-center justify-between rounded-xl border px-3 py-2 text-xs" :class="activeTheme.divider">
                <span :class="activeTheme.textSecondary">{{ L('允许实时网页嵌入 (iframe)', 'Allow live iframe previews') }}</span>
                <input v-model="prefs.enableLiveIframe" type="checkbox" class="rounded border-slate-600 text-sky-500" />
              </label>
            </div>
          </div>

          <button
            v-if="services.length > 0 || auth.authenticated"
            type="button"
            @click="loadAll"
            :class="['rounded-xl border p-2 transition', activeTheme.subtleBtn]"
            :aria-label="L('刷新服务状态', 'Refresh services')"
            :title="L('刷新状态', 'Refresh')"
          >
            <RefreshCw :class="['h-4 w-4', loading ? 'animate-spin' : '']" aria-hidden="true" />
          </button>

          <LanguageToggle variant="adaptive" compact />

          <RouterLink
            v-if="auth.isAdmin && auth.isLAN"
            to="/admin/dashboard"
            :class="['inline-flex items-center gap-1.5 rounded-xl border px-3 py-2 text-xs font-medium transition', activeTheme.subtleBtn]"
          >
            <Settings class="h-3.5 w-3.5 text-sky-400" aria-hidden="true" />
            <span>{{ L('管理后台', 'Admin') }}</span>
          </RouterLink>

          <RouterLink
            v-if="!auth.authenticated"
            to="/login"
            class="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-medium text-white hover:bg-sky-400 transition"
          >
            <LogIn class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ L('登录', 'Sign In') }}</span>
          </RouterLink>
          <button
            v-else
            type="button"
            @click="handleLogout"
            :class="['inline-flex items-center gap-1.5 rounded-xl border px-3 py-2 text-xs transition', activeTheme.subtleBtn]"
          >
            <LogOut class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ auth.user?.username }} · {{ L('退出', 'Sign Out') }}</span>
          </button>
        </div>
      </div>
    </header>

    <!-- 主内容区 -->
    <main id="portal-main" tabindex="-1" class="mx-auto max-w-7xl px-4 py-6 sm:px-6 focus:outline-none space-y-7">
      <!-- 全能搜索引擎与时间栏 -->
      <PortalSearchBar
        :theme="activeTheme"
        :engines="allEngines"
        v-model:active-engine-id="navState.activeEngineId"
        v-model:local-keyword="keyword"
        :services="services"
        :bookmarks="navState.bookmarks"
        :show-clock="navState.showClock"
        :has-wallpaper="hasWallpaper"
        :network-mode="networkMode"
        :detected-is-l-a-n="detectedIsLAN"
        @add-engine="handleAddEngine"
        @delete-engine="handleDeleteEngine"
      />

      <!-- 操作提示横幅 -->
      <div
        v-if="navNotice"
        role="status"
        class="mx-auto max-w-xl rounded-xl border border-sky-500/40 bg-sky-500/15 px-4 py-2 text-center text-xs font-medium text-sky-300 backdrop-blur"
      >
        {{ navNotice }}
      </div>

      <!-- 范围切换（仅在有家庭服务时展示，方便隔离或并存浏览） -->
      <div v-if="services.length > 0" class="flex flex-wrap items-center justify-between gap-3">
        <div role="group" :aria-label="L('内容板块切换', 'Section scope')" :class="['inline-flex rounded-xl border p-0.5 text-xs', activeTheme.cardBg]">
          <button
            type="button"
            :aria-pressed="sectionScope === 'all'"
            @click="sectionScope = 'all'"
            :class="[
              'rounded-lg px-3 py-1.5 font-medium transition',
              sectionScope === 'all' ? 'bg-sky-500 text-white shadow' : activeTheme.textSecondary
            ]"
          >
            {{ L('全部', 'All') }}
          </button>
          <button
            type="button"
            :aria-pressed="sectionScope === 'services'"
            @click="sectionScope = 'services'"
            :class="[
              'rounded-lg px-3 py-1.5 font-medium transition',
              sectionScope === 'services' ? 'bg-sky-500 text-white shadow' : activeTheme.textSecondary
            ]"
          >
            {{ L('家庭服务', 'Services') }} ({{ services.length }})
          </button>
          <button
            type="button"
            :aria-pressed="sectionScope === 'bookmarks'"
            @click="sectionScope = 'bookmarks'"
            :class="[
              'rounded-lg px-3 py-1.5 font-medium transition',
              sectionScope === 'bookmarks' ? 'bg-sky-500 text-white shadow' : activeTheme.textSecondary
            ]"
          >
            {{ L('网址导航', 'Bookmarks') }} ({{ navState.bookmarks.length }})
          </button>
        </div>

        <div class="relative w-full sm:w-64">
          <label for="portal-local-filter" class="visually-hidden">{{ L('筛选服务或网址', 'Filter services or bookmarks') }}</label>
          <Search :class="['pointer-events-none absolute left-3 top-2.5 h-4 w-4', activeTheme.textMuted]" aria-hidden="true" />
          <input
            id="portal-local-filter"
            v-model="keyword"
            type="search"
            enterkeyhint="search"
            :class="['w-full rounded-xl border pl-9 pr-3 py-2 text-xs focus:outline-none', activeTheme.inputCls]"
            :placeholder="L('筛选页面服务或网址...', 'Filter services or bookmarks...')"
          />
        </div>
      </div>

      <!-- 家庭服务区块 -->
      <section v-if="showServiceSection" :aria-label="L('家庭内网与自建服务', 'Home Services')" class="space-y-4">
        <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div class="flex flex-wrap items-center gap-2">
            <h2 :class="['text-sm font-semibold mr-1', activeTheme.textPrimary, hasWallpaper ? 'portal-wallpaper-text-shadow' : '']">
              {{ L('家庭服务', 'Home Services') }}
            </h2>
            <div role="group" :aria-label="L('服务分组筛选', 'Filter service groups')" class="flex flex-wrap gap-1.5">
              <button
                v-for="g in serviceGroups"
                :key="g"
                type="button"
                :aria-pressed="activeServiceGroup === g"
                @click="setActiveServiceGroup(g)"
                :class="[
                  'rounded-xl px-3 py-1 text-xs font-medium transition border',
                  activeServiceGroup === g ? activeTheme.pillActive : activeTheme.pillIdle
                ]"
              >
                {{ g === ALL_GROUP ? L('全部', 'All') : displayGroupName(g) }}
              </button>
            </div>
          </div>
        </div>

        <div
          v-if="!loading && filteredServices.length === 0"
          :class="['rounded-2xl border border-dashed p-6 text-center text-xs', activeTheme.divider, activeTheme.textSecondary]"
        >
          {{ L('没有匹配当前筛选条件的服务卡片', 'No services match the current filter') }}
        </div>

        <div v-else :class="['grid gap-4 transition-all', gridClass]">
          <ServiceCard
            v-for="svc in filteredServices"
            :key="svc.id"
            :service="svc"
            :network-mode="networkMode"
            :detected-is-l-a-n="detectedIsLAN"
            :theme="activeTheme"
            :view-mode="prefs.viewMode"
            :density="cardDensity"
            :enable-live-iframe="prefs.enableLiveIframe"
          />
        </div>
      </section>

      <!-- 个人网址导航区块（未登录也直接可用） -->
      <section v-if="showBookmarkSection" :aria-label="L('常用网址导航', 'Bookmarks')" class="space-y-4">
        <div class="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
          <div class="flex flex-wrap items-center gap-2">
            <h2 :class="['text-sm font-semibold mr-1', activeTheme.textPrimary, hasWallpaper ? 'portal-wallpaper-text-shadow' : '']">
              {{ L('网址导航', 'Bookmarks') }}
            </h2>
            <div role="group" :aria-label="L('网址分组筛选', 'Filter bookmark groups')" class="flex flex-wrap gap-1.5">
              <button
                v-for="g in bookmarkGroups"
                :key="g"
                type="button"
                :aria-pressed="activeBookmarkGroup === g"
                @click="setActiveBookmarkGroup(g)"
                :class="[
                  'rounded-xl px-3 py-1 text-xs font-medium transition border',
                  activeBookmarkGroup === g ? activeTheme.pillActive : activeTheme.pillIdle
                ]"
              >
                {{ g === ALL_GROUP ? L('全部', 'All') : displayBookmarkGroup(g) }}
              </button>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <!-- 当不存在家庭服务时，在此处提供快捷页面筛选输入框 -->
            <div v-if="services.length === 0" class="relative w-full sm:w-52">
              <label for="portal-bookmark-filter" class="visually-hidden">{{ L('筛选网址名称或链接', 'Filter bookmarks') }}</label>
              <Search :class="['pointer-events-none absolute left-3 top-2.5 h-3.5 w-3.5', activeTheme.textMuted]" aria-hidden="true" />
              <input
                id="portal-bookmark-filter"
                v-model="keyword"
                type="search"
                enterkeyhint="search"
                :class="['w-full rounded-xl border pl-8 pr-3 py-1.5 text-xs focus:outline-none', activeTheme.inputCls]"
                :placeholder="L('筛选网址...', 'Filter bookmarks...')"
              />
            </div>

            <!-- 存储同步微标 -->
            <span
              :class="['inline-flex items-center gap-1 rounded-xl border px-2.5 py-1.5 text-[11px]', activeTheme.subtleBtn]"
              :title="auth.authenticated ? L('已启用账号云同步，并自动保存本地备份', 'Cloud sync enabled with local backup') : L('当前保存在本地浏览器，登录后可云同步到其他设备', 'Saved locally in browser; sign in to sync across devices')"
            >
              <Cloud v-if="auth.authenticated" class="h-3 w-3 text-emerald-400" aria-hidden="true" />
              <HardDrive v-else class="h-3 w-3 text-sky-400" aria-hidden="true" />
              <span>
                {{
                  !auth.authenticated
                    ? L('本地保存', 'Local')
                    : cloudSyncState === 'syncing'
                    ? L('同步中...', 'Syncing...')
                    : cloudSyncState === 'error'
                    ? L('本地保存(同步异常)', 'Local (Sync error)')
                    : L('已云同步', 'Synced')
                }}
              </span>
            </span>

            <button
              type="button"
              @click="openAddBookmark"
              class="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-3 py-1.5 text-xs font-medium text-white hover:bg-sky-400 transition shadow-sm"
            >
              <Plus class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('添加网址', 'Add Bookmark') }}</span>
            </button>

            <button
              type="button"
              :aria-pressed="manageBookmarks"
              @click="manageBookmarks = !manageBookmarks"
              :class="[
                'inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-medium transition',
                manageBookmarks ? activeTheme.pillActive : activeTheme.subtleBtn
              ]"
            >
              <SlidersHorizontal class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ manageBookmarks ? L('完成管理', 'Done') : L('管理', 'Manage') }}</span>
            </button>
          </div>
        </div>

        <!-- 管理模式工具条 -->
        <div
          v-if="manageBookmarks"
          :class="['flex flex-wrap items-center justify-between gap-2 rounded-2xl border px-4 py-2.5 text-xs', activeTheme.cardBg]"
        >
          <span :class="activeTheme.textSecondary">
            {{ L('已开启管理模式：可直接点击卡片右上角按钮调整顺序、编辑或删除网址', 'Manage mode enabled: reorder, edit, or delete bookmarks using card buttons') }}
          </span>
          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              @click="handleExportNav"
              :class="['inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 text-xs transition', activeTheme.subtleBtn]"
            >
              <Download class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('导出配置', 'Export') }}</span>
            </button>
            <button
              type="button"
              @click="triggerImportNav"
              :class="['inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 text-xs transition', activeTheme.subtleBtn]"
            >
              <Upload class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('导入配置', 'Import') }}</span>
            </button>
            <input
              ref="importFileEl"
              type="file"
              accept="application/json,.json"
              class="hidden"
              @change="handleImportNavFile"
            />
            <button
              type="button"
              @click="resetDefaultBookmarks"
              :class="['inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 text-xs transition', activeTheme.subtleBtn]"
            >
              <RotateCcw class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('恢复默认推荐', 'Restore Defaults') }}</span>
            </button>
          </div>
        </div>

        <!-- 网址空状态 -->
        <div
          v-if="filteredBookmarks.length === 0"
          :class="['rounded-3xl border border-dashed p-10 text-center space-y-3', activeTheme.cardBg]"
        >
          <p :class="['text-sm', activeTheme.textSecondary]">
            {{ navState.bookmarks.length === 0 ? L('暂无常用导航网址', 'No bookmarks yet') : L('当前筛选条件下没有匹配的网址', 'No bookmarks match the current filter') }}
          </p>
          <div class="flex flex-wrap justify-center gap-2">
            <button
              type="button"
              @click="openAddBookmark"
              class="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-medium text-white hover:bg-sky-400 transition"
            >
              <Plus class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('添加第一个网址', 'Add First Bookmark') }}</span>
            </button>
            <button
              v-if="navState.bookmarks.length === 0"
              type="button"
              @click="resetDefaultBookmarks"
              :class="['inline-flex items-center gap-1.5 rounded-xl border px-3.5 py-2 text-xs font-medium transition', activeTheme.subtleBtn]"
            >
              <RotateCcw class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('加载默认推荐网址', 'Load Recommended Links') }}</span>
            </button>
          </div>
        </div>

        <!-- 网址网格 -->
        <div v-else :class="['grid gap-4 transition-all', gridClass]">
          <BookmarkCard
            v-for="(bm, index) in filteredBookmarks"
            :key="bm.id"
            :bookmark="bm"
            :theme="activeTheme"
            :view-mode="prefs.viewMode"
            :density="cardDensity"
            :manage-mode="manageBookmarks"
            :can-move-up="index > 0 && activeBookmarkGroup === ALL_GROUP && !keyword.trim()"
            :can-move-down="index < filteredBookmarks.length - 1 && activeBookmarkGroup === ALL_GROUP && !keyword.trim()"
            @edit="openEditBookmark"
            @delete="handleDeleteBookmark"
            @move-up="moveBookmark($event, -1)"
            @move-down="moveBookmark($event, 1)"
          />
        </div>
      </section>

      <!-- 未登录态温和提示 -->
      <p
        v-if="!auth.authenticated && !loading && services.length === 0"
        :class="['pt-2 text-center text-xs', activeTheme.textMuted, hasWallpaper ? 'portal-wallpaper-text-shadow' : '']"
      >
        {{ L('当前为访客导航模式（数据保存在本机浏览器）；', 'Guest mode (saved locally in this browser); ') }}<RouterLink to="/login" class="text-sky-400 hover:underline">{{ L('登录账号', 'sign in') }}</RouterLink>{{ L(' 后可查看家庭内部服务并自动云同步个人导航。', ' to view private home services and sync your bookmarks.') }}
      </p>
    </main>

    <!-- 右下角必应每日壁纸信息浮标 -->
    <div
      v-if="navState.wallpaper.mode === 'bing' && bingItems.length > 0"
      :class="['fixed bottom-4 right-4 z-20 flex items-center gap-1.5 rounded-full border px-3 py-1.5 text-[11px] backdrop-blur-md shadow-lg', activeTheme.panelBg]"
    >
      <button
        type="button"
        @click="stepBingWallpaper(-1)"
        :disabled="navState.wallpaper.bingIdx <= 0"
        class="rounded-full p-0.5 hover:bg-white/10 disabled:opacity-35 transition"
        :aria-label="L('上一张必应壁纸', 'Previous Bing wallpaper')"
        :title="L('后一天', 'Newer')"
      >
        <ChevronLeft class="h-3.5 w-3.5" aria-hidden="true" />
      </button>
      <button
        type="button"
        @click="wallpaperModalOpen = true"
        class="max-w-44 truncate font-medium hover:text-sky-400 transition"
        :title="currentBingItem?.copyright || currentBingItem?.title"
      >
        {{ currentBingItem?.title || L('必应每日一图', 'Bing Daily') }}
      </button>
      <button
        type="button"
        @click="stepBingWallpaper(1)"
        :disabled="navState.wallpaper.bingIdx >= bingItems.length - 1"
        class="rounded-full p-0.5 hover:bg-white/10 disabled:opacity-35 transition"
        :aria-label="L('下一张必应壁纸', 'Next Bing wallpaper')"
        :title="L('前一天', 'Older')"
      >
        <ChevronRight class="h-3.5 w-3.5" aria-hidden="true" />
      </button>
    </div>

    <!-- 网址新增 / 编辑弹窗 -->
    <BookmarkModal
      :open="bookmarkModalOpen"
      :bookmark="editingBookmark"
      :existing-groups="editableBookmarkGroups"
      @close="bookmarkModalOpen = false"
      @save="handleSaveBookmark"
    />

    <!-- 壁纸设置弹窗 -->
    <WallpaperModal
      :open="wallpaperModalOpen"
      :wallpaper="navState.wallpaper"
      :local-blob-url="localBlobUrl"
      @close="wallpaperModalOpen = false"
      @update:wallpaper="updateWallpaper"
      @upload-local="handleUploadLocalWallpaper"
      @clear-local="handleClearLocalWallpaper"
    />
  </div>
</template>
