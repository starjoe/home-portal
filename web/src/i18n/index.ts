import { computed, ref } from 'vue'

export type Locale = 'zh-CN' | 'en-US'

const STORAGE_KEY = 'homelab_locale'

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

function detectInitialLocale(): Locale {
  if (typeof window !== 'undefined') {
    try {
      const params = new URLSearchParams(window.location.search)
      const fromQuery = normalizeLocale(params.get('lang'))
      if (fromQuery) {
        window.localStorage.setItem(STORAGE_KEY, fromQuery)
        return fromQuery
      }
    } catch {
      // ignore invalid URL search
    }
    try {
      const fromStorage = normalizeLocale(window.localStorage.getItem(STORAGE_KEY))
      if (fromStorage) return fromStorage
    } catch {
      // ignore storage failure
    }
  }
  if (typeof navigator !== 'undefined') {
    const fromNav = normalizeLocale(navigator.language)
    if (fromNav) return fromNav
    return 'en-US'
  }
  return 'zh-CN'
}

export const locale = ref<Locale>(detectInitialLocale())
export const isEn = computed(() => locale.value === 'en-US')

function syncHtmlLang(next: Locale) {
  if (typeof document !== 'undefined') {
    document.documentElement.lang = next === 'en-US' ? 'en' : 'zh-CN'
  }
}

export function setLocale(next: Locale): void {
  locale.value = next
  if (typeof window !== 'undefined') {
    try {
      window.localStorage.setItem(STORAGE_KEY, next)
    } catch {
      // ignore storage failure
    }
  }
  syncHtmlLang(next)
}

export function toggleLocale(): void {
  setLocale(locale.value === 'en-US' ? 'zh-CN' : 'en-US')
}

export function initLocaleSync(): void {
  syncHtmlLang(locale.value)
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
    isEn,
    setLocale,
    toggleLocale,
    L,
    displaySiteTitle,
    displayGroupName,
    formatDateTime,
  }
}
