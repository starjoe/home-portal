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
  pageBg: string
  headerBg: string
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
  divider: string
  previewFrameBg: string
}

export const PORTAL_THEMES: PortalTheme[] = [
  {
    id: 'aurora',
    name: '深海极光',
    subtitle: '深邃夜空 + 极光微光',
    isDark: true,
    swatch: ['#020617', '#0f172a', '#0ea5e9'],
    pageBg: 'bg-[radial-gradient(ellipse_at_top,_var(--tw-gradient-stops))] from-slate-900 via-slate-950 to-slate-950 text-slate-100',
    headerBg: 'border-slate-800/70 bg-slate-950/75',
    panelBg: 'border-slate-800 bg-slate-900/95 shadow-2xl',
    textPrimary: 'text-slate-100',
    textSecondary: 'text-slate-400',
    textMuted: 'text-slate-500',
    cardBg: 'border-slate-800/90 bg-slate-900/75 backdrop-blur',
    cardHover: 'hover:border-sky-500/50 hover:bg-slate-900 hover:shadow-lg hover:shadow-sky-500/10',
    iconBox: 'bg-gradient-to-br from-sky-500/20 to-indigo-500/20 border-sky-500/20 text-sky-300',
    pillActive: 'border-sky-500/40 bg-sky-500/15 text-sky-300',
    pillIdle: 'border-slate-800 bg-slate-900/60 text-slate-400 hover:text-slate-200',
    inputCls: 'border-slate-800 bg-slate-900/80 text-slate-100 placeholder:text-slate-500 focus:border-sky-500',
    subtleBtn: 'border-slate-700/80 bg-slate-800/70 text-slate-300 hover:border-slate-600 hover:text-white',
    divider: 'border-slate-800/80',
    previewFrameBg: 'bg-slate-950/90 border-slate-800',
  },
  {
    id: 'daylight',
    name: '晴空极简',
    subtitle: '清爽明亮 · 办公护眼',
    isDark: false,
    swatch: ['#f8fafc', '#ffffff', '#0284c7'],
    pageBg: 'bg-gradient-to-br from-slate-50 via-sky-50/40 to-slate-100 text-slate-900',
    headerBg: 'border-slate-200/80 bg-white/80',
    panelBg: 'border-slate-200 bg-white/95 shadow-xl',
    textPrimary: 'text-slate-900',
    textSecondary: 'text-slate-500',
    textMuted: 'text-slate-400',
    cardBg: 'border-slate-200/90 bg-white/90 shadow-sm backdrop-blur',
    cardHover: 'hover:border-sky-400 hover:bg-white hover:shadow-lg hover:shadow-sky-500/10',
    iconBox: 'bg-gradient-to-br from-sky-50 to-indigo-50 border-sky-200/70 text-sky-600',
    pillActive: 'border-sky-500/40 bg-sky-50 text-sky-700',
    pillIdle: 'border-slate-200 bg-white/80 text-slate-600 hover:text-slate-900',
    inputCls: 'border-slate-200 bg-white text-slate-900 placeholder:text-slate-400 focus:border-sky-500',
    subtleBtn: 'border-slate-200 bg-slate-100 text-slate-700 hover:border-slate-300 hover:bg-slate-200/70',
    divider: 'border-slate-200/80',
    previewFrameBg: 'bg-slate-100 border-slate-200',
  },
  {
    id: 'cyber',
    name: '赛博霓虹',
    subtitle: '暗夜矩阵 + 青紫流光',
    isDark: true,
    swatch: ['#090418', '#160b2e', '#e879f9'],
    pageBg: 'bg-[radial-gradient(ellipse_at_top_right,_var(--tw-gradient-stops))] from-fuchsia-950/50 via-slate-950 to-black text-slate-100',
    headerBg: 'border-fuchsia-500/20 bg-black/75',
    panelBg: 'border-fuchsia-500/30 bg-slate-950/95 shadow-2xl shadow-fuchsia-500/10',
    textPrimary: 'text-fuchsia-50',
    textSecondary: 'text-cyan-200/70',
    textMuted: 'text-fuchsia-300/50',
    cardBg: 'border-fuchsia-500/25 bg-slate-950/80 backdrop-blur',
    cardHover: 'hover:border-cyan-400/70 hover:bg-slate-900/90 hover:shadow-lg hover:shadow-cyan-500/20',
    iconBox: 'bg-gradient-to-br from-fuchsia-500/20 to-cyan-500/20 border-fuchsia-500/30 text-cyan-300',
    pillActive: 'border-cyan-400/50 bg-cyan-500/15 text-cyan-300',
    pillIdle: 'border-fuchsia-500/20 bg-slate-950/70 text-slate-400 hover:text-cyan-200',
    inputCls: 'border-fuchsia-500/30 bg-black/60 text-white placeholder:text-slate-500 focus:border-cyan-400',
    subtleBtn: 'border-fuchsia-500/30 bg-fuchsia-950/30 text-fuchsia-200 hover:border-cyan-400/60 hover:text-cyan-200',
    divider: 'border-fuchsia-500/20',
    previewFrameBg: 'bg-black border-fuchsia-500/25',
  },
  {
    id: 'sunset',
    name: '晨曦暖阳',
    subtitle: '暖调琥珀 · 复古质感',
    isDark: true,
    swatch: ['#1c1117', '#2c181d', '#f59e0b'],
    pageBg: 'bg-[radial-gradient(ellipse_at_top,_var(--tw-gradient-stops))] from-amber-950/40 via-stone-950 to-stone-950 text-stone-100',
    headerBg: 'border-amber-500/15 bg-stone-950/80',
    panelBg: 'border-stone-800 bg-stone-900/95 shadow-2xl',
    textPrimary: 'text-amber-50',
    textSecondary: 'text-stone-400',
    textMuted: 'text-stone-500',
    cardBg: 'border-stone-800 bg-stone-900/80 backdrop-blur',
    cardHover: 'hover:border-amber-500/50 hover:bg-stone-900 hover:shadow-lg hover:shadow-amber-500/10',
    iconBox: 'bg-gradient-to-br from-amber-500/20 to-rose-500/20 border-amber-500/25 text-amber-300',
    pillActive: 'border-amber-500/40 bg-amber-500/15 text-amber-300',
    pillIdle: 'border-stone-800 bg-stone-900/70 text-stone-400 hover:text-stone-200',
    inputCls: 'border-stone-800 bg-stone-950/80 text-stone-100 placeholder:text-stone-500 focus:border-amber-500',
    subtleBtn: 'border-stone-700 bg-stone-800/80 text-stone-300 hover:border-amber-500/40 hover:text-white',
    divider: 'border-stone-800/80',
    previewFrameBg: 'bg-stone-950 border-stone-800',
  },
  {
    id: 'forest',
    name: '森林幽境',
    subtitle: '深翠护眼 · 沉稳静谧',
    isDark: true,
    swatch: ['#031510', '#07241c', '#10b981'],
    pageBg: 'bg-[radial-gradient(ellipse_at_top,_var(--tw-gradient-stops))] from-emerald-950/60 via-slate-950 to-slate-950 text-emerald-50',
    headerBg: 'border-emerald-900/60 bg-slate-950/80',
    panelBg: 'border-emerald-900/70 bg-slate-950/95 shadow-2xl',
    textPrimary: 'text-emerald-50',
    textSecondary: 'text-emerald-200/65',
    textMuted: 'text-emerald-300/40',
    cardBg: 'border-emerald-900/50 bg-emerald-950/35 backdrop-blur',
    cardHover: 'hover:border-emerald-400/50 hover:bg-emerald-950/55 hover:shadow-lg hover:shadow-emerald-500/10',
    iconBox: 'bg-gradient-to-br from-emerald-500/20 to-teal-500/20 border-emerald-500/25 text-emerald-300',
    pillActive: 'border-emerald-400/40 bg-emerald-500/15 text-emerald-300',
    pillIdle: 'border-emerald-900/50 bg-emerald-950/30 text-emerald-200/70 hover:text-emerald-100',
    inputCls: 'border-emerald-900/60 bg-slate-950/70 text-emerald-50 placeholder:text-emerald-200/40 focus:border-emerald-400',
    subtleBtn: 'border-emerald-800/70 bg-emerald-900/35 text-emerald-200 hover:border-emerald-500/50 hover:text-white',
    divider: 'border-emerald-900/50',
    previewFrameBg: 'bg-slate-950 border-emerald-900/60',
  },
  {
    id: 'glass',
    name: '星云磨砂',
    subtitle: '弥散渐变 · 高透玻璃态',
    isDark: true,
    swatch: ['#1e1b4b', '#312e81', '#38bdf8'],
    pageBg: 'bg-gradient-to-br from-indigo-950 via-slate-900 to-cyan-950 text-white',
    headerBg: 'border-white/10 bg-white/5 backdrop-blur-xl',
    panelBg: 'border-white/15 bg-slate-900/85 backdrop-blur-2xl shadow-2xl',
    textPrimary: 'text-white',
    textSecondary: 'text-slate-300',
    textMuted: 'text-slate-400',
    cardBg: 'border-white/15 bg-white/[0.07] backdrop-blur-xl',
    cardHover: 'hover:border-white/35 hover:bg-white/[0.12] hover:shadow-xl hover:shadow-indigo-500/20',
    iconBox: 'bg-white/15 border-white/20 text-sky-200',
    pillActive: 'border-white/30 bg-white/20 text-white',
    pillIdle: 'border-white/10 bg-white/5 text-slate-300 hover:bg-white/10 hover:text-white',
    inputCls: 'border-white/15 bg-white/10 text-white placeholder:text-slate-300/60 focus:border-sky-300',
    subtleBtn: 'border-white/15 bg-white/10 text-slate-100 hover:bg-white/20',
    divider: 'border-white/10',
    previewFrameBg: 'bg-black/30 border-white/15',
  },
]

