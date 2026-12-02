<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { Loader2 } from 'lucide-vue-next'
import { api, type ServiceModel, type Certificate, type RouterConfig, type SystemSettings } from '@/api/client'
import BaseDialog from '@/components/BaseDialog.vue'
import ProxyEndpointsEditor from '@/components/ProxyEndpointsEditor.vue'
import { L } from '@/i18n'
import {
  defaultEnabledRouterId,
  endpointsFromService,
  validateAndBuildEndpoints,
  type EditableEndpoint,
} from '@/utils/serviceEndpoints'

const props = defineProps<{
  open: boolean
  initial?: ServiceModel | null
  services?: ServiceModel[]
  certs: Certificate[]
  routers: RouterConfig[]
  settings: SystemSettings | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'saved', svc: ServiceModel): void
}>()

const saving = ref(false)
const errorMsg = ref('')
const editableEndpoints = ref<EditableEndpoint[]>([])

const iconOptions = computed(() => [
  { value: 'globe', label: L('默认网页', 'Default Web') },
  { value: 'film', label: L('影音媒体', 'Media & Video') },
  { value: 'hard-drive', label: L('NAS / 存储', 'NAS / Storage') },
  { value: 'home', label: L('智能家居', 'Smart Home') },
  { value: 'terminal', label: L('SSH / 终端', 'SSH / Terminal') },
  { value: 'shield', label: L('安全 / 路由', 'Security / Router') },
  { value: 'gamepad', label: L('游戏联机', 'Gaming') },
  { value: 'database', label: L('数据库', 'Database') },
  { value: 'cloud', label: L('网盘 / 云服务', 'Cloud / Drive') },
  { value: 'download', label: L('下载器', 'Downloader') },
  { value: 'camera', label: L('监控 / 相册', 'Camera / Photos') },
  { value: 'server', label: L('运维面板', 'Ops Panel') },
])

const form = reactive<Partial<ServiceModel>>({
  id: 0,
  name: '',
  group_name: '常用服务',
  description: '',
  icon: 'globe',
  sort_order: 100,
  visibility: 'member',
  lan_url: '',
  external_url: '',
  expose_wan: false,
  router_id: 0,
  auto_issue_cert: true,
})

watch(
  () => [props.open, props.initial],
  () => {
    errorMsg.value = ''
    if (props.initial) {
      Object.assign(form, {
        ...props.initial,
        auto_issue_cert: true,
      })
      editableEndpoints.value = endpointsFromService(props.initial, props.settings, props.routers)
    } else {
      const defRouter = defaultEnabledRouterId(props.routers)
      Object.assign(form, {
        id: 0,
        name: '',
        group_name: '常用服务',
        description: '',
        icon: 'globe',
        sort_order: 100,
        visibility: 'member',
        lan_url: '',
        external_url: '',
        expose_wan: false,
        router_id: defRouter,
        auto_issue_cert: true,
      })
      editableEndpoints.value = endpointsFromService(null, props.settings, props.routers)
    }
  },
  { immediate: true }
)

const previewContext = computed<Partial<ServiceModel>>(() => ({
  id: form.id || 0,
  name: form.name || 'Service',
  lan_url: form.lan_url || '',
  external_url: form.external_url || '',
  router_id: form.router_id || 0,
}))

