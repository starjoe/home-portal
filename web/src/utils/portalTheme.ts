import { L } from '@/i18n'

export type PortalViewMode = 'compact' | 'standard' | 'preview'
export type PortalColumnSetting = 0 | 2 | 3 | 4 | 5 | 6
export type CardDensity = 'lg' | 'md' | 'sm'

export interface PortalTheme {
  id: string
  name: string
  subtitle: string
  isDark: boolean
  swatch: [string, string, string]
  accentHex: string
  accentHoverHex: string
  surfaceRgb: string
  surfaceHoverRgb: string
  panelRgb: string
  pageBg: string
  headerBg: string
  headerScrolledBg: string
  panelBg: string
  textPrimary: string
  textSecondary: string
  textMuted: string
  cardBg: string
  cardHover: string
  iconBox: string
  pillActive: string
  pillIdle: string
  inputCls: string
  subtleBtn: string
  accentBtn: string
  accentText: string
  accentSoft: string
  segmentedBg: string
  segmentedActive: string
  divider: string
  previewFrameBg: string
}

export const PORTAL_THEMES: PortalTheme[] = [
  {
    id: 'aurora',
    name: '深海极光',
    subtitle: '黑曜底色 · 冷冽极光',
    isDark: true,
    swatch: ['#09090b', '#141418', '#38bdf8'],
    accentHex: '#38bdf8',
    accentHoverHex: '#7dd3fc',
    surfaceRgb: '18 18 22',
    surfaceHoverRgb: '26 26 34',
    panelRgb: '17 17 21',
    pageBg: 'bg-[radial-gradient(ellipse_90%_55%_at_50%_-10%,rgba(56,189,248,0.12),transparent_70%)] bg-[#09090b] text-zinc-100',
    headerBg: 'border-white/[0.06] bg-[#09090b]/60',
    headerScrolledBg: 'border-white/[0.1] bg-[#09090b]/88 shadow-[0_8px_30px_rgba(0,0,0,0.45)]',
    panelBg: 'portal-panel border-white/[0.12] shadow-[0_24px_60px_-12px_rgba(0,0,0,0.75)] backdrop-blur-2xl',
    textPrimary: 'text-zinc-100',
    textSecondary: 'text-zinc-300',
    textMuted: 'text-zinc-400',
    cardBg: 'portal-surface border-white/[0.1] shadow-[inset_0_1px_0_rgba(255,255,255,0.06),0_2px_10px_rgba(0,0,0,0.28)] backdrop-blur-xl',
    cardHover: 'portal-surface-hover hover:border-sky-400/40 hover:shadow-[inset_0_1px_0_rgba(255,255,255,0.09),0_12px_28px_-10px_rgba(56,189,248,0.22)]',
    iconBox: 'bg-white/[0.06] border-white/[0.1] text-sky-300',
    pillActive: 'border-sky-400/45 bg-sky-400/18 text-sky-200',
    pillIdle: 'border-white/[0.09] bg-white/[0.04] text-zinc-300 hover:bg-white/[0.08] hover:text-white',
    inputCls: 'border-white/[0.12] bg-[#0d0d11]/85 text-zinc-100 placeholder:text-zinc-500 focus:border-sky-400/70',
    subtleBtn: 'portal-subtle-btn border-white/[0.12] text-zinc-200 hover:border-white/[0.2] hover:text-white backdrop-blur-md',
    accentBtn: 'bg-sky-400 text-zinc-950 font-semibold hover:bg-sky-300 shadow-[0_1px_2px_rgba(0,0,0,0.3),inset_0_1px_0_rgba(255,255,255,0.35)]',
    accentText: 'text-sky-400',
    accentSoft: 'bg-sky-400/14 text-sky-200 border-sky-400/30',
    segmentedBg: 'portal-chip border-white/[0.1] backdrop-blur-md',
    segmentedActive: 'bg-white/[0.16] text-white shadow-[inset_0_1px_0_rgba(255,255,255,0.14)]',
    divider: 'border-white/[0.08]',
    previewFrameBg: 'bg-[#09090b] border-white/[0.08]',
  },
  {
    id: 'daylight',
    name: '晴空画廊',
    subtitle: '素净纸感 · 日间护眼',
    isDark: false,
    swatch: ['#f5f6f8', '#ffffff', '#0284c7'],
    accentHex: '#0284c7',
    accentHoverHex: '#0369a1',
    surfaceRgb: '255 255 255',
    surfaceHoverRgb: '255 255 255',
    panelRgb: '255 255 255',
    pageBg: 'bg-[radial-gradient(ellipse_90%_55%_at_50%_-10%,rgba(2,132,199,0.08),transparent_68%)] bg-[#f5f6f8] text-slate-900',
    headerBg: 'border-slate-900/[0.06] bg-[#f5f6f8]/75',
    headerScrolledBg: 'border-slate-900/[0.1] bg-white/92 shadow-[0_8px_28px_rgba(15,23,42,0.06)]',
    panelBg: 'portal-panel border-slate-900/12 shadow-[0_20px_50px_-12px_rgba(15,23,42,0.18)] backdrop-blur-2xl',
    textPrimary: 'text-slate-900',
    textSecondary: 'text-slate-700',
    textMuted: 'text-slate-600',
    cardBg: 'portal-surface border-slate-900/[0.1] shadow-[0_1px_2px_rgba(15,23,42,0.04),0_6px_20px_-12px_rgba(15,23,42,0.08)] backdrop-blur-xl',
    cardHover: 'portal-surface-hover hover:border-sky-500/50 hover:shadow-[0_12px_28px_-10px_rgba(2,132,199,0.18)]',
    iconBox: 'bg-slate-900/[0.05] border-slate-900/[0.08] text-sky-600',
    pillActive: 'border-sky-600/40 bg-sky-500/12 text-sky-700',
    pillIdle: 'border-slate-900/10 bg-white/70 text-slate-700 hover:border-slate-900/20 hover:bg-white/90 hover:text-slate-900',
    inputCls: 'border-slate-900/12 bg-white/90 text-slate-900 placeholder:text-slate-500 focus:border-sky-600',
    subtleBtn: 'portal-subtle-btn border-slate-900/12 text-slate-800 hover:border-slate-900/22 hover:text-slate-950 backdrop-blur-md',
    accentBtn: 'bg-sky-600 text-white font-semibold hover:bg-sky-700 shadow-sm',
    accentText: 'text-sky-600',
    accentSoft: 'bg-sky-50/90 text-sky-700 border-sky-200',
    segmentedBg: 'portal-chip border-slate-900/12 backdrop-blur-md',
    segmentedActive: 'bg-white text-slate-900 shadow-sm',
    divider: 'border-slate-900/[0.09]',
    previewFrameBg: 'bg-slate-100 border-slate-200',
  },
  {
    id: 'cyber',
    name: '赛博霓虹',
    subtitle: '暗夜矩阵 · 蓝紫流光',
    isDark: true,
    swatch: ['#070412', '#120b24', '#22d3ee'],
    accentHex: '#22d3ee',
    accentHoverHex: '#67e8f9',
    surfaceRgb: '16 10 32',
    surfaceHoverRgb: '24 15 46',
    panelRgb: '13 8 28',
    pageBg: 'bg-[radial-gradient(ellipse_90%_55%_at_75%_-10%,rgba(217,70,239,0.14),transparent_65%),radial-gradient(ellipse_70%_45%_at_20%_0%,rgba(34,211,238,0.1),transparent_65%)] bg-[#070412] text-zinc-100',
    headerBg: 'border-fuchsia-400/15 bg-[#070412]/65',
    headerScrolledBg: 'border-fuchsia-400/25 bg-[#070412]/90 shadow-[0_8px_30px_rgba(217,70,239,0.14)]',
    panelBg: 'portal-panel border-fuchsia-400/25 shadow-[0_24px_60px_-12px_rgba(0,0,0,0.85)] backdrop-blur-2xl',
    textPrimary: 'text-zinc-100',
    textSecondary: 'text-cyan-100/80',
    textMuted: 'text-fuchsia-200/70',
    cardBg: 'portal-surface border-fuchsia-400/22 shadow-[inset_0_1px_0_rgba(255,255,255,0.06)] backdrop-blur-xl',
    cardHover: 'portal-surface-hover hover:border-cyan-400/60 hover:shadow-[0_12px_30px_-10px_rgba(34,211,238,0.25)]',
    iconBox: 'bg-fuchsia-500/12 border-fuchsia-400/25 text-cyan-300',
    pillActive: 'border-cyan-400/50 bg-cyan-400/18 text-cyan-200',
    pillIdle: 'border-fuchsia-400/20 bg-white/[0.04] text-zinc-300 hover:border-cyan-400/40 hover:text-cyan-100',
    inputCls: 'border-fuchsia-400/25 bg-[#0a0614]/85 text-white placeholder:text-zinc-500 focus:border-cyan-400',
    subtleBtn: 'portal-subtle-btn border-fuchsia-400/25 text-fuchsia-100 hover:border-cyan-400/55 hover:text-cyan-100 backdrop-blur-md',
    accentBtn: 'bg-cyan-400 text-zinc-950 font-semibold hover:bg-cyan-300 shadow-[0_0_20px_rgba(34,211,238,0.25)]',
    accentText: 'text-cyan-300',
    accentSoft: 'bg-cyan-400/15 text-cyan-200 border-cyan-400/30',
    segmentedBg: 'portal-chip border-fuchsia-400/20 backdrop-blur-md',
    segmentedActive: 'bg-cyan-400/22 text-cyan-100 shadow-[inset_0_1px_0_rgba(34,211,238,0.25)]',
    divider: 'border-fuchsia-400/18',
    previewFrameBg: 'bg-[#070412] border-fuchsia-400/20',
  },
  {
    id: 'sunset',
    name: '晨曦暖阳',
    subtitle: '深炭琥珀 · 温暖质感',
    isDark: true,
    swatch: ['#110e0c', '#1c1613', '#f59e0b'],
    accentHex: '#f59e0b',
    accentHoverHex: '#fbbf24',
    surfaceRgb: '26 21 18',
    surfaceHoverRgb: '36 29 25',
    panelRgb: '24 20 17',
    pageBg: 'bg-[radial-gradient(ellipse_90%_55%_at_50%_-10%,rgba(245,158,11,0.13),transparent_68%)] bg-[#110e0c] text-stone-100',
    headerBg: 'border-amber-400/10 bg-[#110e0c]/65',
    headerScrolledBg: 'border-amber-400/20 bg-[#110e0c]/90 shadow-[0_8px_30px_rgba(0,0,0,0.45)]',
    panelBg: 'portal-panel border-stone-700/80 shadow-2xl backdrop-blur-2xl',
    textPrimary: 'text-stone-100',
    textSecondary: 'text-stone-300',
    textMuted: 'text-stone-400',
    cardBg: 'portal-surface border-white/[0.1] shadow-[inset_0_1px_0_rgba(255,255,255,0.06)] backdrop-blur-xl',
    cardHover: 'portal-surface-hover hover:border-amber-400/45 hover:shadow-[0_12px_28px_-10px_rgba(245,158,11,0.2)]',
    iconBox: 'bg-amber-500/12 border-amber-500/22 text-amber-300',
    pillActive: 'border-amber-400/45 bg-amber-400/18 text-amber-200',
    pillIdle: 'border-white/[0.1] bg-white/[0.04] text-stone-300 hover:bg-white/[0.08] hover:text-stone-100',
    inputCls: 'border-stone-700/80 bg-[#14100e]/85 text-stone-100 placeholder:text-stone-500 focus:border-amber-400',
    subtleBtn: 'portal-subtle-btn border-stone-600/75 text-stone-200 hover:border-amber-400/45 hover:text-white backdrop-blur-md',
    accentBtn: 'bg-amber-400 text-stone-950 font-semibold hover:bg-amber-300 shadow-sm',
    accentText: 'text-amber-400',
    accentSoft: 'bg-amber-400/15 text-amber-200 border-amber-400/30',
    segmentedBg: 'portal-chip border-white/[0.1] backdrop-blur-md',
    segmentedActive: 'bg-amber-400/24 text-amber-100',
    divider: 'border-white/[0.09]',
    previewFrameBg: 'bg-[#110e0c] border-stone-800',
  },
  {
    id: 'forest',
    name: '森林幽境',
    subtitle: '深翠松雾 · 沉稳护眼',
    isDark: true,
    swatch: ['#06110e', '#0b1c17', '#34d399'],
    accentHex: '#34d399',
    accentHoverHex: '#6ee7b7',
    surfaceRgb: '11 29 24',
    surfaceHoverRgb: '16 42 35',
    panelRgb: '9 24 20',
    pageBg: 'bg-[radial-gradient(ellipse_90%_55%_at_50%_-10%,rgba(52,211,153,0.12),transparent_68%)] bg-[#06110e] text-emerald-50',
    headerBg: 'border-emerald-400/10 bg-[#06110e]/65',
    headerScrolledBg: 'border-emerald-400/20 bg-[#06110e]/90 shadow-[0_8px_30px_rgba(0,0,0,0.45)]',
    panelBg: 'portal-panel border-emerald-800/80 shadow-2xl backdrop-blur-2xl',
    textPrimary: 'text-emerald-50',
    textSecondary: 'text-emerald-100/80',
    textMuted: 'text-emerald-200/65',
    cardBg: 'portal-surface border-emerald-400/15 shadow-[inset_0_1px_0_rgba(255,255,255,0.06)] backdrop-blur-xl',
    cardHover: 'portal-surface-hover hover:border-emerald-400/45 hover:shadow-[0_12px_28px_-10px_rgba(52,211,153,0.2)]',
    iconBox: 'bg-emerald-500/12 border-emerald-400/22 text-emerald-300',
    pillActive: 'border-emerald-400/45 bg-emerald-400/18 text-emerald-200',
    pillIdle: 'border-emerald-400/15 bg-white/[0.04] text-emerald-100/80 hover:bg-white/[0.08] hover:text-emerald-50',
    inputCls: 'border-emerald-800/70 bg-[#071410]/85 text-emerald-50 placeholder:text-emerald-200/45 focus:border-emerald-400',
    subtleBtn: 'portal-subtle-btn border-emerald-700/70 text-emerald-100 hover:border-emerald-400/50 hover:text-white backdrop-blur-md',
    accentBtn: 'bg-emerald-400 text-emerald-950 font-semibold hover:bg-emerald-300 shadow-sm',
    accentText: 'text-emerald-400',
    accentSoft: 'bg-emerald-400/15 text-emerald-200 border-emerald-400/30',
    segmentedBg: 'portal-chip border-emerald-400/18 backdrop-blur-md',
    segmentedActive: 'bg-emerald-400/24 text-emerald-50',
    divider: 'border-emerald-400/14',
    previewFrameBg: 'bg-[#06110e] border-emerald-900/60',
  },
  {
    id: 'glass',
    name: '星云磨砂',
    subtitle: '弥散星辉 · 高透玻璃',
    isDark: true,
    swatch: ['#131129', '#1e1b4b', '#60a5fa'],
    accentHex: '#60a5fa',
    accentHoverHex: '#93c5fd',
    surfaceRgb: '20 24 48',
    surfaceHoverRgb: '30 36 68',
    panelRgb: '18 22 42',
    pageBg: 'bg-[radial-gradient(ellipse_at_top_left,rgba(99,102,241,0.28),transparent_55%),radial-gradient(ellipse_at_bottom_right,rgba(6,182,212,0.2),transparent_55%)] bg-[#0c0e1d] text-white',
    headerBg: 'border-white/[0.1] bg-white/[0.04] backdrop-blur-2xl',
    headerScrolledBg: 'border-white/[0.16] bg-[#0f1224]/82 backdrop-blur-2xl shadow-[0_8px_32px_rgba(0,0,0,0.35)]',
    panelBg: 'portal-panel border-white/[0.18] backdrop-blur-2xl shadow-2xl',
    textPrimary: 'text-white',
    textSecondary: 'text-slate-200',
    textMuted: 'text-slate-300',
    cardBg: 'portal-surface border-white/[0.16] shadow-[inset_0_1px_0_rgba(255,255,255,0.14)] backdrop-blur-xl',
    cardHover: 'portal-surface-hover hover:border-white/[0.3] hover:shadow-[0_14px_34px_-10px_rgba(99,102,241,0.28)]',
    iconBox: 'bg-white/[0.12] border-white/[0.18] text-sky-200',
    pillActive: 'border-white/35 bg-white/20 text-white',
    pillIdle: 'border-white/[0.12] bg-white/[0.06] text-slate-200 hover:bg-white/[0.12] hover:text-white',
    inputCls: 'border-white/[0.16] bg-white/[0.08] text-white placeholder:text-slate-300/60 focus:border-sky-300',
    subtleBtn: 'portal-subtle-btn border-white/[0.18] text-slate-100 hover:border-white/[0.3] backdrop-blur-md',
    accentBtn: 'bg-sky-400 text-slate-950 font-semibold hover:bg-sky-300 shadow-[0_1px_2px_rgba(0,0,0,0.3),inset_0_1px_0_rgba(255,255,255,0.3)]',
    accentText: 'text-sky-300',
    accentSoft: 'bg-white/15 text-white border-white/25',
    segmentedBg: 'portal-chip border-white/[0.16] backdrop-blur-md',
    segmentedActive: 'bg-white/22 text-white',
    divider: 'border-white/[0.14]',
    previewFrameBg: 'bg-black/35 border-white/[0.14]',
  },
]

