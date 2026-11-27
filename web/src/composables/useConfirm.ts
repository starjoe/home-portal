import { reactive } from 'vue'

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
  title: '请确认操作',
  message: '',
  confirmText: '确认',
  cancelText: '取消',
  danger: true,
})

let resolver: ((ok: boolean) => void) | null = null

export function confirmAction(opts: ConfirmOptions | string): Promise<boolean> {
  if (resolver) {
    resolver(false)
    resolver = null
  }
  const normalized: ConfirmOptions = typeof opts === 'string' ? { message: opts } : opts
  confirmState.title = normalized.title || '请确认操作'
  confirmState.message = normalized.message
  confirmState.confirmText = normalized.confirmText || '确认继续'
  confirmState.cancelText = normalized.cancelText || '取消'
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