async function handleSubmit() {
  errorMsg.value = ''
  const name = (form.name || '').trim()
  if (!name) {
    errorMsg.value = L('请填写应用名称', 'Please enter service name')
    return
  }
  const lan = (form.lan_url || '').trim()
  const ext = (form.external_url || '').trim()
  if (!lan && !ext && !form.expose_wan) {
    errorMsg.value = L('请至少填写「内网地址」、「外部网络地址」之一，或开启外网反代联动', 'Please provide at least one of LAN URL, External URL, or enable WAN reverse proxy')
    return
  }

  let payload: Partial<ServiceModel> = {
    ...form,
    name,
    lan_url: lan,
    external_url: ext,
  }

  if (form.expose_wan) {
    const built = validateAndBuildEndpoints(editableEndpoints.value, props.settings, props.routers)
    if (built.error) {
      errorMsg.value = built.error
      return
    }
    payload = {
      ...payload,
      ...built.legacyFields,
      endpoints: built.endpoints,
    }
  } else {
    payload.upstream_host = ''
    payload.upstream_port = 0
    payload.endpoints = []
    payload.extra_ports = []
    payload.path_routes = []
  }

  saving.value = true
  try {
    const res = form.id && form.id > 0
      ? await api.updateService(form.id, payload)
      : await api.createService(payload)
    emit('saved', res.service)
    emit('close')
  } catch (e: any) {
    errorMsg.value = e.message || L('保存并编排失败（已自动回滚底层变更）', 'Save and orchestration failed (underlying changes automatically rolled back)')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <BaseDialog
    :open="open"
    :title="form.id ? L('编辑应用与联动编排', 'Edit Service & Orchestration') : L('新增应用服务', 'Add Service')"
    :subtitle="L('以应用为中心配置引导页卡片，支持同一应用挂载多个 L7 反代与 L4 端口转发业务（如 Mail 套件）', 'Configure portal cards per app with multiple L7 reverse proxy and L4 port-forward endpoints (e.g. Mail suite)')"
    max-width-class="max-w-4xl"
    closed-by="closerequest"
    @close="emit('close')"
  >
    <form @submit.prevent="handleSubmit" class="p-6 space-y-6">
      <div v-if="errorMsg" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 px-4 py-3 text-[13px] text-rose-200">
        {{ errorMsg }}
      </div>

      <!-- 基础信息 -->
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <label for="svc-name" class="hl-label">{{ L('应用名称 *', 'Service Name *') }}</label>
          <input id="svc-name" v-model="form.name" required autofocus class="hl-input" :placeholder="L('如 Jellyfin / Mail / Synology NAS', 'e.g. Jellyfin / Mail / Synology NAS')" />
        </div>
        <div>
          <label for="svc-group" class="hl-label">{{ L('分组', 'Group') }}</label>
          <input id="svc-group" v-model="form.group_name" class="hl-input" :placeholder="L('影音 / 存储 / 网络工具', 'Media / Storage / Network')" />
        </div>
        <div>
          <label for="svc-icon-select" class="hl-label">{{ L('图标（内置名称或图片 URL）', 'Icon (preset key or image URL)') }}</label>
          <div class="flex gap-2">
            <select id="svc-icon-select" v-model="form.icon" :aria-label="L('预设图标', 'Preset icon')" class="hl-select w-auto shrink-0">
              <option v-for="opt in iconOptions" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
            </select>
            <input v-model="form.icon" :aria-label="L('图标 key 或自定义图片 URL', 'Icon key or custom image URL')" class="hl-input flex-1" :placeholder="L('图标 key 或 URL', 'Icon key or URL')" />
          </div>
        </div>
        <div>
          <label for="svc-visibility" class="hl-label">{{ L('角色可见性', 'Visibility') }}</label>
          <select id="svc-visibility" v-model="form.visibility" class="hl-select">
            <option value="public">{{ L('公开可见（免登录）', 'Public (no login required)') }}</option>
            <option value="member">{{ L('家庭成员可见', 'Members only') }}</option>
            <option value="admin">{{ L('仅管理员可见（高敏服务）', 'Admins only (sensitive)') }}</option>
          </select>
        </div>
        <div>
          <label for="svc-lan-url" class="hl-label">{{ L('内网直连地址（可选）', 'LAN Direct URL (optional)') }}</label>
          <input id="svc-lan-url" v-model="form.lan_url" type="url" class="hl-input font-mono text-[13px]" placeholder="http://192.168.10.10:8096" />
        </div>
        <div>
          <label for="svc-ext-url" class="hl-label">{{ L('外部网络地址 / 外网路径 URI（可选）', 'External URL / WAN Path URI (optional)') }}</label>
          <input id="svc-ext-url" v-model="form.external_url" class="hl-input font-mono text-[13px]" :placeholder="L('https://google.com 或 /249973839/admin', 'https://example.com or /249973839/admin')" />
        </div>
        <div class="sm:col-span-2 text-xs text-zinc-400 -mt-1.5">
          {{ L('提示：添加外部书签可直接填完整 URL；若下方开启自动 Nginx/路由反代联动，此栏留空会自动继承「内网直连地址」中的 URI 路径（如 ', 'Tip: Enter a full URL for external links. When WAN orchestration is enabled below, leaving this empty inherits the URI path from LAN URL (e.g. ') }}<span class="font-mono text-zinc-300">/249973839/admin</span>{{ L('），也可填写相对路径或完整地址覆盖（填 ', '), or enter a relative path / full URL to override (enter ') }}<span class="font-mono text-zinc-300">/</span>{{ L(' 则强制仅访问根路径）。', ' to force root path only).') }}
        </div>
        <div>
          <label for="svc-desc" class="hl-label">{{ L('描述备注', 'Description') }}</label>
          <input id="svc-desc" v-model="form.description" class="hl-input" :placeholder="L('家庭影院 / 邮件系统', 'Home media / Mail server')" />
        </div>
        <div>
          <label for="svc-sort" class="hl-label">{{ L('排序权重（越小越靠前）', 'Sort Order (lower first)') }}</label>
          <input id="svc-sort" v-model.number="form.sort_order" type="number" class="hl-input tabular-nums" />
        </div>
      </div>

      <!-- 一键外网联动开关 -->
      <div class="hl-card-subtle p-4 sm:p-5 space-y-4">
        <div class="flex items-center justify-between gap-4">
          <div>
            <div class="text-sm font-semibold text-zinc-100">{{ L('开启外网访问与基础设施联动', 'Enable WAN Access & Infra Orchestration') }}</div>
            <div class="mt-0.5 text-xs text-zinc-400">{{ L('自动匹配/签发 SSL 证书 → 生成 Nginx 配置并重载 → 联动 OPNsense 放行端口（支持多业务组统一编排）', 'Auto match/issue SSL cert -> generate & reload Nginx -> sync OPNsense port forwards across all endpoints') }}</div>
          </div>
          <label class="relative inline-flex cursor-pointer items-center shrink-0">
            <input v-model="form.expose_wan" type="checkbox" class="peer sr-only" />
            <div class="h-6 w-11 rounded-full bg-zinc-700 peer-checked:bg-sky-400 after:content-[''] after:absolute after:top-0.5 after:left-[2px] after:h-5 after:w-5 after:rounded-full after:bg-white after:transition-transform after:duration-150 peer-checked:after:translate-x-5"></div>
          </label>
        </div>

        <div v-if="form.expose_wan" class="border-t border-white/[0.07] pt-4">
          <ProxyEndpointsEditor
            v-model="editableEndpoints"
            :service-id="form.id || 0"
            :services="services"
            :certs="certs"
            :routers="routers"
            :settings="settings"
            :lan-url="form.lan_url"
            :external-url="form.external_url"
            :preview-context="previewContext"
          />
        </div>
      </div>

      <div class="flex justify-end gap-3 border-t pt-4" style="border-color: var(--hl-border);">
        <button type="button" @click="emit('close')" class="hl-btn hl-btn-secondary">{{ L('取消', 'Cancel') }}</button>
        <button type="submit" :disabled="saving" class="hl-btn hl-btn-primary">
          <Loader2 v-if="saving" class="h-4 w-4 animate-spin" aria-hidden="true" />
          <span>{{ saving ? L('正在编排执行...', 'Orchestrating...') : (form.expose_wan ? L('保存并一键联动生效', 'Save & Apply Orchestration') : L('仅保存内网服务', 'Save LAN Service Only')) }}</span>
        </button>
      </div>
    </form>
  </BaseDialog>
</template>