export interface PortalPrefs {
  theme: string
  viewMode: PortalViewMode
  columns: PortalColumnSetting
  enableLiveIframe: boolean
  surfaceOpacity: number
}

const PREFS_STORAGE_KEY = 'homelab_portal_prefs_v1'
const PREFS_CUSTOMIZED_KEY = 'homelab_portal_prefs_customized_v1'

export function sanitizePortalPrefs(raw: any): PortalPrefs {
  const parsed = raw && typeof raw === 'object' ? raw : {}
  const themeExists = PORTAL_THEMES.some((t) => t.id === parsed.theme)
  const rawOpacity = Number(parsed.surfaceOpacity)
  const surfaceOpacity = Number.isFinite(rawOpacity)
    ? Math.min(100, Math.max(15, Math.round(rawOpacity)))
    : 75
  return {
    theme: themeExists ? parsed.theme : 'aurora',
    viewMode: ['compact', 'standard', 'preview'].includes(parsed.viewMode) ? parsed.viewMode : 'standard',
    columns: [0, 2, 3, 4, 5, 6].includes(Number(parsed.columns)) ? (Number(parsed.columns) as PortalColumnSetting) : 0,
    enableLiveIframe: typeof parsed.enableLiveIframe === 'boolean' ? parsed.enableLiveIframe : true,
    surfaceOpacity,
  }
}

