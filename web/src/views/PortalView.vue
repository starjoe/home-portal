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
import { withViewTransition } from '@/utils/modernWeb'
import { L, displaySiteTitle, locale } from '@/i18n'
import { usePortalGridDrag } from '@/composables/usePortalGridDrag'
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
  bookmarkItemKey,
  clearLocalWallpaperBlob,
  createBookmarkId,
  createDefaultBookmarks,
  displayUnifiedGroup,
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
  serviceItemKey,
  type DefaultPortalConfig,
  type NavBookmark,
  type PortalNavState,
  type SearchEngine,
  type WallpaperConfig,
} from '@/utils/portalNav'

const ALL_GROUP = '__ALL__'
const SERVICES_ONLY_GROUP = '__SERVICES__'

type UnifiedPortalItem =
  | {
      key: string
      kind: 'service'
      label: string
      group: string
      service: PortalService
    }
  | {
      key: string
      kind: 'bookmark'
      label: string
      group: string
      bookmark: NavBookmark
    }

const auth = useAuthStore()
const loading = ref(true)
const services = ref<PortalService[]>([])
const siteTitle = ref('家庭网络门户')
const keyword = ref('')
const activeGroup = ref(ALL_GROUP)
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

// 网址添加/编辑与整理模式状态
const bookmarkModalOpen = ref(false)
const editingBookmark = ref<NavBookmark | null>(null)
const manageMode = ref(false)
const gridRef = ref<HTMLElement | null>(null)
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
  if (typeof window !== 'undefined') {
    window.removeEventListener('keydown', handlePortalKeydown)
  }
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
  navState.itemOrder = [...(cfg.itemOrder || [])]
  navState.groupOrder = [...(cfg.groupOrder || [])]
  navState.showGroupBar = cfg.showGroupBar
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
      navState.itemOrder = parsed.itemOrder
      navState.groupOrder = parsed.groupOrder
      navState.showGroupBar = parsed.showGroupBar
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

