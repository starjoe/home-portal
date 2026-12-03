<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import {
  Save, RotateCcw, Plus, Pencil, Trash2, ArrowUp, ArrowDown,
  Download, Upload, Search, Palette, Image as ImageIcon, Globe, Sparkles, Link2, Check
} from 'lucide-vue-next'
import { api, type BingWallpaperItem } from '@/api/client'
import { confirmAction } from '@/composables/useConfirm'
import BookmarkModal from '@/components/BookmarkModal.vue'
import { L, formatDateTime } from '@/i18n'
import {
  PORTAL_THEMES,
  getThemeLabel,
  getThemeSubtitle,
  type PortalColumnSetting,
  type PortalViewMode,
} from '@/utils/portalTheme'
import {
  BUILTIN_SEARCH_ENGINES,
  BUILTIN_TRANSLATE_PROVIDERS,
  BUILTIN_WALLPAPERS,
  buildSiteFaviconUrl,
  createBookmarkId,
  createDefaultBookmarks,
  createDefaultPortalConfig,
  displayBookmarkGroup,
  getEngineName,
  getHostDisplay,
  getWallpaperName,
  getWallpaperSubtitle,
  normalizeHttpUrl,
  parseImportedNavJson,
  sanitizeDefaultPortalConfig,
  type DefaultPortalConfig,
  type NavBookmark,
  type SearchEngine,
  type WallpaperMode,
} from '@/utils/portalNav'

const ALL_GROUP = '__ALL__'

const loading = ref(true)
const saving = ref(false)
const hasCustomDefault = ref(false)
const updatedAt = ref<string | null>(null)
const msg = ref('')
const errMsg = ref('')

const config = reactive<DefaultPortalConfig>(createDefaultPortalConfig())
const activeGroup = ref(ALL_GROUP)

const bookmarkModalOpen = ref(false)
const editingBookmark = ref<NavBookmark | null>(null)
const importFileEl = ref<HTMLInputElement | null>(null)
const failedFavicons = ref<Record<string, boolean>>({})

const newEngineName = ref('')
const newEngineTpl = ref('')
const newEngineErr = ref('')

const bingItems = ref<BingWallpaperItem[]>([])
const bingLoading = ref(false)

const allEngines = computed<SearchEngine[]>(() => [
  ...BUILTIN_SEARCH_ENGINES,
  ...config.customEngines,
])

const bookmarkGroups = computed(() => {
  const set = new Set<string>([ALL_GROUP])
  for (const bm of config.bookmarks) {
    if (bm.group) set.add(bm.group)
  }
  return Array.from(set)
})

const editableBookmarkGroups = computed(() =>
  bookmarkGroups.value.filter((g) => g !== ALL_GROUP)
)

const filteredBookmarks = computed(() => {
  if (activeGroup.value === ALL_GROUP) return config.bookmarks
  return config.bookmarks.filter((b) => b.group === activeGroup.value)
})

function applyLoadedConfig(next: DefaultPortalConfig) {
  config.version = next.version
  config.initialized = next.initialized
  config.bookmarks = next.bookmarks
  config.itemOrder = next.itemOrder || []
  config.groupOrder = next.groupOrder || []
  config.showGroupBar = next.showGroupBar
  config.customEngines = next.customEngines
  config.activeEngineId = next.activeEngineId
  config.translateProvider = next.translateProvider
  config.wallpaper = { ...next.wallpaper }
  config.showClock = next.showClock
  config.appearance = { ...next.appearance }
  if (!bookmarkGroups.value.includes(activeGroup.value)) {
    activeGroup.value = ALL_GROUP
  }
}

async function fetchBingList() {
  bingLoading.value = true
  try {
    const res = await api.portalBingWallpapers()
    bingItems.value = res.items || []
  } catch {
    bingItems.value = []
  } finally {
    bingLoading.value = false
  }
}

async function loadDefaultConfig() {
  loading.value = true
  errMsg.value = ''
  try {
    const res = await api.getAdminDefaultPortalNav()
    hasCustomDefault.value = Boolean(res.has_data)
    updatedAt.value = res.updated_at
    if (res.has_data && res.data) {
      applyLoadedConfig(sanitizeDefaultPortalConfig(res.data))
    } else {
      applyLoadedConfig(createDefaultPortalConfig())
    }
  } catch (e: any) {
    errMsg.value = e?.message || L('加载默认导航配置失败', 'Failed to load default portal configuration')
  } finally {
    loading.value = false
  }
}

