<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import {
  Globe, Film, HardDrive, Home, Terminal, Shield, Gamepad2,
  Database, Camera, Cloud, Server, Download, Copy, Check, ExternalLink, Wifi, Lock
} from 'lucide-vue-next'
import { api, type PortalService, type ServicePreviewMeta } from '@/api/client'
import type { CardDensity, PortalTheme, PortalViewMode } from '@/utils/portalTheme'
import { L, displayGroupName } from '@/i18n'

const props = defineProps<{
  service: PortalService
  networkMode: 'auto' | 'lan' | 'wan'
  detectedIsLAN: boolean
  theme: PortalTheme
  viewMode: PortalViewMode
  density: CardDensity
  enableLiveIframe: boolean
}>()

const copied = ref(false)
const faviconStage = ref<'proxy' | 'direct' | 'failed'>('proxy')
const previewMeta = ref<ServicePreviewMeta | null>(null)
const previewLoading = ref(false)
const iframeLoaded = ref(false)

const iconMap: Record<string, any> = {
  globe: Globe,
  film: Film,
  'hard-drive': HardDrive,
  home: Home,
  terminal: Terminal,
  shield: Shield,
  gamepad: Gamepad2,
  database: Database,
  camera: Camera,
  cloud: Cloud,
  server: Server,
  download: Download,
}

const IconComp = computed(() => iconMap[props.service.icon] || Globe)

const directOriginIcon = computed(() => {
  const candidates = [props.service.wan_url, props.service.external_url, props.service.lan_url]
  const addr = candidates.find((u) => u && (u.startsWith('http://') || u.startsWith('https://')))
  if (!addr) return ''
  try {
    return `${new URL(addr).origin}/favicon.ico`
  } catch {
    return ''
  }
})

const iconSrc = computed(() => {
  if (faviconStage.value === 'direct') {
    return directOriginIcon.value
  }
  if (props.service.favicon_url) return props.service.favicon_url
  if (props.service.icon.startsWith('http') || props.service.icon.startsWith('/')) {
    return props.service.icon
  }
  return ''
})

const showFaviconImg = computed(() => faviconStage.value !== 'failed' && Boolean(iconSrc.value))

function onFaviconError() {
  if (faviconStage.value === 'proxy' && directOriginIcon.value && directOriginIcon.value !== iconSrc.value) {
    faviconStage.value = 'direct'
    return
  }
  faviconStage.value = 'failed'
}

const preferLAN = computed(() => {
  if (props.networkMode === 'lan') return true
  if (props.networkMode === 'wan') return false
  return props.detectedIsLAN
})

const targetAddress = computed(() => {
  if (preferLAN.value) {
    return props.service.lan_url || props.service.wan_url
  }
  return props.service.wan_url || props.service.lan_url
})

const activeChannelLabel = computed(() => {
  if (!props.service.lan_url && props.service.wan_url) return L('外网直达', 'External Link')
  if (preferLAN.value && props.service.lan_url) return L('内网直连', 'LAN Direct')
  if (!preferLAN.value && props.service.wan_url) return L('外网通道', 'WAN Tunnel')
  return props.service.lan_url ? L('仅内网', 'LAN Only') : L('外网通道', 'WAN Tunnel')
})

const isL4 = computed(() => props.service.protocol === 'l4')
const hasNavigableLink = computed(() => !isL4.value && Boolean(targetAddress.value))

const extraPortsSummary = computed(() =>
  (props.service.extra_ports || [])
    .map((ep) => `${ep.wan_port}/${ep.proto}${ep.label ? ` (${ep.label})` : ''}`)
    .join(', ')
)

// 若当前门户是 HTTPS，浏览器会禁止在 iframe 中嵌入 HTTP 内网页（Mixed Content）
const canRenderLiveIframe = computed(() => {
  if (!props.enableLiveIframe || isL4.value || !targetAddress.value) return false
  if (!previewMeta.value?.can_embed) return false
  if (window.location.protocol === 'https:' && targetAddress.value.startsWith('http://')) {
    return false
  }
  return true
})

