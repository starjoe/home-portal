import { L, displayGroupName, isEn } from '@/i18n'
import {
  sanitizePortalPrefs,
  type PortalColumnSetting,
  type PortalPrefs,
  type PortalViewMode,
} from '@/utils/portalTheme'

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

export type WallpaperMode = 'none' | 'preset' | 'bing' | 'online' | 'url' | 'local'
export type OnlineWallpaperSourceId = 'wallhaven' | 'picsum'
export type TranslateProviderId = 'bing' | 'google' | 'deepl' | 'baidu' | 'none'

export interface TranslateProvider {
  id: TranslateProviderId
  nameZh: string
  nameEn: string
}

export const BUILTIN_TRANSLATE_PROVIDERS: TranslateProvider[] = [
  { id: 'bing', nameZh: '必应翻译', nameEn: 'Bing Translator' },
  { id: 'google', nameZh: 'Google 翻译', nameEn: 'Google Translate' },
  { id: 'deepl', nameZh: 'DeepL 翻译', nameEn: 'DeepL Translate' },
  { id: 'baidu', nameZh: '百度翻译', nameEn: 'Baidu Translate' },
  { id: 'none', nameZh: '关闭快捷翻译', nameEn: 'Disabled' },
]

export function getTranslateProviderName(id: TranslateProviderId): string {
  const found = BUILTIN_TRANSLATE_PROVIDERS.find((p) => p.id === id)
  return found ? L(found.nameZh, found.nameEn) : L('必应翻译', 'Bing Translator')
}

export function buildTranslateUrl(id: TranslateProviderId, query: string): string | null {
  const q = query.trim()
  if (!q || id === 'none') return null
  const encoded = encodeURIComponent(q)
  switch (id) {
    case 'google':
      return `https://translate.google.com/?sl=auto&text=${encoded}&op=translate`
    case 'deepl':
      return `https://www.deepl.com/translator#auto/${isEn.value ? 'en' : 'zh'}/${encoded}`
    case 'baidu':
      return `https://fanyi.baidu.com/#auto/${isEn.value ? 'en' : 'zh'}/${encoded}`
    case 'bing':
    default:
      return `https://cn.bing.com/translator?text=${encoded}`
  }
}

export interface WallpaperConfig {
  mode: WallpaperMode
  presetId: string
  bingIdx: number
  onlineUrl?: string
  onlineTitle?: string
  onlineSource?: OnlineWallpaperSourceId
  customUrl: string
  blur: number
  dim: number
  hasLocalBlob: boolean
}

export function normalizeOnlineWallpaperUrl(raw: string): string {
  const trimmed = String(raw || '').trim()
  if (trimmed.startsWith('/api/portal/wallpaper/online/image?')) {
    return trimmed
  }
  return ''
}

export interface PortalNavState {
  version: number
  initialized: boolean
  bookmarks: NavBookmark[]
  itemOrder: string[]
  groupOrder: string[]
  showGroupBar: boolean
  customEngines: SearchEngine[]
  activeEngineId: string
  translateProvider: TranslateProviderId
  wallpaper: WallpaperConfig
  showClock: boolean
}

export interface DefaultPortalAppearance {
  theme: string
  viewMode: PortalViewMode
  columns: PortalColumnSetting
  enableLiveIframe: boolean
  surfaceOpacity: number
}

export interface DefaultPortalConfig extends PortalNavState {
  appearance: DefaultPortalAppearance
}

export interface BuiltinWallpaper {
  id: string
  name: string
  subtitle: string
  dataUrl: string
}