onMounted(async () => {
  await loadDefaultConfig()
  void fetchBingList()
})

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
    const idx = config.bookmarks.findIndex((b) => b.id === payload.id)
    if (idx !== -1) {
      config.bookmarks[idx] = {
        ...config.bookmarks[idx],
        name: payload.name,
        url: payload.url,
        group: payload.group,
        description: payload.description,
        icon: payload.icon,
      }
    }
  } else {
    config.bookmarks.push({
      id: createBookmarkId(),
      name: payload.name,
      url: payload.url,
      group: payload.group,
      description: payload.description,
      icon: payload.icon,
      createdAt: Date.now(),
    })
  }
  bookmarkModalOpen.value = false
}

async function handleDeleteBookmark(bm: NavBookmark) {
  const ok = await confirmAction({
    title: L('移除默认网址', 'Remove Default Bookmark'),
    message: L(`确定从默认导航配置中移除「${bm.name}」(${bm.url}) 吗？`, `Remove "${bm.name}" (${bm.url}) from default bookmarks?`),
    confirmText: L('确认移除', 'Remove'),
    danger: true,
  })
  if (!ok) return
  config.bookmarks = config.bookmarks.filter((b) => b.id !== bm.id)
  if (!bookmarkGroups.value.includes(activeGroup.value)) {
    activeGroup.value = ALL_GROUP
  }
}

function moveBookmark(bm: NavBookmark, delta: -1 | 1) {
  const idx = config.bookmarks.findIndex((b) => b.id === bm.id)
  const targetIdx = idx + delta
  if (idx < 0 || targetIdx < 0 || targetIdx >= config.bookmarks.length) return
  const arr = [...config.bookmarks]
  const [item] = arr.splice(idx, 1)
  arr.splice(targetIdx, 0, item)
  config.bookmarks = arr
}

function appendBuiltinBookmarks() {
  const existingUrls = new Set(config.bookmarks.map((b) => b.url))
  const additions = createDefaultBookmarks().filter((b) => !existingUrls.has(b.url))
  config.bookmarks = [...config.bookmarks, ...additions]
  msg.value = L(`已补充 ${additions.length} 个系统内置推荐网址`, `Added ${additions.length} built-in bookmarks`)
  errMsg.value = ''
}

function handleAddEngine() {
  const name = newEngineName.value.trim()
  let tpl = newEngineTpl.value.trim()
  if (!name) {
    newEngineErr.value = L('请输入搜索引擎名称', 'Please enter an engine name')
    return
  }
  if (!/^https?:\/\//i.test(tpl)) {
    newEngineErr.value = L('搜索 URL 必须以 http:// 或 https:// 开头', 'Search URL must start with http:// or https://')
    return
  }
  if (!tpl.includes('{query}') && !tpl.includes('%s')) {
    newEngineErr.value = L('搜索 URL 模板必须包含 {query} 或 %s 占位符', 'URL template must include {query} or %s')
    return
  }
  tpl = tpl.replace(/%s/g, '{query}')
  const eng: SearchEngine = {
    id: `custom-${createBookmarkId()}`,
    name: name.slice(0, 40),
    shortLabel: name.slice(0, 6),
    urlTemplate: tpl,
    color: '#38bdf8',
    builtin: false,
  }
  config.customEngines.push(eng)
  config.activeEngineId = eng.id
  newEngineName.value = ''
  newEngineTpl.value = ''
  newEngineErr.value = ''
}

function handleDeleteEngine(id: string) {
  config.customEngines = config.customEngines.filter((e) => e.id !== id)
  if (config.activeEngineId === id) {
    config.activeEngineId = 'bing'
  }
}

function setWallpaperMode(mode: WallpaperMode) {
  config.wallpaper.mode = mode
  if (mode === 'bing' && bingItems.value.length === 0) {
    void fetchBingList()
  }
}

