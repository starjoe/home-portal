import { L } from '@/i18n'

export interface NavBookmark {
  id: string
  name: string
  url: string
  group: string
  description: string
  icon?: string
  createdAt: number
}

export interface SearchEngine {
  id: string
  name: string
  shortLabel: string
  urlTemplate: string
  color: string
  builtin?: boolean
}

export type WallpaperMode = 'none' | 'preset' | 'bing' | 'url' | 'local'

export interface WallpaperConfig {
  mode: WallpaperMode
  presetId: string
  bingIdx: number
  customUrl: string
  blur: number
  dim: number
  hasLocalBlob: boolean
}

export interface PortalNavState {
  version: number
  initialized: boolean
  bookmarks: NavBookmark[]
  customEngines: SearchEngine[]
  activeEngineId: string
  wallpaper: WallpaperConfig
  showClock: boolean
}

export interface BuiltinWallpaper {
  id: string
  name: string
  subtitle: string
  dataUrl: string
}

const NAV_STORAGE_KEY = 'homelab_portal_nav_v1'
const IDB_NAME = 'homelab_portal_assets'
const IDB_STORE = 'wallpapers'
const IDB_LOCAL_WALLPAPER_KEY = 'custom_local_wallpaper'

export const BUILTIN_SEARCH_ENGINES: SearchEngine[] = [
  {
    id: 'bing',
    name: '必应搜索',
    shortLabel: '必应',
    urlTemplate: 'https://cn.bing.com/search?q={query}',
    color: '#0ea5e9',
    builtin: true,
  },
  {
    id: 'baidu',
    name: '百度搜索',
    shortLabel: '百度',
    urlTemplate: 'https://www.baidu.com/s?wd={query}',
    color: '#2563eb',
    builtin: true,
  },
  {
    id: 'google',
    name: 'Google',
    shortLabel: 'Google',
    urlTemplate: 'https://www.google.com/search?q={query}',
    color: '#ef4444',
    builtin: true,
  },
  {
    id: 'duckduckgo',
    name: 'DuckDuckGo',
    shortLabel: 'DDG',
    urlTemplate: 'https://duckduckgo.com/?q={query}',
    color: '#f97316',
    builtin: true,
  },
  {
    id: 'github',
    name: 'GitHub',
    shortLabel: 'GitHub',
    urlTemplate: 'https://github.com/search?q={query}',
    color: '#a855f7',
    builtin: true,
  },
  {
    id: 'bilibili',
    name: '哔哩哔哩',
    shortLabel: 'B站',
    urlTemplate: 'https://search.bilibili.com/all?keyword={query}',
    color: '#ec4899',
    builtin: true,
  },
  {
    id: 'zhihu',
    name: '知乎',
    shortLabel: '知乎',
    urlTemplate: 'https://www.zhihu.com/search?type=content&q={query}',
    color: '#0284c7',
    builtin: true,
  },
  {
    id: 'local',
    name: '站内筛选',
    shortLabel: '站内',
    urlTemplate: '',
    color: '#10b981',
    builtin: true,
  },
]

