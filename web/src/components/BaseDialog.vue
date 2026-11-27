<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import { X } from 'lucide-vue-next'
import { attachDialogClosedByFallback, closeTopLayerDialog } from '@/utils/modernWeb'
import { L } from '@/i18n'

const props = withDefaults(
  defineProps<{
    open: boolean
    title: string
    subtitle?: string
    maxWidthClass?: string
    closedBy?: 'any' | 'closerequest' | 'none'
  }>(),
  {
    subtitle: '',
    maxWidthClass: 'max-w-lg',
    closedBy: 'any',
  }
)

const emit = defineEmits<{
  (e: 'close'): void
}>()

const dialogEl = ref<HTMLDialogElement | null>(null)
const titleId = `dlg-title-${useId()}`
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
  if (props.closedBy === 'none') return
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

watch(
  () => props.open,
  (val) => {
    void syncOpenState(val)
  }
)

onMounted(() => {
  const el = dialogEl.value
  if (!el) return
  cleanupFallback = attachDialogClosedByFallback(
    el,
    () => props.closedBy === 'any',
    () => void closeTopLayerDialog(el)
  )
  if (props.open) {
    void syncOpenState(true)
  }
})

onBeforeUnmount(() => {
  cleanupFallback?.()
  if (dialogEl.value?.open) {
    dialogEl.value.close()
  }
})
</script>

<template>
  <dialog
    ref="dialogEl"
    class="mwg-dialog w-full"
    :class="maxWidthClass"
    :aria-labelledby="titleId"
    :closedby="closedBy"
    @cancel="handleCancel"
    @close="handleClose"
  >
    <div class="flex max-h-[92dvh] w-full flex-col overflow-hidden rounded-2xl border border-slate-800 bg-slate-900 text-slate-100 shadow-2xl">
      <div class="flex items-center justify-between gap-3 border-b border-slate-800 px-6 py-4">
        <div class="flex items-center gap-2.5 min-w-0">
          <slot name="icon" />
          <div class="min-w-0">
            <h1 :id="titleId" class="truncate text-base font-semibold text-white">{{ title }}</h1>
            <p v-if="subtitle" class="mt-0.5 text-xs text-slate-400">{{ subtitle }}</p>
          </div>
        </div>
        <button
          type="button"
          :aria-label="L('关闭弹窗', 'Close dialog')"
          @click="requestClose"
          class="shrink-0 rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white transition"
        >
          <X class="h-5 w-5" aria-hidden="true" />
        </button>
      </div>

      <div class="mwg-scroller flex-1 overflow-y-auto">
        <slot :close="requestClose" />
      </div>
    </div>
  </dialog>
</template>
