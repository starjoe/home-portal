<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import {
  Globe, Film, HardDrive, Home, Terminal, Shield, Gamepad2,
  Database, Camera, Cloud, Server, Download, Copy, Check, ExternalLink, Lock, GripVertical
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
  manageMode?: boolean
  isDragging?: boolean
  isKeyboardGrabbed?: boolean
  dragDisabled?: boolean
}>()

const emit = defineEmits<{
  (e: 'drag-handle-keydown', event: KeyboardEvent): void
  (e: 'drag-handle-blur'): void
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
  if (!props.service.lan_url && props.service.wan_url) return L('外网直达', 'External')
  if (preferLAN.value && props.service.lan_url) return L('内网直连', 'LAN')
  if (!preferLAN.value && props.service.wan_url) return L('外网通道', 'WAN')
  return props.service.lan_url ? L('仅内网', 'LAN Only') : L('外网通道', 'WAN')
})

const isL4 = computed(() => props.service.protocol === 'l4')
const hasNavigableLink = computed(() => !isL4.value && Boolean(targetAddress.value))

const extraPortsSummary = computed(() =>
  (props.service.extra_ports || [])
    .map((ep) => `${ep.wan_port}/${ep.proto}${ep.label ? ` (${ep.label})` : ''}`)
    .join(', ')
)

