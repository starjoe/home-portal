<script setup lang="ts">
import { computed, ref } from 'vue'
import { Globe, Copy, Check, RefreshCw, Info, Wifi } from 'lucide-vue-next'
import type { PortalIPInfo } from '@/api/client'
import type { PortalTheme } from '@/utils/portalTheme'
import { L } from '@/i18n'

const props = defineProps<{
  theme: PortalTheme
  hasWallpaper: boolean
  ipInfo: PortalIPInfo | null
  loading: boolean
}>()

const emit = defineEmits<{
  (e: 'refresh'): void
}>()

const popoverEl = ref<HTMLElement | null>(null)
const hasNativePopover = typeof HTMLElement !== 'undefined' && Object.hasOwn(HTMLElement.prototype, 'popover')
const copiedTarget = ref<'' | 'main' | 'client' | 'public'>('')

function togglePopoverFallback() {
  if (hasNativePopover || !popoverEl.value) return
  popoverEl.value.classList.toggle(':popover-open')
}

const locationParts = computed(() => {
  if (!props.ipInfo) return []
  const raw = [props.ipInfo.country, props.ipInfo.region, props.ipInfo.city]
    .map((s) => (s || '').trim())
    .filter(Boolean)
  const deduped: string[] = []
  for (const part of raw) {
    if (!deduped.includes(part)) deduped.push(part)
  }
  return deduped
})

const compactLocation = computed(() => {
  const parts = locationParts.value
  if (parts.length === 0) return ''
  if (parts.length >= 2) {
    return `${parts[0]} ${parts[parts.length - 1]}`
  }
  return parts[0]
})

const fullLocation = computed(() => locationParts.value.join(' · '))

const scopeLabel = computed(() => {
  const scope = props.ipInfo?.network_scope
  switch (scope) {
    case 'loopback':
      return L('本机回环', 'Loopback')
    case 'lan':
      return L('局域网', 'LAN')
    case 'cgnat':
      return L('运营商内网 (CGNAT)', 'CGNAT')
    case 'wan':
      return L('公网', 'WAN')
    default:
      return L('未知网络', 'Unknown')
  }
})

const primaryCopyIP = computed(() => {
  if (!props.ipInfo) return ''
  if (props.ipInfo.is_lan && props.ipInfo.public_ip) {
    return props.ipInfo.public_ip
  }
  return props.ipInfo.client_ip || props.ipInfo.public_ip || ''
})

async function copyIP(val: string, target: 'main' | 'client' | 'public') {
  if (!val) return
  try {
    await navigator.clipboard.writeText(val)
    copiedTarget.value = target
    setTimeout(() => {
      if (copiedTarget.value === target) copiedTarget.value = ''
    }, 1500)
  } catch {
    // ignore clipboard failure
  }
}
</script>