function encodeSvgDataUrl(svg: string): string {
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg.trim())}`
}

export const BUILTIN_WALLPAPERS: BuiltinWallpaper[] = [
  {
    id: 'aurora-peaks',
    name: '极光雪峰',
    subtitle: '青蓝极光 · 层峦夜色',
    dataUrl: encodeSvgDataUrl(`
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900">
        <defs>
          <linearGradient id="sky" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stop-color="#020617"/>
            <stop offset="50%" stop-color="#0f172a"/>
            <stop offset="100%" stop-color="#082f49"/>
          </linearGradient>
          <radialGradient id="glow1" cx="30%" cy="28%" r="55%">
            <stop offset="0%" stop-color="#22d3ee" stop-opacity="0.48"/>
            <stop offset="55%" stop-color="#6366f1" stop-opacity="0.18"/>
            <stop offset="100%" stop-color="#020617" stop-opacity="0"/>
          </radialGradient>
          <radialGradient id="glow2" cx="76%" cy="22%" r="45%">
            <stop offset="0%" stop-color="#34d399" stop-opacity="0.38"/>
            <stop offset="100%" stop-color="#020617" stop-opacity="0"/>
          </radialGradient>
        </defs>
        <rect width="1600" height="900" fill="url(#sky)"/>
        <rect width="1600" height="900" fill="url(#glow1)"/>
        <rect width="1600" height="900" fill="url(#glow2)"/>
        <path d="M0,620 L240,460 L470,560 L760,390 L1050,540 L1320,420 L1600,560 L1600,900 L0,900 Z" fill="#0f172a" fill-opacity="0.72"/>
        <path d="M0,710 L320,560 L610,660 L930,490 L1240,650 L1600,530 L1600,900 L0,900 Z" fill="#091124" fill-opacity="0.88"/>
        <path d="M0,790 L420,680 L840,760 L1220,660 L1600,770 L1600,900 L0,900 Z" fill="#020617"/>
      </svg>
    `),
  },
  {
    id: 'nebula-horizon',
    name: '星云深空',
    subtitle: '紫罗兰光晕 · 宁静深空',
    dataUrl: encodeSvgDataUrl(`
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900">
        <defs>
          <linearGradient id="bg" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stop-color="#090418"/>
            <stop offset="50%" stop-color="#1e1b4b"/>
            <stop offset="100%" stop-color="#0f172a"/>
          </linearGradient>
          <radialGradient id="neb1" cx="68%" cy="35%" r="52%">
            <stop offset="0%" stop-color="#c084fc" stop-opacity="0.45"/>
            <stop offset="50%" stop-color="#38bdf8" stop-opacity="0.18"/>
            <stop offset="100%" stop-color="#090418" stop-opacity="0"/>
          </radialGradient>
          <radialGradient id="neb2" cx="25%" cy="72%" r="48%">
            <stop offset="0%" stop-color="#f472b6" stop-opacity="0.28"/>
            <stop offset="100%" stop-color="#090418" stop-opacity="0"/>
          </radialGradient>
        </defs>
        <rect width="1600" height="900" fill="url(#bg)"/>
        <rect width="1600" height="900" fill="url(#neb1)"/>
        <rect width="1600" height="900" fill="url(#neb2)"/>
        <circle cx="240" cy="180" r="2" fill="#e2e8f0" opacity="0.7"/>
        <circle cx="520" cy="110" r="1.5" fill="#bae6fd" opacity="0.8"/>
        <circle cx="890" cy="210" r="2.2" fill="#f5d0fe" opacity="0.7"/>
        <circle cx="1220" cy="140" r="1.8" fill="#ffffff" opacity="0.75"/>
        <circle cx="1410" cy="310" r="1.5" fill="#7dd3fc" opacity="0.65"/>
        <circle cx="380" cy="420" r="1.4" fill="#ffffff" opacity="0.5"/>
      </svg>
    `),
  },
  {
    id: 'sunset-coast',
    name: '暖阳海岸',
    subtitle: '琥珀晚霞 · 海平暮色',
    dataUrl: encodeSvgDataUrl(`
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900">
        <defs>
          <linearGradient id="sunset" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stop-color="#1c1917"/>
            <stop offset="42%" stop-color="#451a03"/>
            <stop offset="72%" stop-color="#9a3412"/>
            <stop offset="100%" stop-color="#0c0a09"/>
          </linearGradient>
          <radialGradient id="sun" cx="50%" cy="56%" r="36%">
            <stop offset="0%" stop-color="#fde68a" stop-opacity="0.7"/>
            <stop offset="45%" stop-color="#f59e0b" stop-opacity="0.32"/>
            <stop offset="100%" stop-color="#451a03" stop-opacity="0"/>
          </radialGradient>
        </defs>
        <rect width="1600" height="900" fill="url(#sunset)"/>
        <rect width="1600" height="900" fill="url(#sun)"/>
        <path d="M0,590 Q400,545 800,595 T1600,580 L1600,900 L0,900 Z" fill="#1c1917" fill-opacity="0.72"/>
        <path d="M0,670 Q420,635 880,680 T1600,665 L1600,900 L0,900 Z" fill="#0c0a09" fill-opacity="0.9"/>
      </svg>
    `),
  },
  {
    id: 'emerald-mist',
    name: '静谧松林',
    subtitle: '深翠雾霭 · 护眼自然',
    dataUrl: encodeSvgDataUrl(`
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900">
        <defs>
          <linearGradient id="fbg" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stop-color="#022c22"/>
            <stop offset="55%" stop-color="#064e3b"/>
            <stop offset="100%" stop-color="#020617"/>
          </linearGradient>
          <radialGradient id="mist" cx="38%" cy="32%" r="55%">
            <stop offset="0%" stop-color="#34d399" stop-opacity="0.34"/>
            <stop offset="100%" stop-color="#022c22" stop-opacity="0"/>
          </radialGradient>
        </defs>
        <rect width="1600" height="900" fill="url(#fbg)"/>
        <rect width="1600" height="900" fill="url(#mist)"/>
        <path d="M0,640 C260,550 520,690 820,580 C1120,470 1360,640 1600,560 L1600,900 L0,900 Z" fill="#03221a" fill-opacity="0.8"/>
        <path d="M0,740 C340,660 640,780 980,700 C1280,630 1440,730 1600,690 L1600,900 L0,900 Z" fill="#021510"/>
      </svg>
    `),
  },
  {
    id: 'cyber-grid',
    name: '赛博矩阵',
    subtitle: '霓虹射线 · 科技质感',
    dataUrl: encodeSvgDataUrl(`
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900">
        <defs>
          <linearGradient id="cbg" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stop-color="#050214"/>
            <stop offset="50%" stop-color="#170b3b"/>
            <stop offset="100%" stop-color="#030712"/>
          </linearGradient>
          <radialGradient id="cglow" cx="50%" cy="38%" r="50%">
            <stop offset="0%" stop-color="#22d3ee" stop-opacity="0.35"/>
            <stop offset="55%" stop-color="#e879f9" stop-opacity="0.18"/>
            <stop offset="100%" stop-color="#050214" stop-opacity="0"/>
          </radialGradient>
        </defs>
        <rect width="1600" height="900" fill="url(#cbg)"/>
        <rect width="1600" height="900" fill="url(#cglow)"/>
        <g stroke="#38bdf8" stroke-opacity="0.12" stroke-width="1">
          <line x1="0" y1="600" x2="1600" y2="600"/>
          <line x1="0" y1="670" x2="1600" y2="670"/>
          <line x1="0" y1="760" x2="1600" y2="760"/>
          <line x1="800" y1="540" x2="100" y2="900"/>
          <line x1="800" y1="540" x2="450" y2="900"/>
          <line x1="800" y1="540" x2="800" y2="900"/>
          <line x1="800" y1="540" x2="1150" y2="900"/>
          <line x1="800" y1="540" x2="1500" y2="900"/>
        </g>
      </svg>
    `),
  },
  {
    id: 'misty-blue',
    name: '雾蓝山峦',
    subtitle: '清透浅调 · 晴空昼景',
    dataUrl: encodeSvgDataUrl(`
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900">
        <defs>
          <linearGradient id="lbg" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stop-color="#e0f2fe"/>
            <stop offset="55%" stop-color="#f0f9ff"/>
            <stop offset="100%" stop-color="#dbeafe"/>
          </linearGradient>
          <radialGradient id="lsun" cx="75%" cy="22%" r="40%">
            <stop offset="0%" stop-color="#ffffff" stop-opacity="0.9"/>
            <stop offset="100%" stop-color="#bae6fd" stop-opacity="0"/>
          </radialGradient>
        </defs>
        <rect width="1600" height="900" fill="url(#lbg)"/>
        <rect width="1600" height="900" fill="url(#lsun)"/>
        <path d="M0,620 Q350,510 760,600 T1600,560 L1600,900 L0,900 Z" fill="#93c5fd" fill-opacity="0.38"/>
        <path d="M0,710 Q480,620 960,710 T1600,670 L1600,900 L0,900 Z" fill="#60a5fa" fill-opacity="0.28"/>
        <path d="M0,800 Q400,740 900,800 T1600,770 L1600,900 L0,900 Z" fill="#3b82f6" fill-opacity="0.18"/>
      </svg>
    `),
  },
]

const ENGINE_I18N: Record<string, { nameEn: string; shortEn: string }> = {
  bing: { nameEn: 'Bing Search', shortEn: 'Bing' },
  baidu: { nameEn: 'Baidu', shortEn: 'Baidu' },
  google: { nameEn: 'Google', shortEn: 'Google' },
  duckduckgo: { nameEn: 'DuckDuckGo', shortEn: 'DDG' },
  github: { nameEn: 'GitHub', shortEn: 'GitHub' },
  bilibili: { nameEn: 'Bilibili', shortEn: 'Bilibili' },
  zhihu: { nameEn: 'Zhihu', shortEn: 'Zhihu' },
  local: { nameEn: 'On-Page Filter', shortEn: 'Filter' },
}

export function getEngineName(eng: SearchEngine): string {
  const en = ENGINE_I18N[eng.id]?.nameEn
  return en ? L(eng.name, en) : eng.name
}

export function getEngineShortLabel(eng: SearchEngine): string {
  const en = ENGINE_I18N[eng.id]?.shortEn
  return en ? L(eng.shortLabel, en) : eng.shortLabel
}

const WALLPAPER_I18N: Record<string, { nameEn: string; subtitleEn: string }> = {
  'aurora-peaks': { nameEn: 'Aurora Peaks', subtitleEn: 'Cyan aurora · layered night ridges' },
  'nebula-horizon': { nameEn: 'Nebula Horizon', subtitleEn: 'Violet glow · serene deep space' },
  'sunset-coast': { nameEn: 'Sunset Coast', subtitleEn: 'Amber dusk · ocean horizon' },
  'emerald-mist': { nameEn: 'Emerald Mist', subtitleEn: 'Deep pine · soothing nature' },
  'cyber-grid': { nameEn: 'Cyber Grid', subtitleEn: 'Neon rays · tech aesthetic' },
  'misty-blue': { nameEn: 'Misty Blue', subtitleEn: 'Crisp light · clear daylight hills' },
}

export function getWallpaperName(wp: BuiltinWallpaper): string {
  const en = WALLPAPER_I18N[wp.id]?.nameEn
  return en ? L(wp.name, en) : wp.name
}

export function getWallpaperSubtitle(wp: BuiltinWallpaper): string {
  const en = WALLPAPER_I18N[wp.id]?.subtitleEn
  return en ? L(wp.subtitle, en) : wp.subtitle
}

const BOOKMARK_GROUP_I18N: Record<string, string> = {
  常用导航: 'Quick Links',
  开发效率: 'Dev Tools',
  资讯影音: 'Media & News',
  未分组: 'Ungrouped',
}

export function displayBookmarkGroup(group?: string): string {
  const g = (group || '').trim()
  if (!g) return L('常用导航', 'Quick Links')
  const en = BOOKMARK_GROUP_I18N[g]
  return en ? L(g, en) : g
}

export function createDefaultBookmarks(): NavBookmark[] {
  const now = Date.now()
  return [
    {
      id: 'preset-github',
      name: 'GitHub',
      url: 'https://github.com',
      group: '开发效率',
      description: '全球代码托管与开源社区',
      createdAt: now,
    },
    {
      id: 'preset-mdn',
      name: 'MDN Web Docs',
      url: 'https://developer.mozilla.org/zh-CN/',
      group: '开发效率',
      description: '权威前端与 Web 标准文档',
      createdAt: now,
    },
    {
      id: 'preset-excalidraw',
      name: 'Excalidraw',
      url: 'https://excalidraw.com',
      group: '开发效率',
      description: '手绘风在线架构图与白板工具',
      createdAt: now,
    },
    {
      id: 'preset-juejin',
      name: '稀土掘金',
      url: 'https://juejin.cn',
      group: '开发效率',
      description: '中文开发者技术社区',
      createdAt: now,
    },
    {
      id: 'preset-bing-trans',
      name: '必应翻译',
      url: 'https://cn.bing.com/translator',
      group: '常用导航',
      description: '在线多语种实时文本翻译',
      createdAt: now,
    },
    {
      id: 'preset-deepseek',
      name: 'DeepSeek',
      url: 'https://chat.deepseek.com',
      group: '常用导航',
      description: 'AI 问答与编程助手',
      createdAt: now,
    },
    {
      id: 'preset-wikipedia',
      name: '维基百科',
      url: 'https://zh.wikipedia.org',
      group: '常用导航',
      description: '自由的多语言百科全书',
      createdAt: now,
    },
    {
      id: 'preset-sspai',
      name: '少数派',
      url: 'https://sspai.com',
      group: '常用导航',
      description: '数字效率工具与生活方式媒体',
      createdAt: now,
    },
    {
      id: 'preset-bilibili',
      name: '哔哩哔哩',
      url: 'https://www.bilibili.com',
      group: '资讯影音',
      description: '视频弹幕社区与知识分享平台',
      createdAt: now,
    },
    {
      id: 'preset-zhihu',
      name: '知乎',
      url: 'https://www.zhihu.com',
      group: '资讯影音',
      description: '中文高质量问答与专栏社区',
      createdAt: now,
    },
  ]
}

export function createDefaultWallpaper(): WallpaperConfig {
  return {
    mode: 'none',
    presetId: BUILTIN_WALLPAPERS[0].id,
    bingIdx: 0,
    customUrl: '',
    blur: 0,
    dim: 32,
    hasLocalBlob: false,
  }
}

export function createDefaultPortalNavState(): PortalNavState {
  return {
    version: 1,
    initialized: true,
    bookmarks: createDefaultBookmarks(),
    customEngines: [],
    activeEngineId: 'bing',
    wallpaper: createDefaultWallpaper(),
    showClock: true,
  }
}

export function normalizeHttpUrl(raw: string): string | null {
  let trimmed = (raw || '').trim()
  if (!trimmed) return null
  if (/^(javascript|data|vbscript|file):/i.test(trimmed)) return null

  if (!/^[a-zA-Z][a-zA-Z\d+\-.]*:\/\//.test(trimmed)) {
    if (trimmed.includes('://')) return null
    trimmed = `https://${trimmed}`
  }

  try {
    const u = new URL(trimmed)
    if (u.protocol !== 'http:' && u.protocol !== 'https:') return null
    if (!u.hostname) return null
    return u.toString()
  } catch {
    return null
  }
}

