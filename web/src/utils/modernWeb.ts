// 现代 Web 平台能力封装与渐进增强回退

let supportsDisplayTransition: boolean | undefined

export function canTransitionDisplay(): boolean {
  if (supportsDisplayTransition !== undefined) return supportsDisplayTransition
  if (typeof window === 'undefined' || !window.CSS?.supports?.('transition-behavior', 'allow-discrete') || !document.body) {
    return false
  }
  const probe = document.createElement('div')
  probe.style.cssText = 'transition: display 1s allow-discrete !important; display: block;'
  document.body.appendChild(probe)
  getComputedStyle(probe).display
  probe.style.display = 'none'
  supportsDisplayTransition = getComputedStyle(probe).display === 'block'
  probe.remove()
  return supportsDisplayTransition
}

export function supportsTopLayerExit(): boolean {
  if (typeof window === 'undefined') return false
  return Boolean(window.CSS?.supports?.('overlay', 'auto')) && canTransitionDisplay()
}

export async function closeTopLayerDialog(dialog: HTMLDialogElement | null): Promise<void> {
  if (!dialog || !dialog.open) return
  if (!supportsTopLayerExit()) {
    dialog.setAttribute('data-closing', '')
    const animations = dialog.getAnimations({ subtree: true })
    if (animations.length > 0) {
      await Promise.race([
        Promise.allSettled(animations.map((a) => a.finished)),
        new Promise((resolve) => setTimeout(resolve, 400)),
      ])
    }
    if (!dialog.hasAttribute('data-closing')) return
    dialog.removeAttribute('data-closing')
  }
  if (dialog.open) {
    dialog.close()
  }
}

export function attachDialogClosedByFallback(
  dialog: HTMLDialogElement,
  shouldLightDismiss: () => boolean,
  onLightDismiss: () => void
): () => void {
  if (typeof HTMLDialogElement === 'undefined' || 'closedBy' in HTMLDialogElement.prototype) {
    return () => {}
  }
  const isOutside = (e: PointerEvent) => {
    const r = dialog.getBoundingClientRect()
    return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom
  }
  let pressedOutside = false
  const onDown = (e: PointerEvent) => {
    if (!dialog.open || !shouldLightDismiss()) {
      pressedOutside = false
      return
    }
    pressedOutside = isOutside(e)
  }
  const onUp = (e: PointerEvent) => {
    if (pressedOutside && dialog.open && shouldLightDismiss() && isOutside(e)) {
      onLightDismiss()
    }
    pressedOutside = false
  }
  dialog.addEventListener('pointerdown', onDown)
  dialog.addEventListener('pointerup', onUp)
  return () => {
    dialog.removeEventListener('pointerdown', onDown)
    dialog.removeEventListener('pointerup', onUp)
  }
}

// 同步 :user-invalid 与 aria-invalid / aria-describedby，并为老浏览器提供 WeakMap 回退
let validationInitialized = false

