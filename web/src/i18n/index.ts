import { computed, ref, watchEffect } from 'vue'

export type Locale = 'zh-CN' | 'en-US'
export type LocalePreference = 'auto' | Locale

const STORAGE_KEY = 'homelab_locale'
let listenerAttached = false

function normalizeLocale(raw: string | null | undefined): Locale | null {
  if (!raw) return null
  const lower = raw.trim().toLowerCase()
  if (lower === 'en' || lower.startsWith('en-') || lower.startsWith('en_')) {
    return 'en-US'
  }
  if (lower === 'zh' || lower.startsWith('zh-') || lower.startsWith('zh_')) {
    return 'zh-CN'
  }
  return null
}

export function detectBrowserLocale(): Locale {
  if (typeof navigator !== 'undefined') {
    if (Array.isArray(navigator.languages)) {
      for (const candidate of navigator.languages) {
        const matched = normalizeLocale(candidate)
        if (matched) return matched
      }
    }
    const fromNav = normalizeLocale(navigator.language)
    if (fromNav) return fromNav
    return 'en-US'
  }
  return 'zh-CN'
}

function loadInitialPreference(): LocalePreference {
  if (typeof window !== 'undefined') {
    try {
      const params = new URLSearchParams(window.location.search)
      const rawLang = params.get('lang')
      if (rawLang && rawLang.trim().toLowerCase() === 'auto') {
        window.localStorage.removeItem(STORAGE_KEY)
        return 'auto'
      }
      const fromQuery = normalizeLocale(rawLang)
      if (fromQuery) {
        window.localStorage.setItem(STORAGE_KEY, fromQuery)
        return fromQuery
      }
    } catch {
      // ignore invalid URL search
    }
    try {
      const stored = window.localStorage.getItem(STORAGE_KEY)
      if (stored && stored.trim().toLowerCase() === 'auto') {
        return 'auto'
      }
      const fromStorage = normalizeLocale(stored)
      if (fromStorage) return fromStorage
    } catch {
      // ignore storage failure
    }
  }
  return 'auto'
}

export const browserLocale = ref<Locale>(detectBrowserLocale())
export const localePreference = ref<LocalePreference>(loadInitialPreference())
export const locale = computed<Locale>(() =>
  localePreference.value === 'auto' ? browserLocale.value : localePreference.value
)
export const isEn = computed(() => locale.value === 'en-US')
export const isAutoLocale = computed(() => localePreference.value === 'auto')

function syncHtmlLang(next: Locale) {
  if (typeof document !== 'undefined') {
    document.documentElement.lang = next === 'en-US' ? 'en' : 'zh-CN'
  }
}

export function setLocale(next: LocalePreference): void {
  localePreference.value = next
  if (typeof window !== 'undefined') {
    try {
      if (next === 'auto') {
        window.localStorage.removeItem(STORAGE_KEY)
      } else {
        window.localStorage.setItem(STORAGE_KEY, next)
      }
    } catch {
      // ignore storage failure
    }
  }
  syncHtmlLang(locale.value)
}

export function toggleLocale(): void {
  const next: Locale = locale.value === 'en-US' ? 'zh-CN' : 'en-US'
  // 切换回浏览器默认语言时清除手动覆盖，恢复自动跟随
  if (next === browserLocale.value) {
    setLocale('auto')
  } else {
    setLocale(next)
  }
}

export function initLocaleSync(): void {
  syncHtmlLang(locale.value)
  watchEffect(() => {
    syncHtmlLang(locale.value)
  })
  if (typeof window !== 'undefined' && !listenerAttached) {
    listenerAttached = true
    window.addEventListener('languagechange', () => {
      browserLocale.value = detectBrowserLocale()
    })
  }
}

export function L(zh: string, en: string): string {
  return locale.value === 'en-US' ? en : zh
}

export function displaySiteTitle(raw?: string): string {
  const trimmed = (raw || '').trim()
  if (!trimmed || trimmed === '家庭网络门户') {
    return locale.value === 'en-US' ? 'HomeLab Portal' : '家庭网络门户'
  }
  return trimmed
}

export function displayGroupName(raw?: string): string {
  const trimmed = (raw || '').trim()
  if (!trimmed || trimmed === '未分组') {
    return L('未分组', 'Ungrouped')
  }
  if (trimmed === '常用服务') {
    return L('常用服务', 'Common Services')
  }
  if (trimmed === '全部') {
    return L('全部', 'All')
  }
  return trimmed
}

export function formatDateTime(val?: string | number | Date | null): string {
  if (val === undefined || val === null || val === '') return '-'
  const d = val instanceof Date ? val : new Date(val)
  if (Number.isNaN(d.getTime())) return String(val)
  return d.toLocaleString(locale.value === 'en-US' ? 'en-US' : 'zh-CN')
}

export function useI18n() {
  return {
    locale,
    localePreference,
    browserLocale,
    isAutoLocale,
    isEn,
    setLocale,
    toggleLocale,
    L,
    displaySiteTitle,
    displayGroupName,
    formatDateTime,
  }
}