function handleExportJson() {
  const sanitized = sanitizeDefaultPortalConfig(config)
  const payload = {
    app: 'homelab-portal',
    exportedAt: new Date().toISOString(),
    ...sanitized,
  }
  const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `homelab-default-portal-${new Date().toISOString().slice(0, 10)}.json`
  a.click()
  URL.revokeObjectURL(url)
}

function triggerImportJson() {
  importFileEl.value?.click()
}

async function handleImportFile(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  try {
    const text = await file.text()
    const raw = JSON.parse(text)
    const parsedNav = parseImportedNavJson(text)
    if (!parsedNav) {
      errMsg.value = L('导入失败：JSON 格式无效', 'Import failed: invalid JSON format')
      return
    }
    const sanitized = sanitizeDefaultPortalConfig({
      ...parsedNav,
      appearance: raw?.appearance || config.appearance,
    })
    applyLoadedConfig(sanitized)
    errMsg.value = ''
    msg.value = L('已载入导入的默认导航配置，点击“保存默认配置”后生效', 'Imported config into editor; click Save Default Config to apply')
  } catch {
    errMsg.value = L('读取导入文件失败', 'Failed to read import file')
  }
}

async function handleSave() {
  errMsg.value = ''
  msg.value = ''
  if (config.wallpaper.mode === 'url' && !normalizeHttpUrl(config.wallpaper.customUrl)) {
    errMsg.value = L('自定义壁纸 URL 必须是合法的 http:// 或 https:// 链接', 'Custom wallpaper URL must be a valid http:// or https:// link')
    return
  }
  saving.value = true
  try {
    const sanitized = sanitizeDefaultPortalConfig(config)
    const res = await api.saveAdminDefaultPortalNav(sanitized)
    applyLoadedConfig(sanitized)
    hasCustomDefault.value = true
    updatedAt.value = res.updated_at
    msg.value = L('默认导航页配置已保存，未自定义导航的访客与新用户将自动加载此配置', 'Default portal configuration saved')
  } catch (e: any) {
    errMsg.value = e?.message || L('保存失败', 'Failed to save')
  } finally {
    saving.value = false
  }
}

async function handleResetToBuiltin() {
  const ok = await confirmAction({
    title: L('恢复系统内置默认配置', 'Restore Built-in Defaults'),
    message: L('将清除管理员保存的默认导航配置，并恢复为系统出厂默认网址、搜索引擎与主题。是否继续？', 'This will clear the custom admin default portal configuration and restore built-in defaults. Continue?'),
    confirmText: L('确认恢复', 'Restore Defaults'),
    danger: true,
  })
  if (!ok) return
  errMsg.value = ''
  msg.value = ''
  saving.value = true
  try {
    await api.resetAdminDefaultPortalNav()
    hasCustomDefault.value = false
    updatedAt.value = null
    applyLoadedConfig(createDefaultPortalConfig())
    msg.value = L('已恢复为系统内置默认导航配置', 'Restored built-in default portal configuration')
  } catch (e: any) {
    errMsg.value = e?.message || L('重置失败', 'Failed to reset')
  } finally {
    saving.value = false
  }
}

const viewModeOptions = computed<{ key: PortalViewMode; label: string }[]>(() => [
  { key: 'compact', label: L('紧凑模式', 'Compact') },
  { key: 'standard', label: L('标准卡片', 'Cards') },
  { key: 'preview', label: L('实时预览', 'Preview') },
])

const columnOptions = computed<{ value: PortalColumnSetting; label: string }[]>(() => [
  { value: 0, label: L('自动响应', 'Auto') },
  { value: 2, label: L('2 列', '2 Cols') },
  { value: 3, label: L('3 列', '3 Cols') },
  { value: 4, label: L('4 列', '4 Cols') },
  { value: 5, label: L('5 列', '5 Cols') },
  { value: 6, label: L('6 列', '6 Cols') },
])
</script>