export function initAccessibleValidationSync(): void {
  if (validationInitialized || typeof document === 'undefined') return
  validationInitialized = true

  const supportsUserInvalid = typeof CSS !== 'undefined' && CSS.supports?.('selector(:user-invalid)')
  const dirtyState = new WeakMap<Element, { hasInteracted: boolean; hasBlurred: boolean }>()
  const flagged = new WeakSet<Element>()
  const announced = new WeakSet<Element>()

  const announcer = document.createElement('div')
  announcer.setAttribute('aria-live', 'polite')
  announcer.classList.add('visually-hidden')
  document.body.append(announcer)
  let announceTimer: ReturnType<typeof setTimeout> | undefined
  let announcedField: Element | undefined

  const linkError = (el: HTMLElement, shown: boolean) => {
    const errorId = el.dataset.error
    if (!errorId) return
    const ids = (el.getAttribute('aria-describedby') || '')
      .split(/\s+/)
      .filter((id) => id && id !== errorId)
    if (shown) ids.push(errorId)
    if (ids.length) el.setAttribute('aria-describedby', ids.join(' '))
    else el.removeAttribute('aria-describedby')
  }

  const announceError = (el: HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement) => {
    const errorId = el.dataset.error
    if (!errorId) return
    const errorEl = document.getElementById(errorId)
    if (!errorEl) return
    const labelText = el.labels?.[0]?.textContent?.replace(/\s+/g, ' ').trim() || ''
    const errText = errorEl.textContent?.replace(/\s+/g, ' ').trim() || ''
    if (!errText) return
    clearTimeout(announceTimer)
    announcer.textContent = ''
    announcedField = el
    announceTimer = setTimeout(() => {
      announcer.textContent = labelText ? `${labelText}: ${errText}` : errText
    }, 500)
  }

  const isField = (el: EventTarget | null): el is HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement =>
    el instanceof HTMLElement && el.matches('input, select, textarea')

  const syncAria = (el: EventTarget | null, announce = false) => {
    if (!isField(el)) return
    let invalid = false
    if (supportsUserInvalid) {
      invalid = el.matches(':user-invalid')
    } else {
      invalid = el.classList.contains('user-invalid-fallback')
    }

    if (invalid) {
      if (announce && !announced.has(el)) {
        announceError(el)
        announced.add(el)
      }
      el.setAttribute('aria-invalid', 'true')
      linkError(el, true)
      flagged.add(el)
    } else if (flagged.has(el) || el.getAttribute('aria-invalid') !== 'true') {
      el.setAttribute('aria-invalid', 'false')
      linkError(el, false)
      flagged.delete(el)
      announced.delete(el)
      if (announcedField === el) {
        clearTimeout(announceTimer)
        announcer.textContent = ''
      }
    }
  }

  const updateFallbackState = (el: HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement, announce = false) => {
    if (supportsUserInvalid) {
      syncAria(el, announce)
      return
    }
    const isValid = el.validity.valid
    el.classList.toggle('user-invalid-fallback', !isValid)
    el.classList.toggle('user-valid-fallback', isValid)
    syncAria(el, announce)
  }

  document.querySelectorAll('input, select, textarea').forEach((el) => syncAria(el))

  document.addEventListener(
    'focusin',
    (e) => {
      if (isField(e.target) && !e.target.hasAttribute('aria-invalid')) {
        e.target.setAttribute('aria-invalid', 'false')
      }
    },
    true
  )

  document.addEventListener(
    'blur',
    (e) => {
      if (!isField(e.target)) return
      if (!supportsUserInvalid) {
        const st = dirtyState.get(e.target) || { hasInteracted: false, hasBlurred: false }
        st.hasBlurred = true
        dirtyState.set(e.target, st)
        if (st.hasInteracted) updateFallbackState(e.target, true)
        return
      }
      syncAria(e.target, true)
    },
    true
  )

  document.addEventListener('input', (e) => {
    if (!isField(e.target)) return
    if (!supportsUserInvalid) {
      const st = dirtyState.get(e.target) || { hasInteracted: false, hasBlurred: false }
      st.hasInteracted = true
      dirtyState.set(e.target, st)
      if (st.hasBlurred) updateFallbackState(e.target, false)
      return
    }
    if (e.target.hasAttribute('aria-invalid')) syncAria(e.target)
  })

  document.addEventListener(
    'change',
    (e) => {
      if (!isField(e.target)) return
      if (!supportsUserInvalid) {
        const st = dirtyState.get(e.target) || { hasInteracted: false, hasBlurred: false }
        st.hasInteracted = true
        dirtyState.set(e.target, st)
        updateFallbackState(e.target, true)
        return
      }
      syncAria(e.target, true)
    },
    true
  )

  document.addEventListener(
    'invalid',
    (e) => {
      if (!isField(e.target)) return
      announced.add(e.target)
      if (!supportsUserInvalid) {
        dirtyState.set(e.target, { hasInteracted: true, hasBlurred: true })
        updateFallbackState(e.target, false)
        return
      }
      syncAria(e.target)
    },
    true
  )

  document.addEventListener(
    'reset',
    (e) => {
      const form = e.target
      if (!(form instanceof HTMLFormElement)) return
      setTimeout(() => {
        for (const el of Array.from(form.elements)) {
          if (!isField(el)) continue
          dirtyState.delete(el)
          el.classList.remove('user-invalid-fallback', 'user-valid-fallback')
          syncAria(el)
        }
      })
    },
    true
  )
}

export function withViewTransition(update: () => void): void {
  const doc = document as Document & { startViewTransition?: (cb: () => void) => { finished: Promise<void> } }
  const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  if (!doc.startViewTransition || reduced) {
    update()
    return
  }
  doc.startViewTransition(update)
}

export function isImeEnter(event: KeyboardEvent): boolean {
  return event.isComposing || event.keyCode === 229
}
