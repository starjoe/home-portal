<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  Search, X, ArrowUpRight, Calculator, Languages,
  Plus, Trash2, Check, Copy, Settings, Globe
} from 'lucide-vue-next'
import BaseDialog from '@/components/BaseDialog.vue'
import SearchEngineIcon from '@/components/SearchEngineIcon.vue'
import { type PortalService } from '@/api/client'
import type { PortalTheme } from '@/utils/portalTheme'
import { isImeEnter } from '@/utils/modernWeb'
import {
  buildSearchQueryUrl,
  buildTranslateUrl,
  createBookmarkId,
  evaluateSimpleMath,
  getEngineName,
  getHostDisplay,
  getTranslateProviderName,
  looksLikeDirectUrl,
  normalizeHttpUrl,
  type NavBookmark,
  type SearchEngine,
  type TranslateProviderId,
} from '@/utils/portalNav'
import { L, displayGroupName, locale } from '@/i18n'

const props = withDefaults(
  defineProps<{
    theme: PortalTheme
    engines: SearchEngine[]
    activeEngineId: string
    translateProvider?: TranslateProviderId
    localKeyword: string
    services: PortalService[]
    bookmarks: NavBookmark[]
    showClock: boolean
    hasWallpaper: boolean
    networkMode: 'auto' | 'lan' | 'wan'
    detectedIsLAN: boolean
  }>(),
  {
    translateProvider: 'bing',
  }
)

const emit = defineEmits<{
  (e: 'update:activeEngineId', id: string): void
  (e: 'update:localKeyword', val: string): void
  (e: 'add-engine', engine: SearchEngine): void
  (e: 'delete-engine', id: string): void
}>()

const query = ref('')
const inputEl = ref<HTMLInputElement | null>(null)
const popoverEl = ref<HTMLElement | null>(null)
const hasNativePopover = typeof HTMLElement !== 'undefined' && Object.hasOwn(HTMLElement.prototype, 'popover')
const calcCopied = ref(false)
const isFocused = ref(false)

// 实时时钟
const now = ref(new Date())
let clockTimer: ReturnType<typeof setInterval> | undefined