export interface PortalPrefs {
  theme: string
  viewMode: PortalViewMode
  columns: PortalColumnSetting
  enableLiveIframe: boolean
}

const PREFS_STORAGE_KEY = 'homelab_portal_prefs_v1'

export function loadPortalPrefs(): PortalPrefs {
  try {
    const raw = localStorage.getItem(PREFS_STORAGE_KEY)
    if (raw) {
      const parsed = JSON.parse(raw)
      return {
        theme: parsed.theme || 'aurora',
        viewMode: ['compact', 'standard', 'preview'].includes(parsed.viewMode) ? parsed.viewMode : 'standard',
        columns: [0, 2, 3, 4, 5, 6].includes(Number(parsed.columns)) ? (Number(parsed.columns) as PortalColumnSetting) : 0,
        enableLiveIframe: typeof parsed.enableLiveIframe === 'boolean' ? parsed.enableLiveIframe : true,
      }
    }
  } catch {
    // ignore storage errors
  }
  return {
    theme: 'aurora',
    viewMode: 'standard',
    columns: 0,
    enableLiveIframe: true,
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
  aurora: { nameEn: 'Aurora Abyss', subtitleEn: 'Deep night sky + subtle aurora' },
  daylight: { nameEn: 'Daylight Minimal', subtitleEn: 'Crisp bright · eye-friendly' },
  cyber: { nameEn: 'Cyber Neon', subtitleEn: 'Dark matrix + cyan-violet glow' },
  sunset: { nameEn: 'Warm Sunset', subtitleEn: 'Warm amber · vintage tone' },
  forest: { nameEn: 'Forest Mist', subtitleEn: 'Deep emerald · calm & restful' },
  glass: { nameEn: 'Nebula Glass', subtitleEn: 'Soft gradient · frosted glass' },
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
