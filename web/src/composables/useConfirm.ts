import { reactive } from 'vue'
import { L } from '@/i18n'

interface ConfirmOptions {
  title?: string
  message: string
  confirmText?: string
  cancelText?: string
  danger?: boolean
}

interface ConfirmState {
  open: boolean
  title: string
  message: string
  confirmText: string
  cancelText: string
  danger: boolean
}

export const confirmState = reactive<ConfirmState>({
  open: false,
  title: '',
  message: '',
  confirmText: '',
  cancelText: '',
  danger: true,
})

let resolver: ((ok: boolean) => void) | null = null

export function confirmAction(opts: ConfirmOptions | string): Promise<boolean> {
  if (resolver) {
    resolver(false)
    resolver = null
  }
  const normalized: ConfirmOptions = typeof opts === 'string' ? { message: opts } : opts
  confirmState.title = normalized.title || L('请确认操作', 'Confirm Action')
  confirmState.message = normalized.message
  confirmState.confirmText = normalized.confirmText || L('确认继续', 'Confirm')
  confirmState.cancelText = normalized.cancelText || L('取消', 'Cancel')
  confirmState.danger = normalized.danger !== false
  confirmState.open = true

  const { promise, resolve } = Promise.withResolvers<boolean>()
  resolver = resolve
  return promise
}

export function resolveConfirm(accepted: boolean): void {
  confirmState.open = false
  if (resolver) {
    const fn = resolver
    resolver = null
    fn(accepted)
  }
}