const footerMetaText = computed(() => {
  const parts = [activeChannelLabel.value]
  if (isL4.value) {
    parts.push(`L4 ${props.service.l4_proto.toUpperCase()}`)
  }
  if ((props.service.endpoints_count || 0) > 1) {
    const l7 = props.service.l7_count || 0
    const l4p = props.service.l4_port_count || 0
    if (l7 > 0 && l4p > 0) {
      parts.push(`${l7}×L7 + ${l4p}×L4`)
    } else if (l7 > 1) {
      parts.push(`${l7}×L7`)
    } else if (l4p > 0) {
      parts.push(`+${l4p} ${L('端口', 'ports')}`)
    }
  } else if (props.service.extra_ports && props.service.extra_ports.length > 0) {
    parts.push(`+${props.service.extra_ports.length} ${L('端口', 'ports')}`)
  }
  return parts.join(' · ')
})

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
        pad: props.viewMode === 'compact' ? 'p-3.5' : 'p-5',
        iconWrap: 'h-12 w-12 rounded-[14px]',
        iconImg: 'h-7 w-7',
        iconSvg: 'h-5 w-5',
        title: 'text-[15px]',
        desc: 'text-[13px]',
        previewHeight: 'h-48',
      }
    case 'sm':
      return {
        pad: props.viewMode === 'compact' ? 'p-2.5' : 'p-3.5',
        iconWrap: 'h-9 w-9 rounded-xl',
        iconImg: 'h-5 w-5',
        iconSvg: 'h-4 w-4',
        title: 'text-[13px]',
        desc: 'text-xs',
        previewHeight: 'h-28',
      }
    default:
      return {
        pad: props.viewMode === 'compact' ? 'p-3' : 'p-4',
        iconWrap: 'h-11 w-11 rounded-[13px]',
        iconImg: 'h-6 w-6',
        iconSvg: 'h-5 w-5',
        title: 'text-sm',
        desc: 'text-[13px]',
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
      'service-card-shell group relative flex items-center gap-3 rounded-2xl border transition-[transform,border-color,background-color,box-shadow] duration-200',
      theme.cardBg,
      densityClasses.pad,
      manageMode && !dragDisabled ? 'cursor-grab' : '',
      isDragging || isKeyboardGrabbed ? 'ring-2 ring-[var(--brand-accent)]/60 shadow-2xl' : '',
      !manageMode && hasNavigableLink ? `hover:-translate-y-0.5 ${theme.cardHover}` : ''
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
          'absolute bottom-0.5 right-0.5 h-2 w-2 rounded-full ring-2',
          theme.isDark ? 'ring-zinc-950/90' : 'ring-white',
          service.health_status === 'online' ? 'bg-emerald-400' : service.health_status === 'offline' ? 'bg-rose-400' : 'bg-zinc-500'
        ]"
        :aria-label="service.health_status === 'online' ? L('在线', 'Online') : service.health_status === 'offline' ? L('离线', 'Offline') : L('状态未知', 'Unknown status')"
      />
    </div>
    <div class="min-w-0 flex-1">
      <div class="flex items-center gap-1.5">
        <h3 :class="['truncate font-semibold tracking-tight', theme.textPrimary, densityClasses.title]">
          <a
            v-if="hasNavigableLink && !manageMode"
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
      <div :class="['truncate text-xs tabular-nums', theme.textSecondary]">
        {{ service.health_status === 'online' ? `${service.health_latency_ms}ms · ` : '' }}{{ activeChannelLabel }}
      </div>
    </div>
    <button
      v-if="manageMode"
      type="button"
      data-drag-handle
      :disabled="dragDisabled"
      :aria-pressed="Boolean(isKeyboardGrabbed)"
      :aria-label="L(`拖动或按空格调整 ${service.name} 位置`, `Drag or press Space to reorder ${service.name}`)"
      :title="dragDisabled ? L('请先清空搜索关键词再排序', 'Clear search filter to reorder') : L('拖动排序（键盘可按空格抓取）', 'Drag to reorder (Space to grab)')"
      @keydown="emit('drag-handle-keydown', $event)"
      @blur="emit('drag-handle-blur')"
      :class="[
        'portal-drag-handle relative z-10 shrink-0 rounded-lg border p-1 transition-[background-color,color,opacity] duration-150',
        dragDisabled ? 'opacity-35 cursor-not-allowed' : 'cursor-grab active:cursor-grabbing',
        isKeyboardGrabbed ? theme.pillActive : theme.subtleBtn
      ]"
    >
      <GripVertical class="h-3.5 w-3.5" aria-hidden="true" />
    </button>
    <ExternalLink v-else-if="hasNavigableLink" :class="['h-3.5 w-3.5 shrink-0 opacity-0 group-hover:opacity-75 transition-opacity duration-150', theme.textSecondary]" aria-hidden="true" />
  </article>

  <!-- 页面预览模式 / 标准卡片模式 -->
  <article
    v-else
    :class="[
      'service-card-shell group relative flex flex-col justify-between overflow-hidden rounded-2xl border transition-[transform,border-color,background-color,box-shadow] duration-200',
      theme.cardBg,
      viewMode === 'preview' ? '' : densityClasses.pad,
      manageMode && !dragDisabled ? 'cursor-grab' : '',
      isDragging || isKeyboardGrabbed ? 'ring-2 ring-[var(--brand-accent)]/60 shadow-2xl' : '',
      !manageMode && hasNavigableLink ? `hover:-translate-y-0.5 ${theme.cardHover}` : ''
    ]"
  >
    <!-- 迷你浏览器预览窗（仅 preview 模式展示） -->
    <div v-if="viewMode === 'preview'" :class="['border-b', theme.divider]">
      <div class="flex items-center justify-between px-3.5 py-2 bg-black/20">
        <div class="flex items-center gap-1.5" aria-hidden="true">
          <span class="h-2 w-2 rounded-full bg-rose-400/75" />
          <span class="h-2 w-2 rounded-full bg-amber-400/75" />
          <span class="h-2 w-2 rounded-full bg-emerald-400/75" />
        </div>
        <span :class="['max-w-[75%] truncate font-mono text-[11px]', theme.textMuted]">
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
            class="absolute inset-0 flex flex-col items-center justify-center gap-2 bg-zinc-950/65 backdrop-blur-sm"
          >
            <img v-if="showFaviconImg" :src="iconSrc" alt="" class="h-9 w-9 rounded-lg object-contain" @error="onFaviconError" />
            <span class="text-xs text-zinc-300">{{ L('正在加载实时网页预览...', 'Loading live web preview...') }}</span>
          </div>
        </template>

        <template v-else>
          <div
            class="relative flex h-full w-full flex-col justify-between p-4"
            :style="previewMeta?.theme_color ? { background: `linear-gradient(135deg, ${previewMeta.theme_color}2e, transparent 72%)` } : undefined"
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
                  <div :class="['truncate text-[13px] font-semibold', theme.textPrimary]">
                    {{ previewMeta?.title || service.name }}
                  </div>
                  <div :class="['text-xs', theme.textMuted]">
                    {{ isL4 ? L(`四层端口转发 (${service.l4_proto.toUpperCase()})`, `L4 Port Forward (${service.l4_proto.toUpperCase()})`) : (previewMeta?.status_code ? `HTTP ${previewMeta.status_code}` : L('网页元数据快照', 'Web Snapshot')) }}
                  </div>
                </div>
              </div>
            </div>
            <p :class="['relative line-clamp-2 text-xs leading-relaxed', theme.textSecondary]">
              {{ previewMeta?.description || service.description || L('点击卡片即可在新标签页快速打开该服务', 'Click card to open this service in a new tab') }}
            </p>
          </div>
        </template>
      </div>
    </div>

    <!-- 卡片主体信息区 -->
    <div :class="[viewMode === 'preview' ? densityClasses.pad : '', 'flex flex-1 flex-col justify-between']">
      <div class="flex items-start justify-between gap-3">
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
              <h3 :class="['truncate font-semibold tracking-tight', theme.textPrimary, densityClasses.title]">
                <a
                  v-if="hasNavigableLink && !manageMode"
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

        <!-- 克制的语义健康状态与延迟 -->
        <div
          class="flex items-center gap-1.5 shrink-0 pt-0.5 text-xs tabular-nums"
          :class="service.health_status === 'online' ? theme.textSecondary : service.health_status === 'offline' ? 'text-rose-400' : theme.textMuted"
          :aria-label="service.health_status === 'online' ? L('在线', 'Online') : service.health_status === 'offline' ? L('离线', 'Offline') : L('状态未知', 'Unknown')"
        >
          <span
            :class="[
              'h-2 w-2 rounded-full',
              service.health_status === 'online'
                ? 'bg-emerald-400 shadow-[0_0_8px_rgba(52,211,153,0.7)]'
                : service.health_status === 'offline'
                ? 'bg-rose-400'
                : 'bg-zinc-500'
            ]"
            aria-hidden="true"
          />
          <span>
            {{ service.health_status === 'online' ? `${service.health_latency_ms}ms` : service.health_status === 'offline' ? L('离线', 'Offline') : L('待测', 'Unknown') }}
          </span>
        </div>
      </div>

      <!-- 极简底栏：纯文本路由信息 + 悬停微操作 -->
      <div :class="['mt-4 flex items-center justify-between gap-2 border-t pt-2.5 text-xs', theme.divider]">
        <span :class="['service-card-channel-badge truncate tabular-nums', theme.textMuted]" :title="extraPortsSummary || undefined">
          {{ footerMetaText }}
        </span>

        <div class="relative z-10 flex items-center gap-1.5 ml-auto">
          <button
            v-if="manageMode"
            type="button"
            data-drag-handle
            :disabled="dragDisabled"
            :aria-pressed="Boolean(isKeyboardGrabbed)"
            :aria-label="L(`拖动或按空格调整 ${service.name} 位置`, `Drag or press Space to reorder ${service.name}`)"
            :title="dragDisabled ? L('请先清空搜索关键词再排序', 'Clear search filter to reorder') : L('拖动排序（键盘可按空格抓取）', 'Drag to reorder (Space to grab)')"
            @keydown="emit('drag-handle-keydown', $event)"
            @blur="emit('drag-handle-blur')"
            :class="[
              'portal-drag-handle inline-flex items-center gap-1 rounded-lg border px-1.5 py-1 text-xs transition-[background-color,color,opacity] duration-150',
              dragDisabled ? 'opacity-35 cursor-not-allowed' : 'cursor-grab active:cursor-grabbing',
              isKeyboardGrabbed ? theme.pillActive : theme.subtleBtn
            ]"
          >
            <GripVertical class="h-3.5 w-3.5" aria-hidden="true" />
          </button>
          <template v-else>
            <button
              v-if="targetAddress"
              type="button"
              @click.stop.prevent="copyAddress"
              :class="[
                'inline-flex items-center gap-1 rounded-lg px-2 py-1 text-xs transition-[background-color,color,opacity] duration-150 cursor-pointer',
                copied || isL4
                  ? `opacity-100 ${theme.subtleBtn} border`
                  : `opacity-0 group-hover:opacity-100 group-focus-within:opacity-100 hover:bg-white/[0.08] ${theme.textSecondary}`
              ]"
              :aria-label="L(`复制 ${service.name} 访问地址`, `Copy URL for ${service.name}`)"
              :title="targetAddress"
            >
              <Check v-if="copied" class="h-3.5 w-3.5 text-emerald-400" aria-hidden="true" />
              <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ copied ? L('已复制', 'Copied') : (isL4 ? targetAddress : L('复制', 'Copy')) }}</span>
            </button>
            <ExternalLink v-if="hasNavigableLink" :class="['h-3.5 w-3.5 opacity-55 group-hover:opacity-100 transition-opacity duration-150', theme.textMuted]" aria-hidden="true" />
          </template>
        </div>
      </div>
    </div>
  </article>
</template>
