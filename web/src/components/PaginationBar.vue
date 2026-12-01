<script setup lang="ts">
import { computed, useId } from 'vue'
import { ChevronLeft, ChevronRight, ChevronsLeft, ChevronsRight } from 'lucide-vue-next'
import { L } from '@/i18n'

const props = withDefaults(
  defineProps<{
    page: number
    pageSize: number
    total: number
    pageSizes?: number[]
  }>(),
  {
    pageSizes: () => [10, 20, 50, 100],
  }
)

const emit = defineEmits<{
  (e: 'update:page', value: number): void
  (e: 'update:pageSize', value: number): void
}>()

const sizeSelectId = `page-size-${useId()}`

const totalPages = computed(() => Math.max(1, Math.ceil((props.total || 0) / Math.max(1, props.pageSize))))

const pageItems = computed<Array<number | 'ellipsis-left' | 'ellipsis-right'>>(() => {
  const total = totalPages.value
  const current = Math.min(Math.max(1, props.page), total)
  if (total <= 7) {
    return Array.from({ length: total }, (_, i) => i + 1)
  }
  const items: Array<number | 'ellipsis-left' | 'ellipsis-right'> = [1]
  const start = Math.max(2, current - 1)
  const end = Math.min(total - 1, current + 1)
  if (start > 2) items.push('ellipsis-left')
  for (let p = start; p <= end; p++) {
    items.push(p)
  }
  if (end < total - 1) items.push('ellipsis-right')
  items.push(total)
  return items
})

function goTo(p: number) {
  const clamped = Math.min(Math.max(1, p), totalPages.value)
  if (clamped !== props.page) {
    emit('update:page', clamped)
  }
}

function onSizeChange(e: Event) {
  const val = Number((e.target as HTMLSelectElement).value)
  if (Number.isFinite(val) && val > 0 && val !== props.pageSize) {
    emit('update:pageSize', val)
  }
}
</script>

<template>
  <nav
    :aria-label="L('分页导航', 'Pagination')"
    class="flex flex-wrap items-center justify-between gap-3 text-[13px] text-zinc-400"
  >
    <div class="flex flex-wrap items-center gap-3">
      <span class="tabular-nums">
        {{ L(`共 ${total} 条记录 · 第 ${page} / ${totalPages} 页`, `${total} total · Page ${page} of ${totalPages}`) }}
      </span>
      <div class="flex items-center gap-1.5">
        <label :for="sizeSelectId" class="text-xs text-zinc-500">{{ L('每页', 'Per page') }}</label>
        <select
          :id="sizeSelectId"
          :value="pageSize"
          @change="onSizeChange"
          class="hl-select w-auto min-w-[4.5rem] py-1 px-2 text-xs min-h-[2rem]"
        >
          <option v-for="s in pageSizes" :key="s" :value="s">{{ s }}</option>
        </select>
      </div>
    </div>

    <div class="flex items-center gap-1">
      <button
        type="button"
        :disabled="page <= 1"
        @click="goTo(1)"
        :aria-label="L('首页', 'First page')"
        :title="L('首页', 'First page')"
        class="hl-btn hl-btn-secondary px-2 py-1.5 text-xs"
      >
        <ChevronsLeft class="h-3.5 w-3.5" aria-hidden="true" />
      </button>
      <button
        type="button"
        :disabled="page <= 1"
        @click="goTo(page - 1)"
        :aria-label="L('上一页', 'Previous page')"
        class="hl-btn hl-btn-secondary px-2.5 py-1.5 text-xs"
      >
        <ChevronLeft class="h-3.5 w-3.5" aria-hidden="true" />
        <span class="hidden sm:inline">{{ L('上一页', 'Prev') }}</span>
      </button>

      <template v-for="item in pageItems" :key="String(item)">
        <span v-if="item === 'ellipsis-left' || item === 'ellipsis-right'" class="px-1.5 text-xs text-zinc-500 select-none" aria-hidden="true">…</span>
        <button
          v-else
          type="button"
          @click="goTo(item)"
          :aria-current="item === page ? 'page' : undefined"
          :class="[
            'hl-btn min-w-[2rem] px-2.5 py-1.5 text-xs tabular-nums',
            item === page ? 'hl-btn-primary' : 'hl-btn-secondary'
          ]"
        >
          {{ item }}
        </button>
      </template>

      <button
        type="button"
        :disabled="page >= totalPages"
        @click="goTo(page + 1)"
        :aria-label="L('下一页', 'Next page')"
        class="hl-btn hl-btn-secondary px-2.5 py-1.5 text-xs"
      >
        <span class="hidden sm:inline">{{ L('下一页', 'Next') }}</span>
        <ChevronRight class="h-3.5 w-3.5" aria-hidden="true" />
      </button>
      <button
        type="button"
        :disabled="page >= totalPages"
        @click="goTo(totalPages)"
        :aria-label="L('末页', 'Last page')"
        :title="L('末页', 'Last page')"
        class="hl-btn hl-btn-secondary px-2 py-1.5 text-xs"
      >
        <ChevronsRight class="h-3.5 w-3.5" aria-hidden="true" />
      </button>
    </div>
  </nav>
</template>