const timeStr = computed(() =>
  now.value.toLocaleTimeString(locale.value === 'en-US' ? 'en-US' : 'zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false })
)
const dateStr = computed(() =>
  now.value.toLocaleDateString(locale.value === 'en-US' ? 'en-US' : 'zh-CN', { month: 'long', day: 'numeric', weekday: 'long' })
)

const activeEngine = computed(
  () => props.engines.find((e) => e.id === props.activeEngineId) || props.engines[0]
)

const isLocalMode = computed(() => activeEngine.value?.id === 'local')

watch(
  () => props.localKeyword,
  (val) => {
    if (isLocalMode.value && query.value !== val) {
      query.value = val
    }
  }
)

function handleInput(val: string) {
  query.value = val
  if (isLocalMode.value) {
    emit('update:localKeyword', val)
  }
}

function selectEngine(id: string) {
  emit('update:activeEngineId', id)
  if (id === 'local') {
    emit('update:localKeyword', query.value)
  } else if (props.localKeyword) {
    emit('update:localKeyword', '')
  }
  hideEnginePopover()
  inputEl.value?.focus()
}

function toggleEnginePopoverFallback() {
  if (hasNativePopover || !popoverEl.value) return
  popoverEl.value.classList.toggle(':popover-open')
}

function hideEnginePopover() {
  if (!popoverEl.value) return
  if (hasNativePopover && typeof popoverEl.value.hidePopover === 'function') {
    try {
      popoverEl.value.hidePopover()
    } catch {
      // ignore if already hidden
    }
  } else {
    popoverEl.value.classList.remove(':popover-open')
  }
}

function resolveServiceHref(svc: PortalService): string {
  const preferLAN =
    props.networkMode === 'lan' ? true : props.networkMode === 'wan' ? false : props.detectedIsLAN
  return preferLAN ? svc.lan_url || svc.wan_url : svc.wan_url || svc.lan_url
}

const mathResult = computed(() => {
  if (isLocalMode.value) return null
  return evaluateSimpleMath(query.value)
})

const directUrlCandidate = computed(() => {
  if (isLocalMode.value) return null
  const q = query.value.trim()
  if (!looksLikeDirectUrl(q)) return null
  return normalizeHttpUrl(q)
})

interface QuickMatchItem {
  key: string
  kind: 'service' | 'bookmark'
  name: string
  sub: string
  url: string
}

const quickMatches = computed<QuickMatchItem[]>(() => {
  const kw = query.value.trim().toLowerCase()
  if (!kw || isLocalMode.value) return []

  const results: QuickMatchItem[] = []
  for (const svc of props.services) {
    if (results.length >= 8) break
    const href = resolveServiceHref(svc)
    if (!href || svc.protocol === 'l4') continue
    if (
      svc.name.toLowerCase().includes(kw) ||
      svc.description.toLowerCase().includes(kw) ||
      svc.group_name.toLowerCase().includes(kw)
    ) {
      results.push({
        key: `svc-${svc.id}`,
        kind: 'service',
        name: svc.name,
        sub: svc.group_name ? displayGroupName(svc.group_name) : L('家庭服务', 'Home Service'),
        url: href,
      })
    }
  }

  for (const bm of props.bookmarks) {
    if (results.length >= 8) break
    if (
      bm.name.toLowerCase().includes(kw) ||
      bm.url.toLowerCase().includes(kw) ||
      bm.description.toLowerCase().includes(kw) ||
      bm.group.toLowerCase().includes(kw)
    ) {
      results.push({
        key: `bm-${bm.id}`,
        kind: 'bookmark',
        name: bm.name,
        sub: getHostDisplay(bm.url),
        url: bm.url,
      })
    }
  }
  return results
})

const showSuggestions = computed(() => {
  const q = query.value.trim()
  if (!q || isLocalMode.value) return false
  if (props.translateProvider === 'none') {
    return mathResult.value !== null || quickMatches.value.length > 0 || directUrlCandidate.value !== null
  }
  return true
})

function submitSearch() {
  const q = query.value.trim()
  if (!q) {
    inputEl.value?.focus()
    return
  }
  if (isLocalMode.value) {
    emit('update:localKeyword', q)
    return
  }
  const targetUrl = buildSearchQueryUrl(activeEngine.value, q)
  if (targetUrl) {
    window.open(targetUrl, '_blank', 'noopener,noreferrer')
  }
}

function onInputKeydown(e: KeyboardEvent) {
  if (e.key === 'Enter' && isImeEnter(e)) {
    e.preventDefault()
    return
  }
  if (e.key === 'Escape') {
    clearQuery()
  }
}

function clearQuery() {
  query.value = ''
  if (isLocalMode.value) {
    emit('update:localKeyword', '')
  }
  inputEl.value?.focus()
}

async function copyCalcResult() {
  if (!mathResult.value) return
  try {
    await navigator.clipboard.writeText(mathResult.value)
    calcCopied.value = true
    setTimeout(() => (calcCopied.value = false), 1500)
  } catch {
    // ignore clipboard failure
  }
}

function openTranslate() {
  const url = buildTranslateUrl(props.translateProvider, query.value)
  if (!url) return
  window.open(url, '_blank', 'noopener,noreferrer')
}

// 自定义搜索引擎管理弹窗
const engineManagerOpen = ref(false)
const newEngineName = ref('')
const newEngineTpl = ref('')
const newEngineError = ref('')

function openEngineManager() {
  hideEnginePopover()
  newEngineError.value = ''
  engineManagerOpen.value = true
}

function handleAddEngine() {
  const name = newEngineName.value.trim()
  let tpl = newEngineTpl.value.trim()
  if (!name) {
    newEngineError.value = L('请输入搜索引擎名称', 'Please enter a search engine name')
    return
  }
  if (!/^https?:\/\//i.test(tpl)) {
    newEngineError.value = L('搜索 URL 必须以 http:// 或 https:// 开头', 'Search URL must start with http:// or https://')
    return
  }
  if (!tpl.includes('{query}') && !tpl.includes('%s')) {
    newEngineError.value = L('搜索 URL 模板必须包含 {query} 或 %s 占位符', 'Search URL template must contain {query} or %s placeholder')
    return
  }
  tpl = tpl.replace(/%s/g, '{query}')
  emit('add-engine', {
    id: `custom-${createBookmarkId()}`,
    name: name.slice(0, 40),
    shortLabel: name.slice(0, 6),
    urlTemplate: tpl,
    color: '#38bdf8',
    builtin: false,
  })
  newEngineName.value = ''
  newEngineTpl.value = ''
  newEngineError.value = ''
}

function handleGlobalKeydown(e: KeyboardEvent) {
  if (typeof document !== 'undefined' && document.querySelector('dialog[open]')) {
    return
  }
  if ((e.ctrlKey || e.metaKey) && !e.altKey && e.key.toLowerCase() === 'k') {
    e.preventDefault()
    inputEl.value?.focus()
    inputEl.value?.select()
    return
  }
  if (e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey) {
    const codeMatch = /^Digit([1-9])$/.exec(e.code)
    const digitStr = codeMatch ? codeMatch[1] : (e.key >= '1' && e.key <= '9' ? e.key : '')
    if (digitStr) {
      const idx = Number(digitStr) - 1
      if (idx >= 0 && idx < props.engines.length) {
        e.preventDefault()
        selectEngine(props.engines[idx].id)
      }
      return
    }
  }
  if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey) return
  const target = e.target as HTMLElement | null
  if (target && (target.matches('input, textarea, select') || target.isContentEditable)) return
  e.preventDefault()
  inputEl.value?.focus()
}