const NAV_STORAGE_KEY = 'homelab_portal_nav_v1'
const NAV_CUSTOMIZED_KEY = 'homelab_portal_nav_customized_v1'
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
    subtitle: '冷冽极光 · 层峦夜色',
    dataUrl: encodeSvgDataUrl(`
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900">
        <defs>
          <linearGradient id="sky" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stop-color="#05060a"/>
            <stop offset="55%" stop-color="#0c1220"/>
            <stop offset="100%" stop-color="#061f2f"/>
          </linearGradient>
          <radialGradient id="glow1" cx="32%" cy="22%" r="58%">
            <stop offset="0%" stop-color="#38bdf8" stop-opacity="0.34"/>
            <stop offset="52%" stop-color="#6366f1" stop-opacity="0.14"/>
            <stop offset="100%" stop-color="#05060a" stop-opacity="0"/>
          </radialGradient>
          <radialGradient id="glow2" cx="76%" cy="26%" r="46%">
            <stop offset="0%" stop-color="#2dd4bf" stop-opacity="0.24"/>
            <stop offset="100%" stop-color="#05060a" stop-opacity="0"/>
          </radialGradient>
        </defs>
        <rect width="1600" height="900" fill="url(#sky)"/>
        <rect width="1600" height="900" fill="url(#glow1)"/>
        <rect width="1600" height="900" fill="url(#glow2)"/>
        <path d="M0,630 C260,510 470,580 760,440 C1040,320 1320,500 1600,450 L1600,900 L0,900 Z" fill="#0b1120" fill-opacity="0.72"/>
        <path d="M0,720 C320,610 620,690 940,560 C1230,450 1420,620 1600,560 L1600,900 L0,900 Z" fill="#070b14" fill-opacity="0.9"/>
        <path d="M0,805 C420,730 840,785 1240,705 C1430,670 1520,720 1600,740 L1600,900 L0,900 Z" fill="#04060b"/>
      </svg>
    `),
  },
  {
    id: 'nebula-horizon',
    name: '星云深空',
    subtitle: '紫蓝光晕 · 宁静深空',
    dataUrl: encodeSvgDataUrl(`
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900">
        <defs>
          <linearGradient id="bg" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stop-color="#080614"/>
            <stop offset="52%" stop-color="#171436"/>
            <stop offset="100%" stop-color="#090c17"/>
          </linearGradient>
          <radialGradient id="neb1" cx="68%" cy="32%" r="54%">
            <stop offset="0%" stop-color="#a78bfa" stop-opacity="0.36"/>
            <stop offset="48%" stop-color="#38bdf8" stop-opacity="0.14"/>
            <stop offset="100%" stop-color="#080614" stop-opacity="0"/>
          </radialGradient>
          <radialGradient id="neb2" cx="24%" cy="72%" r="50%">
            <stop offset="0%" stop-color="#f472b6" stop-opacity="0.22"/>
            <stop offset="100%" stop-color="#080614" stop-opacity="0"/>
          </radialGradient>
        </defs>
        <rect width="1600" height="900" fill="url(#bg)"/>
        <rect width="1600" height="900" fill="url(#neb1)"/>
        <rect width="1600" height="900" fill="url(#neb2)"/>
        <g fill="none" stroke="#c4b5fd" stroke-opacity="0.08" stroke-width="1">
          <circle cx="800" cy="450" r="220"/>
          <circle cx="800" cy="450" r="360"/>
          <circle cx="800" cy="450" r="520"/>
        </g>
        <circle cx="240" cy="180" r="1.8" fill="#e2e8f0" opacity="0.65"/>
        <circle cx="520" cy="110" r="1.4" fill="#bae6fd" opacity="0.75"/>
        <circle cx="890" cy="210" r="2" fill="#f5d0fe" opacity="0.65"/>
        <circle cx="1220" cy="140" r="1.6" fill="#ffffff" opacity="0.7"/>
        <circle cx="1410" cy="310" r="1.4" fill="#7dd3fc" opacity="0.6"/>
        <circle cx="380" cy="420" r="1.3" fill="#ffffff" opacity="0.45"/>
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
            <stop offset="0%" stop-color="#141110"/>
            <stop offset="44%" stop-color="#3a190a"/>
            <stop offset="76%" stop-color="#7c2d12"/>
            <stop offset="100%" stop-color="#0b0908"/>
          </linearGradient>
          <radialGradient id="sun" cx="50%" cy="54%" r="38%">
            <stop offset="0%" stop-color="#fde68a" stop-opacity="0.58"/>
            <stop offset="45%" stop-color="#f59e0b" stop-opacity="0.26"/>
            <stop offset="100%" stop-color="#3a190a" stop-opacity="0"/>
          </radialGradient>
        </defs>
        <rect width="1600" height="900" fill="url(#sunset)"/>
        <rect width="1600" height="900" fill="url(#sun)"/>
        <path d="M0,590 Q400,545 800,595 T1600,580 L1600,900 L0,900 Z" fill="#18120f" fill-opacity="0.75"/>
        <path d="M0,675 Q420,640 880,685 T1600,670 L1600,900 L0,900 Z" fill="#0b0908" fill-opacity="0.92"/>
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
            <stop offset="0%" stop-color="#041914"/>
            <stop offset="55%" stop-color="#083328"/>
            <stop offset="100%" stop-color="#050a09"/>
          </linearGradient>
          <radialGradient id="mist" cx="38%" cy="32%" r="55%">
            <stop offset="0%" stop-color="#34d399" stop-opacity="0.28"/>
            <stop offset="100%" stop-color="#041914" stop-opacity="0"/>
          </radialGradient>
        </defs>
        <rect width="1600" height="900" fill="url(#fbg)"/>
        <rect width="1600" height="900" fill="url(#mist)"/>
        <path d="M0,640 C260,550 520,690 820,580 C1120,470 1360,640 1600,560 L1600,900 L0,900 Z" fill="#041d17" fill-opacity="0.82"/>
        <path d="M0,740 C340,660 640,780 980,700 C1280,630 1440,730 1600,690 L1600,900 L0,900 Z" fill="#03110d"/>
      </svg>
    `),
  },
  {
    id: 'cyber-grid',
    name: '赛博矩阵',
    subtitle: '精密等高线 · 科技质感',
    dataUrl: encodeSvgDataUrl(`
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900">
        <defs>
          <linearGradient id="cbg" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stop-color="#060411"/>
            <stop offset="55%" stop-color="#140b2e"/>
            <stop offset="100%" stop-color="#050814"/>
          </linearGradient>
          <radialGradient id="cglow" cx="50%" cy="36%" r="52%">
            <stop offset="0%" stop-color="#22d3ee" stop-opacity="0.28"/>
            <stop offset="55%" stop-color="#d946ef" stop-opacity="0.16"/>
            <stop offset="100%" stop-color="#060411" stop-opacity="0"/>
          </radialGradient>
        </defs>
        <rect width="1600" height="900" fill="url(#cbg)"/>
        <rect width="1600" height="900" fill="url(#cglow)"/>
        <g stroke="#38bdf8" stroke-opacity="0.11" stroke-width="1">
          <line x1="0" y1="590" x2="1600" y2="590"/>
          <line x1="0" y1="665" x2="1600" y2="665"/>
          <line x1="0" y1="755" x2="1600" y2="755"/>
          <line x1="800" y1="530" x2="80" y2="900"/>
          <line x1="800" y1="530" x2="440" y2="900"/>
          <line x1="800" y1="530" x2="800" y2="900"/>
          <line x1="800" y1="530" x2="1160" y2="900"/>
          <line x1="800" y1="530" x2="1520" y2="900"/>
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
            <stop offset="0%" stop-color="#e8f3ff"/>
            <stop offset="55%" stop-color="#f5f8fc"/>
            <stop offset="100%" stop-color="#e0edff"/>
          </linearGradient>
          <radialGradient id="lsun" cx="75%" cy="22%" r="42%">
            <stop offset="0%" stop-color="#ffffff" stop-opacity="0.95"/>
            <stop offset="100%" stop-color="#bae6fd" stop-opacity="0"/>
          </radialGradient>
        </defs>
        <rect width="1600" height="900" fill="url(#lbg)"/>
        <rect width="1600" height="900" fill="url(#lsun)"/>
        <path d="M0,620 Q350,510 760,600 T1600,560 L1600,900 L0,900 Z" fill="#93c5fd" fill-opacity="0.32"/>
        <path d="M0,710 Q480,620 960,710 T1600,670 L1600,900 L0,900 Z" fill="#60a5fa" fill-opacity="0.22"/>
        <path d="M0,800 Q400,740 900,800 T1600,770 L1600,900 L0,900 Z" fill="#3b82f6" fill-opacity="0.14"/>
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

export function displayUnifiedGroup(group?: string): string {
  const g = (group || '').trim()
  if (!g) return displayGroupName(g)
  if (BOOKMARK_GROUP_I18N[g]) {
    return L(g, BOOKMARK_GROUP_I18N[g])
  }
  return displayGroupName(g)
}

export function serviceItemKey(id: number): string {
  return `svc:${id}`
}

export function bookmarkItemKey(id: string): string {
  return `bm:${id}`
}

export function sanitizeItemOrder(raw: unknown): string[] {
  if (!Array.isArray(raw)) return []
  const seen = new Set<string>()
  const out: string[] = []
  const validPattern = /^(svc:\d+|bm:[a-zA-Z0-9_-]{1,64})$/
  for (const item of raw) {
    if (typeof item !== 'string') continue
    if (!validPattern.test(item) || seen.has(item)) continue
    seen.add(item)
    out.push(item)
    if (out.length >= 500) break
  }
  return out
}

export function sanitizeGroupOrder(raw: unknown): string[] {
  if (!Array.isArray(raw)) return []
  const seen = new Set<string>()
  const out: string[] = []
  for (const item of raw) {
    if (typeof item !== 'string') continue
    const trimmed = item.trim().slice(0, 32)
    if (!trimmed || seen.has(trimmed)) continue
    seen.add(trimmed)
    out.push(trimmed)
    if (out.length >= 64) break
  }
  return out
}

export function createDefaultBookmarks(): NavBookmark[] {
  const now = Date.now()
  return [
    {
      id: 'preset-github',
      name: 'GitHub',
      url: 'https://github.com',
      group: '开发效率',
      description: L('全球代码托管与开源社区', 'Code hosting and open-source community'),
      createdAt: now,
    },
    {
      id: 'preset-mdn',
      name: 'MDN Web Docs',
      url: isEn.value ? 'https://developer.mozilla.org/en-US/' : 'https://developer.mozilla.org/zh-CN/',
      group: '开发效率',
      description: L('权威前端与 Web 标准文档', 'Authoritative web technology documentation'),
      createdAt: now,
    },
    {
      id: 'preset-excalidraw',
      name: 'Excalidraw',
      url: 'https://excalidraw.com',
      group: '开发效率',
      description: L('手绘风在线架构图与白板工具', 'Hand-drawn style virtual whiteboard tool'),
      createdAt: now,
    },
    {
      id: 'preset-juejin',
      name: L('稀土掘金', 'Hacker News'),
      url: isEn.value ? 'https://news.ycombinator.com' : 'https://juejin.cn',
      group: '开发效率',
      description: L('中文开发者技术社区', 'Tech news and developer community'),
      createdAt: now,
    },
    {
      id: 'preset-bing-trans',
      name: L('必应翻译', 'Bing Translator'),
      url: 'https://cn.bing.com/translator',
      group: '常用导航',
      description: L('在线多语种实时文本翻译', 'Online multi-language real-time translator'),
      createdAt: now,
    },
    {
      id: 'preset-deepseek',
      name: 'DeepSeek',
      url: 'https://chat.deepseek.com',
      group: '常用导航',
      description: L('AI 问答与编程助手', 'AI assistant for Q&A and coding'),
      createdAt: now,
    },
    {
      id: 'preset-wikipedia',
      name: L('维基百科', 'Wikipedia'),
      url: isEn.value ? 'https://en.wikipedia.org' : 'https://zh.wikipedia.org',
      group: '常用导航',
      description: L('自由的多语言百科全书', 'The free multilingual encyclopedia'),
      createdAt: now,
    },
    {
      id: 'preset-sspai',
      name: L('少数派', 'AlternativeTo'),
      url: isEn.value ? 'https://alternativeto.net' : 'https://sspai.com',
      group: '常用导航',
      description: L('数字效率工具与生活方式媒体', 'Crowdsourced software recommendations & productivity'),
      createdAt: now,
    },
    {
      id: 'preset-bilibili',
      name: L('哔哩哔哩', 'YouTube'),
      url: isEn.value ? 'https://www.youtube.com' : 'https://www.bilibili.com',
      group: '资讯影音',
      description: L('视频弹幕社区与知识分享平台', 'Video sharing and creator community'),
      createdAt: now,
    },
    {
      id: 'preset-zhihu',
      name: L('知乎', 'Reddit'),
      url: isEn.value ? 'https://www.reddit.com' : 'https://www.zhihu.com',
      group: '资讯影音',
      description: L('中文高质量问答与专栏社区', 'Community discussions and Q&A'),
      createdAt: now,
    },
  ]
}

export function createDefaultWallpaper(): WallpaperConfig {
  return {
    mode: 'none',
    presetId: BUILTIN_WALLPAPERS[0].id,
    bingIdx: 0,
    onlineUrl: '',
    onlineTitle: '',
    onlineSource: 'wallhaven',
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
    itemOrder: [],
    groupOrder: [],
    showGroupBar: true,
    customEngines: [],
    activeEngineId: 'bing',
    translateProvider: 'bing',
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
  const validModes: WallpaperMode[] = ['none', 'preset', 'bing', 'online', 'url', 'local']
  let mode: WallpaperMode = validModes.includes(wpRaw.mode) ? wpRaw.mode : 'none'
  const presetId = BUILTIN_WALLPAPERS.some((p) => p.id === wpRaw.presetId)
    ? wpRaw.presetId
    : BUILTIN_WALLPAPERS[0].id
  const bingIdx =
    typeof wpRaw.bingIdx === 'number' && wpRaw.bingIdx >= 0 && wpRaw.bingIdx <= 14
      ? Math.trunc(wpRaw.bingIdx)
      : 0
  const onlineUrl = normalizeOnlineWallpaperUrl(String(wpRaw.onlineUrl || ''))
  const onlineTitle = typeof wpRaw.onlineTitle === 'string' ? wpRaw.onlineTitle.trim().slice(0, 80) : ''
  const onlineSource: OnlineWallpaperSourceId = wpRaw.onlineSource === 'picsum' ? 'picsum' : 'wallhaven'
  if (mode === 'online' && !onlineUrl) {
    mode = 'none'
  }
  const customUrl = normalizeHttpUrl(String(wpRaw.customUrl || '')) || ''
  const blur =
    typeof wpRaw.blur === 'number' && Number.isFinite(wpRaw.blur)
      ? Math.min(24, Math.max(0, Math.round(wpRaw.blur)))
      : 0
  const dim =
    typeof wpRaw.dim === 'number' && Number.isFinite(wpRaw.dim)
      ? Math.min(80, Math.max(0, Math.round(wpRaw.dim)))
      : 32

  const validTranslateIds = new Set<TranslateProviderId>(['bing', 'google', 'deepl', 'baidu', 'none'])
  const translateProvider: TranslateProviderId = validTranslateIds.has(raw.translateProvider)
    ? raw.translateProvider
    : 'bing'

  return {
    version: 1,
    initialized: true,
    bookmarks,
    itemOrder: sanitizeItemOrder(raw.itemOrder),
    groupOrder: sanitizeGroupOrder(raw.groupOrder),
    showGroupBar: typeof raw.showGroupBar === 'boolean' ? raw.showGroupBar : true,
    customEngines,
    activeEngineId,
    translateProvider,
    wallpaper: {
      mode,
      presetId,
      bingIdx,
      onlineUrl,
      onlineTitle,
      onlineSource,
      customUrl,
      blur,
      dim,
      hasLocalBlob: Boolean(wpRaw.hasLocalBlob),
    },
    showClock: typeof raw.showClock === 'boolean' ? raw.showClock : true,
  }
}

export function createDefaultPortalConfig(): DefaultPortalConfig {
  const nav = createDefaultPortalNavState()
  const appearance: PortalPrefs = sanitizePortalPrefs(null)
  return {
    ...nav,
    appearance,
  }
}

export function sanitizeDefaultPortalConfig(raw: any): DefaultPortalConfig {
  const nav = sanitizePortalNavState(raw)
  const wpMode = nav.wallpaper.mode === 'local' ? 'none' : nav.wallpaper.mode
  const appearanceRaw = raw && typeof raw === 'object' ? raw.appearance : null
  const appearance = sanitizePortalPrefs(appearanceRaw)
  return {
    ...nav,
    wallpaper: {
      ...nav.wallpaper,
      mode: wpMode,
      hasLocalBlob: false,
    },
    appearance,
  }
}

export function hasLocalNavState(): boolean {
  try {
    return Boolean(localStorage.getItem(NAV_STORAGE_KEY))
  } catch {
    return false
  }
}

export function isPortalNavCustomized(): boolean {
  try {
    return localStorage.getItem(NAV_CUSTOMIZED_KEY) === '1'
  } catch {
    return false
  }
}

export function markPortalNavCustomized(val = true): void {
  try {
    if (val) {
      localStorage.setItem(NAV_CUSTOMIZED_KEY, '1')
    } else {
      localStorage.removeItem(NAV_CUSTOMIZED_KEY)
    }
  } catch {
    // ignore storage errors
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
  return createDefaultPortalNavState()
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
    itemOrder: state.itemOrder,
    groupOrder: state.groupOrder,
    showGroupBar: state.showGroupBar,
    customEngines: state.customEngines,
    activeEngineId: state.activeEngineId,
    translateProvider: state.translateProvider,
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