function setActiveGroup(group: string) {
  withViewTransition(() => {
    activeGroup.value = group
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

const unifiedGroups = computed(() => {
  const candidates: string[] = []
  if (services.value.length > 0) {
    candidates.push(SERVICES_ONLY_GROUP)
  }

  const serviceGroupSet = new Set<string>()
  for (const s of services.value) {
    if (s.group_name) serviceGroupSet.add(s.group_name)
  }

  const bookmarkGroupSet = new Set<string>()
  for (const bm of navState.bookmarks) {
    if (bm.group) bookmarkGroupSet.add(bm.group)
  }

  const candidateSet = new Set<string>(candidates)
  for (const g of serviceGroupSet) {
    const isRedundantDefault =
      serviceGroupSet.size === 1 &&
      !bookmarkGroupSet.has(g) &&
      (g === '常用服务' || g === '未分组')
    if (isRedundantDefault) continue
    if (!candidateSet.has(g)) {
      candidateSet.add(g)
      candidates.push(g)
    }
  }

  for (const g of bookmarkGroupSet) {
    if (!candidateSet.has(g)) {
      candidateSet.add(g)
      candidates.push(g)
    }
  }

  const ordered: string[] = [ALL_GROUP]
  const used = new Set<string>(ordered)
  for (const g of navState.groupOrder) {
    if (candidateSet.has(g) && !used.has(g)) {
      used.add(g)
      ordered.push(g)
    }
  }
  for (const g of candidates) {
    if (!used.has(g)) {
      used.add(g)
      ordered.push(g)
    }
  }
  return ordered
})

const editableBookmarkGroups = computed(() => {
  const set = new Set<string>()
  for (const bm of navState.bookmarks) {
    if (bm.group) set.add(bm.group)
  }
  return Array.from(set)
})

const quickBookmarkGroups = computed(() => {
  const set = new Set<string>(editableBookmarkGroups.value)
  for (const s of services.value) {
    if (s.group_name) set.add(s.group_name)
  }
  return Array.from(set)
})

watch(
  () => navState.showGroupBar,
  (visible) => {
    if (!visible) {
      activeGroup.value = ALL_GROUP
    }
  }
)

const orderedItems = computed<UnifiedPortalItem[]>(() => {
  const itemMap = new Map<string, UnifiedPortalItem>()
  const serviceItems: UnifiedPortalItem[] = services.value.map((s) => ({
    key: serviceItemKey(s.id),
    kind: 'service',
    label: s.name,
    group: s.group_name || '常用服务',
    service: s,
  }))
  const bookmarkItems: UnifiedPortalItem[] = navState.bookmarks.map((bm) => ({
    key: bookmarkItemKey(bm.id),
    kind: 'bookmark',
    label: bm.name,
    group: bm.group || '常用导航',
    bookmark: bm,
  }))

  for (const item of serviceItems) itemMap.set(item.key, item)
  for (const item of bookmarkItems) itemMap.set(item.key, item)

  const out: UnifiedPortalItem[] = []
  const used = new Set<string>()
  for (const key of navState.itemOrder) {
    const found = itemMap.get(key)
    if (found && !used.has(key)) {
      used.add(key)
      out.push(found)
    }
  }
  for (const item of serviceItems) {
    if (!used.has(item.key)) {
      used.add(item.key)
      out.push(item)
    }
  }
  for (const item of bookmarkItems) {
    if (!used.has(item.key)) {
      used.add(item.key)
      out.push(item)
    }
  }
  return out
})

const filteredItems = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  return orderedItems.value.filter((item) => {
    if (activeGroup.value === SERVICES_ONLY_GROUP) {
      if (item.kind !== 'service') return false
    } else if (activeGroup.value !== ALL_GROUP) {
      if (item.group !== activeGroup.value) return false
    }
    if (!kw) return true
    if (item.kind === 'service') {
      return (
        item.service.name.toLowerCase().includes(kw) ||
        item.service.description.toLowerCase().includes(kw) ||
        item.service.group_name.toLowerCase().includes(kw)
      )
    }
    return (
      item.bookmark.name.toLowerCase().includes(kw) ||
      item.bookmark.url.toLowerCase().includes(kw) ||
      item.bookmark.description.toLowerCase().includes(kw) ||
      item.bookmark.group.toLowerCase().includes(kw)
    )
  })
})

const onlineCount = computed(() => services.value.filter((s) => s.health_status === 'online').length)

const groupCounts = computed<Record<string, number>>(() => {
  const counts: Record<string, number> = {
    [ALL_GROUP]: orderedItems.value.length,
    [SERVICES_ONLY_GROUP]: services.value.length,
  }
  for (const item of orderedItems.value) {
    counts[item.group] = (counts[item.group] || 0) + 1
  }
  return counts
})

function getGroupLabel(g: string): string {
  if (g === ALL_GROUP) return L('全部', 'All')
  if (g === SERVICES_ONLY_GROUP) return L('家庭服务', 'Services')
  return displayUnifiedGroup(g)
}

function getGroupTitle(g: string): string {
  const label = getGroupLabel(g)
  const count = groupCounts.value[g] ?? 0
  return `${label} · ${count} ${L('项', 'items')}`
}

const densityHint = computed(() => {
  if (cardDensity.value === 'lg') return L('大号舒展', 'Spacious')
  if (cardDensity.value === 'sm') return L('高密度紧凑', 'Compact')
  return L('均衡标准', 'Balanced')
})

function syncBookmarksOrderFromItemOrder(order: string[]) {
  const bmMap = new Map(navState.bookmarks.map((b) => [bookmarkItemKey(b.id), b]))
  const nextBookmarks: NavBookmark[] = []
  const used = new Set<string>()
  for (const key of order) {
    const bm = bmMap.get(key)
    if (bm && !used.has(key)) {
      used.add(key)
      nextBookmarks.push(bm)
    }
  }
  for (const bm of navState.bookmarks) {
    const key = bookmarkItemKey(bm.id)
    if (!used.has(key)) {
      nextBookmarks.push(bm)
    }
  }
  navState.bookmarks = nextBookmarks
}

function buildCompleteOrderKeys(): string[] {
  const visibleKeys = orderedItems.value.map((i) => i.key)
  const visibleSet = new Set(visibleKeys)
  // 保留当前未显示的服务排序记录（例如退出登录后隐藏的私密服务）
  const preservedHidden = navState.itemOrder.filter((k) => k.startsWith('svc:') && !visibleSet.has(k))
  return [...visibleKeys, ...preservedHidden]
}

function reorderItems(fromKey: string, toKey: string) {
  const fullOrder = buildCompleteOrderKeys()
  const fromIdx = fullOrder.indexOf(fromKey)
  const toIdx = fullOrder.indexOf(toKey)
  if (fromIdx === -1 || toIdx === -1 || fromIdx === toIdx) return
  const [moved] = fullOrder.splice(fromIdx, 1)
  fullOrder.splice(toIdx, 0, moved)
  navState.itemOrder = fullOrder
  syncBookmarksOrderFromItemOrder(fullOrder)
}

function restoreItemOrder(snapshot: string[]) {
  navState.itemOrder = [...snapshot]
  syncBookmarksOrderFromItemOrder(snapshot)
}

function resetPortalOrder() {
  navState.itemOrder = []
  navState.groupOrder = []
  showNotice(L('已恢复默认卡片与分组排序', 'Reset card and group order to default'))
}

function moveGroup(groupKey: string, delta: -1 | 1) {
  const movable = unifiedGroups.value.filter((g) => g !== ALL_GROUP)
  const idx = movable.indexOf(groupKey)
  const targetIdx = idx + delta
  if (idx === -1 || targetIdx < 0 || targetIdx >= movable.length) return
  const nextVisible = [...movable]
  const [moved] = nextVisible.splice(idx, 1)
  nextVisible.splice(targetIdx, 0, moved)
  const visibleSet = new Set(nextVisible)
  const preservedHidden = navState.groupOrder.filter((g) => !visibleSet.has(g))
  navState.groupOrder = [...nextVisible, ...preservedHidden]
}

const dragEnabled = computed(() => manageMode.value && !keyword.value.trim())

const {
  draggingKey,
  keyboardGrabbedKey,
  announcement: dragAnnouncement,
  getItemStyle,
  onCardPointerDown,
  onHandleKeyDown,
  onHandleBlur,
} = usePortalGridDrag({
  gridRef,
  enabled: dragEnabled,
  items: computed(() => filteredItems.value.map((i) => ({ key: i.key, label: i.label }))),
  onReorder: reorderItems,
  onRestoreOrder: restoreItemOrder,
  getOrderSnapshot: () => (navState.itemOrder.length > 0 ? [...navState.itemOrder] : buildCompleteOrderKeys()),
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
    const id = createBookmarkId()
    navState.bookmarks.push({
      id,
      name: payload.name,
      url: payload.url,
      group: payload.group,
      description: payload.description,
      icon: payload.icon,
      createdAt: Date.now(),
    })
    if (navState.itemOrder.length > 0) {
      navState.itemOrder = [...navState.itemOrder, bookmarkItemKey(id)]
    }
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
  const key = bookmarkItemKey(bm.id)
  if (navState.itemOrder.includes(key)) {
    navState.itemOrder = navState.itemOrder.filter((k) => k !== key)
  }
  if (!unifiedGroups.value.includes(activeGroup.value)) {
    activeGroup.value = ALL_GROUP
  }
  showNotice(L(`已移除「${bm.name}」`, `Removed "${bm.name}"`))
}

function handleQuickChangeBookmarkGroup(bm: NavBookmark, nextGroup: string) {
  const idx = navState.bookmarks.findIndex((b) => b.id === bm.id)
  if (idx === -1 || bm.group === nextGroup) return
  navState.bookmarks[idx] = {
    ...navState.bookmarks[idx],
    group: nextGroup,
  }
  if (!unifiedGroups.value.includes(activeGroup.value)) {
    activeGroup.value = ALL_GROUP
  }
  showNotice(L(`已将「${bm.name}」移至「${displayUnifiedGroup(nextGroup)}」`, `Moved "${bm.name}" to "${displayUnifiedGroup(nextGroup)}"`))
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
    navState.itemOrder = imported.itemOrder
    navState.groupOrder = imported.groupOrder
    navState.showGroupBar = imported.showGroupBar
    navState.customEngines = imported.customEngines
    navState.activeEngineId = imported.activeEngineId
    navState.translateProvider = imported.translateProvider
    activeGroup.value = ALL_GROUP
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

function retryCloudSync() {
  if (!auth.authenticated || cloudSyncState.value === 'syncing') return
  scheduleCloudSave(sanitizePortalNavState(navState))
}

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
    if (!unifiedGroups.value.includes(activeGroup.value)) {
      activeGroup.value = ALL_GROUP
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

function handlePortalKeydown(e: KeyboardEvent) {
  if (e.key !== 'Escape' || e.defaultPrevented) return
  if (!manageMode.value || draggingKey.value || keyboardGrabbedKey.value) return
  if (bookmarkModalOpen.value || appearanceModalOpen.value) return
  if (typeof document !== 'undefined' && document.querySelector('dialog[open]')) return
  manageMode.value = false
  showNotice(L('已退出整理模式', 'Exited organize mode'))
}

onMounted(async () => {
  if (typeof document !== 'undefined') {
    document.documentElement.classList.add('portal-has-bottom-bar')
  }
  if (typeof window !== 'undefined') {
    window.addEventListener('keydown', handlePortalKeydown)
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

    <!-- 轻盈右上角功能区（仅登录后显示控制台与账号，访客态彻底留白） -->
    <div v-if="auth.authenticated || auth.canAccessAdmin" class="mx-auto max-w-7xl px-4 pt-4 sm:px-6 sm:pt-5">
      <div class="flex min-h-8 items-center justify-end gap-1.5 sm:gap-2">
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

      <!-- 移动端展开浮卡（仅收纳控制台与退出） -->
      <div
        v-if="mobileMenuOpen"
        :class="['sm:hidden mt-3 flex flex-wrap items-center justify-between gap-2 rounded-2xl border p-3 backdrop-blur-xl', activeTheme.panelBg]"
      >
        <RouterLink
          v-if="auth.canAccessAdmin"
          to="/admin/dashboard"
          @click="mobileMenuOpen = false"
          :class="['inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-[13px] font-medium', activeTheme.subtleBtn]"
        >
          <Settings :class="['h-3.5 w-3.5', activeTheme.accentText]" aria-hidden="true" />
          <span>{{ L('控制台', 'Admin') }}</span>
        </RouterLink>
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

    <!-- 主内容区（预留固定底栏安全距离；未登录时顶部适当增加留白） -->
    <main
      id="portal-main"
      tabindex="-1"
      :class="[
        'mx-auto max-w-7xl px-4 pb-28 sm:px-6 sm:pb-24 focus:outline-none space-y-8',
        auth.authenticated || auth.canAccessAdmin ? 'pt-6 sm:pt-10' : 'pt-12 sm:pt-16'
      ]"
    >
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

      <!-- 融合导航区：家庭服务 + 网址导航统一控制栏与混合卡片网格 -->
      <section :aria-label="L('服务与网址导航', 'Services and Bookmarks')" class="space-y-4">
        <div :class="['flex flex-col gap-3 lg:flex-row lg:items-center', navState.showGroupBar ? 'lg:justify-between' : 'lg:justify-end']">
          <div
            v-if="navState.showGroupBar"
            role="group"
            :aria-label="L('分组筛选', 'Filter groups')"
            :class="['flex flex-wrap items-center gap-1 rounded-xl p-0.5', hasWallpaper ? `${activeTheme.segmentedBg} border` : '']"
          >
            <div
              v-for="(g, gIdx) in unifiedGroups"
              :key="g"
              class="inline-flex items-center"
            >
              <button
                v-if="manageMode && g !== ALL_GROUP && gIdx > 1"
                type="button"
                @click="moveGroup(g, -1)"
                :class="['rounded p-0.5 opacity-65 hover:opacity-100 hover:bg-white/[0.08] transition-opacity cursor-pointer', activeTheme.textSecondary]"
                :aria-label="L(`左移分组 ${getGroupLabel(g)}`, `Move group ${getGroupLabel(g)} left`)"
                :title="L('左移分组', 'Move group left')"
              >
                <ChevronLeft class="h-3 w-3" aria-hidden="true" />
              </button>
              <button
                type="button"
                :aria-pressed="activeGroup === g"
                :title="getGroupTitle(g)"
                @click="setActiveGroup(g)"
                :class="[
                  'rounded-lg px-2.5 py-1 text-[13px] font-medium transition-[background-color,color] duration-150 cursor-pointer',
                  activeGroup === g
                    ? activeTheme.segmentedActive
                    : `${activeTheme.textSecondary} hover:bg-white/[0.08]`
                ]"
              >
                {{ getGroupLabel(g) }}
              </button>
              <button
                v-if="manageMode && g !== ALL_GROUP && gIdx < unifiedGroups.length - 1"
                type="button"
                @click="moveGroup(g, 1)"
                :class="['rounded p-0.5 opacity-65 hover:opacity-100 hover:bg-white/[0.08] transition-opacity cursor-pointer', activeTheme.textSecondary]"
                :aria-label="L(`右移分组 ${getGroupLabel(g)}`, `Move group ${getGroupLabel(g)} right`)"
                :title="L('右移分组', 'Move group right')"
              >
                <ChevronRight class="h-3 w-3" aria-hidden="true" />
              </button>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-2 shrink-0">
            <template v-if="services.length > 0">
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
            </template>

            <button
              type="button"
              :aria-pressed="manageMode"
              @click="manageMode = !manageMode"
              :class="[
                'inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-[13px] font-medium transition-[background-color,border-color,color] duration-150 cursor-pointer',
                manageMode ? activeTheme.pillActive : activeTheme.subtleBtn
              ]"
            >
              <SlidersHorizontal class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ manageMode ? L('完成', 'Done') : L('整理', 'Organize') }}</span>
            </button>
          </div>
        </div>

        <!-- 整理模式工具条（包含添加网址、导入导出与重置排序） -->
        <div
          v-if="manageMode"
          :class="['flex flex-wrap items-center justify-between gap-2.5 rounded-2xl border px-4 py-2.5 text-[13px]', activeTheme.cardBg]"
        >
          <span :class="activeTheme.textSecondary">
            {{
              keyword.trim()
                ? L('当前处于搜索筛选状态，清空关键词后可拖动卡片排序（按 Esc 退出）', 'Clear search filter to drag cards (press Esc to exit)')
                : L('整理模式：拖动卡片或手柄可排序，按 Esc 退出整理', 'Organize mode: drag cards or handles to reorder, press Esc to exit')
            }}
          </span>
          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              @click="openAddBookmark"
              :class="['inline-flex items-center gap-1.5 rounded-lg border px-3 py-1 text-xs font-medium transition-[background-color,border-color,color] duration-150 cursor-pointer', activeTheme.pillActive]"
            >
              <Plus class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('添加网址', 'Add Bookmark') }}</span>
            </button>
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
            <button
              v-if="navState.itemOrder.length > 0 || navState.groupOrder.length > 0"
              type="button"
              @click="resetPortalOrder"
              :class="['inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs font-medium transition-[background-color,color] duration-150 cursor-pointer', activeTheme.subtleBtn]"
            >
              <RotateCcw class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('重置排序', 'Reset Order') }}</span>
            </button>
          </div>
        </div>

        <!-- 统一空状态 -->
        <div
          v-if="!loading && filteredItems.length === 0"
          :class="['rounded-2xl border border-dashed p-10 text-center space-y-3', activeTheme.cardBg]"
        >
          <p :class="['text-sm', activeTheme.textSecondary]">
            {{
              services.length === 0 && navState.bookmarks.length === 0
                ? L('暂无服务与常用导航网址', 'No services or bookmarks yet')
                : L('当前筛选条件下没有匹配的卡片', 'No items match the current filter')
            }}
          </p>
          <div v-if="activeGroup !== SERVICES_ONLY_GROUP" class="flex flex-wrap justify-center gap-2">
            <button
              type="button"
              @click="openAddBookmark"
              :class="['inline-flex items-center gap-1.5 rounded-xl px-4 py-2 text-[13px] transition-[background-color,color] duration-150 cursor-pointer', activeTheme.accentBtn]"
            >
              <Plus class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ navState.bookmarks.length === 0 ? L('添加第一个网址', 'Add First Bookmark') : L('添加网址', 'Add Bookmark') }}</span>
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

        <!-- 融合卡片网格（全部服务 + 网址支持同区混排与 2D 拖拽排序） -->
        <div
          v-else
          ref="gridRef"
          :class="['relative grid gap-3.5 sm:gap-4', gridClass]"
        >
          <div
            v-for="item in filteredItems"
            :key="item.key"
            :data-drag-item="item.key"
            class="portal-card-item min-w-0"
            :style="getItemStyle(item.key)"
            @pointerdown="onCardPointerDown(item.key, $event)"
          >
            <ServiceCard
              v-if="item.kind === 'service'"
              class="h-full"
              :service="item.service"
              :network-mode="networkMode"
              :detected-is-l-a-n="detectedIsLAN"
              :theme="activeTheme"
              :view-mode="prefs.viewMode"
              :density="cardDensity"
              :enable-live-iframe="prefs.enableLiveIframe"
              :manage-mode="manageMode"
              :is-dragging="draggingKey === item.key"
              :is-keyboard-grabbed="keyboardGrabbedKey === item.key"
              :drag-disabled="!dragEnabled"
              @drag-handle-keydown="onHandleKeyDown(item.key, $event)"
              @drag-handle-blur="onHandleBlur(item.key)"
            />
            <BookmarkCard
              v-else
              class="h-full"
              :bookmark="item.bookmark"
              :theme="activeTheme"
              :view-mode="prefs.viewMode"
              :density="cardDensity"
              :manage-mode="manageMode"
              :available-groups="quickBookmarkGroups"
              :is-dragging="draggingKey === item.key"
              :is-keyboard-grabbed="keyboardGrabbedKey === item.key"
              :drag-disabled="!dragEnabled"
              @edit="openEditBookmark"
              @delete="handleDeleteBookmark"
              @change-group="handleQuickChangeBookmarkGroup"
              @drag-handle-keydown="onHandleKeyDown(item.key, $event)"
              @drag-handle-blur="onHandleBlur(item.key)"
            />
          </div>
        </div>

        <p role="status" class="visually-hidden">{{ dragAnnouncement }}</p>
      </section>
    </main>

    <!-- 固定底部栏：居中紧凑状态胶囊 + 右下角悬浮外观/壁纸 Dock -->
    <footer
      class="portal-bottom-bar pointer-events-none"
      :aria-label="L('连接状态与外观快捷栏', 'Connection status and appearance dock')"
    >
      <div class="mx-auto flex max-w-7xl items-end justify-between gap-2 lg:grid lg:grid-cols-[1fr_auto_1fr] lg:items-center">
        <div class="hidden lg:block" aria-hidden="true" />

        <!-- 精简去重后的单一状态胶囊 -->
        <div
          :class="[
            'pointer-events-auto inline-flex min-w-0 max-w-full items-center gap-x-2 rounded-full border px-3 py-1.5 text-xs backdrop-blur-xl shadow-sm transition-colors duration-200',
            activeTheme.cardBg,
            activeTheme.textSecondary,
            hasWallpaper ? 'portal-wallpaper-text-shadow' : ''
          ]"
        >
          <span
            class="inline-flex shrink-0 items-center gap-1.5 font-medium"
            :title="clientIP ? `${detectedIsLAN ? L('局域网', 'LAN') : L('公网', 'WAN')} · ${clientIP}` : undefined"
          >
            <span
              :class="['h-1.5 w-1.5 rounded-full shrink-0', detectedIsLAN ? 'bg-emerald-400' : 'bg-sky-400']"
              aria-hidden="true"
            />
            <span>{{ detectedIsLAN ? L('局域网', 'LAN') : L('公网', 'WAN') }}</span>
            <span v-if="services.length > 0" class="tabular-nums opacity-85">· {{ onlineCount }}/{{ services.length }} {{ L('在线', 'Online') }}</span>
            <span class="hidden sm:inline tabular-nums opacity-85">· {{ navState.bookmarks.length }} {{ L('书签', 'Bookmarks') }}</span>
          </span>

          <span aria-hidden="true" class="opacity-35">|</span>

          <span
            v-if="!auth.authenticated"
            class="inline-flex min-w-0 items-center gap-1.5 truncate"
            :title="L('当前保存在本机浏览器，登录后可云同步个人导航与排序', 'Saved locally in this browser; sign in to sync across devices')"
          >
            <HardDrive class="h-3.5 w-3.5 shrink-0 opacity-75" aria-hidden="true" />
            <span class="truncate">{{ L('本地保存', 'Local') }}</span>
            <span aria-hidden="true" class="opacity-40">·</span>
            <RouterLink to="/login" :class="['shrink-0 font-medium hover:underline', activeTheme.accentText]">
              {{ L('登录同步', 'Sign in to sync') }}
            </RouterLink>
          </span>

          <button
            v-else-if="cloudSyncState === 'error'"
            type="button"
            @click="retryCloudSync"
            class="inline-flex min-w-0 items-center gap-1.5 text-rose-400 hover:underline cursor-pointer"
            :title="L('点击重试云同步', 'Click to retry cloud sync')"
          >
            <Cloud class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
            <span class="truncate">{{ auth.user?.display_name || auth.user?.username || '' }} · {{ L('同步异常，点击重试', 'Sync error, retry') }}</span>
          </button>

          <span
            v-else
            class="inline-flex min-w-0 items-center gap-1.5 truncate"
            :title="L('已启用账号云同步，并自动保存本地备份', 'Cloud sync enabled with local backup')"
          >
            <Cloud :class="['h-3.5 w-3.5 shrink-0', cloudSyncState === 'syncing' ? 'text-sky-400 animate-pulse' : 'text-emerald-400']" aria-hidden="true" />
            <span class="truncate">{{ auth.user?.display_name || auth.user?.username || '' }} · {{ cloudSyncStateLabel }}</span>
          </span>
        </div>

        <!-- 右下角统一悬浮 Dock：必应每日壁纸切换 + 外观按钮 -->
        <div class="pointer-events-none shrink-0 flex flex-col items-end gap-2 sm:flex-row sm:items-center lg:justify-self-end">
          <div
            v-if="navState.wallpaper.mode === 'bing' && bingItems.length > 0"
            :class="['pointer-events-auto flex items-center gap-1 rounded-full border px-2 py-1 text-xs backdrop-blur-xl shadow-lg', activeTheme.panelBg]"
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
              :class="['max-w-36 sm:max-w-44 truncate px-1 font-medium transition-colors duration-150 cursor-pointer', `hover:${activeTheme.accentText}`]"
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

          <button
            type="button"
            @click="openAppearance('theme')"
            :class="[
              'pointer-events-auto inline-flex items-center justify-center gap-1.5 rounded-full border h-10 w-10 sm:h-9 sm:w-auto sm:px-3.5 text-xs font-medium backdrop-blur-xl shadow-lg transition-[transform,background-color,border-color,box-shadow] duration-150 hover:-translate-y-0.5 cursor-pointer',
              activeTheme.panelBg
            ]"
            :aria-label="L('外观与壁纸定制', 'Appearance & Wallpaper')"
            :title="L('外观与壁纸定制', 'Appearance & Wallpaper')"
          >
            <Palette :class="['h-4 w-4 shrink-0', activeTheme.accentText]" aria-hidden="true" />
            <span class="hidden sm:inline">{{ L('外观', 'Appearance') }}</span>
          </button>
        </div>
      </div>
    </footer>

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
      :show-group-bar="navState.showGroupBar"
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
      @update:show-group-bar="navState.showGroupBar = $event"
      @update:translate-provider="navState.translateProvider = $event"
      @update:wallpaper="updateWallpaper"
      @bing-updated="bingItems = $event"
      @upload-local="handleUploadLocalWallpaper"
      @clear-local="handleClearLocalWallpaper"
    />
  </div>
</template>