<template>
  <div class="mx-auto -mt-5 mb-7 flex justify-center px-2">
    <div
      :class="[
        'inline-flex max-w-full items-center gap-1 rounded-full border px-2.5 py-1 text-xs backdrop-blur-xl transition-[background-color,border-color,color] duration-150',
        theme.cardBg,
        theme.textSecondary
      ]"
    >
      <button
        type="button"
        popovertarget="portal-ip-popover"
        @click="togglePopoverFallback"
        class="inline-flex min-w-0 items-center gap-1.5 rounded-full px-1.5 py-0.5 text-left transition-colors duration-150 hover:bg-white/[0.06] cursor-pointer"
        :title="L('点击查看当前 IP 与网络详情', 'Click to view IP & network details')"
      >
        <span
          :class="[
            'h-1.5 w-1.5 shrink-0 rounded-full',
            ipInfo?.is_lan ?? true ? 'bg-emerald-400' : 'bg-sky-400'
          ]"
          aria-hidden="true"
        />
        <Wifi v-if="ipInfo?.is_lan" class="h-3.5 w-3.5 shrink-0 opacity-80" aria-hidden="true" />
        <Globe v-else class="h-3.5 w-3.5 shrink-0 opacity-80" aria-hidden="true" />

        <span v-if="loading && !ipInfo" class="truncate">
          {{ L('正在检测当前 IP...', 'Detecting IP...') }}
        </span>

        <span v-else-if="ipInfo" class="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5">
          <span :class="['font-mono tabular-nums font-medium', theme.textPrimary]">
            {{ ipInfo.is_lan ? L('内网', 'LAN') : 'IP' }} {{ ipInfo.client_ip || '-' }}
          </span>
          <span
            v-if="ipInfo.is_lan && ipInfo.public_ip && ipInfo.public_ip !== ipInfo.client_ip"
            class="hidden sm:inline font-mono tabular-nums opacity-85"
          >
            · {{ L('公网', 'WAN') }} {{ ipInfo.public_ip }}
          </span>
          <span v-if="compactLocation || ipInfo.isp" class="truncate opacity-85">
            · {{ [compactLocation, ipInfo.isp].filter(Boolean).join(' · ') }}
          </span>
        </span>

        <span v-else class="truncate opacity-80">
          {{ L('IP 信息暂不可用', 'IP info unavailable') }}
        </span>

        <Info class="ml-0.5 h-3 w-3 shrink-0 opacity-55" aria-hidden="true" />
      </button>

      <button
        v-if="primaryCopyIP"
        type="button"
        @click="copyIP(primaryCopyIP, 'main')"
        class="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-full transition-colors duration-150 hover:bg-white/[0.08] cursor-pointer"
        :aria-label="L(`复制 IP ${primaryCopyIP}`, `Copy IP ${primaryCopyIP}`)"
        :title="copiedTarget === 'main' ? L('已复制', 'Copied') : L(`复制 ${primaryCopyIP}`, `Copy ${primaryCopyIP}`)"
      >
        <Check v-if="copiedTarget === 'main'" class="h-3 w-3 text-emerald-400" aria-hidden="true" />
        <Copy v-else class="h-3 w-3 opacity-70" aria-hidden="true" />
      </button>
    </div>

    <!-- IP 详情 Popover -->
    <div
      id="portal-ip-popover"
      ref="popoverEl"
      popover="auto"
      :aria-label="L('当前网络与 IP 详情', 'Current network and IP details')"
      :class="['mwg-ip-popover w-[min(22rem,calc(100vw-2rem))] rounded-2xl border p-4 shadow-2xl space-y-3', theme.panelBg]"
    >
      <div class="flex items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          <Globe :class="['h-4 w-4', theme.accentText]" aria-hidden="true" />
          <span :class="['text-[13px] font-semibold', theme.textPrimary]">
            {{ L('当前网络与 IP 信息', 'Network & IP Information') }}
          </span>
        </div>
        <button
          type="button"
          @click="emit('refresh')"
          :disabled="loading"
          :class="['inline-flex items-center gap-1 rounded-lg border px-2 py-1 text-xs font-medium transition-colors duration-150 cursor-pointer disabled:opacity-50', theme.subtleBtn]"
          :title="L('重新检测 IP 与归属地', 'Refresh IP info')"
        >
          <RefreshCw :class="['h-3 w-3', loading ? 'animate-spin' : '']" aria-hidden="true" />
          <span>{{ L('刷新', 'Refresh') }}</span>
        </button>
      </div>

      <div v-if="ipInfo" class="space-y-2.5 text-xs">
        <div :class="['rounded-xl border px-3 py-2 space-y-1', theme.divider]">
          <div class="flex items-center justify-between gap-2">
            <span :class="theme.textMuted">{{ L('当前访问 IP', 'Client IP') }}</span>
            <div class="flex items-center gap-1.5">
              <span v-if="ipInfo.ip_version" :class="['rounded px-1.5 py-0.5 text-[11px] font-medium', theme.accentSoft]">
                {{ ipInfo.ip_version }}
              </span>
              <span :class="['rounded px-1.5 py-0.5 text-[11px] font-medium border', theme.divider, theme.textSecondary]">
                {{ scopeLabel }}
              </span>
            </div>
          </div>
          <div class="flex items-center justify-between gap-2">
            <span :class="['font-mono text-[13px] font-semibold tabular-nums', theme.textPrimary]">
              {{ ipInfo.client_ip || '-' }}
            </span>
            <button
              v-if="ipInfo.client_ip"
              type="button"
              @click="copyIP(ipInfo.client_ip, 'client')"
              :class="['inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[11px] hover:bg-white/[0.08] cursor-pointer', theme.textSecondary]"
            >
              <Check v-if="copiedTarget === 'client'" class="h-3 w-3 text-emerald-400" aria-hidden="true" />
              <Copy v-else class="h-3 w-3" aria-hidden="true" />
              <span>{{ copiedTarget === 'client' ? L('已复制', 'Copied') : L('复制', 'Copy') }}</span>
            </button>
          </div>
        </div>

        <div
          v-if="ipInfo.public_ip && ipInfo.public_ip !== ipInfo.client_ip"
          :class="['rounded-xl border px-3 py-2 space-y-1', theme.divider]"
        >
          <div :class="theme.textMuted">{{ L('出口公网 IP', 'Public Exit IP') }}</div>
          <div class="flex items-center justify-between gap-2">
            <span :class="['font-mono text-[13px] font-semibold tabular-nums', theme.textPrimary]">
              {{ ipInfo.public_ip }}
            </span>
            <button
              type="button"
              @click="copyIP(ipInfo.public_ip, 'public')"
              :class="['inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[11px] hover:bg-white/[0.08] cursor-pointer', theme.textSecondary]"
            >
              <Check v-if="copiedTarget === 'public'" class="h-3 w-3 text-emerald-400" aria-hidden="true" />
              <Copy v-else class="h-3 w-3" aria-hidden="true" />
              <span>{{ copiedTarget === 'public' ? L('已复制', 'Copied') : L('复制', 'Copy') }}</span>
            </button>
          </div>
        </div>

        <dl class="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1.5 px-0.5">
          <dt :class="theme.textMuted">{{ L('归属地', 'Location') }}</dt>
          <dd :class="['text-right truncate', theme.textPrimary]">
            {{ fullLocation || (ipInfo.lookup_ok ? '-' : L('离线或暂不可用', 'Unavailable')) }}
          </dd>

          <dt :class="theme.textMuted">{{ L('运营商', 'ISP') }}</dt>
          <dd :class="['text-right truncate', theme.textPrimary]">
            {{ ipInfo.isp || ipInfo.org || '-' }}
          </dd>

          <dt v-if="ipInfo.asn" :class="theme.textMuted">ASN</dt>
          <dd v-if="ipInfo.asn" :class="['text-right font-mono truncate', theme.textSecondary]">
            {{ ipInfo.asn }}
          </dd>

          <dt v-if="ipInfo.timezone" :class="theme.textMuted">{{ L('时区', 'Timezone') }}</dt>
          <dd v-if="ipInfo.timezone" :class="['text-right truncate', theme.textSecondary]">
            {{ ipInfo.timezone }}
          </dd>
        </dl>

        <div :class="['flex items-center justify-between border-t pt-2 text-[11px]', theme.divider, theme.textMuted]">
          <span>
            {{ ipInfo.lookup_ok ? `${L('来源', 'Source')}: ${ipInfo.source}` : L('离线环境仅展示本地探针结果', 'Offline mode: local probe only') }}
          </span>
        </div>
      </div>
    </div>
  </div>
</template>
