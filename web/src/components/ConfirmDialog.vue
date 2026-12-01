<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { AlertTriangle } from 'lucide-vue-next'
import { confirmState, resolveConfirm } from '@/composables/useConfirm'
import { attachDialogClosedByFallback, closeTopLayerDialog } from '@/utils/modernWeb'

const dialogEl = ref<HTMLDialogElement | null>(null)
let cleanupFallback: (() => void) | null = null

watch(
  () => confirmState.open,
  async (open) => {
    const el = dialogEl.value
    if (!el) return
    if (open) {
      el.removeAttribute('data-closing')
      if (!el.open) el.showModal()
    } else if (el.open) {
      await closeTopLayerDialog(el)
    }
  }
)

function handleCancel(e: Event) {
  e.preventDefault()
  if (dialogEl.value) dialogEl.value.returnValue = 'cancel'
  void closeTopLayerDialog(dialogEl.value)
}

function handleClose() {
  const el = dialogEl.value
  const val = el?.returnValue || ''
  if (el) {
    el.removeAttribute('data-closing')
    el.returnValue = ''
  }
  if (confirmState.open) {
    resolveConfirm(val === 'confirm')
  }
}

onMounted(() => {
  const el = dialogEl.value
  if (!el) return
  cleanupFallback = attachDialogClosedByFallback(
    el,
    () => true,
    () => {
      el.returnValue = 'cancel'
      void closeTopLayerDialog(el)
    }
  )
})

onBeforeUnmount(() => {
  cleanupFallback?.()
})
</script>

<template>
  <dialog
    ref="dialogEl"
    class="mwg-dialog w-full max-w-md"
    aria-labelledby="mwg-confirm-title"
    closedby="any"
    @cancel="handleCancel"
    @close="handleClose"
  >
    <div
      class="w-full overflow-hidden rounded-2xl border p-6 shadow-[0_24px_70px_-15px_rgba(0,0,0,0.65)]"
      style="background-color: var(--hl-dialog-bg); border-color: var(--hl-dialog-border); color: var(--hl-text);"
    >
      <div class="flex items-start gap-3.5">
        <div
          :class="[
            'flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border',
            confirmState.danger
              ? 'border-rose-500/30 bg-rose-500/15 text-rose-400'
              : 'border-sky-500/30 bg-sky-500/15 text-sky-400'
          ]"
        >
          <AlertTriangle class="h-5 w-5" aria-hidden="true" />
        </div>
        <div class="min-w-0 flex-1">
          <h1 id="mwg-confirm-title" class="text-base font-semibold tracking-tight" style="color: var(--hl-text);">{{ confirmState.title }}</h1>
          <p class="mt-2 text-[13px] leading-relaxed" style="color: var(--hl-text-secondary);">{{ confirmState.message }}</p>
        </div>
      </div>

      <form method="dialog" class="mt-6 flex justify-end gap-2.5">
        <button
          type="submit"
          value="cancel"
          autofocus
          class="hl-btn hl-btn-secondary"
        >
          {{ confirmState.cancelText }}
        </button>
        <button
          type="submit"
          value="confirm"
          :class="[
            'hl-btn font-semibold',
            confirmState.danger ? 'bg-rose-600 text-white hover:bg-rose-500 border border-rose-500/40' : 'hl-btn-primary'
          ]"
        >
          {{ confirmState.confirmText }}
        </button>
      </form>
    </div>
  </dialog>
</template>
