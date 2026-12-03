<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ExternalLink, Pencil, Trash2, GripVertical } from 'lucide-vue-next'
import type { CardDensity, PortalTheme, PortalViewMode } from '@/utils/portalTheme'
import { buildSiteFaviconUrl, displayUnifiedGroup, getHostDisplay, type NavBookmark } from '@/utils/portalNav'
import { L } from '@/i18n'

const props = defineProps<{
  bookmark: NavBookmark
  theme: PortalTheme
  viewMode: PortalViewMode
  density: CardDensity
  manageMode: boolean
  availableGroups?: string[]
  isDragging?: boolean
  isKeyboardGrabbed?: boolean
  dragDisabled?: boolean
}>()

const emit = defineEmits<{
  (e: 'edit', bookmark: NavBookmark): void
  (e: 'delete', bookmark: NavBookmark): void
  (e: 'change-group', bookmark: NavBookmark, nextGroup: string): void
  (e: 'drag-handle-keydown', event: KeyboardEvent): void
  (e: 'drag-handle-blur'): void
}>()

const selectableGroups = computed(() => {
  const set = new Set<string>(props.availableGroups || [])
  if (props.bookmark.group) {
    set.add(props.bookmark.group)
  }
  return Array.from(set)
})

function onGroupSelect(e: Event) {
  const next = (e.target as HTMLSelectElement).value
  if (next && next !== props.bookmark.group) {
    emit('change-group', props.bookmark, next)
  }
}

const faviconStage = ref<'custom' | 'proxy' | 'direct' | 'failed'>(
  props.bookmark.icon ? 'custom' : 'proxy'
)

watch(
  () => [props.bookmark.id, props.bookmark.url, props.bookmark.icon],
  () => {
    faviconStage.value = props.bookmark.icon ? 'custom' : 'proxy'
  }
)

const hostDisplay = computed(() => getHostDisplay(props.bookmark.url))

const directOriginIcon = computed(() => {
  try {
    return `${new URL(props.bookmark.url).origin}/favicon.ico`
  } catch {
    return ''
  }
})

const iconSrc = computed(() => {
  if (faviconStage.value === 'custom' && props.bookmark.icon) {
    return props.bookmark.icon
  }
  if (faviconStage.value === 'proxy') {
    return buildSiteFaviconUrl(props.bookmark.url)
  }
  if (faviconStage.value === 'direct') {
    return directOriginIcon.value
  }
  return ''
})

const showFaviconImg = computed(() => faviconStage.value !== 'failed' && Boolean(iconSrc.value))

function onFaviconError() {
  if (faviconStage.value === 'custom') {
    faviconStage.value = 'proxy'
    return
  }
  if (faviconStage.value === 'proxy' && directOriginIcon.value) {
    faviconStage.value = 'direct'
    return
  }
  faviconStage.value = 'failed'
}

const initialLetter = computed(() => {
  const ch = (props.bookmark.name || hostDisplay.value || '?').trim().charAt(0)
  return ch.toUpperCase()
})

const darkBadgeColors = [
  'from-sky-500/20 to-indigo-500/20 text-sky-300 border-sky-400/25',
  'from-emerald-500/20 to-teal-500/20 text-emerald-300 border-emerald-400/25',
  'from-amber-500/20 to-orange-500/20 text-amber-300 border-amber-400/25',
  'from-violet-500/20 to-purple-500/20 text-violet-300 border-violet-400/25',
  'from-rose-500/20 to-pink-500/20 text-rose-300 border-rose-400/25',
]

const lightBadgeColors = [
  'from-sky-500/15 to-indigo-500/15 text-sky-700 border-sky-600/25',
  'from-emerald-500/15 to-teal-500/15 text-emerald-700 border-emerald-600/25',
  'from-amber-500/15 to-orange-500/15 text-amber-700 border-amber-600/25',
  'from-violet-500/15 to-purple-500/15 text-violet-700 border-violet-600/25',
  'from-rose-500/15 to-pink-500/15 text-rose-700 border-rose-600/25',
]

const fallbackBadgeCls = computed(() => {
  let hash = 0
  for (let i = 0; i < hostDisplay.value.length; i++) {
    hash = (hash * 31 + hostDisplay.value.charCodeAt(i)) | 0
  }
  const palette = props.theme.isDark ? darkBadgeColors : lightBadgeColors
  return palette[Math.abs(hash) % palette.length]
})

