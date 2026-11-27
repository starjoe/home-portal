<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  Search, ChevronDown, X, ArrowUpRight, Calculator, Languages,
  Plus, Trash2, Check, Copy, Settings2, Globe
} from 'lucide-vue-next'
import BaseDialog from '@/components/BaseDialog.vue'
import { type PortalService } from '@/api/client'
import type { PortalTheme } from '@/utils/portalTheme'
import { isImeEnter } from '@/utils/modernWeb'
import {
  buildSearchQueryUrl,
  createBookmarkId,
  evaluateSimpleMath,
  getEngineName,
  getEngineShortLabel,
  getHostDisplay,
  looksLikeDirectUrl,
  normalizeHttpUrl,
  type NavBookmark,
  type SearchEngine,
} from '@/utils/portalNav'
import { L, displayGroupName, locale } from '@/i18n'

const props = defineProps<{
  theme: PortalTheme
  engines: SearchEngine[]
  activeEngineId: string
  localKeyword: string
  services: PortalService[]
  bookmarks: NavBookmark[]
  showClock: boolean
  hasWallpaper: boolean
  networkMode: 'auto' | 'lan' | 'wan'
  detectedIsLAN: boolean
}>()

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
    if (results.length >= 4) break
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
    if (results.length >= 4) break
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
  const q = query.value.trim()
  if (!q) return
  window.open(`https://cn.bing.com/translator?text=${encodeURIComponent(q)}`, '_blank', 'noopener,noreferrer')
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

const quickSwitchEngines = computed(() => props.engines.slice(0, 8))
</script>