const densityClasses = computed(() => {
  switch (props.density) {
    case 'lg':
      return {
        pad: props.viewMode === 'compact' ? 'p-4' : 'p-5',
        iconWrap: 'h-13 w-13 rounded-2xl',
        iconImg: 'h-8 w-8',
        iconSvg: 'h-6 w-6',
        title: 'text-base',
        desc: 'text-xs',
        previewHeight: 'h-48',
      }
    case 'sm':
      return {
        pad: props.viewMode === 'compact' ? 'p-2.5' : 'p-3',
        iconWrap: 'h-9 w-9 rounded-xl',
        iconImg: 'h-5 w-5',
        iconSvg: 'h-4 w-4',
        title: 'text-xs',
        desc: 'text-[11px]',
        previewHeight: 'h-28',
      }
    default:
      return {
        pad: props.viewMode === 'compact' ? 'p-3' : 'p-4',
        iconWrap: 'h-11 w-11 rounded-xl',
        iconImg: 'h-6 w-6',
        iconSvg: 'h-5 w-5',
        title: 'text-sm',
        desc: 'text-xs',
        previewHeight: 'h-36',
      }
  }
})

async function ensurePreviewMeta() {
  if (props.viewMode !== 'preview' || isL4.value || previewMeta.value || previewLoading.value) return
  previewLoading.value = true
  try {
    previewMeta.value = await api.portalServicePreview(props.service.id)
  } catch {
    previewMeta.value = {
      title: props.service.name,
      description: props.service.description,
      theme_color: '',
      og_image: '',
      can_embed: false,
      status_code: 0,
      target_url: targetAddress.value,
    }
  } finally {
    previewLoading.value = false
  }
}

watch(() => props.viewMode, () => {
  ensurePreviewMeta()
})

watch(() => props.service.id, () => {
  faviconStage.value = 'proxy'
  previewMeta.value = null
  iframeLoaded.value = false
  ensurePreviewMeta()
})

onMounted(() => {
  ensurePreviewMeta()
})

async function copyAddress() {
  if (!targetAddress.value) return
  try {
    await navigator.clipboard.writeText(targetAddress.value)
    copied.value = true
    setTimeout(() => (copied.value = false), 1500)
  } catch {
    // ignore clipboard error
  }
}
</script>