export function loadPortalPrefs(): PortalPrefs {
  try {
    const raw = localStorage.getItem(PREFS_STORAGE_KEY)
    if (raw) {
      return sanitizePortalPrefs(JSON.parse(raw))
    }
  } catch {
    // ignore storage errors
  }
  return sanitizePortalPrefs(null)
}

export function isPortalPrefsCustomized(): boolean {
  try {
    return localStorage.getItem(PREFS_CUSTOMIZED_KEY) === '1'
  } catch {
    return false
  }
}

export function markPortalPrefsCustomized(val = true): void {
  try {
    if (val) {
      localStorage.setItem(PREFS_CUSTOMIZED_KEY, '1')
    } else {
      localStorage.removeItem(PREFS_CUSTOMIZED_KEY)
    }
  } catch {
    // ignore storage errors
  }
}

export function savePortalPrefs(prefs: PortalPrefs) {
  try {
    localStorage.setItem(PREFS_STORAGE_KEY, JSON.stringify(prefs))
  } catch {
    // ignore storage errors
  }
}

export function getThemeById(id: string): PortalTheme {
  return PORTAL_THEMES.find((t) => t.id === id) || PORTAL_THEMES[0]
}

const THEME_I18N_MAP: Record<string, { nameEn: string; subtitleEn: string }> = {
  aurora: { nameEn: 'Obsidian Aurora', subtitleEn: 'Obsidian base · cool aurora' },
  daylight: { nameEn: 'Daylight Gallery', subtitleEn: 'Crisp paper · eye-friendly' },
  cyber: { nameEn: 'Cyber Neon', subtitleEn: 'Dark matrix · cyan-violet glow' },
  sunset: { nameEn: 'Warm Sunset', subtitleEn: 'Charcoal amber · warm tone' },
  forest: { nameEn: 'Forest Mist', subtitleEn: 'Deep emerald · calm & restful' },
  glass: { nameEn: 'Nebula Glass', subtitleEn: 'Soft aura · frosted glass' },
}

