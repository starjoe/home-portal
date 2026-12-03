import { nextTick, onBeforeUnmount, ref, type ComputedRef, type Ref } from 'vue'
import { L } from '@/i18n'

export interface GridDragItemMeta {
  key: string
  label: string
}

export interface UsePortalGridDragOptions {
  gridRef: Ref<HTMLElement | null>
  enabled: ComputedRef<boolean>
  items: ComputedRef<GridDragItemMeta[]>
  onReorder: (fromKey: string, toKey: string) => void
  onRestoreOrder: (orderSnapshot: string[]) => void
  getOrderSnapshot: () => string[]
}

const EDGE_SCROLL_ZONE_PX = 72
const MAX_SCROLL_PX_PER_FRAME = 14
const FLIP_DURATION_MS = 220

export function usePortalGridDrag(options: UsePortalGridDragOptions) {
  const draggingKey = ref<string | null>(null)
  const keyboardGrabbedKey = ref<string | null>(null)
  const announcement = ref('')
  const dragTx = ref(0)
  const dragTy = ref(0)

  let activePointerId: number | null = null
  let pendingKey: string | null = null
  let captureTarget: HTMLElement | null = null
  let startClientX = 0
  let startClientY = 0
  let startDocX = 0
  let startDocY = 0
  let lastClientX = 0
  let lastClientY = 0
  let initialSlotDocLeft = 0
  let initialSlotDocTop = 0
  let originOrder: string[] = []
  let pointerType = 'mouse'
  let isSwapping = false
  let scrollRafId: number | null = null
  let lastScrollFrameTs = 0

  let keyboardOriginOrder: string[] = []
  let ignoringBlur = false

  function prefersReducedMotion(): boolean {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false
    return window.matchMedia('(prefers-reduced-motion: reduce)').matches
  }

  function findItemEl(key: string): HTMLElement | null {
    const grid = options.gridRef.value
    if (!grid) return null
    const escaped = typeof CSS !== 'undefined' && typeof CSS.escape === 'function' ? CSS.escape(key) : key
    return grid.querySelector<HTMLElement>(`[data-drag-item="${escaped}"]`)
  }

  function getAllItemEls(): HTMLElement[] {
    const grid = options.gridRef.value
    if (!grid) return []
    return Array.from(grid.querySelectorAll<HTMLElement>('[data-drag-item]'))
  }

  function snapshotRects(excludeKey?: string | null): Map<HTMLElement, DOMRect> {
    const map = new Map<HTMLElement, DOMRect>()
    for (const el of getAllItemEls()) {
      if (excludeKey && el.dataset.dragItem === excludeKey) continue
      map.set(el, el.getBoundingClientRect())
    }
    return map
  }

  function playFlipAnimations(beforeRects: Map<HTMLElement, DOMRect>, excludeKey?: string | null) {
    if (prefersReducedMotion()) return
    for (const el of getAllItemEls()) {
      if (excludeKey && el.dataset.dragItem === excludeKey) continue
      const prev = beforeRects.get(el)
      if (!prev) continue
      const next = el.getBoundingClientRect()
      const dx = prev.left - next.left
      const dy = prev.top - next.top
      if (Math.abs(dx) < 1 && Math.abs(dy) < 1) continue
      if (typeof el.animate === 'function') {
        el.animate(
          [{ translate: `${dx}px ${dy}px` }, { translate: '0 0' }],
          {
            duration: FLIP_DURATION_MS,
            easing: 'cubic-bezier(0.22, 1, 0.36, 1)',
          }
        )
      }
    }
  }

  function updateDragOffset() {
    const key = draggingKey.value
    if (!key) return
    const grid = options.gridRef.value
    const el = findItemEl(key)
    if (!grid || !el) return
    const gridRect = grid.getBoundingClientRect()
    const currentSlotDocLeft = gridRect.left + window.scrollX + el.offsetLeft
    const currentSlotDocTop = gridRect.top + window.scrollY + el.offsetTop
    dragTx.value = (lastClientX + window.scrollX - startDocX) - (currentSlotDocLeft - initialSlotDocLeft)
    dragTy.value = (lastClientY + window.scrollY - startDocY) - (currentSlotDocTop - initialSlotDocTop)
  }

  async function evaluateDropTarget(clientX: number, clientY: number) {
    const activeKey = draggingKey.value
    const grid = options.gridRef.value
    if (!activeKey || !grid || isSwapping) return

    const gridRect = grid.getBoundingClientRect()
    let hitKey: string | null = null

    for (const el of getAllItemEls()) {
      const itemKey = el.dataset.dragItem
      if (!itemKey) continue
      // 使用无 transform 的布局坐标判定命中，避免 FLIP 动画期间抖动
      const left = gridRect.left + el.offsetLeft
      const top = gridRect.top + el.offsetTop
      const right = left + el.offsetWidth
      const bottom = top + el.offsetHeight
      if (clientX >= left && clientX <= right && clientY >= top && clientY <= bottom) {
        hitKey = itemKey
        break
      }
    }

    if (!hitKey || hitKey === activeKey) return

    isSwapping = true
    try {
      const beforeRects = snapshotRects(activeKey)
      options.onReorder(activeKey, hitKey)
      await nextTick()
      updateDragOffset()
      playFlipAnimations(beforeRects, activeKey)
    } finally {
      isSwapping = false
    }
  }

  function stopAutoScroll() {
    if (scrollRafId !== null) {
      cancelAnimationFrame(scrollRafId)
      scrollRafId = null
    }
    lastScrollFrameTs = 0
  }

  function tickAutoScroll(ts: number) {
    if (!draggingKey.value) {
      stopAutoScroll()
      return
    }
    const dt = lastScrollFrameTs ? Math.min(32, ts - lastScrollFrameTs) : 16
    lastScrollFrameTs = ts
    const scale = dt / 16

    let deltaY = 0
    if (lastClientY < EDGE_SCROLL_ZONE_PX) {
      const ratio = Math.min(1.5, (EDGE_SCROLL_ZONE_PX - lastClientY) / EDGE_SCROLL_ZONE_PX)
      deltaY = -Math.ceil(ratio * MAX_SCROLL_PX_PER_FRAME * scale)
    } else if (lastClientY > window.innerHeight - EDGE_SCROLL_ZONE_PX) {
      const ratio = Math.min(1.5, (lastClientY - (window.innerHeight - EDGE_SCROLL_ZONE_PX)) / EDGE_SCROLL_ZONE_PX)
      deltaY = Math.ceil(ratio * MAX_SCROLL_PX_PER_FRAME * scale)
    }

    if (deltaY !== 0) {
      const prevY = window.scrollY
      window.scrollBy(0, deltaY)
      if (window.scrollY !== prevY) {
        updateDragOffset()
        void evaluateDropTarget(lastClientX, lastClientY)
      }
    }

    scrollRafId = requestAnimationFrame(tickAutoScroll)
  }

  function startAutoScroll() {
    if (scrollRafId !== null) return
    lastScrollFrameTs = 0
    scrollRafId = requestAnimationFrame(tickAutoScroll)
  }

  function announceMove(key: string) {
    const idx = options.items.value.findIndex((i) => i.key === key)
    if (idx === -1) return
    const item = options.items.value[idx]
    const pos = idx + 1
    const total = options.items.value.length
    announcement.value = ''
    requestAnimationFrame(() => {
      announcement.value = L(
        `已将「${item.label}」移至第 ${pos} 位（共 ${total} 项）`,
        `Moved "${item.label}" to position ${pos} of ${total}`
      )
    })
  }

  function cleanupPointerListeners() {
    window.removeEventListener('pointermove', onWindowPointerMove)
    window.removeEventListener('pointerup', onWindowPointerUp)
    window.removeEventListener('pointercancel', onWindowPointerCancel)
    window.removeEventListener('keydown', onWindowKeyDown)
    if (captureTarget) {
      captureTarget.removeEventListener('lostpointercapture', onLostPointerCapture)
      if (activePointerId !== null && captureTarget.hasPointerCapture?.(activePointerId)) {
        try {
          captureTarget.releasePointerCapture(activePointerId)
        } catch {
          // ignore
        }
      }
    }
    stopAutoScroll()
    if (typeof document !== 'undefined') {
      document.documentElement.classList.remove('portal-grid-dragging')
    }
    activePointerId = null
    pendingKey = null
    captureTarget = null
    isSwapping = false
  }

  function finishPointerDrag(cancelled: boolean) {
    const activeKey = draggingKey.value
    const releasedTx = dragTx.value
    const releasedTy = dragTy.value
    const savedOriginOrder = [...originOrder]

    draggingKey.value = null
    dragTx.value = 0
    dragTy.value = 0
    cleanupPointerListeners()

    if (!activeKey) return

    if (cancelled) {
      const beforeRects = snapshotRects(null)
      options.onRestoreOrder(savedOriginOrder)
      void nextTick().then(() => {
        playFlipAnimations(beforeRects, null)
      })
      announcement.value = L('已取消排序调整', 'Reordering cancelled')
      return
    }

    const releasedEl = findItemEl(activeKey)
    if (releasedEl && !prefersReducedMotion() && typeof releasedEl.animate === 'function') {
      releasedEl.getAnimations?.().forEach((anim) => anim.finish())
      releasedEl.animate(
        [
          { translate: `${releasedTx}px ${releasedTy}px`, scale: '1.03' },
          { translate: '0 0', scale: '1' },
        ],
        {
          duration: 200,
          easing: 'cubic-bezier(0.22, 1, 0.36, 1)',
        }
      )
    }

    const afterOrder = options.getOrderSnapshot()
    const changed =
      savedOriginOrder.length !== afterOrder.length ||
      savedOriginOrder.some((k, idx) => afterOrder[idx] !== k)
    if (changed) {
      announceMove(activeKey)
    }
  }

  function onWindowPointerMove(event: PointerEvent) {
    if (event.pointerId !== activePointerId || !pendingKey) return
    lastClientX = event.clientX
    lastClientY = event.clientY

    if (!draggingKey.value) {
      const threshold = pointerType === 'touch' ? 2 : 5
      if (Math.hypot(event.clientX - startClientX, event.clientY - startClientY) < threshold) {
        return
      }
      draggingKey.value = pendingKey
      if (typeof document !== 'undefined') {
        document.documentElement.classList.add('portal-grid-dragging')
      }
      startAutoScroll()
    }

    updateDragOffset()
    void evaluateDropTarget(event.clientX, event.clientY)
  }

  function onWindowPointerUp(event: PointerEvent) {
    if (event.pointerId !== activePointerId) return
    finishPointerDrag(false)
  }

  function onWindowPointerCancel(event: PointerEvent) {
    if (event.pointerId !== activePointerId) return
    finishPointerDrag(true)
  }

  function onLostPointerCapture(event: PointerEvent) {
    if (event.pointerId !== activePointerId) return
    finishPointerDrag(false)
  }

  function onWindowKeyDown(event: KeyboardEvent) {
    if (event.key === 'Escape' && activePointerId !== null) {
      event.preventDefault()
      finishPointerDrag(true)
    }
  }

  function onCardPointerDown(key: string, event: PointerEvent) {
    if (!options.enabled.value || activePointerId !== null) return
    if (event.pointerType === 'mouse' && event.button !== 0) return

    const target = event.target as HTMLElement | null
    const handleEl = target?.closest<HTMLElement>('[data-drag-handle]')
    const fromHandle = Boolean(handleEl)

    // 触控设备仅允许通过专用拖拽手柄触发，保留页面其余区域的正常上下滑动
    if (event.pointerType === 'touch' && !fromHandle) {
      return
    }
    if (!fromHandle && target?.closest('button, a, input, select, textarea, [data-no-drag]')) {
      return
    }

    const cardEl = findItemEl(key)
    const grid = options.gridRef.value
    if (!cardEl || !grid) return

    if (fromHandle) {
      event.preventDefault()
    }

    const gridRect = grid.getBoundingClientRect()
    activePointerId = event.pointerId
    pendingKey = key
    pointerType = event.pointerType || 'mouse'
    startClientX = event.clientX
    startClientY = event.clientY
    lastClientX = event.clientX
    lastClientY = event.clientY
    startDocX = event.clientX + window.scrollX
    startDocY = event.clientY + window.scrollY
    initialSlotDocLeft = gridRect.left + window.scrollX + cardEl.offsetLeft
    initialSlotDocTop = gridRect.top + window.scrollY + cardEl.offsetTop
    originOrder = options.getOrderSnapshot()
    dragTx.value = 0
    dragTy.value = 0

    captureTarget = handleEl || cardEl
    try {
      captureTarget.setPointerCapture(event.pointerId)
      captureTarget.addEventListener('lostpointercapture', onLostPointerCapture)
    } catch {
      // ignore if synthetic or unsupported
    }

    window.addEventListener('pointermove', onWindowPointerMove)
    window.addEventListener('pointerup', onWindowPointerUp)
    window.addEventListener('pointercancel', onWindowPointerCancel)
    window.addEventListener('keydown', onWindowKeyDown)
  }

  function detectGridColumnCount(): number {
    const els = getAllItemEls()
    if (els.length <= 1) return 1
    const firstRowTop = els[0].offsetTop
    let cols = 0
    for (const el of els) {
      if (Math.abs(el.offsetTop - firstRowTop) <= 4) {
        cols++
      } else {
        break
      }
    }
    return Math.max(1, cols)
  }

  async function onHandleKeyDown(key: string, event: KeyboardEvent) {
    if (!options.enabled.value) return
    const itemMeta = options.items.value.find((i) => i.key === key)
    if (!itemMeta) return

    if (event.key === ' ' || event.key === 'Enter') {
      event.preventDefault()
      if (keyboardGrabbedKey.value === key) {
        keyboardGrabbedKey.value = null
        const afterOrder = options.getOrderSnapshot()
        const changed =
          keyboardOriginOrder.length !== afterOrder.length ||
          keyboardOriginOrder.some((k, idx) => afterOrder[idx] !== k)
        announcement.value = changed
          ? L(`已放置「${itemMeta.label}」`, `Dropped "${itemMeta.label}"`)
          : L(`已取消抓取「${itemMeta.label}」`, `Released "${itemMeta.label}"`)
      } else {
        keyboardOriginOrder = options.getOrderSnapshot()
        keyboardGrabbedKey.value = key
        announcement.value = L(
          `已抓取「${itemMeta.label}」，使用方向键移动位置，按空格或回车放置，按 Esc 取消`,
          `Grabbed "${itemMeta.label}". Use arrow keys to move, Space or Enter to drop, Escape to cancel`
        )
      }
      return
    }

    if (keyboardGrabbedKey.value !== key) return

    if (event.key === 'Escape') {
      event.preventDefault()
      keyboardGrabbedKey.value = null
      const beforeRects = snapshotRects(null)
      ignoringBlur = true
      options.onRestoreOrder([...keyboardOriginOrder])
      await nextTick()
      const handle = findItemEl(key)?.querySelector<HTMLElement>('[data-drag-handle]')
      findItemEl(key)?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
      handle?.focus({ preventScroll: true })
      playFlipAnimations(beforeRects, null)
      ignoringBlur = false
      announcement.value = L('已取消键盘排序', 'Keyboard reordering cancelled')
      return
    }

    const currentIdx = options.items.value.findIndex((i) => i.key === key)
    if (currentIdx === -1) return

    let delta = 0
    if (event.key === 'ArrowLeft') delta = -1
    else if (event.key === 'ArrowRight') delta = 1
    else if (event.key === 'ArrowUp') delta = -detectGridColumnCount()
    else if (event.key === 'ArrowDown') delta = detectGridColumnCount()
    else return

    event.preventDefault()
    const targetIdx = Math.max(0, Math.min(options.items.value.length - 1, currentIdx + delta))
    if (targetIdx === currentIdx) return

    const targetItem = options.items.value[targetIdx]
    const beforeRects = snapshotRects(null)
    ignoringBlur = true
    options.onReorder(key, targetItem.key)
    await nextTick()
    const itemEl = findItemEl(key)
    const handle = itemEl?.querySelector<HTMLElement>('[data-drag-handle]')
    itemEl?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
    handle?.focus({ preventScroll: true })
    playFlipAnimations(beforeRects, null)
    ignoringBlur = false
    announceMove(key)
  }

  function onHandleBlur(key: string) {
    if (ignoringBlur) return
    if (keyboardGrabbedKey.value === key) {
      keyboardGrabbedKey.value = null
    }
  }

  function getItemStyle(key: string): Record<string, string> | undefined {
    if (draggingKey.value !== key) return undefined
    return {
      transform: `translate3d(${dragTx.value}px, ${dragTy.value}px, 0) scale(1.03)`,
      zIndex: '40',
      pointerEvents: 'none',
      willChange: 'transform',
    }
  }

  onBeforeUnmount(() => {
    cleanupPointerListeners()
  })

  return {
    draggingKey,
    keyboardGrabbedKey,
    announcement,
    getItemStyle,
    onCardPointerDown,
    onHandleKeyDown,
    onHandleBlur,
  }
}
