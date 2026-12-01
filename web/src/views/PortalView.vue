<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch, watchEffect } from 'vue'
import { RouterLink } from 'vue-router'
import {
  Settings, LogOut, RefreshCw, Palette,
  Plus, SlidersHorizontal, Download, Upload, RotateCcw, Cloud, HardDrive,
  ChevronLeft, ChevronRight, Menu, X
} from 'lucide-vue-next'
import { api, type BingWallpaperItem, type PortalIPInfo, type PortalService } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import { confirmAction } from '@/composables/useConfirm'
import ServiceCard from '@/components/ServiceCard.vue'
import BookmarkCard from '@/components/BookmarkCard.vue'
import BookmarkModal from '@/components/BookmarkModal.vue'
import PortalSearchBar from '@/components/PortalSearchBar.vue'
import PortalIPBadge from '@/components/PortalIPBadge.vue'
import WallpaperLayer from '@/components/WallpaperLayer.vue'
import AppearanceModal from '@/components/AppearanceModal.vue'
import LanguageToggle from '@/components/LanguageToggle.vue'
import { withViewTransition } from '@/utils/modernWeb'
import { L, displaySiteTitle, displayGroupName, locale } from '@/i18n'
import {
  computeCardDensity,
  computeGridClass,
  getThemeById,
  isPortalPrefsCustomized,
  loadPortalPrefs,
  markPortalPrefsCustomized,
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
  isPortalNavCustomized,
  loadLocalWallpaperBlob,
  loadPortalNavState,
  markPortalNavCustomized,
  parseImportedNavJson,
  sanitizeDefaultPortalConfig,
  sanitizePortalNavState,
  saveLocalWallpaperBlob,
  savePortalNavState,
  type DefaultPortalConfig,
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
const ipInfo = ref<PortalIPInfo | null>(null)
const ipLoading = ref(false)
const mobileMenuOpen = ref(false)
const adminDefaultConfig = ref<DefaultPortalConfig | null>(null)

const savedMode = localStorage.getItem('homelab_network_mode') as 'auto' | 'lan' | 'wan' | null
const networkMode = ref<'auto' | 'lan' | 'wan'>(savedMode || 'auto')

const prefs = reactive(loadPortalPrefs())
const navState = reactive<PortalNavState>(loadPortalNavState())

// 本地壁纸 ObjectURL（来自 IndexedDB）
const localBlobUrl = ref('')
const appearanceModalOpen = ref(false)
const appearanceInitialTab = ref<'theme' | 'wallpaper'>('theme')
const bingItems = ref<BingWallpaperItem[]>([])

// 网址添加/编辑与管理状态
const bookmarkModalOpen = ref(false)
const editingBookmark = ref<NavBookmark | null>(null)
const manageBookmarks = ref(false)
const importFileEl = ref<HTMLInputElement | null>(null)
const navNotice = ref('')

// 云同步与默认配置应用守卫状态
const cloudSyncState = ref<'local' | 'syncing' | 'synced' | 'error'>('local')
let cloudReady = false
let applyingCloud = false
let applyingDefault = false
let applyingDefaultPrefs = false
let syncTimer: ReturnType<typeof setTimeout> | undefined

watch(
  () => ({ ...prefs }),
  (val) => {
    if (!applyingDefaultPrefs) {
      markPortalPrefsCustomized(true)
    }
    savePortalPrefs(val)
  },
  { deep: true }
)

watch(
  navState,
  (val) => {
    const snapshot = sanitizePortalNavState(val)
    if (!applyingCloud && !applyingDefault) {
      markPortalNavCustomized(true)
      savePortalNavState(snapshot)
      if (cloudReady && auth.authenticated) {
        scheduleCloudSave(snapshot)
      }
    } else if (applyingCloud) {
      savePortalNavState(snapshot)
    }
  },
  { deep: true }
)

watch(locale, () => {
  void loadIPInfo(false)
})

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
  const root = document.documentElement
  const surfaceAlpha = Math.min(1, Math.max(0.15, prefs.surfaceOpacity / 100))
  const panelAlpha = Math.min(0.97, surfaceAlpha + 0.14)
  root.dataset.colorScheme = activeTheme.value.isDark ? 'dark' : 'light'
  root.style.setProperty('--brand-accent', activeTheme.value.accentHex)
  root.style.setProperty('--brand-accent-hover', activeTheme.value.accentHoverHex)
  root.style.setProperty('--portal-surface-rgb', activeTheme.value.surfaceRgb)
  root.style.setProperty('--portal-surface-hover-rgb', activeTheme.value.surfaceHoverRgb)
  root.style.setProperty('--portal-panel-rgb', activeTheme.value.panelRgb)
  root.style.setProperty('--portal-surface-alpha', String(surfaceAlpha))
  root.style.setProperty('--portal-panel-alpha', String(panelAlpha))
})