<template>
  <div class="space-y-6 max-w-5xl">
    <!-- 顶部标题与全局操作 -->
    <div class="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
      <div>
        <div class="flex flex-wrap items-center gap-2.5">
          <h1 class="text-xl font-bold tracking-tight text-zinc-100">{{ L('默认导航页配置', 'Default Portal Configuration') }}</h1>
          <span
            :class="[
              'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium',
              hasCustomDefault
                ? 'border-emerald-500/35 bg-emerald-500/12 text-emerald-300'
                : 'border-white/10 bg-white/[0.04] text-zinc-400'
            ]"
          >
            <span :class="['h-1.5 w-1.5 rounded-full', hasCustomDefault ? 'bg-emerald-400' : 'bg-zinc-500']" aria-hidden="true" />
            <span>{{ hasCustomDefault ? L('已启用管理员默认配置', 'Custom Default Active') : L('系统内置默认', 'Built-in Defaults') }}</span>
          </span>
        </div>
        <p class="mt-1 text-[13px] text-zinc-400">
          {{ L('配置访客首次打开门户及尚未自定义导航的登录用户默认看到的网址书签、搜索引擎、主题布局与壁纸。用户自行修改后会独立保存在其个人配置中。', 'Configure default bookmarks, search engines, theme, layout, and wallpaper for new visitors and users without custom settings.') }}
        </p>
        <p v-if="updatedAt && hasCustomDefault" class="mt-1 text-xs text-zinc-500">
          {{ L('最近更新：', 'Last updated: ') }}{{ formatDateTime(updatedAt) }}
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2 shrink-0">
        <button type="button" @click="handleExportJson" class="hl-btn hl-btn-secondary">
          <Download class="h-4 w-4" aria-hidden="true" />
          <span>{{ L('导出 JSON', 'Export') }}</span>
        </button>
        <button type="button" @click="triggerImportJson" class="hl-btn hl-btn-secondary">
          <Upload class="h-4 w-4" aria-hidden="true" />
          <span>{{ L('导入 JSON', 'Import') }}</span>
        </button>
        <input
          ref="importFileEl"
          type="file"
          accept="application/json,.json"
          class="hidden"
          @change="handleImportFile"
        />
        <button
          v-if="hasCustomDefault"
          type="button"
          :disabled="saving"
          @click="handleResetToBuiltin"
          class="hl-btn hl-btn-danger"
        >
          <RotateCcw class="h-4 w-4" aria-hidden="true" />
          <span>{{ L('恢复内置默认', 'Reset') }}</span>
        </button>
        <button
          type="button"
          :disabled="saving || loading"
          @click="handleSave"
          class="hl-btn hl-btn-primary"
        >
          <Save class="h-4 w-4" aria-hidden="true" />
          <span>{{ saving ? L('保存中...', 'Saving...') : L('保存默认配置', 'Save Default Config') }}</span>
        </button>
      </div>
    </div>

    <div v-if="errMsg" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 px-4 py-3 text-[13px] text-rose-200">{{ errMsg }}</div>
    <div v-if="msg" role="status" class="rounded-xl border border-emerald-500/35 bg-emerald-500/10 px-4 py-3 text-[13px] text-emerald-200">{{ msg }}</div>

    <!-- 区块 1：默认网址导航列表 -->
    <section class="hl-card p-6 space-y-4">
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h2 class="text-base font-semibold text-zinc-100">{{ L('默认网址导航', 'Default Bookmarks') }} ({{ config.bookmarks.length }})</h2>
          <p class="mt-0.5 text-xs text-zinc-400">{{ L('支持添加、自动抓取标题简介、调整显示顺序或按分组整理', 'Add, auto-fetch title & description, reorder, or group default bookmarks') }}</p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <button type="button" @click="appendBuiltinBookmarks" class="hl-btn hl-btn-secondary">
            <RotateCcw class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ L('补充内置推荐', 'Add Built-in') }}</span>
          </button>
          <button type="button" @click="openAddBookmark" class="hl-btn hl-btn-primary">
            <Plus class="h-4 w-4" aria-hidden="true" />
            <span>{{ L('添加默认网址', 'Add Bookmark') }}</span>
          </button>
        </div>
      </div>

      <div v-if="bookmarkGroups.length > 1" class="flex flex-wrap gap-1.5">
        <button
          v-for="g in bookmarkGroups"
          :key="g"
          type="button"
          @click="activeGroup = g"
          :class="[
            'rounded-lg px-2.5 py-1 text-xs font-medium transition-colors cursor-pointer',
            activeGroup === g
              ? 'bg-sky-400/15 text-sky-300 border border-sky-400/35'
              : 'bg-white/[0.03] text-zinc-400 border border-white/[0.06] hover:text-zinc-200'
          ]"
        >
          {{ g === ALL_GROUP ? L('全部分组', 'All Groups') : displayBookmarkGroup(g) }}
        </button>
      </div>

      <div
        v-if="filteredBookmarks.length === 0"
        class="rounded-xl border border-dashed border-white/10 p-8 text-center text-[13px] text-zinc-400"
      >
        {{ L('暂无默认网址，请点击“添加默认网址”或“补充内置推荐”。', 'No default bookmarks yet. Click Add Bookmark or Add Built-in.') }}
      </div>

      <div v-else class="space-y-2">
        <div
          v-for="(bm, index) in filteredBookmarks"
          :key="bm.id"
          class="hl-card-subtle flex flex-col gap-3 px-4 py-3 sm:flex-row sm:items-center sm:justify-between"
        >
          <div class="flex items-center gap-3 min-w-0 flex-1">
            <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-white/10 bg-white/[0.04] overflow-hidden">
              <img
                v-if="!failedFavicons[bm.id]"
                :src="bm.icon || buildSiteFaviconUrl(bm.url)"
                :alt="bm.name"
                class="h-5 w-5 object-contain"
                @error="failedFavicons[bm.id] = true"
              />
              <span v-else class="text-xs font-semibold text-sky-300">{{ bm.name.slice(0, 1).toUpperCase() }}</span>
            </div>

            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-2">
                <span class="truncate text-sm font-medium text-zinc-100">{{ bm.name }}</span>
                <span class="rounded-md border border-white/10 bg-white/[0.04] px-2 py-0.5 text-[11px] text-zinc-300">
                  {{ displayBookmarkGroup(bm.group) }}
                </span>
              </div>
              <div class="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-zinc-400">
                <a :href="bm.url" target="_blank" rel="noopener noreferrer" class="font-mono text-sky-400/90 hover:underline truncate max-w-xs">
                  {{ getHostDisplay(bm.url) }}
                </a>
                <span v-if="bm.description" class="truncate text-zinc-500">· {{ bm.description }}</span>
              </div>
            </div>
          </div>

          <div class="flex items-center gap-1 shrink-0 self-end sm:self-center">
            <button
              v-if="activeGroup === ALL_GROUP"
              type="button"
              :disabled="index === 0"
              @click="moveBookmark(bm, -1)"
              class="rounded-lg p-1.5 text-zinc-400 hover:bg-white/[0.07] hover:text-zinc-100 disabled:opacity-30 cursor-pointer"
              :title="L('上移', 'Move up')"
            >
              <ArrowUp class="h-4 w-4" aria-hidden="true" />
            </button>
            <button
              v-if="activeGroup === ALL_GROUP"
              type="button"
              :disabled="index === filteredBookmarks.length - 1"
              @click="moveBookmark(bm, 1)"
              class="rounded-lg p-1.5 text-zinc-400 hover:bg-white/[0.07] hover:text-zinc-100 disabled:opacity-30 cursor-pointer"
              :title="L('下移', 'Move down')"
            >
              <ArrowDown class="h-4 w-4" aria-hidden="true" />
            </button>
            <button
              type="button"
              @click="openEditBookmark(bm)"
              class="rounded-lg p-1.5 text-zinc-400 hover:bg-white/[0.07] hover:text-sky-300 cursor-pointer"
              :title="L('编辑', 'Edit')"
            >
              <Pencil class="h-4 w-4" aria-hidden="true" />
            </button>
            <button
              type="button"
              @click="handleDeleteBookmark(bm)"
              class="rounded-lg p-1.5 text-zinc-400 hover:bg-rose-500/15 hover:text-rose-300 cursor-pointer"
              :title="L('删除', 'Delete')"
            >
              <Trash2 class="h-4 w-4" aria-hidden="true" />
            </button>
          </div>
        </div>
      </div>
    </section>

    <!-- 区块 2：默认搜索引擎配置 -->
    <section class="hl-card p-6 space-y-4">
      <div class="flex items-center gap-2">
        <Search class="h-4 w-4 text-sky-400" aria-hidden="true" />
        <h2 class="text-base font-semibold text-zinc-100">{{ L('默认搜索引擎', 'Default Search Engine') }}</h2>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <label for="def-active-engine" class="hl-label">{{ L('默认选中搜索引擎', 'Active Default Engine') }}</label>
          <select id="def-active-engine" v-model="config.activeEngineId" class="hl-select">
            <option v-for="eng in allEngines" :key="eng.id" :value="eng.id">
              {{ getEngineName(eng) }} {{ eng.builtin ? '' : L('(自定义)', '(Custom)') }}
            </option>
          </select>
        </div>
        <div>
          <label for="def-translate-provider" class="hl-label">{{ L('默认快捷翻译服务', 'Default Quick Translator') }}</label>
          <select id="def-translate-provider" v-model="config.translateProvider" class="hl-select">
            <option v-for="tp in BUILTIN_TRANSLATE_PROVIDERS" :key="tp.id" :value="tp.id">
              {{ L(tp.nameZh, tp.nameEn) }}
            </option>
          </select>
        </div>
      </div>

      <div class="border-t border-white/[0.07] pt-4 space-y-3">
        <div class="text-[13px] font-medium text-zinc-300">{{ L('预设自定义搜索引擎（随默认配置下发）', 'Preset Custom Search Engines') }}</div>
        <div class="grid grid-cols-1 sm:grid-cols-[1fr_2fr_auto] gap-2.5 items-end">
          <div>
            <label for="def-eng-name" class="hl-label">{{ L('引擎名称', 'Engine Name') }}</label>
            <input id="def-eng-name" v-model="newEngineName" type="text" class="hl-input" :placeholder="L('例如：Docker Hub', 'e.g. Docker Hub')" />
          </div>
          <div>
            <label for="def-eng-tpl" class="hl-label">{{ L('搜索链接模板（含 {query} 或 %s）', 'URL Template ({query} or %s)') }}</label>
            <input id="def-eng-tpl" v-model="newEngineTpl" type="url" class="hl-input font-mono text-[13px]" placeholder="https://hub.docker.com/search?q={query}" />
          </div>
          <button type="button" @click="handleAddEngine" class="hl-btn hl-btn-secondary h-[2.4375rem]">
            <Plus class="h-4 w-4" aria-hidden="true" />
            <span>{{ L('添加', 'Add') }}</span>
          </button>
        </div>
        <p v-if="newEngineErr" class="text-xs text-rose-400">{{ newEngineErr }}</p>

        <div v-if="config.customEngines.length > 0" class="grid grid-cols-1 sm:grid-cols-2 gap-2 pt-1">
          <div
            v-for="eng in config.customEngines"
            :key="eng.id"
            class="hl-card-subtle flex items-center justify-between gap-2 px-3.5 py-2.5"
          >
            <div class="min-w-0">
              <div class="text-[13px] font-medium text-zinc-100 truncate">{{ eng.name }}</div>
              <div class="text-xs font-mono text-zinc-400 truncate">{{ eng.urlTemplate }}</div>
            </div>
            <button
              type="button"
              @click="handleDeleteEngine(eng.id)"
              class="rounded-lg p-1.5 text-zinc-400 hover:bg-rose-500/15 hover:text-rose-300 cursor-pointer shrink-0"
              :title="L('删除', 'Delete')"
            >
              <Trash2 class="h-4 w-4" aria-hidden="true" />
            </button>
          </div>
        </div>
      </div>
    </section>

    <!-- 区块 3：默认外观、布局与壁纸 -->
    <section class="hl-card p-6 space-y-5">
      <div class="flex items-center gap-2">
        <Palette class="h-4 w-4 text-sky-400" aria-hidden="true" />
        <h2 class="text-base font-semibold text-zinc-100">{{ L('默认外观、布局与壁纸', 'Default Theme, Layout & Wallpaper') }}</h2>
      </div>

      <!-- 主题选择 -->
      <div class="space-y-2.5">
        <div class="hl-label">{{ L('默认主题配色', 'Default Theme') }}</div>
        <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-2.5">
          <button
            v-for="t in PORTAL_THEMES"
            :key="t.id"
            type="button"
            @click="config.appearance.theme = t.id"
            :class="[
              'flex items-center justify-between gap-3 rounded-xl border p-3 text-left transition-colors cursor-pointer',
              config.appearance.theme === t.id
                ? 'border-sky-400/55 bg-sky-400/12'
                : 'border-white/[0.08] bg-white/[0.02] hover:bg-white/[0.05]'
            ]"
          >
            <div class="flex items-center gap-2.5 min-w-0">
              <div class="flex -space-x-1 shrink-0">
                <span
                  v-for="(hex, i) in t.swatch"
                  :key="i"
                  class="h-4 w-4 rounded-full border border-white/20"
                  :style="{ backgroundColor: hex }"
                />
              </div>
              <div class="min-w-0">
                <div class="truncate text-[13px] font-medium text-zinc-100">{{ getThemeLabel(t) }}</div>
                <div class="truncate text-[11px] text-zinc-400">{{ getThemeSubtitle(t) }}</div>
              </div>
            </div>
            <Check v-if="config.appearance.theme === t.id" class="h-4 w-4 text-sky-400 shrink-0" aria-hidden="true" />
          </button>
        </div>
      </div>

      <!-- 布局与功能开关 -->
      <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4 border-t border-white/[0.07] pt-4">
        <div>
          <label for="def-view-mode" class="hl-label">{{ L('默认卡片样式', 'Default Card Mode') }}</label>
          <select id="def-view-mode" v-model="config.appearance.viewMode" class="hl-select">
            <option v-for="opt in viewModeOptions" :key="opt.key" :value="opt.key">{{ opt.label }}</option>
          </select>
        </div>
        <div>
          <label for="def-columns" class="hl-label">{{ L('默认每行列数', 'Default Columns') }}</label>
          <select id="def-columns" v-model.number="config.appearance.columns" class="hl-select">
            <option v-for="opt in columnOptions" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
          </select>
        </div>
        <label class="hl-choice-card items-center justify-between">
          <div>
            <div class="text-[13px] font-medium text-zinc-100">{{ L('显示时钟日期', 'Show Clock & Date') }}</div>
            <div class="text-[11px] text-zinc-400">{{ L('首页顶部时钟抬头', 'Clock above search bar') }}</div>
          </div>
          <input v-model="config.showClock" type="checkbox" class="h-4 w-4 accent-sky-400" />
        </label>
        <label class="hl-choice-card items-center justify-between">
          <div>
            <div class="text-[13px] font-medium text-zinc-100">{{ L('内嵌实时预览', 'Live Card Preview') }}</div>
            <div class="text-[11px] text-zinc-400">{{ L('预览模式下允许 iframe', 'Allow iframe in preview') }}</div>
          </div>
          <input v-model="config.appearance.enableLiveIframe" type="checkbox" class="h-4 w-4 accent-sky-400" />
        </label>
      </div>

      <!-- 默认卡片与控件不透明度 -->
      <div class="rounded-xl border border-white/[0.07] bg-white/[0.02] p-4 space-y-2">
        <div class="flex justify-between text-xs text-zinc-300">
          <label for="def-surface-opacity" class="font-medium">{{ L('默认卡片与控件不透明度', 'Default Card & Surface Opacity') }}</label>
          <span class="font-mono tabular-nums text-sky-400">{{ config.appearance.surfaceOpacity }}%</span>
        </div>
        <input
          id="def-surface-opacity"
          v-model.number="config.appearance.surfaceOpacity"
          type="range"
          min="15"
          max="100"
          step="1"
          class="w-full accent-sky-400"
        />
      </div>

      <!-- 默认壁纸设置 -->
      <div class="border-t border-white/[0.07] pt-4 space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="hl-label mb-0">{{ L('默认背景壁纸', 'Default Wallpaper') }}</div>
          <div class="hl-segmented">
            <button
              v-for="tab in [
                { key: 'none', label: L('主题默认', 'Theme'), icon: Sparkles },
                { key: 'preset', label: L('内置精选', 'Built-in'), icon: ImageIcon },
                { key: 'bing', label: L('必应每日', 'Bing'), icon: Globe },
                { key: 'url', label: L('自定义 URL', 'Custom URL'), icon: Link2 }
              ]"
              :key="tab.key"
              type="button"
              @click="setWallpaperMode(tab.key as WallpaperMode)"
              :class="[
                'inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1 text-xs font-medium cursor-pointer transition-colors',
                config.wallpaper.mode === tab.key ? 'bg-sky-400/20 text-sky-200' : 'text-zinc-400 hover:text-zinc-200'
              ]"
            >
              <component :is="tab.icon" class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ tab.label }}</span>
            </button>
          </div>
        </div>

        <div v-if="config.wallpaper.mode === 'preset'" class="grid grid-cols-2 sm:grid-cols-3 gap-3">
          <button
            v-for="wp in BUILTIN_WALLPAPERS"
            :key="wp.id"
            type="button"
            @click="config.wallpaper.presetId = wp.id"
            :class="[
              'overflow-hidden rounded-xl border text-left transition-all cursor-pointer',
              config.wallpaper.presetId === wp.id
                ? 'border-sky-400 ring-2 ring-sky-400/25'
                : 'border-white/10 hover:border-white/25'
            ]"
          >
            <img :src="wp.dataUrl" :alt="getWallpaperName(wp)" class="h-20 w-full object-cover" />
            <div class="p-2 bg-zinc-900/90">
              <div class="text-xs font-medium text-zinc-100 truncate">{{ getWallpaperName(wp) }}</div>
              <div class="text-[11px] text-zinc-400 truncate">{{ getWallpaperSubtitle(wp) }}</div>
            </div>
          </button>
        </div>

        <div v-else-if="config.wallpaper.mode === 'bing'" class="space-y-2.5">
          <div v-if="bingLoading" class="text-xs text-zinc-400">{{ L('正在加载必应每日壁纸列表...', 'Loading Bing wallpapers...') }}</div>
          <div v-else-if="bingItems.length === 0" class="text-xs text-zinc-400">
            {{ L('未能拉取必应壁纸预览（离线或网络受限），保存后默认将使用第 0 张（今日壁纸）。', 'Could not load Bing wallpaper list; index 0 (today) will be used by default.') }}
          </div>
          <div v-else class="grid grid-cols-2 sm:grid-cols-4 gap-2.5">
            <button
              v-for="item in bingItems"
              :key="item.idx"
              type="button"
              @click="config.wallpaper.bingIdx = item.idx"
              :class="[
                'overflow-hidden rounded-xl border text-left transition-all cursor-pointer',
                config.wallpaper.bingIdx === item.idx
                  ? 'border-sky-400 ring-2 ring-sky-400/25'
                  : 'border-white/10 hover:border-white/25'
              ]"
            >
              <img :src="item.image_url" :alt="item.title" class="h-16 w-full object-cover" />
              <div class="p-2 bg-zinc-900/90 text-[11px] text-zinc-200 truncate">{{ item.title }}</div>
            </button>
          </div>
        </div>

        <div v-else-if="config.wallpaper.mode === 'url'">
          <label for="def-wp-url" class="hl-label">{{ L('壁纸图片链接 (http/https)', 'Wallpaper Image URL (http/https)') }}</label>
          <input
            id="def-wp-url"
            v-model="config.wallpaper.customUrl"
            type="url"
            class="hl-input font-mono text-[13px]"
            placeholder="https://example.com/wallpaper.jpg"
          />
        </div>

        <div v-if="config.wallpaper.mode !== 'none'" class="grid grid-cols-1 sm:grid-cols-2 gap-4 pt-1">
          <div>
            <div class="flex justify-between text-xs text-zinc-300 mb-1">
              <span>{{ L('背景模糊度', 'Blur') }}</span>
              <span class="font-mono tabular-nums">{{ config.wallpaper.blur }}px</span>
            </div>
            <input v-model.number="config.wallpaper.blur" type="range" min="0" max="24" class="w-full accent-sky-400" />
          </div>
          <div>
            <div class="flex justify-between text-xs text-zinc-300 mb-1">
              <span>{{ L('暗角遮罩强度', 'Dimming') }}</span>
              <span class="font-mono tabular-nums">{{ config.wallpaper.dim }}%</span>
            </div>
            <input v-model.number="config.wallpaper.dim" type="range" min="0" max="80" class="w-full accent-sky-400" />
          </div>
        </div>
      </div>
    </section>

    <BookmarkModal
      :open="bookmarkModalOpen"
      :bookmark="editingBookmark"
      :existing-groups="editableBookmarkGroups"
      @close="bookmarkModalOpen = false"
      @save="handleSaveBookmark"
    />
  </div>
</template>