<template>
  <section :aria-label="L('全网搜索与快捷工具', 'Web search and quick tools')" class="mx-auto mb-7 max-w-3xl">
    <!-- 紧凑时间日期抬头 -->
    <div v-if="showClock" class="mb-4 text-center select-none">
      <div
        :class="[
          'text-4xl sm:text-5xl font-semibold tracking-tight tabular-nums',
          theme.textPrimary,
          hasWallpaper ? 'portal-wallpaper-text-shadow' : ''
        ]"
      >
        {{ timeStr }}
      </div>
      <div
        :class="[
          'mt-1 text-xs font-medium tracking-wide',
          theme.textSecondary,
          hasWallpaper ? 'portal-wallpaper-text-shadow' : ''
        ]"
      >
        {{ dateStr }}
      </div>
    </div>

    <!-- 搜索主框 -->
    <form
      @submit.prevent="submitSearch"
      :class="[
        'relative flex items-center gap-1.5 rounded-2xl border p-1.5 shadow-lg transition',
        theme.cardBg
      ]"
    >
      <!-- 左侧引擎切换按钮（Popover API + CSS Anchor Positioning） -->
      <button
        type="button"
        popovertarget="portal-search-engine-popover"
        @click="toggleEnginePopoverFallback"
        :class="[
          'inline-flex items-center gap-1.5 rounded-xl border px-3 py-2 text-xs font-medium transition shrink-0',
          theme.subtleBtn
        ]"
        :title="L('切换搜索引擎', 'Switch search engine')"
      >
        <span
          class="h-2.5 w-2.5 rounded-full shrink-0"
          :style="{ backgroundColor: activeEngine?.color || '#38bdf8' }"
          aria-hidden="true"
        />
        <span class="max-w-[5.5rem] truncate">{{ activeEngine ? getEngineShortLabel(activeEngine) : L('搜索', 'Search') }}</span>
        <ChevronDown class="h-3.5 w-3.5 opacity-70" aria-hidden="true" />
      </button>

      <!-- 引擎选择弹出层 -->
      <div
        id="portal-search-engine-popover"
        ref="popoverEl"
        popover="auto"
        :aria-label="L('选择搜索引擎', 'Select search engine')"
        :class="['mwg-engine-popover w-72 rounded-2xl border p-2.5 shadow-2xl space-y-1.5', theme.panelBg]"
      >
        <div class="flex items-center justify-between px-2 py-1">
          <span :class="['text-[11px] font-semibold', theme.textSecondary]">{{ L('选择搜索引擎', 'Search Engine') }}</span>
          <button
            type="button"
            @click="openEngineManager"
            class="inline-flex items-center gap-1 text-[11px] text-sky-400 hover:underline"
          >
            <Settings2 class="h-3 w-3" aria-hidden="true" />
            <span>{{ L('自定义引擎', 'Custom') }}</span>
          </button>
        </div>

        <div class="grid grid-cols-2 gap-1.5">
          <button
            v-for="eng in engines"
            :key="eng.id"
            type="button"
            :aria-pressed="eng.id === activeEngineId"
            @click="selectEngine(eng.id)"
            :class="[
              'flex items-center justify-between gap-2 rounded-xl border px-2.5 py-2 text-left text-xs transition',
              eng.id === activeEngineId ? theme.pillActive : theme.pillIdle
            ]"
          >
            <span class="flex items-center gap-2 min-w-0">
              <span
                class="h-2 w-2 rounded-full shrink-0"
                :style="{ backgroundColor: eng.color }"
                aria-hidden="true"
              />
              <span class="truncate font-medium">{{ getEngineName(eng) }}</span>
            </span>
            <Check v-if="eng.id === activeEngineId" class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          </button>
        </div>
      </div>

      <!-- 搜索输入框 -->
      <label for="portal-global-search" class="visually-hidden">{{ L('输入关键词搜索或直达网址', 'Search or enter URL') }}</label>
      <div class="relative flex-1 min-w-0">
        <input
          id="portal-global-search"
          ref="inputEl"
          :value="query"
          @input="handleInput(($event.target as HTMLInputElement).value)"
          @keydown="onInputKeydown"
          type="search"
          enterkeyhint="search"
          autocomplete="off"
          :placeholder="isLocalMode ? L('实时筛选页面中的服务与导航网址...', 'Filter services and bookmarks...') : L(`在 ${activeEngine ? getEngineName(activeEngine) : ''} 中搜索，或输入算式 / 网址 (按 / 聚焦)`, `Search ${activeEngine ? getEngineName(activeEngine) : ''}, or type math / URL (press /)`)"
          :class="[
            'w-full bg-transparent px-2.5 py-2 text-sm focus:outline-none',
            theme.textPrimary,
            'placeholder:text-slate-400/75'
          ]"
        />
      </div>

      <button
        v-if="query"
        type="button"
        @click="clearQuery"
        :aria-label="L('清空输入', 'Clear search')"
        :class="['rounded-xl p-2 transition', theme.textMuted, 'hover:text-sky-400']"
      >
        <X class="h-4 w-4" aria-hidden="true" />
      </button>

      <button
        type="submit"
        class="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-medium text-white hover:bg-sky-400 transition shrink-0 shadow-sm"
      >
        <Search class="h-3.5 w-3.5" aria-hidden="true" />
        <span class="hidden sm:inline">{{ isLocalMode ? L('筛选', 'Filter') : L('搜索', 'Search') }}</span>
      </button>
    </form>

    <!-- 快捷引擎切换条 -->
    <div class="mt-2.5 flex flex-wrap items-center justify-center gap-1.5">
      <button
        v-for="eng in quickSwitchEngines"
        :key="eng.id"
        type="button"
        @click="selectEngine(eng.id)"
        :class="[
          'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11px] font-medium transition',
          eng.id === activeEngineId ? theme.pillActive : theme.pillIdle
        ]"
      >
        <span class="h-1.5 w-1.5 rounded-full" :style="{ backgroundColor: eng.color }" aria-hidden="true" />
        <span>{{ getEngineShortLabel(eng) }}</span>
      </button>
      <button
        type="button"
        @click="openEngineManager"
        :class="['inline-flex items-center gap-1 rounded-full border px-2.5 py-1 text-[11px] transition', theme.pillIdle]"
        :title="L('添加或管理自定义搜索引擎', 'Add or manage custom search engines')"
      >
        <Plus class="h-3 w-3" aria-hidden="true" />
        <span>{{ L('引擎', 'Engines') }}</span>
      </button>
    </div>

    <!-- 智能联想面板（算式计算、直达网址、站内匹配、快速翻译） -->
    <div
      v-if="showSuggestions"
      :class="['mt-2.5 rounded-2xl border p-2.5 space-y-2 shadow-xl', theme.panelBg]"
    >
      <!-- 算式实时计算 -->
      <div
        v-if="mathResult !== null"
        :class="['flex items-center justify-between gap-3 rounded-xl border px-3 py-2', theme.divider]"
      >
        <div class="flex items-center gap-2 min-w-0">
          <Calculator class="h-4 w-4 text-emerald-400 shrink-0" aria-hidden="true" />
          <span :class="['text-xs truncate', theme.textSecondary]">{{ query.trim() }} =</span>
          <span :class="['text-sm font-bold tabular-nums', theme.textPrimary]">{{ mathResult }}</span>
        </div>
        <button
          type="button"
          @click="copyCalcResult"
          :class="['inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 text-[11px] transition shrink-0', theme.subtleBtn]"
        >
          <Check v-if="calcCopied" class="h-3 w-3 text-emerald-400" aria-hidden="true" />
          <Copy v-else class="h-3 w-3" aria-hidden="true" />
          <span>{{ calcCopied ? L('已复制', 'Copied') : L('复制结果', 'Copy') }}</span>
        </button>
      </div>

      <!-- 站内已有服务 / 导航匹配 -->
      <div v-if="quickMatches.length > 0" class="grid grid-cols-1 sm:grid-cols-2 gap-1.5">
        <a
          v-for="item in quickMatches"
          :key="item.key"
          :href="item.url"
          target="_blank"
          rel="noopener noreferrer"
          :class="[
            'flex items-center justify-between gap-2 rounded-xl border px-3 py-2 text-xs transition',
            theme.pillIdle
          ]"
        >
          <span class="flex items-center gap-2 min-w-0">
            <Globe class="h-3.5 w-3.5 text-sky-400 shrink-0" aria-hidden="true" />
            <span :class="['truncate font-medium', theme.textPrimary]">{{ item.name }}</span>
            <span :class="['truncate text-[11px]', theme.textMuted]">{{ item.sub }}</span>
          </span>
          <ArrowUpRight class="h-3.5 w-3.5 shrink-0 opacity-70" aria-hidden="true" />
        </a>
      </div>

      <!-- 快捷工具行：网址直达 & 必应翻译 -->
      <div class="flex flex-wrap items-center gap-2">
        <a
          v-if="directUrlCandidate"
          :href="directUrlCandidate"
          target="_blank"
          rel="noopener noreferrer"
          class="inline-flex items-center gap-1.5 rounded-xl border border-sky-500/40 bg-sky-500/15 px-3 py-1.5 text-xs font-medium text-sky-300 hover:bg-sky-500/25 transition"
        >
          <ArrowUpRight class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ L(`直接访问 ${getHostDisplay(directUrlCandidate)}`, `Open ${getHostDisplay(directUrlCandidate)}`) }}</span>
        </a>

        <button
          type="button"
          @click="openTranslate"
          :class="['inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs transition', theme.subtleBtn]"
        >
          <Languages class="h-3.5 w-3.5 text-sky-400" aria-hidden="true" />
          <span>{{ L('必应翻译', 'Translate') }} "{{ query.trim().slice(0, 24) }}{{ query.trim().length > 24 ? '…' : '' }}"</span>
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
        <form @submit.prevent="handleAddEngine" class="rounded-2xl border border-slate-800 bg-slate-950/60 p-4 space-y-3">
          <div class="text-xs font-semibold text-white">{{ L('新增自定义引擎', 'Add Custom Engine') }}</div>
          <div>
            <label for="custom-engine-name" class="mb-1 block text-xs text-slate-400">{{ L('引擎名称', 'Engine Name') }}</label>
            <input
              id="custom-engine-name"
              v-model="newEngineName"
              type="text"
              :placeholder="L('例如：Docker Hub / 豆瓣', 'e.g. Docker Hub / Wikipedia')"
              class="w-full rounded-xl border border-slate-800 bg-slate-900 px-3 py-2 text-xs text-white placeholder:text-slate-500 focus:border-sky-500 focus:outline-none"
            />
          </div>
          <div>
            <label for="custom-engine-tpl" class="mb-1 block text-xs text-slate-400">{{ L('搜索链接模板', 'Search URL Template') }}</label>
            <input
              id="custom-engine-tpl"
              v-model="newEngineTpl"
              type="url"
              placeholder="https://hub.docker.com/search?q={query}"
              class="w-full rounded-xl border border-slate-800 bg-slate-900 px-3 py-2 text-xs text-white placeholder:text-slate-500 focus:border-sky-500 focus:outline-none"
            />
          </div>
          <p v-if="newEngineError" class="text-xs text-rose-400">{{ newEngineError }}</p>
          <div class="flex justify-end">
            <button
              type="submit"
              class="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-white hover:bg-sky-400 transition"
            >
              <Plus class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('添加引擎', 'Add Engine') }}</span>
            </button>
          </div>
        </form>

        <div class="space-y-2">
          <div class="text-xs font-semibold text-slate-300">{{ L('已有自定义引擎', 'Custom Engines') }}</div>
          <div
            v-if="engines.filter((e) => !e.builtin).length === 0"
            class="rounded-xl border border-dashed border-slate-800 p-4 text-center text-xs text-slate-500"
          >
            {{ L('尚未添加自定义搜索引擎', 'No custom search engines added yet') }}
          </div>
          <div
            v-for="eng in engines.filter((e) => !e.builtin)"
            :key="eng.id"
            class="flex items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-950/60 px-3.5 py-2.5"
          >
            <div class="min-w-0">
              <div class="text-xs font-medium text-white">{{ eng.name }}</div>
              <div class="truncate font-mono text-[11px] text-slate-400">{{ eng.urlTemplate }}</div>
            </div>
            <button
              type="button"
              @click="emit('delete-engine', eng.id)"
              class="shrink-0 rounded-lg p-1.5 text-slate-400 hover:bg-rose-500/15 hover:text-rose-400 transition"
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