<template>
  <!-- 紧凑图标模式 -->
  <article
    v-if="viewMode === 'compact'"
    :class="[
      'service-card-shell group relative flex items-center gap-3 rounded-2xl border transition-all duration-200',
      theme.cardBg,
      densityClasses.pad,
      hasNavigableLink ? `hover:-translate-y-0.5 ${theme.cardHover}` : ''
    ]"
  >
    <div :class="['relative flex shrink-0 items-center justify-center border overflow-hidden', theme.iconBox, densityClasses.iconWrap]">
      <img
        v-if="showFaviconImg"
        :src="iconSrc"
        :alt="L(`${service.name} 图标`, `${service.name} icon`)"
        loading="lazy"
        :class="['object-contain', densityClasses.iconImg]"
        @error="onFaviconError"
      />
      <component :is="IconComp" v-else :class="densityClasses.iconSvg" aria-hidden="true" />
      <span
        :class="[
          'absolute -bottom-0.5 -right-0.5 h-2.5 w-2.5 rounded-full ring-2 ring-slate-950/80',
          service.health_status === 'online' ? 'bg-emerald-400' : service.health_status === 'offline' ? 'bg-rose-400' : 'bg-slate-500'
        ]"
        :aria-label="service.health_status === 'online' ? L('在线', 'Online') : service.health_status === 'offline' ? L('离线', 'Offline') : L('状态未知', 'Unknown status')"
      />
    </div>
    <div class="min-w-0 flex-1">
      <div class="flex items-center gap-1">
        <h3 :class="['truncate font-semibold', theme.textPrimary, densityClasses.title]">
          <a
            v-if="hasNavigableLink"
            :href="targetAddress"
            target="_blank"
            rel="noopener noreferrer"
            class="after:absolute after:inset-0 focus:outline-none focus-visible:underline"
          >
            {{ service.name }}
          </a>
          <span v-else>{{ service.name }}</span>
        </h3>
        <Lock v-if="service.visibility === 'admin'" class="h-3 w-3 shrink-0 text-amber-400" aria-hidden="true" />
      </div>
      <div :class="['truncate', theme.textSecondary, 'text-[11px]']">
        {{ service.health_status === 'online' ? `${service.health_latency_ms}ms · ` : '' }}{{ activeChannelLabel }}
      </div>
    </div>
    <ExternalLink v-if="hasNavigableLink" :class="['h-3.5 w-3.5 shrink-0 opacity-0 group-hover:opacity-100 transition', theme.textSecondary]" aria-hidden="true" />
  </article>

  <!-- 页面预览模式 / 标准卡片模式 -->
  <article
    v-else
    :class="[
      'service-card-shell group relative flex flex-col justify-between overflow-hidden rounded-2xl border transition-all duration-200',
      theme.cardBg,
      viewMode === 'preview' ? '' : densityClasses.pad,
      hasNavigableLink ? `hover:-translate-y-0.5 ${theme.cardHover}` : ''
    ]"
  >
    <!-- 迷你浏览器预览窗（仅 preview 模式展示） -->
    <div v-if="viewMode === 'preview'" :class="['border-b', theme.divider]">
      <div class="flex items-center justify-between px-3 py-1.5 bg-black/20">
        <div class="flex items-center gap-1.5" aria-hidden="true">
          <span class="h-2 w-2 rounded-full bg-rose-400/80" />
          <span class="h-2 w-2 rounded-full bg-amber-400/80" />
          <span class="h-2 w-2 rounded-full bg-emerald-400/80" />
        </div>
        <span :class="['max-w-[70%] truncate font-mono text-[10px]', theme.textMuted]">
          {{ targetAddress || L('未配置地址', 'No URL configured') }}
        </span>
      </div>

      <div :class="['relative w-full overflow-hidden', theme.previewFrameBg, densityClasses.previewHeight]">
        <template v-if="canRenderLiveIframe">
          <iframe
            :src="targetAddress"
            :title="L(`${service.name} 实时预览`, `${service.name} live preview`)"
            sandbox="allow-same-origin allow-scripts"
            loading="lazy"
            referrerpolicy="no-referrer"
            class="pointer-events-none h-[400%] w-[400%] origin-top-left scale-25 border-0 bg-white"
            @load="iframeLoaded = true"
          />
          <div
            v-if="!iframeLoaded"
            class="absolute inset-0 flex flex-col items-center justify-center gap-2 bg-slate-950/60 backdrop-blur-sm"
          >
            <img v-if="showFaviconImg" :src="iconSrc" alt="" class="h-9 w-9 rounded-lg object-contain" @error="onFaviconError" />
            <span class="text-[11px] text-slate-300">{{ L('正在加载实时网页预览...', 'Loading live web preview...') }}</span>
          </div>
        </template>

        <template v-else>
          <div
            class="relative flex h-full w-full flex-col justify-between p-3.5"
            :style="previewMeta?.theme_color ? { background: `linear-gradient(135deg, ${previewMeta.theme_color}2e, transparent 70%)` } : undefined"
          >
            <img
              v-if="previewMeta?.og_image"
              :src="previewMeta.og_image"
              alt=""
              loading="lazy"
              class="pointer-events-none absolute inset-0 h-full w-full object-cover opacity-20"
            />
            <div class="relative flex items-start justify-between gap-2">
              <div class="flex items-center gap-2.5 min-w-0">
                <div :class="['flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border bg-white/10 p-1.5', theme.divider]">
                  <img
                    v-if="showFaviconImg"
                    :src="iconSrc"
                    alt=""
                    loading="lazy"
                    class="h-full w-full object-contain"
                    @error="onFaviconError"
                  />
                  <component :is="IconComp" v-else class="h-5 w-5" aria-hidden="true" />
                </div>
                <div class="min-w-0">
                  <div :class="['truncate text-xs font-semibold', theme.textPrimary]">
                    {{ previewMeta?.title || service.name }}
                  </div>
                  <div :class="['text-[10px]', theme.textMuted]">
                    {{ isL4 ? L(`四层端口转发 (${service.l4_proto.toUpperCase()})`, `L4 Port Forward (${service.l4_proto.toUpperCase()})`) : (previewMeta?.status_code ? L(`HTTP ${previewMeta.status_code} · 网页快照`, `HTTP ${previewMeta.status_code} · Web Snapshot`) : L('网页元数据快照', 'Web Metadata Snapshot')) }}
                  </div>
                </div>
              </div>
            </div>
            <p :class="['relative line-clamp-2 text-[11px] leading-relaxed', theme.textSecondary]">
              {{ previewMeta?.description || service.description || L('点击卡片即可在新标签页快速打开该服务', 'Click card to open this service in a new tab') }}
            </p>
          </div>
        </template>
      </div>
    </div>

    <!-- 卡片主体信息区 -->
    <div :class="[viewMode === 'preview' ? densityClasses.pad : '', 'flex flex-1 flex-col justify-between']">
      <div class="flex items-start justify-between gap-2.5">
        <div class="flex items-center gap-3 min-w-0">
          <div
            v-if="viewMode !== 'preview'"
            :class="['flex shrink-0 items-center justify-center border overflow-hidden', theme.iconBox, densityClasses.iconWrap]"
          >
            <img
              v-if="showFaviconImg"
              :src="iconSrc"
              :alt="L(`${service.name} 图标`, `${service.name} icon`)"
              loading="lazy"
              :class="['object-contain', densityClasses.iconImg]"
              @error="onFaviconError"
            />
            <component :is="IconComp" v-else :class="densityClasses.iconSvg" aria-hidden="true" />
          </div>
          <div class="min-w-0">
            <div class="flex items-center gap-1.5">
              <h3 :class="['truncate font-semibold', theme.textPrimary, densityClasses.title]">
                <a
                  v-if="hasNavigableLink"
                  :href="targetAddress"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="after:absolute after:inset-0 focus:outline-none focus-visible:underline"
                >
                  {{ service.name }}
                </a>
                <span v-else>{{ service.name }}</span>
              </h3>
              <Lock v-if="service.visibility === 'admin'" class="h-3.5 w-3.5 shrink-0 text-amber-400" :title="L('仅管理员可见', 'Admin only')" aria-hidden="true" />
            </div>
            <p :class="['mt-0.5 truncate', theme.textSecondary, densityClasses.desc]">
              {{ service.description || displayGroupName(service.group_name) }}
            </p>
          </div>
        </div>

        <!-- 健康状态与延迟 -->
        <div :class="['flex items-center gap-1.5 shrink-0 rounded-full border px-2 py-0.5 text-[11px]', theme.subtleBtn]">
          <span
            :class="[
              'h-2 w-2 rounded-full',
              service.health_status === 'online'
                ? 'bg-emerald-400 shadow-[0_0_8px_rgba(52,211,153,0.75)]'
                : service.health_status === 'offline'
                ? 'bg-rose-400'
                : 'bg-slate-500'
            ]"
            aria-hidden="true"
          />
          <span>
            {{ service.health_status === 'online' ? `${service.health_latency_ms}ms` : service.health_status === 'offline' ? L('离线', 'Offline') : L('未知', 'Unknown') }}
          </span>
        </div>
      </div>

      <div :class="['mt-3.5 flex items-center justify-between gap-2 border-t pt-2.5 text-xs', theme.divider]">
        <div class="flex items-center gap-1.5 min-w-0">
          <span :class="['service-card-channel-badge inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] font-medium', theme.subtleBtn]">
            <Wifi class="h-3 w-3 text-sky-400" aria-hidden="true" />
            {{ activeChannelLabel }}
          </span>
          <span v-if="isL4" class="rounded-md bg-indigo-500/15 px-2 py-0.5 text-[11px] font-medium text-indigo-300 uppercase">
            L4 {{ service.l4_proto }}
          </span>
          <span
            v-if="service.extra_ports && service.extra_ports.length > 0"
            class="relative z-10 rounded-md bg-sky-500/15 px-2 py-0.5 text-[11px] font-medium text-sky-300"
            :title="extraPortsSummary"
          >
            +{{ service.extra_ports.length }} {{ L('端口', 'ports') }}
          </span>
        </div>

        <div class="relative z-10 flex items-center gap-1.5">
          <button
            v-if="targetAddress"
            type="button"
            @click.stop.prevent="copyAddress"
            :class="['inline-flex items-center gap-1 rounded-lg border px-2 py-1 text-[11px] transition', theme.subtleBtn]"
            :aria-label="L(`复制 ${service.name} 访问地址`, `Copy URL for ${service.name}`)"
            :title="targetAddress"
          >
            <Check v-if="copied" class="h-3 w-3 text-emerald-400" aria-hidden="true" />
            <Copy v-else class="h-3 w-3" aria-hidden="true" />
            <span>{{ copied ? L('已复制', 'Copied') : (isL4 ? targetAddress : L('复制', 'Copy')) }}</span>
          </button>
          <ExternalLink v-if="hasNavigableLink" :class="['h-3.5 w-3.5 transition', theme.textMuted]" aria-hidden="true" />
        </div>
      </div>
    </div>
  </article>
</template>
