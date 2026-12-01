<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ExternalLink, Pencil, Trash2, ArrowUp, ArrowDown } from 'lucide-vue-next'
import type { CardDensity, PortalTheme, PortalViewMode } from '@/utils/portalTheme'
import { buildSiteFaviconUrl, displayBookmarkGroup, getHostDisplay, type NavBookmark } from '@/utils/portalNav'
import { L } from '@/i18n'

const props = defineProps<{
  bookmark: NavBookmark
  theme: PortalTheme
  viewMode: PortalViewMode
  density: CardDensity
  manageMode: boolean
  canMoveUp: boolean
  canMoveDown: boolean
}>()

const emit = defineEmits<{
  (e: 'edit', bookmark: NavBookmark): void
  (e: 'delete', bookmark: NavBookmark): void
  (e: 'move-up', bookmark: NavBookmark): void
  (e: 'move-down', bookmark: NavBookmark): void
}>()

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
      }
    case 'sm':
      return {
        pad: props.viewMode === 'compact' ? 'p-2.5' : 'p-3.5',
        iconWrap: 'h-9 w-9 rounded-xl',
        iconImg: 'h-5 w-5',
        title: 'text-[13px]',
        desc: 'text-xs',
      }
    default:
      return {
        pad: props.viewMode === 'compact' ? 'p-3' : 'p-4',
        iconWrap: 'h-11 w-11 rounded-[13px]',
        iconImg: 'h-6 w-6',
        title: 'text-sm',
        desc: 'text-[13px]',
      }
  }
})
</script>

<template>
  <!-- 紧凑模式 -->
  <article
    v-if="viewMode === 'compact'"
    :class="[
      'service-card-shell group relative flex items-center gap-3 rounded-2xl border transition-[transform,border-color,background-color,box-shadow] duration-200 hover:-translate-y-0.5',
      theme.cardBg,
      theme.cardHover,
      densityClasses.pad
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
          :href="bookmark.url"
          target="_blank"
          rel="noopener noreferrer"
          class="after:absolute after:inset-0 focus:outline-none focus-visible:underline"
        >
          {{ bookmark.name }}
        </a>
      </h3>
      <div :class="['truncate text-xs', theme.textSecondary]">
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
        v-if="manageMode && canMoveUp"
        type="button"
        @click.stop.prevent="emit('move-up', bookmark)"
        :class="['rounded-lg border p-1 transition-[background-color,color] duration-150 cursor-pointer', theme.subtleBtn]"
        :aria-label="L(`前移 ${bookmark.name}`, `Move ${bookmark.name} up`)"
        :title="L('前移', 'Move up')"
      >
        <ArrowUp class="h-3 w-3" aria-hidden="true" />
      </button>
      <button
        v-if="manageMode && canMoveDown"
        type="button"
        @click.stop.prevent="emit('move-down', bookmark)"
        :class="['rounded-lg border p-1 transition-[background-color,color] duration-150 cursor-pointer', theme.subtleBtn]"
        :aria-label="L(`后移 ${bookmark.name}`, `Move ${bookmark.name} down`)"
        :title="L('后移', 'Move down')"
      >
        <ArrowDown class="h-3 w-3" aria-hidden="true" />
      </button>
      <button
        type="button"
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
        @click.stop.prevent="emit('delete', bookmark)"
        class="rounded-lg border border-rose-500/30 bg-rose-500/10 p-1 text-rose-300 hover:bg-rose-500/20 transition-[background-color,color] duration-150 cursor-pointer"
        :aria-label="L(`删除 ${bookmark.name}`, `Delete ${bookmark.name}`)"
        :title="L('删除', 'Delete')"
      >
        <Trash2 class="h-3 w-3" aria-hidden="true" />
      </button>
    </div>
  </article>

  <!-- 标准卡片 / 预览模式 -->
  <article
    v-else
    :class="[
      'service-card-shell group relative flex flex-col justify-between overflow-hidden rounded-2xl border transition-[transform,border-color,background-color,box-shadow] duration-200 hover:-translate-y-0.5',
      theme.cardBg,
      theme.cardHover,
      densityClasses.pad
    ]"
  >
    <div class="flex items-start gap-3">
      <div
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
            :href="bookmark.url"
            target="_blank"
            rel="noopener noreferrer"
            class="after:absolute after:inset-0 focus:outline-none focus-visible:underline"
          >
            {{ bookmark.name }}
          </a>
        </h3>
        <p :class="['mt-0.5 truncate', theme.textSecondary, densityClasses.desc]">
          {{ bookmark.description || hostDisplay }}
        </p>
      </div>
    </div>

    <div :class="['mt-4 flex items-center justify-between gap-2 border-t pt-2.5 text-xs', theme.divider]">
      <span :class="['truncate font-mono', theme.textMuted]">
        {{ hostDisplay }}<span class="font-sans opacity-80"> · {{ displayBookmarkGroup(bookmark.group) }}</span>
      </span>

      <div class="relative z-10 flex items-center gap-1 shrink-0">
        <div
          :class="[
            'flex items-center gap-1 transition-opacity duration-150',
            manageMode ? 'opacity-100' : 'opacity-0 group-hover:opacity-100 group-focus-within:opacity-100'
          ]"
        >
          <button
            v-if="manageMode && canMoveUp"
            type="button"
            @click.stop.prevent="emit('move-up', bookmark)"
            :class="['rounded-lg border p-1 transition-[background-color,color] duration-150 cursor-pointer', theme.subtleBtn]"
            :aria-label="L(`前移 ${bookmark.name}`, `Move ${bookmark.name} up`)"
            :title="L('前移', 'Move up')"
          >
            <ArrowUp class="h-3 w-3" aria-hidden="true" />
          </button>
          <button
            v-if="manageMode && canMoveDown"
            type="button"
            @click.stop.prevent="emit('move-down', bookmark)"
            :class="['rounded-lg border p-1 transition-[background-color,color] duration-150 cursor-pointer', theme.subtleBtn]"
            :aria-label="L(`后移 ${bookmark.name}`, `Move ${bookmark.name} down`)"
            :title="L('后移', 'Move down')"
          >
            <ArrowDown class="h-3 w-3" aria-hidden="true" />
          </button>
          <button
            type="button"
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
            @click.stop.prevent="emit('delete', bookmark)"
            class="rounded-lg border border-rose-500/30 bg-rose-500/10 p-1 text-rose-300 hover:bg-rose-500/20 transition-[background-color,color] duration-150 cursor-pointer"
            :aria-label="L(`删除 ${bookmark.name}`, `Delete ${bookmark.name}`)"
            :title="L('删除', 'Delete')"
          >
            <Trash2 class="h-3 w-3" aria-hidden="true" />
          </button>
        </div>
        <ExternalLink :class="['h-3.5 w-3.5 opacity-55 group-hover:opacity-100 transition-opacity duration-150', theme.textMuted]" aria-hidden="true" />
      </div>
    </div>
  </article>
</template>