onMounted(() => {
  clockTimer = setInterval(() => {
    now.value = new Date()
  }, 15000)
  window.addEventListener('keydown', handleGlobalKeydown)
})

onBeforeUnmount(() => {
  if (clockTimer) clearInterval(clockTimer)
  window.removeEventListener('keydown', handleGlobalKeydown)
})
</script>

<template>
  <section :aria-label="L('全网搜索与快捷工具', 'Web search and quick tools')" class="mx-auto mb-9 max-w-[46rem]">
    <!-- 舒展时间日期抬头 -->
    <div v-if="showClock" class="mb-7 text-center select-none">
      <div
        :class="[
          'font-semibold tracking-[-0.04em] leading-none tabular-nums',
          theme.textPrimary,
          hasWallpaper ? 'portal-wallpaper-text-shadow' : ''
        ]"
        style="font-size: clamp(3.25rem, 6.5vw, 4.75rem);"
      >
        {{ timeStr }}
      </div>
      <div
        :class="[
          'mt-2.5 text-sm font-medium tracking-wide',
          theme.textSecondary,
          hasWallpaper ? 'portal-wallpaper-text-shadow' : ''
        ]"
      >
        {{ dateStr }}
      </div>
    </div>

    <!-- 极简全圆角胶囊搜索框 -->
    <form
      @submit.prevent="submitSearch"
      :class="[
        'relative flex items-center gap-1.5 rounded-full border px-2 py-1.5 shadow-[0_16px_44px_-14px_rgba(0,0,0,0.45)] transition-[border-color,box-shadow,background-color] duration-200',
        theme.cardBg
      ]"
      :style="isFocused ? {
        borderColor: 'color-mix(in oklab, var(--brand-accent), transparent 30%)',
        boxShadow: '0 0 0 3px color-mix(in oklab, var(--brand-accent), transparent 82%), 0 20px 50px -14px rgba(0, 0, 0, 0.5)'
      } : undefined"
    >
      <!-- 左侧圆形引擎图标触发按钮（Popover API + CSS Anchor Positioning） -->
      <button
        type="button"
        popovertarget="portal-search-engine-popover"
        @click="toggleEnginePopoverFallback"
        :class="[
          'inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-full transition-[background-color,color] duration-150 cursor-pointer',
          theme.textSecondary,
          theme.isDark ? 'hover:bg-white/[0.08] hover:text-white' : 'hover:bg-slate-900/[0.06] hover:text-slate-950'
        ]"
        :aria-label="L(`切换搜索引擎（当前：${activeEngine ? getEngineName(activeEngine) : ''}）`, `Switch search engine (current: ${activeEngine ? getEngineName(activeEngine) : ''})`)"
        :title="activeEngine ? getEngineName(activeEngine) : L('切换搜索引擎', 'Switch search engine')"
      >
        <SearchEngineIcon :engine-id="activeEngine?.id || 'bing'" size-class="h-[18px] w-[18px]" />
      </button>

      <!-- 单列搜索引擎下拉菜单 -->
      <div
        id="portal-search-engine-popover"
        ref="popoverEl"
        popover="auto"
        :aria-label="L('选择搜索引擎', 'Select search engine')"
        :class="['mwg-engine-popover w-60 rounded-2xl border p-1.5 shadow-2xl', theme.panelBg]"
      >
        <div class="space-y-0.5">
          <button
            v-for="(eng, idx) in engines"
            :key="eng.id"
            type="button"
            :aria-pressed="eng.id === activeEngineId"
            @click="selectEngine(eng.id)"
            :class="[
              'flex w-full items-center justify-between gap-3 rounded-xl px-3 py-2 text-left text-[13px] transition-[background-color,color] duration-150 cursor-pointer',
              eng.id === activeEngineId
                ? (theme.isDark ? 'bg-white/[0.11] text-white' : 'bg-slate-900/[0.07] text-slate-950')
                : `${theme.textSecondary} ${theme.isDark ? 'hover:bg-white/[0.06] hover:text-white' : 'hover:bg-slate-900/[0.04] hover:text-slate-950'}`
            ]"
          >
            <span class="flex items-center gap-2.5 min-w-0">
              <SearchEngineIcon
                :engine-id="eng.id"
                size-class="h-4 w-4"
                :class="eng.id === activeEngineId ? theme.accentText : 'opacity-80'"
              />
              <span class="truncate font-medium">{{ getEngineName(eng) }}</span>
            </span>
            <span
              v-if="idx < 9"
              :class="['shrink-0 font-mono text-xs tabular-nums opacity-60', theme.textMuted]"
            >
              Alt+{{ idx + 1 }}
            </span>
          </button>
        </div>

        <div :class="['my-1.5 border-t', theme.divider]" />

        <button
          type="button"
          @click="openEngineManager"
          :class="[
            'flex w-full items-center gap-2.5 rounded-xl px-3 py-2 text-left text-[13px] font-medium transition-[background-color,color] duration-150 cursor-pointer',
            theme.textSecondary,
            theme.isDark ? 'hover:bg-white/[0.06] hover:text-white' : 'hover:bg-slate-900/[0.04] hover:text-slate-950'
          ]"
        >
          <Settings class="h-4 w-4 shrink-0 opacity-80" aria-hidden="true" />
          <span>{{ L('搜索引擎偏好', 'Search Engine Preferences') }}</span>
        </button>
      </div>

      <!-- 搜索输入框 -->
      <label for="portal-global-search" class="visually-hidden">{{ L('输入关键词搜索或直达网址', 'Search or enter URL') }}</label>
      <div class="relative flex-1 min-w-0 flex items-center">
        <input
          id="portal-global-search"
          ref="inputEl"
          :value="query"
          @input="handleInput(($event.target as HTMLInputElement).value)"
          @keydown="onInputKeydown"
          @focus="isFocused = true"
          @blur="isFocused = false"
          type="search"
          enterkeyhint="search"
          autocomplete="off"
          :placeholder="isLocalMode ? L('实时筛选页面中的服务与导航网址...', 'Filter services and bookmarks...') : L(`在 ${activeEngine ? getEngineName(activeEngine) : ''} 中搜索，或输入算式 / 网址`, `Search ${activeEngine ? getEngineName(activeEngine) : ''}, or type math / URL`)"
          :class="[
            'w-full bg-transparent px-2 py-2 text-[15px] sm:text-base focus:outline-none',
            theme.textPrimary,
            'placeholder:opacity-55'
          ]"
        />
      </div>

      <kbd
        v-if="!query && !isFocused"
        aria-hidden="true"
        :class="[
          'hidden sm:inline-flex shrink-0 items-center rounded-md border px-1.5 py-0.5 font-mono text-[11px] leading-none opacity-55 select-none',
          theme.divider,
          theme.textMuted
        ]"
        :title="L('按 / 或 Ctrl+K 聚焦搜索框', 'Press / or Ctrl+K to focus search')"
      >
        /
      </kbd>

      <button
        v-if="query"
        type="button"
        @click="clearQuery"
        :aria-label="L('清空输入', 'Clear search')"
        :class="[
          'inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-full transition-[color,background-color] duration-150 cursor-pointer',
          theme.textMuted,
          theme.isDark ? 'hover:bg-white/[0.08] hover:text-white' : 'hover:bg-slate-900/[0.06] hover:text-slate-950'
        ]"
      >
        <X class="h-4 w-4" aria-hidden="true" />
      </button>

      <!-- 右侧圆形搜索图标提交按钮 -->
      <button
        type="submit"
        :aria-label="isLocalMode ? L('筛选', 'Filter') : L('搜索', 'Search')"
        :title="isLocalMode ? L('筛选', 'Filter') : L('搜索', 'Search')"
        :class="[
          'inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-full transition-[background-color,transform] duration-150 cursor-pointer',
          theme.accentText,
          theme.isDark ? 'hover:bg-white/[0.08]' : 'hover:bg-slate-900/[0.06]'
        ]"
      >
        <Search class="h-[18px] w-[18px]" aria-hidden="true" />
      </button>
    </form>

    <!-- 智能联想面板（算式计算、直达网址、站内匹配、快速翻译） -->
    <div
      v-if="showSuggestions"
      :class="['mt-3 rounded-2xl border p-3.5 space-y-2.5 shadow-2xl', theme.panelBg]"
    >
      <!-- 算式实时计算 -->
      <div
        v-if="mathResult !== null"
        :class="['flex items-center justify-between gap-3 rounded-xl border px-3.5 py-2.5', theme.divider]"
      >
        <div class="flex items-center gap-2.5 min-w-0">
          <Calculator class="h-4 w-4 text-emerald-400 shrink-0" aria-hidden="true" />
          <span :class="['text-sm truncate', theme.textSecondary]">{{ query.trim() }} =</span>
          <span :class="['text-base font-bold tabular-nums', theme.textPrimary]">{{ mathResult }}</span>
        </div>
        <button
          type="button"
          @click="copyCalcResult"
          :class="['inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-[13px] transition-[background-color,color] duration-150 shrink-0 cursor-pointer', theme.subtleBtn]"
        >
          <Check v-if="calcCopied" class="h-3.5 w-3.5 text-emerald-400" aria-hidden="true" />
          <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ calcCopied ? L('已复制', 'Copied') : L('复制结果', 'Copy') }}</span>
        </button>
      </div>

      <!-- 站内已有服务 / 导航匹配 -->
      <div v-if="quickMatches.length > 0" class="grid grid-cols-1 sm:grid-cols-2 gap-2">
        <a
          v-for="item in quickMatches"
          :key="item.key"
          :href="item.url"
          target="_blank"
          rel="noopener noreferrer"
          :class="[
            'flex items-center justify-between gap-2 rounded-xl border px-3.5 py-2.5 text-sm transition-[background-color,border-color] duration-150',
            theme.pillIdle
          ]"
        >
          <span class="flex items-center gap-2 min-w-0">
            <Globe :class="['h-4 w-4 shrink-0', theme.accentText]" aria-hidden="true" />
            <span :class="['truncate font-medium', theme.textPrimary]">{{ item.name }}</span>
            <span :class="['truncate text-[13px]', theme.textMuted]">{{ item.sub }}</span>
          </span>
          <ArrowUpRight class="h-3.5 w-3.5 shrink-0 opacity-70" aria-hidden="true" />
        </a>
      </div>

      <!-- 快捷工具行：网址直达 & 快捷翻译 -->
      <div v-if="directUrlCandidate || translateProvider !== 'none'" class="flex flex-wrap items-center gap-2">
        <a
          v-if="directUrlCandidate"
          :href="directUrlCandidate"
          target="_blank"
          rel="noopener noreferrer"
          :class="['inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-[13px] font-medium transition-[background-color,border-color] duration-150', theme.accentSoft]"
        >
          <ArrowUpRight class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ L(`直接访问 ${getHostDisplay(directUrlCandidate)}`, `Open ${getHostDisplay(directUrlCandidate)}`) }}</span>
        </a>

        <button
          v-if="translateProvider !== 'none'"
          type="button"
          @click="openTranslate"
          :class="['inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-[13px] transition-[background-color,color] duration-150 cursor-pointer', theme.subtleBtn]"
        >
          <Languages :class="['h-3.5 w-3.5', theme.accentText]" aria-hidden="true" />
          <span>{{ getTranslateProviderName(translateProvider) }} "{{ query.trim().slice(0, 24) }}{{ query.trim().length > 24 ? '…' : '' }}"</span>
        </button>
      </div>
    </div>

    <!-- 自定义搜索引擎管理弹窗 -->
    <BaseDialog
      :open="engineManagerOpen"
      :title="L('管理搜索引擎', 'Manage Search Engines')"
      :subtitle="L('添加您自己的常用搜索或站内检索模板（使用 {query} 或 %s 作为关键词占位符）', 'Add your custom search templates (use {query} or %s as the query placeholder)')"
      max-width-class="max-w-lg"
      @close="engineManagerOpen = false"
    >
      <div class="p-6 space-y-5">
        <form @submit.prevent="handleAddEngine" class="hl-card-subtle p-4 space-y-3.5">
          <div class="text-sm font-semibold" style="color: var(--hl-text);">{{ L('新增自定义引擎', 'Add Custom Engine') }}</div>
          <div>
            <label for="custom-engine-name" class="hl-label">{{ L('引擎名称', 'Engine Name') }}</label>
            <input
              id="custom-engine-name"
              v-model="newEngineName"
              type="text"
              :placeholder="L('例如：Docker Hub / 豆瓣', 'e.g. Docker Hub / Wikipedia')"
              class="hl-input"
            />
          </div>
          <div>
            <label for="custom-engine-tpl" class="hl-label">{{ L('搜索链接模板', 'Search URL Template') }}</label>
            <input
              id="custom-engine-tpl"
              v-model="newEngineTpl"
              type="url"
              placeholder="https://hub.docker.com/search?q={query}"
              class="hl-input font-mono text-[13px]"
            />
          </div>
          <p v-if="newEngineError" class="text-[13px] text-rose-400">{{ newEngineError }}</p>
          <div class="flex justify-end">
            <button type="submit" class="hl-btn hl-btn-primary">
              <Plus class="h-4 w-4" aria-hidden="true" />
              <span>{{ L('添加引擎', 'Add Engine') }}</span>
            </button>
          </div>
        </form>

        <div class="space-y-2.5">
          <div class="text-[13px] font-semibold" style="color: var(--hl-text-secondary);">{{ L('已有自定义引擎', 'Custom Engines') }}</div>
          <div
            v-if="engines.filter((e) => !e.builtin).length === 0"
            class="rounded-xl border border-dashed p-5 text-center text-[13px]"
            style="border-color: var(--hl-border-strong); color: var(--hl-text-muted);"
          >
            {{ L('尚未添加自定义搜索引擎', 'No custom search engines added yet') }}
          </div>
          <div
            v-for="eng in engines.filter((e) => !e.builtin)"
            :key="eng.id"
            class="hl-card-subtle flex items-center justify-between gap-3 px-4 py-3"
          >
            <div class="min-w-0">
              <div class="text-sm font-medium" style="color: var(--hl-text);">{{ eng.name }}</div>
              <div class="truncate font-mono text-xs" style="color: var(--hl-text-muted);">{{ eng.urlTemplate }}</div>
            </div>
            <button
              type="button"
              @click="emit('delete-engine', eng.id)"
              class="shrink-0 rounded-lg p-1.5 text-zinc-400 hover:bg-rose-500/15 hover:text-rose-400 transition-[background-color,color] duration-150"
              :aria-label="L(`删除 ${eng.name}`, `Delete ${eng.name}`)"
            >
              <Trash2 class="h-4 w-4" aria-hidden="true" />
            </button>
          </div>
        </div>
      </div>
    </BaseDialog>
  </section>
</template>