onBeforeUnmount(() => {
  if (typeof document !== 'undefined') {
    const root = document.documentElement
    root.classList.remove('portal-has-bottom-bar')
    root.dataset.colorScheme = 'dark'
    root.style.removeProperty('--brand-accent')
    root.style.removeProperty('--brand-accent-hover')
    root.style.removeProperty('--portal-surface-rgb')
    root.style.removeProperty('--portal-surface-hover-rgb')
    root.style.removeProperty('--portal-panel-rgb')
    root.style.removeProperty('--portal-surface-alpha')
    root.style.removeProperty('--portal-panel-alpha')
  }
  if (localBlobUrl.value) {
    URL.revokeObjectURL(localBlobUrl.value)
  }
  if (syncTimer) clearTimeout(syncTimer)
})

function openAppearance(tab: 'theme' | 'wallpaper' = 'theme') {
  appearanceInitialTab.value = tab
  appearanceModalOpen.value = true
}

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

async function applyDefaultConfigToState(cfg: DefaultPortalConfig) {
  applyingDefault = true
  navState.bookmarks = cfg.bookmarks.map((b) => ({ ...b }))
  navState.customEngines = cfg.customEngines.map((e) => ({ ...e }))
  navState.activeEngineId = cfg.activeEngineId
  navState.translateProvider = cfg.translateProvider
  navState.showClock = cfg.showClock
  const keepLocalWallpaper = navState.wallpaper.mode === 'local' && Boolean(localBlobUrl.value)
  if (!keepLocalWallpaper) {
    navState.wallpaper = { ...cfg.wallpaper }
    if (cfg.wallpaper.mode === 'bing' && bingItems.value.length === 0) {
      void loadBingWallpaperMeta()
    }
  }
  if (!isPortalPrefsCustomized() && cfg.appearance) {
    applyingDefaultPrefs = true
    prefs.theme = cfg.appearance.theme
    prefs.viewMode = cfg.appearance.viewMode
    prefs.columns = cfg.appearance.columns
    prefs.enableLiveIframe = cfg.appearance.enableLiveIframe
    prefs.surfaceOpacity = cfg.appearance.surfaceOpacity
  }
  await nextTick()
  applyingDefault = false
  applyingDefaultPrefs = false
}

async function applyAdminDefaultIfAppropriate() {
  const cfg = adminDefaultConfig.value
  if (!cfg) return
  if (!isPortalPrefsCustomized() && cfg.appearance) {
    applyingDefaultPrefs = true
    prefs.theme = cfg.appearance.theme
    prefs.viewMode = cfg.appearance.viewMode
    prefs.columns = cfg.appearance.columns
    prefs.enableLiveIframe = cfg.appearance.enableLiveIframe
    prefs.surfaceOpacity = cfg.appearance.surfaceOpacity
    await nextTick()
    applyingDefaultPrefs = false
  }
  if (!auth.authenticated && !isPortalNavCustomized()) {
    await applyDefaultConfigToState(cfg)
  }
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
      navState.translateProvider = parsed.translateProvider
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
      await nextTick()
      applyingCloud = false
      cloudSyncState.value = 'synced'
    } else {
      if (!isPortalNavCustomized() && adminDefaultConfig.value) {
        await applyDefaultConfigToState(adminDefaultConfig.value)
      }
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
    applyingCloud = false
    cloudReady = true
    cloudSyncState.value = 'error'
  }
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