export function getThemeLabel(theme: PortalTheme): string {
  const en = THEME_I18N_MAP[theme.id]?.nameEn
  return en ? L(theme.name, en) : theme.name
}

export function getThemeSubtitle(theme: PortalTheme): string {
  const en = THEME_I18N_MAP[theme.id]?.subtitleEn
  return en ? L(theme.subtitle, en) : theme.subtitle
}

export function computeGridClass(columns: PortalColumnSetting, viewMode: PortalViewMode): string {
  if (columns === 0) {
    if (viewMode === 'compact') {
      return 'grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6'
    }
    if (viewMode === 'preview') {
      return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-3'
    }
    return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4'
  }

  switch (columns) {
    case 2:
      return 'grid-cols-1 sm:grid-cols-2'
    case 3:
      return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-3'
    case 4:
      return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4'
    case 5:
      return 'grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5'
    case 6:
      return 'grid-cols-2 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-6'
  }
}

export function computeCardDensity(columns: PortalColumnSetting, viewMode: PortalViewMode): CardDensity {
  if (columns === 2 || columns === 3) return 'lg'
  if (columns === 5 || columns === 6) return 'sm'
  if (columns === 0 && viewMode === 'compact') return 'sm'
  if (columns === 0 && viewMode === 'preview') return 'lg'
  return 'md'
}