const densityClasses = computed(() => {
  switch (props.density) {
    case 'lg':
      return {
        pad: props.viewMode === 'compact' ? 'p-3.5' : 'p-5',
        iconWrap: 'h-12 w-12 rounded-[14px]',
        iconImg: 'h-7 w-7',
        title: 'text-[15px]',
        desc: 'text-[13px]',
        previewHeight: 'h-48',
      }
    case 'sm':
      return {
        pad: props.viewMode === 'compact' ? 'p-2.5' : 'p-3.5',
        iconWrap: 'h-9 w-9 rounded-xl',
        iconImg: 'h-5 w-5',
        title: 'text-[13px]',
        desc: 'text-xs',
        previewHeight: 'h-28',
      }
    default:
      return {
        pad: props.viewMode === 'compact' ? 'p-3' : 'p-4',
        iconWrap: 'h-11 w-11 rounded-[13px]',
        iconImg: 'h-6 w-6',
        title: 'text-sm',
        desc: 'text-[13px]',
        previewHeight: 'h-36',
      }
  }
})
</script>

<template>
  <!-- 紧凑模式 -->
  <article
    v-if="viewMode === 'compact'"
    :class="[
      'service-card-shell group relative flex items-center gap-3 rounded-2xl border transition-[transform,border-color,background-color,box-shadow] duration-200',
      theme.cardBg,
      densityClasses.pad,
      manageMode && !dragDisabled ? 'cursor-grab' : '',
      isDragging || isKeyboardGrabbed ? 'ring-2 ring-[var(--brand-accent)]/60 shadow-2xl' : '',
      !manageMode ? `hover:-translate-y-0.5 ${theme.cardHover}` : ''
    ]"
  >
    <div
      :class="[
        'relative flex shrink-0 items-center justify-center border overflow-hidden',
        showFaviconImg ? theme.iconBox : `bg-gradient-to-br ${fallbackBadgeCls}`,
        densityClasses.iconWrap
      ]"
    >
      <img
        v-if="showFaviconImg"
        :src="iconSrc"
        :alt="L(`${bookmark.name} 图标`, `${bookmark.name} icon`)"
        loading="lazy"
        :class="['object-contain', densityClasses.iconImg]"
        @error="onFaviconError"
      />
      <span v-else class="text-sm font-bold">{{ initialLetter }}</span>
    </div>

    <div class="min-w-0 flex-1">
      <h3 :class="['truncate font-semibold tracking-tight', theme.textPrimary, densityClasses.title]">
        <a
          v-if="!manageMode"
          :href="bookmark.url"
          target="_blank"
          rel="noopener noreferrer"
          class="after:absolute after:inset-0 focus:outline-none focus-visible:underline"
        >
          {{ bookmark.name }}
        </a>
        <span v-else>{{ bookmark.name }}</span>
      </h3>
      <div v-if="manageMode && selectableGroups.length > 1" class="mt-0.5">
        <select
          data-no-drag
          :value="bookmark.group"
          :aria-label="L(`更改 ${bookmark.name} 所属分组`, `Change group for ${bookmark.name}`)"
          @click.stop
          @change="onGroupSelect"
          :class="[
            'max-w-full rounded-md border px-1.5 py-0.5 text-[11px] bg-transparent cursor-pointer focus:outline-none',
            theme.divider,
            theme.textSecondary
          ]"
        >
          <option
            v-for="g in selectableGroups"
            :key="g"
            :value="g"
            :class="theme.isDark ? 'bg-zinc-900 text-zinc-100' : 'bg-white text-slate-900'"
          >
            {{ displayUnifiedGroup(g) }}
          </option>
        </select>
      </div>
      <div v-else :class="['truncate text-xs', theme.textSecondary]">
        {{ hostDisplay }}
      </div>
    </div>

    <div
      :class="[
        'relative z-10 flex items-center gap-1 transition-opacity duration-150',
        manageMode ? 'opacity-100' : 'opacity-0 group-hover:opacity-100 group-focus-within:opacity-100'
      ]"
    >
      <button
        type="button"
        data-no-drag
        @click.stop.prevent="emit('edit', bookmark)"
        :class="['rounded-lg border p-1 transition-[background-color,color] duration-150 cursor-pointer', theme.subtleBtn]"
        :aria-label="L(`编辑 ${bookmark.name}`, `Edit ${bookmark.name}`)"
        :title="L('编辑', 'Edit')"
      >
        <Pencil class="h-3 w-3" aria-hidden="true" />
      </button>
      <button
        v-if="manageMode"
        type="button"
        data-no-drag
        @click.stop.prevent="emit('delete', bookmark)"
        class="rounded-lg border border-rose-500/30 bg-rose-500/10 p-1 text-rose-300 hover:bg-rose-500/20 transition-[background-color,color] duration-150 cursor-pointer"
        :aria-label="L(`删除 ${bookmark.name}`, `Delete ${bookmark.name}`)"
        :title="L('删除', 'Delete')"
      >
        <Trash2 class="h-3 w-3" aria-hidden="true" />
      </button>
      <button
        v-if="manageMode"
        type="button"
        data-drag-handle
        :disabled="dragDisabled"
        :aria-pressed="Boolean(isKeyboardGrabbed)"
        :aria-label="L(`拖动或按空格调整 ${bookmark.name} 位置`, `Drag or press Space to reorder ${bookmark.name}`)"
        :title="dragDisabled ? L('请先清空搜索关键词再排序', 'Clear search filter to reorder') : L('拖动排序（键盘可按空格抓取）', 'Drag to reorder (Space to grab)')"
        @keydown="emit('drag-handle-keydown', $event)"
        @blur="emit('drag-handle-blur')"
        :class="[
          'portal-drag-handle rounded-lg border p-1 transition-[background-color,color,opacity] duration-150',
          dragDisabled ? 'opacity-35 cursor-not-allowed' : 'cursor-grab active:cursor-grabbing',
          isKeyboardGrabbed ? theme.pillActive : theme.subtleBtn
        ]"
      >
        <GripVertical class="h-3 w-3" aria-hidden="true" />
      </button>
    </div>
  </article>

  <!-- 标准卡片 / 预览模式 -->
  <article
    v-else
    :class="[
      'service-card-shell group relative flex flex-col justify-between overflow-hidden rounded-2xl border transition-[transform,border-color,background-color,box-shadow] duration-200',
      theme.cardBg,
      viewMode === 'preview' ? '' : densityClasses.pad,
      manageMode && !dragDisabled ? 'cursor-grab' : '',
      isDragging || isKeyboardGrabbed ? 'ring-2 ring-[var(--brand-accent)]/60 shadow-2xl' : '',
      !manageMode ? `hover:-translate-y-0.5 ${theme.cardHover}` : ''
    ]"
  >
    <!-- 轻量网页快照头图（仅 preview 模式展示，与 ServiceCard 高度对齐） -->
    <div v-if="viewMode === 'preview'" :class="['border-b', theme.divider]">
      <div class="flex items-center justify-between px-3.5 py-2 bg-black/20">
        <div class="flex items-center gap-1.5" aria-hidden="true">
          <span class="h-2 w-2 rounded-full bg-rose-400/75" />
          <span class="h-2 w-2 rounded-full bg-amber-400/75" />
          <span class="h-2 w-2 rounded-full bg-emerald-400/75" />
        </div>
        <span :class="['max-w-[75%] truncate font-mono text-[11px]', theme.textMuted]">
          {{ hostDisplay }}
        </span>
      </div>

      <div :class="['relative w-full overflow-hidden', theme.previewFrameBg, densityClasses.previewHeight]">
        <div class="relative flex h-full w-full flex-col justify-between p-4 bg-[radial-gradient(ellipse_at_top_right,color-mix(in_oklab,var(--brand-accent),transparent_84%),transparent_70%)]">
          <div class="flex items-start justify-between gap-2">
            <div class="flex items-center gap-2.5 min-w-0">
              <div
                :class="[
                  'flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border overflow-hidden p-1',
                  showFaviconImg ? 'bg-white/10 border-white/15' : `bg-gradient-to-br ${fallbackBadgeCls}`
                ]"
              >
                <img
                  v-if="showFaviconImg"
                  :src="iconSrc"
                  alt=""
                  loading="lazy"
                  class="h-full w-full object-contain"
                  @error="onFaviconError"
                />
                <span v-else class="text-xs font-bold">{{ initialLetter }}</span>
              </div>
              <div class="min-w-0">
                <div :class="['truncate text-[13px] font-semibold', theme.textPrimary]">
                  {{ bookmark.name }}
                </div>
                <div :class="['text-xs', theme.textMuted]">
                  {{ displayUnifiedGroup(bookmark.group) }}
                </div>
              </div>
            </div>
          </div>
          <p :class="['line-clamp-2 text-xs leading-relaxed', theme.textSecondary]">
            {{ bookmark.description || L('点击卡片即可在新标签页快速打开该网址', 'Click card to open this link in a new tab') }}
          </p>
        </div>
      </div>
    </div>

    <div :class="[viewMode === 'preview' ? densityClasses.pad : '', 'flex flex-1 flex-col justify-between']">
      <div class="flex items-start gap-3">
        <div
          v-if="viewMode !== 'preview'"
          :class="[
            'flex shrink-0 items-center justify-center border overflow-hidden',
            showFaviconImg ? theme.iconBox : `bg-gradient-to-br ${fallbackBadgeCls}`,
            densityClasses.iconWrap
          ]"
        >
          <img
            v-if="showFaviconImg"
            :src="iconSrc"
            :alt="L(`${bookmark.name} 图标`, `${bookmark.name} icon`)"
            loading="lazy"
            :class="['object-contain', densityClasses.iconImg]"
            @error="onFaviconError"
          />
          <span v-else class="text-base font-bold">{{ initialLetter }}</span>
        </div>

        <div class="min-w-0 flex-1">
          <h3 :class="['truncate font-semibold tracking-tight', theme.textPrimary, densityClasses.title]">
            <a
              v-if="!manageMode"
              :href="bookmark.url"
              target="_blank"
              rel="noopener noreferrer"
              class="after:absolute after:inset-0 focus:outline-none focus-visible:underline"
            >
              {{ bookmark.name }}
            </a>
            <span v-else>{{ bookmark.name }}</span>
          </h3>
          <p :class="['mt-0.5 truncate', theme.textSecondary, densityClasses.desc]">
            {{ bookmark.description || hostDisplay }}
          </p>
        </div>
      </div>

      <div :class="['mt-4 flex items-center justify-between gap-2 border-t pt-2.5 text-xs', theme.divider]">
        <div class="flex min-w-0 items-center gap-1.5">
          <span :class="['truncate font-mono', theme.textMuted]">
            {{ hostDisplay }}
          </span>
          <select
            v-if="manageMode && selectableGroups.length > 1"
            data-no-drag
            :value="bookmark.group"
            :aria-label="L(`更改 ${bookmark.name} 所属分组`, `Change group for ${bookmark.name}`)"
            @click.stop
            @change="onGroupSelect"
            :class="[
              'max-w-[7.5rem] truncate rounded-md border px-1.5 py-0.5 text-[11px] bg-transparent cursor-pointer focus:outline-none',
              theme.divider,
              theme.textSecondary
            ]"
          >
            <option
              v-for="g in selectableGroups"
              :key="g"
              :value="g"
              :class="theme.isDark ? 'bg-zinc-900 text-zinc-100' : 'bg-white text-slate-900'"
            >
              {{ displayUnifiedGroup(g) }}
            </option>
          </select>
          <span v-else :class="['shrink-0 font-sans opacity-80', theme.textMuted]">
            · {{ displayUnifiedGroup(bookmark.group) }}
          </span>
        </div>

        <div class="relative z-10 flex items-center gap-1 shrink-0">
          <div
            :class="[
              'flex items-center gap-1 transition-opacity duration-150',
              manageMode ? 'opacity-100' : 'opacity-0 group-hover:opacity-100 group-focus-within:opacity-100'
            ]"
          >
            <button
              type="button"
              data-no-drag
              @click.stop.prevent="emit('edit', bookmark)"
              :class="['rounded-lg border p-1 transition-[background-color,color] duration-150 cursor-pointer', theme.subtleBtn]"
              :aria-label="L(`编辑 ${bookmark.name}`, `Edit ${bookmark.name}`)"
              :title="L('编辑', 'Edit')"
            >
              <Pencil class="h-3 w-3" aria-hidden="true" />
            </button>
            <button
              v-if="manageMode"
              type="button"
              data-no-drag
              @click.stop.prevent="emit('delete', bookmark)"
              class="rounded-lg border border-rose-500/30 bg-rose-500/10 p-1 text-rose-300 hover:bg-rose-500/20 transition-[background-color,color] duration-150 cursor-pointer"
              :aria-label="L(`删除 ${bookmark.name}`, `Delete ${bookmark.name}`)"
              :title="L('删除', 'Delete')"
            >
              <Trash2 class="h-3 w-3" aria-hidden="true" />
            </button>
            <button
              v-if="manageMode"
              type="button"
              data-drag-handle
              :disabled="dragDisabled"
              :aria-pressed="Boolean(isKeyboardGrabbed)"
              :aria-label="L(`拖动或按空格调整 ${bookmark.name} 位置`, `Drag or press Space to reorder ${bookmark.name}`)"
              :title="dragDisabled ? L('请先清空搜索关键词再排序', 'Clear search filter to reorder') : L('拖动排序（键盘可按空格抓取）', 'Drag to reorder (Space to grab)')"
              @keydown="emit('drag-handle-keydown', $event)"
              @blur="emit('drag-handle-blur')"
              :class="[
                'portal-drag-handle rounded-lg border p-1 transition-[background-color,color,opacity] duration-150',
                dragDisabled ? 'opacity-35 cursor-not-allowed' : 'cursor-grab active:cursor-grabbing',
                isKeyboardGrabbed ? theme.pillActive : theme.subtleBtn
              ]"
            >
              <GripVertical class="h-3 w-3" aria-hidden="true" />
            </button>
          </div>
          <ExternalLink v-if="!manageMode" :class="['h-3.5 w-3.5 opacity-55 group-hover:opacity-100 transition-opacity duration-150', theme.textMuted]" aria-hidden="true" />
        </div>
      </div>
    </div>
  </article>
</template>