function setColumns(cols: PortalColumnSetting) {
  prefs.columns = cols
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

const densityHint = computed(() => {
  if (cardDensity.value === 'lg') return L('大号舒展', 'Spacious')
  if (cardDensity.value === 'sm') return L('高密度紧凑', 'Compact')
  return L('均衡标准', 'Balanced')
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
  const sourceDefaults =
    adminDefaultConfig.value && adminDefaultConfig.value.bookmarks.length > 0
      ? adminDefaultConfig.value.bookmarks.map((b) => ({ ...b }))
      : createDefaultBookmarks()
  const defaults = sourceDefaults.filter((b) => !existingUrls.has(b.url))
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
    navState.translateProvider = imported.translateProvider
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

const currentBingImageUrl = computed(() => currentBingItem.value?.image_url || '')

function stepBingWallpaper(delta: -1 | 1) {
  const maxIdx = Math.max(0, bingItems.value.length - 1 || 14)
  const next = Math.min(maxIdx, Math.max(0, navState.wallpaper.bingIdx + delta))
  navState.wallpaper.bingIdx = next
}

const cloudSyncStateLabel = computed(() => {
  if (cloudSyncState.value === 'syncing') return L('同步中', 'Syncing')
  if (cloudSyncState.value === 'error') return L('同步异常', 'Sync error')
  return L('已云同步', 'Synced')
})

async function loadIPInfo(refresh = false) {
  ipLoading.value = true
  try {
    ipInfo.value = await api.portalIPInfo({ lang: locale.value, refresh })
  } catch {
    // 保持静默降级，不阻断门户使用
  } finally {
    ipLoading.value = false
  }
}

async function loadAll() {
  loading.value = true
  try {
    const [portalRes, probeRes, defaultNavRes] = await Promise.all([
      api.portalServices(),
      api.lanProbe().catch(() => ({ ok: false, is_lan: true, client_ip: '' })),
      api.getDefaultPortalNav().catch(() => null),
    ])
    services.value = portalRes.services || []
    siteTitle.value = portalRes.site_title || auth.siteTitle
    detectedIsLAN.value = probeRes.is_lan
    clientIP.value = probeRes.client_ip
    if (defaultNavRes?.has_data && defaultNavRes.data) {
      adminDefaultConfig.value = sanitizeDefaultPortalConfig(defaultNavRes.data)
    } else {
      adminDefaultConfig.value = null
    }
    await applyAdminDefaultIfAppropriate()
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
  if (typeof document !== 'undefined') {
    document.documentElement.classList.add('portal-has-bottom-bar')
  }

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

  void loadIPInfo(false)
  await loadAll()
  await syncWithCloudIfNeeded()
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
    :bing-image-url="currentBingImageUrl"
    :is-dark="activeTheme.isDark"
  />

  <div :class="['relative min-h-screen transition-colors duration-300', activeTheme.textPrimary]">
    <a href="#portal-main" class="skip-link">{{ L('跳至主页内容', 'Skip to main content') }}</a>
    <h1 class="visually-hidden">{{ displaySiteTitle(siteTitle) }}</h1>

    <!-- 轻盈右上角功能区（已移除左上角门户图标/标题与右上角登录按钮） -->
    <div class="mx-auto max-w-7xl px-4 pt-4 sm:px-6 sm:pt-5">
      <div class="flex items-center justify-end gap-1.5 sm:gap-2">
        <!-- 统一外观与壁纸入口 -->
        <button
          type="button"
          @click="openAppearance('theme')"
          :class="['inline-flex items-center gap-1.5 rounded-xl border px-2.5 sm:px-3 py-1.5 text-[13px] font-medium backdrop-blur-md transition-[background-color,border-color,color] duration-150 cursor-pointer', activeTheme.subtleBtn]"
          :title="L('外观与壁纸定制', 'Appearance & Wallpaper')"
        >
          <Palette :class="['h-3.5 w-3.5', activeTheme.accentText]" aria-hidden="true" />
          <span class="hidden sm:inline">{{ L('外观', 'Appearance') }}</span>
        </button>

        <div class="hidden sm:inline-flex">
          <LanguageToggle variant="adaptive" compact :btn-class="activeTheme.subtleBtn" />
        </div>

        <RouterLink
          v-if="auth.canAccessAdmin"
          to="/admin/dashboard"
          :class="['hidden sm:inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-[13px] font-medium backdrop-blur-md transition-[background-color,border-color,color] duration-150', activeTheme.subtleBtn]"
        >
          <Settings :class="['h-3.5 w-3.5', activeTheme.accentText]" aria-hidden="true" />
          <span>{{ L('控制台', 'Admin') }}</span>
        </RouterLink>

        <button
          v-if="auth.authenticated"
          type="button"
          @click="handleLogout"
          :class="['hidden sm:inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-[13px] font-medium backdrop-blur-md transition-[background-color,border-color,color] duration-150 cursor-pointer', activeTheme.subtleBtn]"
          :title="L('退出登录', 'Sign Out')"
        >
          <LogOut class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ auth.user?.username }}</span>
        </button>

        <!-- 移动端折叠更多按钮 -->
        <button
          type="button"
          :aria-expanded="mobileMenuOpen"
          :aria-label="mobileMenuOpen ? L('关闭菜单', 'Close menu') : L('更多操作', 'More actions')"
          @click="mobileMenuOpen = !mobileMenuOpen"
          :class="['inline-flex sm:hidden items-center justify-center rounded-xl border p-2 backdrop-blur-md transition-[background-color,border-color,color] duration-150 cursor-pointer', activeTheme.subtleBtn]"
        >
          <X v-if="mobileMenuOpen" class="h-4 w-4" aria-hidden="true" />
          <Menu v-else class="h-4 w-4" aria-hidden="true" />
        </button>
      </div>

      <!-- 移动端展开浮卡（仅收纳语言、控制台与退出） -->
      <div
        v-if="mobileMenuOpen"
        :class="['sm:hidden mt-3 flex flex-wrap items-center justify-between gap-2 rounded-2xl border p-3 backdrop-blur-xl', activeTheme.panelBg]"
      >
        <div class="flex flex-wrap items-center gap-2">
          <LanguageToggle variant="adaptive" compact :btn-class="activeTheme.subtleBtn" />
          <RouterLink
            v-if="auth.canAccessAdmin"
            to="/admin/dashboard"
            @click="mobileMenuOpen = false"
            :class="['inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-[13px] font-medium', activeTheme.subtleBtn]"
          >
            <Settings :class="['h-3.5 w-3.5', activeTheme.accentText]" aria-hidden="true" />
            <span>{{ L('控制台', 'Admin') }}</span>
          </RouterLink>
        </div>
        <button
          v-if="auth.authenticated"
          type="button"
          @click="handleLogout(); mobileMenuOpen = false"
          :class="['inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-[13px] font-medium', activeTheme.subtleBtn]"
        >
          <LogOut class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ L('退出', 'Sign Out') }} ({{ auth.user?.username }})</span>
        </button>
      </div>
    </div>

    <!-- 主内容区（预留固定底栏安全距离） -->
    <main id="portal-main" tabindex="-1" class="mx-auto max-w-7xl px-4 pt-6 pb-24 sm:px-6 sm:pt-10 sm:pb-20 focus:outline-none space-y-8">
      <!-- 放大版全能命令搜索与时钟 -->
      <PortalSearchBar
        :theme="activeTheme"
        :engines="allEngines"
        v-model:active-engine-id="navState.activeEngineId"
        :translate-provider="navState.translateProvider"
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

      <!-- 当前 IP 地址与网络归属地微标 -->
      <PortalIPBadge
        :theme="activeTheme"
        :has-wallpaper="hasWallpaper"
        :ip-info="ipInfo"
        :loading="ipLoading"
        @refresh="loadIPInfo(true)"
      />

      <!-- 操作提示横幅 -->
      <div
        v-if="navNotice"
        role="status"
        :class="['mx-auto max-w-md rounded-xl border px-4 py-2 text-center text-[13px] font-medium backdrop-blur-md', activeTheme.accentSoft]"
      >
        {{ navNotice }}
      </div>

      <!-- 范围切换栏（存在家庭服务时展示，筛选统一由顶部搜索框负责） -->
      <div v-if="services.length > 0" class="flex flex-wrap items-center justify-between gap-3">
        <div role="group" :aria-label="L('内容板块切换', 'Section scope')" :class="['inline-flex items-center rounded-xl border p-0.5 text-[13px]', activeTheme.segmentedBg]">
          <button
            type="button"
            :aria-pressed="sectionScope === 'all'"
            @click="sectionScope = 'all'"
            :class="[
              'rounded-[9px] px-3 py-1.5 font-medium transition-[background-color,color] duration-150 cursor-pointer',
              sectionScope === 'all' ? activeTheme.segmentedActive : activeTheme.textSecondary
            ]"
          >
            {{ L('全部', 'All') }}
          </button>
          <button
            type="button"
            :aria-pressed="sectionScope === 'services'"
            @click="sectionScope = 'services'"
            :class="[
              'rounded-[9px] px-3 py-1.5 font-medium tabular-nums transition-[background-color,color] duration-150 cursor-pointer',
              sectionScope === 'services' ? activeTheme.segmentedActive : activeTheme.textSecondary
            ]"
          >
            {{ L('家庭服务', 'Services') }} ({{ services.length }})
          </button>
          <button
            type="button"
            :aria-pressed="sectionScope === 'bookmarks'"
            @click="sectionScope = 'bookmarks'"
            :class="[
              'rounded-[9px] px-3 py-1.5 font-medium tabular-nums transition-[background-color,color] duration-150 cursor-pointer',
              sectionScope === 'bookmarks' ? activeTheme.segmentedActive : activeTheme.textSecondary
            ]"
          >
            {{ L('网址导航', 'Bookmarks') }} ({{ navState.bookmarks.length }})
          </button>
        </div>
      </div>

      <!-- 家庭服务区块（包含线路模式与刷新状态控件） -->
      <section v-if="showServiceSection" :aria-label="L('家庭内网与自建服务', 'Home Services')" class="space-y-4">
        <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div class="flex flex-wrap items-center gap-3">
            <h2 :class="['text-base font-semibold tracking-tight', activeTheme.textPrimary, hasWallpaper ? 'portal-wallpaper-text-shadow' : '']">
              {{ L('家庭服务', 'Home Services') }}
            </h2>
            <div
              role="group"
              :aria-label="L('服务分组筛选', 'Filter service groups')"
              :class="['flex flex-wrap gap-1 rounded-xl p-0.5', hasWallpaper ? `${activeTheme.segmentedBg} border` : '']"
            >
              <button
                v-for="g in serviceGroups"
                :key="g"
                type="button"
                :aria-pressed="activeServiceGroup === g"
                @click="setActiveServiceGroup(g)"
                :class="[
                  'rounded-lg px-2.5 py-1 text-[13px] font-medium transition-[background-color,color] duration-150 cursor-pointer',
                  activeServiceGroup === g
                    ? activeTheme.segmentedActive
                    : `${activeTheme.textSecondary} hover:bg-white/[0.08]`
                ]"
              >
                {{ g === ALL_GROUP ? L('全部', 'All') : displayGroupName(g) }}
              </button>
            </div>
          </div>

          <!-- 服务专属工具：访问线路模式切换 + 刷新服务状态 -->
          <div class="flex items-center gap-2 shrink-0">
            <div
              role="group"
              :aria-label="L('访问线路模式', 'Network route mode')"
              :class="['inline-flex items-center rounded-xl border p-0.5 text-[13px]', activeTheme.segmentedBg]"
            >
              <button
                v-for="opt in [
                  { key: 'auto', label: L('自动', 'Auto') },
                  { key: 'lan', label: L('内网', 'LAN') },
                  { key: 'wan', label: L('外网', 'WAN') }
                ]"
                :key="opt.key"
                type="button"
                :aria-pressed="networkMode === opt.key"
                @click="setNetworkMode(opt.key as any)"
                :class="[
                  'rounded-[9px] px-2.5 py-1 font-medium transition-[background-color,color] duration-150 cursor-pointer',
                  networkMode === opt.key ? activeTheme.segmentedActive : activeTheme.textSecondary
                ]"
              >
                {{ opt.label }}
              </button>
            </div>

            <button
              type="button"
              @click="loadAll"
              :class="['inline-flex items-center gap-1.5 rounded-xl border px-2.5 py-1.5 text-[13px] font-medium transition-[background-color,border-color,color] duration-150 cursor-pointer', activeTheme.subtleBtn]"
              :aria-label="L('刷新服务状态', 'Refresh services')"
              :title="L('刷新服务状态', 'Refresh services')"
            >
              <RefreshCw :class="['h-3.5 w-3.5', loading ? 'animate-spin' : '']" aria-hidden="true" />
              <span class="hidden sm:inline">{{ L('刷新', 'Refresh') }}</span>
            </button>
          </div>
        </div>

        <div
          v-if="!loading && filteredServices.length === 0"
          :class="['rounded-2xl border border-dashed p-8 text-center text-[13px]', activeTheme.divider, activeTheme.textSecondary]"
        >
          {{ L('没有匹配当前筛选条件的服务卡片', 'No services match the current filter') }}
        </div>

        <div v-else :class="['grid gap-3.5 sm:gap-4', gridClass]">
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

      <!-- 个人网址导航区块 -->
      <section v-if="showBookmarkSection" :aria-label="L('常用网址导航', 'Bookmarks')" class="space-y-4">
        <div class="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
          <div class="flex flex-wrap items-center gap-3">
            <h2 :class="['text-base font-semibold tracking-tight', activeTheme.textPrimary, hasWallpaper ? 'portal-wallpaper-text-shadow' : '']">
              {{ L('网址导航', 'Bookmarks') }}
            </h2>
            <div
              role="group"
              :aria-label="L('网址分组筛选', 'Filter bookmark groups')"
              :class="['flex flex-wrap gap-1 rounded-xl p-0.5', hasWallpaper ? `${activeTheme.segmentedBg} border` : '']"
            >
              <button
                v-for="g in bookmarkGroups"
                :key="g"
                type="button"
                :aria-pressed="activeBookmarkGroup === g"
                @click="setActiveBookmarkGroup(g)"
                :class="[
                  'rounded-lg px-2.5 py-1 text-[13px] font-medium transition-[background-color,color] duration-150 cursor-pointer',
                  activeBookmarkGroup === g
                    ? activeTheme.segmentedActive
                    : `${activeTheme.textSecondary} hover:bg-white/[0.08]`
                ]"
              >
                {{ g === ALL_GROUP ? L('全部', 'All') : displayBookmarkGroup(g) }}
              </button>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <!-- 轻量同步状态文本 -->
            <span
              :class="[
                'inline-flex items-center gap-1.5 rounded-xl px-2.5 py-1.5 text-xs',
                hasWallpaper ? `${activeTheme.segmentedBg} border` : '',
                activeTheme.textSecondary
              ]"
              :title="auth.authenticated ? L('已启用账号云同步，并自动保存本地备份', 'Cloud sync enabled with local backup') : L('当前保存在本地浏览器，登录后可云同步到其他设备', 'Saved locally in browser; sign in to sync across devices')"
            >
              <Cloud v-if="auth.authenticated" class="h-3.5 w-3.5 text-emerald-400" aria-hidden="true" />
              <HardDrive v-else class="h-3.5 w-3.5 opacity-75" aria-hidden="true" />
              <span>
                {{
                  !auth.authenticated
                    ? L('本地保存', 'Local')
                    : cloudSyncState === 'syncing'
                    ? L('同步中', 'Syncing')
                    : cloudSyncState === 'error'
                    ? L('同步异常', 'Sync error')
                    : L('已云同步', 'Synced')
                }}
              </span>
            </span>

            <button
              type="button"
              :aria-pressed="manageBookmarks"
              @click="manageBookmarks = !manageBookmarks"
              :class="[
                'inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-[13px] font-medium transition-[background-color,border-color,color] duration-150 cursor-pointer',
                manageBookmarks ? activeTheme.pillActive : activeTheme.subtleBtn
              ]"
            >
              <SlidersHorizontal class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ manageBookmarks ? L('完成', 'Done') : L('管理', 'Manage') }}</span>
            </button>

            <button
              type="button"
              @click="openAddBookmark"
              :class="['inline-flex items-center gap-1.5 rounded-xl px-3.5 py-1.5 text-[13px] transition-[background-color,color] duration-150 cursor-pointer', activeTheme.accentBtn]"
            >
              <Plus class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('添加网址', 'Add Bookmark') }}</span>
            </button>
          </div>
        </div>

        <!-- 管理模式工具条 -->
        <div
          v-if="manageBookmarks"
          :class="['flex flex-wrap items-center justify-between gap-2 rounded-2xl border px-4 py-2.5 text-[13px]', activeTheme.cardBg]"
        >
          <span :class="activeTheme.textSecondary">
            {{ L('管理模式已开启：可调整卡片排序、编辑或移除网址', 'Manage mode: reorder, edit, or delete bookmarks') }}
          </span>
          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              @click="handleExportNav"
              :class="['inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs font-medium transition-[background-color,color] duration-150 cursor-pointer', activeTheme.subtleBtn]"
            >
              <Download class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('导出配置', 'Export') }}</span>
            </button>
            <button
              type="button"
              @click="triggerImportNav"
              :class="['inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs font-medium transition-[background-color,color] duration-150 cursor-pointer', activeTheme.subtleBtn]"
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
              :class="['inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs font-medium transition-[background-color,color] duration-150 cursor-pointer', activeTheme.subtleBtn]"
            >
              <RotateCcw class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('恢复默认推荐', 'Restore Defaults') }}</span>
            </button>
          </div>
        </div>

        <!-- 网址空状态 -->
        <div
          v-if="filteredBookmarks.length === 0"
          :class="['rounded-2xl border border-dashed p-10 text-center space-y-3', activeTheme.cardBg]"
        >
          <p :class="['text-sm', activeTheme.textSecondary]">
            {{ navState.bookmarks.length === 0 ? L('暂无常用导航网址', 'No bookmarks yet') : L('当前筛选条件下没有匹配的网址', 'No bookmarks match the current filter') }}
          </p>
          <div class="flex flex-wrap justify-center gap-2">
            <button
              type="button"
              @click="openAddBookmark"
              :class="['inline-flex items-center gap-1.5 rounded-xl px-4 py-2 text-[13px] transition-[background-color,color] duration-150 cursor-pointer', activeTheme.accentBtn]"
            >
              <Plus class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('添加第一个网址', 'Add First Bookmark') }}</span>
            </button>
            <button
              v-if="navState.bookmarks.length === 0"
              type="button"
              @click="resetDefaultBookmarks"
              :class="['inline-flex items-center gap-1.5 rounded-xl border px-4 py-2 text-[13px] font-medium transition-[background-color,color] duration-150 cursor-pointer', activeTheme.subtleBtn]"
            >
              <RotateCcw class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('加载默认推荐网址', 'Load Recommended Links') }}</span>
            </button>
          </div>
        </div>

        <!-- 网址网格 -->
        <div v-else :class="['grid gap-3.5 sm:gap-4', gridClass]">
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
    </main>

    <!-- 固定底部状态与模式栏（含网络状态、统计与访客/登录提示） -->
    <footer
      class="portal-bottom-bar pointer-events-none"
      :aria-label="L('连接状态与模式提示', 'Connection status and portal mode')"
    >
      <div class="mx-auto flex max-w-7xl justify-center">
        <p
          :class="[
            'pointer-events-auto inline-flex flex-wrap items-center justify-center gap-x-2 gap-y-1 rounded-full border px-3.5 py-1.5 text-center text-xs backdrop-blur-md transition-colors duration-200',
            activeTheme.cardBg,
            activeTheme.textSecondary,
            hasWallpaper ? 'portal-wallpaper-text-shadow' : ''
          ]"
        >
          <span
            class="inline-flex items-center gap-1.5 font-medium"
            :title="clientIP ? `${detectedIsLAN ? L('局域网', 'LAN') : L('公网', 'WAN')} · ${clientIP}` : undefined"
          >
            <span
              :class="['h-1.5 w-1.5 rounded-full shrink-0', detectedIsLAN ? 'bg-emerald-400' : 'bg-sky-400']"
              aria-hidden="true"
            />
            <span>{{ detectedIsLAN ? L('局域网', 'LAN') : L('公网', 'WAN') }}</span>
            <span v-if="services.length > 0" class="tabular-nums opacity-85">· {{ onlineCount }}/{{ services.length }} {{ L('在线', 'Online') }}</span>
            <span class="tabular-nums opacity-85">· {{ navState.bookmarks.length }} {{ L('书签', 'Bookmarks') }}</span>
          </span>

          <span aria-hidden="true" class="hidden sm:inline opacity-35">|</span>

          <span v-if="!auth.authenticated" :class="activeTheme.textMuted">
            {{ L('当前为访客导航模式（数据保存在本机浏览器），', 'Guest mode (saved locally in this browser); ') }}<RouterLink to="/login" :class="['font-medium hover:underline', activeTheme.accentText]">{{ L('登录账号', 'sign in') }}</RouterLink>{{ L(' 后可查看家庭内部服务并自动云同步个人导航。', ' to view private home services and sync your bookmarks.') }}
          </span>
          <span v-else :class="activeTheme.textMuted">
            {{ L(`已登录 ${auth.user?.display_name || auth.user?.username || ''} · ${cloudSyncStateLabel}`, `Signed in as ${auth.user?.display_name || auth.user?.username || ''} · ${cloudSyncStateLabel}`) }}
          </span>
        </p>
      </div>
    </footer>

    <!-- 右下角必应每日壁纸信息浮标 -->
    <div
      v-if="navState.wallpaper.mode === 'bing' && bingItems.length > 0"
      :class="['fixed bottom-16 sm:bottom-14 right-4 z-20 flex items-center gap-1 rounded-full border px-2.5 py-1.5 text-xs backdrop-blur-xl shadow-lg', activeTheme.panelBg]"
    >
      <button
        type="button"
        @click="stepBingWallpaper(-1)"
        :disabled="navState.wallpaper.bingIdx <= 0"
        class="rounded-full p-1 hover:bg-white/10 disabled:opacity-35 transition-colors duration-150 cursor-pointer"
        :aria-label="L('上一张必应壁纸', 'Previous Bing wallpaper')"
        :title="L('后一天', 'Newer')"
      >
        <ChevronLeft class="h-3.5 w-3.5" aria-hidden="true" />
      </button>
      <button
        type="button"
        @click="openAppearance('wallpaper')"
        :class="['max-w-44 truncate px-1 font-medium transition-colors duration-150 cursor-pointer', `hover:${activeTheme.accentText}`]"
        :title="currentBingItem?.copyright || currentBingItem?.title"
      >
        {{ currentBingItem?.title || L('必应每日一图', 'Bing Daily') }}
      </button>
      <button
        type="button"
        @click="stepBingWallpaper(1)"
        :disabled="navState.wallpaper.bingIdx >= bingItems.length - 1"
        class="rounded-full p-1 hover:bg-white/10 disabled:opacity-35 transition-colors duration-150 cursor-pointer"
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

    <!-- 统一外观与壁纸设置弹窗 -->
    <AppearanceModal
      :open="appearanceModalOpen"
      :initial-tab="appearanceInitialTab"
      :prefs="prefs"
      :show-clock="navState.showClock"
      :translate-provider="navState.translateProvider"
      :density-hint="densityHint"
      :wallpaper="navState.wallpaper"
      :local-blob-url="localBlobUrl"
      @close="appearanceModalOpen = false"
      @update:theme="setTheme"
      @update:view-mode="setViewMode"
      @update:columns="setColumns"
      @update:enable-live-iframe="prefs.enableLiveIframe = $event"
      @update:surface-opacity="prefs.surfaceOpacity = $event"
      @update:show-clock="navState.showClock = $event"
      @update:translate-provider="navState.translateProvider = $event"
      @update:wallpaper="updateWallpaper"
      @bing-updated="bingItems = $event"
      @upload-local="handleUploadLocalWallpaper"
      @clear-local="handleClearLocalWallpaper"
    />
  </div>
</template>