export function looksLikeDirectUrl(raw: string): boolean {
  const q = raw.trim()
  if (!q || /\s/.test(q)) return false
  if (/^https?:\/\//i.test(q)) return normalizeHttpUrl(q) !== null
  if (/^localhost(:\d+)?(\/.*)?$/i.test(q)) return true
  if (/^\d{1,3}(\.\d{1,3}){3}(:\d+)?(\/.*)?$/.test(q)) return true
  if (/^[a-zA-Z0-9-]+(\.[a-zA-Z]{2,})+(:\d+)?(\/.*)?$/.test(q)) return true
  return false
}

export function sanitizeNavBookmark(raw: any): NavBookmark | null {
  if (!raw || typeof raw !== 'object') return null
  const url = normalizeHttpUrl(String(raw.url || ''))
  const name = String(raw.name || '').trim()
  if (!url || !name) return null
  const icon = raw.icon ? normalizeHttpUrl(String(raw.icon)) || undefined : undefined
  return {
    id: String(raw.id || createBookmarkId()),
    name: name.slice(0, 80),
    url,
    group: String(raw.group || '常用导航').trim().slice(0, 32) || '常用导航',
    description: String(raw.description || '').trim().slice(0, 160),
    icon,
    createdAt: typeof raw.createdAt === 'number' && Number.isFinite(raw.createdAt) ? raw.createdAt : Date.now(),
  }
}

export function sanitizeCustomEngine(raw: any): SearchEngine | null {
  if (!raw || typeof raw !== 'object') return null
  const name = String(raw.name || '').trim()
  const tpl = String(raw.urlTemplate || '').trim()
  if (!name || !tpl) return null
  if (!/^https?:\/\//i.test(tpl)) return null
  if (!tpl.includes('{query}') && !tpl.includes('%s')) return null
  const normalizedTpl = tpl.includes('{query}') ? tpl : tpl.replace(/%s/g, '{query}')
  return {
    id: String(raw.id || `custom-${createBookmarkId()}`),
    name: name.slice(0, 40),
    shortLabel: String(raw.shortLabel || name).trim().slice(0, 10) || name.slice(0, 6),
    urlTemplate: normalizedTpl,
    color: typeof raw.color === 'string' && /^#[0-9a-fA-F]{3,8}$/.test(raw.color) ? raw.color : '#38bdf8',
    builtin: false,
  }
}

export function sanitizePortalNavState(raw: any): PortalNavState {
  const def = createDefaultPortalNavState()
  if (!raw || typeof raw !== 'object') return def

  const initialized = typeof raw.initialized === 'boolean' ? raw.initialized : true
  const bookmarks = Array.isArray(raw.bookmarks)
    ? raw.bookmarks
        .map((item: unknown) => sanitizeNavBookmark(item))
        .filter((b: NavBookmark | null): b is NavBookmark => Boolean(b))
    : initialized
    ? []
    : def.bookmarks

  const customEngines = Array.isArray(raw.customEngines)
    ? raw.customEngines
        .map((item: unknown) => sanitizeCustomEngine(item))
        .filter((e: SearchEngine | null): e is SearchEngine => Boolean(e))
    : []

  const allEngineIds = new Set([
    ...BUILTIN_SEARCH_ENGINES.map((e) => e.id),
    ...customEngines.map((e: SearchEngine) => e.id),
  ])
  const activeEngineId =
    typeof raw.activeEngineId === 'string' && allEngineIds.has(raw.activeEngineId)
      ? raw.activeEngineId
      : 'bing'

  const wpRaw = raw.wallpaper && typeof raw.wallpaper === 'object' ? raw.wallpaper : {}
  const validModes: WallpaperMode[] = ['none', 'preset', 'bing', 'url', 'local']
  const mode: WallpaperMode = validModes.includes(wpRaw.mode) ? wpRaw.mode : 'none'
  const presetId = BUILTIN_WALLPAPERS.some((p) => p.id === wpRaw.presetId)
    ? wpRaw.presetId
    : BUILTIN_WALLPAPERS[0].id
  const bingIdx =
    typeof wpRaw.bingIdx === 'number' && wpRaw.bingIdx >= 0 && wpRaw.bingIdx <= 7
      ? Math.trunc(wpRaw.bingIdx)
      : 0
  const customUrl = normalizeHttpUrl(String(wpRaw.customUrl || '')) || ''
  const blur =
    typeof wpRaw.blur === 'number' && Number.isFinite(wpRaw.blur)
      ? Math.min(24, Math.max(0, Math.round(wpRaw.blur)))
      : 0
  const dim =
    typeof wpRaw.dim === 'number' && Number.isFinite(wpRaw.dim)
      ? Math.min(80, Math.max(0, Math.round(wpRaw.dim)))
      : 32

  return {
    version: 1,
    initialized: true,
    bookmarks,
    customEngines,
    activeEngineId,
    wallpaper: {
      mode,
      presetId,
      bingIdx,
      customUrl,
      blur,
      dim,
      hasLocalBlob: Boolean(wpRaw.hasLocalBlob),
    },
    showClock: typeof raw.showClock === 'boolean' ? raw.showClock : true,
  }
}

export function loadPortalNavState(): PortalNavState {
  try {
    const raw = localStorage.getItem(NAV_STORAGE_KEY)
    if (raw) {
      return sanitizePortalNavState(JSON.parse(raw))
    }
  } catch {
    // ignore storage errors
  }
  const initial = createDefaultPortalNavState()
  savePortalNavState(initial)
  return initial
}

export function savePortalNavState(state: PortalNavState): void {
  try {
    localStorage.setItem(NAV_STORAGE_KEY, JSON.stringify(state))
  } catch {
    // ignore storage errors
  }
}

export function createBookmarkId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID().slice(0, 8)
  }
  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`
}

export function buildSearchQueryUrl(engine: SearchEngine, query: string): string | null {
  if (!engine.urlTemplate) return null
  const encoded = encodeURIComponent(query)
  return engine.urlTemplate.replace(/\{query\}|%s/g, encoded)
}

export function buildSiteFaviconUrl(siteUrl: string): string {
  return `/api/portal/site-favicon?url=${encodeURIComponent(siteUrl)}`
}

export function getHostDisplay(rawUrl: string): string {
  try {
    return new URL(rawUrl).hostname.replace(/^www\./i, '')
  } catch {
    return rawUrl
  }
}

export function exportPortalNavJson(state: PortalNavState): string {
  const payload = {
    app: 'homelab-portal',
    version: 1,
    exportedAt: new Date().toISOString(),
    bookmarks: state.bookmarks,
    customEngines: state.customEngines,
    activeEngineId: state.activeEngineId,
    wallpaper: {
      ...state.wallpaper,
      mode: state.wallpaper.mode === 'local' ? 'none' : state.wallpaper.mode,
      hasLocalBlob: false,
    },
    showClock: state.showClock,
  }
  return JSON.stringify(payload, null, 2)
}

export function parseImportedNavJson(text: string): PortalNavState | null {
  try {
    const parsed = JSON.parse(text)
    if (!parsed || typeof parsed !== 'object') return null
    if (!Array.isArray(parsed.bookmarks) && !Array.isArray(parsed.customEngines)) return null
    return sanitizePortalNavState({
      ...parsed,
      initialized: true,
    })
  } catch {
    return null
  }
}

// 安全递归下降四则运算解析器（绝不使用 eval / Function）
export function evaluateSimpleMath(raw: string): string | null {
  const input = raw.replace(/\s+/g, '').replace(/×/g, '*').replace(/÷/g, '/').replace(/（/g, '(').replace(/）/g, ')')
  if (!input || input.length > 80) return null
  if (!/^[0-9+\-*/%^().]+$/.test(input)) return null
  if (!/[+\-*/%^()]/.test(input)) return null
  if (!/\d/.test(input)) return null

  let pos = 0

  function peek(): string {
    return input[pos] || ''
  }

  function parseExpression(): number {
    let val = parseTerm()
    while (peek() === '+' || peek() === '-') {
      const op = input[pos++]
      const right = parseTerm()
      val = op === '+' ? val + right : val - right
    }
    return val
  }

  function parseTerm(): number {
    let val = parsePower()
    while (peek() === '*' || peek() === '/' || peek() === '%') {
      const op = input[pos++]
      const right = parsePower()
      if (op === '*') val *= right
      else if (op === '/') {
        if (right === 0) throw new Error('div0')
        val /= right
      } else {
        if (right === 0) throw new Error('mod0')
        val %= right
      }
    }
    return val
  }

  function parsePower(): number {
    const base = parseUnary()
    if (peek() === '^') {
      pos++
      const exp = parsePower()
      return Math.pow(base, exp)
    }
    return base
  }

  function parseUnary(): number {
    if (peek() === '+') {
      pos++
      return parseUnary()
    }
    if (peek() === '-') {
      pos++
      return -parseUnary()
    }
    return parsePrimary()
  }

  function parsePrimary(): number {
    if (peek() === '(') {
      pos++
      const val = parseExpression()
      if (peek() !== ')') throw new Error('paren')
      pos++
      return val
    }
    const start = pos
    let hasDot = false
    while (pos < input.length) {
      const ch = input[pos]
      if (ch >= '0' && ch <= '9') {
        pos++
      } else if (ch === '.' && !hasDot) {
        hasDot = true
        pos++
      } else {
        break
      }
    }
    if (pos === start) throw new Error('num')
    const num = Number(input.slice(start, pos))
    if (!Number.isFinite(num)) throw new Error('nan')
    return num
  }

  try {
    const res = parseExpression()
    if (pos !== input.length || !Number.isFinite(res)) return null
    const rounded = Math.abs(res - Math.round(res)) < 1e-10 ? Math.round(res) : Number(res.toPrecision(12))
    return String(rounded)
  } catch {
    return null
  }
}

// IndexedDB 本地壁纸读写封装
function openAssetDB(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    if (typeof indexedDB === 'undefined') {
      reject(new Error(L('浏览器不支持 IndexedDB', 'Browser does not support IndexedDB')))
      return
    }
    const req = indexedDB.open(IDB_NAME, 1)
    req.onupgradeneeded = () => {
      const db = req.result
      if (!db.objectStoreNames.contains(IDB_STORE)) {
        db.createObjectStore(IDB_STORE)
      }
    }
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error || new Error(L('打开本地壁纸存储失败', 'Failed to open local wallpaper storage')))
  })
}

export async function saveLocalWallpaperBlob(blob: Blob): Promise<void> {
  const db = await openAssetDB()
  return new Promise((resolve, reject) => {
    const tx = db.transaction(IDB_STORE, 'readwrite')
    tx.objectStore(IDB_STORE).put(blob, IDB_LOCAL_WALLPAPER_KEY)
    tx.oncomplete = () => {
      db.close()
      resolve()
    }
    tx.onerror = () => {
      db.close()
      reject(tx.error || new Error(L('保存本地壁纸失败', 'Failed to save local wallpaper')))
    }
  })
}

export async function loadLocalWallpaperBlob(): Promise<Blob | null> {
  try {
    const db = await openAssetDB()
    return await new Promise((resolve) => {
      const tx = db.transaction(IDB_STORE, 'readonly')
      const req = tx.objectStore(IDB_STORE).get(IDB_LOCAL_WALLPAPER_KEY)
      req.onsuccess = () => {
        db.close()
        resolve(req.result instanceof Blob ? req.result : null)
      }
      req.onerror = () => {
        db.close()
        resolve(null)
      }
    })
  } catch {
    return null
  }
}

export async function clearLocalWallpaperBlob(): Promise<void> {
  try {
    const db = await openAssetDB()
    await new Promise<void>((resolve) => {
      const tx = db.transaction(IDB_STORE, 'readwrite')
      tx.objectStore(IDB_STORE).delete(IDB_LOCAL_WALLPAPER_KEY)
      tx.oncomplete = () => {
        db.close()
        resolve()
      }
      tx.onerror = () => {
        db.close()
        resolve()
      }
    })
  } catch {
    // ignore
  }
}
