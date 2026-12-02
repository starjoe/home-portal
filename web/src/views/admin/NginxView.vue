<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import {
  AlertTriangle,
  Check,
  CheckCircle2,
  Code2,
  Copy,
  FileCode2,
  Loader2,
  Plus,
  RefreshCw,
  RotateCcw,
  Save,
  SlidersHorizontal,
  Trash2,
} from 'lucide-vue-next'
import {
  api,
  type Certificate,
  type NginxConfigFile,
  type RouterConfig,
  type ServiceModel,
  type SystemSettings,
} from '@/api/client'
import BaseDialog from '@/components/BaseDialog.vue'
import ProxyEndpointsEditor from '@/components/ProxyEndpointsEditor.vue'
import { confirmAction } from '@/composables/useConfirm'
import { L } from '@/i18n'
import {
  endpointsFromService,
  validateAndBuildEndpoints,
  type EditableEndpoint,
} from '@/utils/serviceEndpoints'

const dryRun = ref(false)
const files = ref<NginxConfigFile[]>([])
const services = ref<ServiceModel[]>([])
const certs = ref<Certificate[]>([])
const routers = ref<RouterConfig[]>([])
const settings = ref<SystemSettings | null>(null)

const selected = ref<NginxConfigFile | null>(null)
const editTab = ref<'visual' | 'raw'>('visual')
const editableEndpoints = ref<EditableEndpoint[]>([])
const rawDraft = ref('')

const output = ref('')
const isError = ref(false)
const copied = ref(false)
const savingVisual = ref(false)
const savingRaw = ref(false)
const deletingRaw = ref(false)

// 新建自定义配置文件弹窗
const createOpen = ref(false)
const createLayer = ref<'l7' | 'l4'>('l7')
const createName = ref('')
const createError = ref('')
const creating = ref(false)

const servicesByID = computed(() => {
  const m = new Map<number, ServiceModel>()
  for (const s of services.value) {
    m.set(s.id, s)
  }
  return m
})

const managedFiles = computed(() => files.value.filter((f) => f.managed))
const customFiles = computed(() => files.value.filter((f) => !f.managed))

const selectedService = computed<ServiceModel | null>(() => {
  const sid = selected.value?.service_id
  if (!sid) return null
  return servicesByID.value.get(sid) || null
})

const hasLinkedService = computed(() => Boolean(selected.value?.managed && selectedService.value))
const rawDirty = computed(() => Boolean(selected.value && rawDraft.value !== selected.value.content))

function syncSelectedState(file: NginxConfigFile | null) {
  if (!file) {
    rawDraft.value = ''
    editableEndpoints.value = []
    return
  }
  rawDraft.value = file.content
  const svc = file.service_id ? servicesByID.value.get(file.service_id) : undefined
  if (file.managed && svc) {
    editTab.value = 'visual'
    const list = endpointsFromService(svc, settings.value, routers.value)
    for (const ep of list) {
      ep.expanded = ep.protocol === file.layer
    }
    if (!list.some((e) => e.expanded) && list.length > 0) {
      list[0].expanded = true
    }
    editableEndpoints.value = list
  } else {
    editTab.value = 'raw'
    editableEndpoints.value = []
  }
}

watch(selected, (next) => {
  syncSelectedState(next)
})

async function loadAll(keepKey?: { layer: string; name: string }) {
  const [cfgRes, svcRes, certRes, rRes, setRes] = await Promise.all([
    api.nginxConfigs(),
    api.listServices(),
    api.listCertificates(),
    api.listRouters(),
    api.getSettings(),
  ])
  dryRun.value = cfgRes.dry_run
  files.value = cfgRes.files || []
  services.value = svcRes.services || []
  certs.value = certRes.certificates || []
  routers.value = rRes.routers || []
  settings.value = setRes.settings

  const target = keepKey || (selected.value ? { layer: selected.value.layer, name: selected.value.name } : null)
  if (target) {
    const matched = files.value.find((f) => f.layer === target.layer && f.name === target.name)
    if (matched) {
      selected.value = matched
      syncSelectedState(matched)
      return
    }
  }
  selected.value = files.value[0] || null
  syncSelectedState(selected.value)
}

function selectFile(f: NginxConfigFile) {
  selected.value = f
}

function resetVisual() {
  if (!selectedService.value || !selected.value) return
  syncSelectedState(selected.value)
  output.value = ''
  isError.value = false
}

function resetRaw() {
  if (!selected.value) return
  rawDraft.value = selected.value.content
  output.value = ''
  isError.value = false
}

async function saveVisual() {
  const svc = selectedService.value
  const file = selected.value
  if (!svc || !file) return
  isError.value = false
  output.value = ''

  const built = validateAndBuildEndpoints(editableEndpoints.value, settings.value, routers.value)
  if (built.error) {
    isError.value = true
    output.value = built.error
    return
  }

  savingVisual.value = true
  try {
    const payload: Partial<ServiceModel> = {
      ...svc,
      expose_wan: true,
      ...built.legacyFields,
      endpoints: built.endpoints,
      auto_issue_cert: true,
    }
    await api.updateService(svc.id, payload)
    output.value = L(
      `已保存「${svc.name}」的反向代理与转发配置，并同步完成证书/Nginx 预检重载与路由器规则联动`,
      `Saved "${svc.name}" orchestration config, reloaded Nginx after validation, and synced router rules`
    )
    await loadAll({ layer: file.layer, name: file.name })
  } catch (e: any) {
    isError.value = true
    output.value = e.data?.output || e.message || L('保存并联动生效失败', 'Failed to save and apply')
  } finally {
    savingVisual.value = false
  }
}

async function saveRaw() {
  const file = selected.value
  if (!file) return
  isError.value = false
  output.value = ''
  savingRaw.value = true
  try {
    const res = await api.saveNginxConfig({
      layer: file.layer,
      name: file.name,
      content: rawDraft.value,
      create: false,
    })
    output.value = L(
      `已写入 ${res.file.name} 并通过 nginx -t 校验且平滑重载成功`,
      `Saved ${res.file.name}, passed nginx -t, and reloaded Nginx`
    )
    await loadAll({ layer: res.file.layer, name: res.file.name })
  } catch (e: any) {
    isError.value = true
    const detail = e.data?.output ? `\n${e.data.output}` : ''
    output.value = `${e.message || L('保存配置失败', 'Failed to save config')}${detail}`
  } finally {
    savingRaw.value = false
  }
}

async function deleteCustomFile() {
  const file = selected.value
  if (!file || file.managed) return
  const ok = await confirmAction({
    title: L('删除自定义 Nginx 配置', 'Delete Custom Nginx Config'),
    message: L(
      `确认删除 ${file.layer.toUpperCase()} 配置文件「${file.name}」？删除后将自动执行 nginx -t 与 reload（失败自动恢复）。`,
      `Delete ${file.layer.toUpperCase()} config "${file.name}"? Nginx will run nginx -t and reload (auto-reverted on failure).`
    ),
    confirmText: L('确认删除', 'Delete'),
    danger: true,
  })
  if (!ok) return

  deletingRaw.value = true
  isError.value = false
  try {
    await api.deleteNginxConfig(file.layer, file.name)
    output.value = L(`已删除配置文件 ${file.name} 并完成 Nginx 重载`, `Deleted ${file.name} and reloaded Nginx`)
    selected.value = null
    await loadAll()
  } catch (e: any) {
    isError.value = true
    const detail = e.data?.output ? `\n${e.data.output}` : ''
    output.value = `${e.message || L('删除配置失败', 'Failed to delete config')}${detail}`
  } finally {
    deletingRaw.value = false
  }
}

function openCreateDialog() {
  createLayer.value = 'l7'
  createName.value = ''
  createError.value = ''
  createOpen.value = true
}

function defaultTemplateForLayer(layer: 'l7' | 'l4', name: string): string {
  if (layer === 'l4') {
    return `# Custom L4 Stream Config - ${name}\nserver {\n    listen 18080;\n    listen [::]:18080;\n    proxy_pass 127.0.0.1:8080;\n    proxy_connect_timeout 10s;\n    proxy_timeout 600s;\n}\n`
  }
  return `# Custom L7 Server Config - ${name}\nserver {\n    listen 8081;\n    listen [::]:8081;\n    server_name custom.example.com;\n\n    location / {\n        proxy_pass http://127.0.0.1:8080;\n        proxy_set_header Host $http_host;\n        proxy_set_header X-Real-IP $remote_addr;\n        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n        proxy_set_header X-Forwarded-Proto $scheme;\n    }\n}\n`
}

async function handleCreateCustom() {
  createError.value = ''
  let name = createName.value.trim()
  if (!name) {
    createError.value = L('请输入配置文件名', 'Please enter a config filename')
    return
  }
  if (!name.endsWith('.conf')) {
    name += '.conf'
  }
  if (name.startsWith('app_')) {
    createError.value = L('自定义配置文件名不能以 app_ 开头', 'Custom config filename cannot start with app_')
    return
  }
  if (!/^[a-zA-Z0-9][a-zA-Z0-9._-]{0,80}\.conf$/.test(name)) {
    createError.value = L('文件名仅允许字母、数字、点、短横线与下划线，且以字母或数字开头', 'Filename may only contain letters, digits, dots, hyphens, and underscores, starting with a letter or digit')
    return
  }

  creating.value = true
  try {
    const res = await api.saveNginxConfig({
      layer: createLayer.value,
      name,
      content: defaultTemplateForLayer(createLayer.value, name),
      create: true,
    })
    createOpen.value = false
    isError.value = false
    output.value = L(
      `已创建自定义配置文件 ${res.file.name} 并通过 nginx -t 校验`,
      `Created custom config ${res.file.name} and passed nginx -t`
    )
    await loadAll({ layer: res.file.layer, name: res.file.name })
  } catch (e: any) {
    const detail = e.data?.output ? `\n${e.data.output}` : ''
    createError.value = `${e.message || L('创建配置失败', 'Failed to create config')}${detail}`
  } finally {
    creating.value = false
  }
}

function handleTextareaKeydown(e: KeyboardEvent) {
  if (e.key === 'Tab') {
    e.preventDefault()
    const el = e.target as HTMLTextAreaElement
    const start = el.selectionStart
    const end = el.selectionEnd
    rawDraft.value = rawDraft.value.substring(0, start) + '    ' + rawDraft.value.substring(end)
    requestAnimationFrame(() => {
      el.selectionStart = el.selectionEnd = start + 4
    })
  }
}

async function runTest() {
  isError.value = false
  try {
    const res = await api.nginxTest()
    output.value = res.output || L('nginx -t 校验通过', 'nginx -t syntax check passed')
  } catch (e: any) {
    isError.value = true
    output.value = e.data?.output || e.message
  }
}

async function runReload() {
  isError.value = false
  try {
    const res = await api.nginxReload()
    output.value = res.output || L('Nginx 平滑重载成功', 'Nginx reloaded successfully')
  } catch (e: any) {
    isError.value = true
    output.value = e.data?.output || e.message
  }
}

async function copyConfig() {
  const text = editTab.value === 'raw' ? rawDraft.value : selected.value?.content
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    copied.value = true
    setTimeout(() => (copied.value = false), 1500)
  } catch {
    // ignore
  }
}

function serviceLabelForFile(f: NginxConfigFile): string {
  if (!f.service_id) return ''
  return servicesByID.value.get(f.service_id)?.name || `#${f.service_id}`
}

onMounted(() => loadAll())
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-xl font-bold tracking-tight text-zinc-100">{{ L('托管 Nginx 反向代理', 'Managed Nginx Reverse Proxy') }}</h1>
        <p class="mt-1 text-[13px] text-zinc-400">
          {{ L('支持可视化编辑关联应用的反代/转发业务（联动证书与路由），也支持手动修改与新建 Nginx 配置文件并自动预检回滚', 'Edit linked service proxy/forwarding rules visually with full orchestration, or manually edit/create Nginx config files with pre-flight rollback') }}
          <span v-if="dryRun" class="ml-2 text-amber-300 font-medium">· {{ L('Dry-Run 模式', 'Dry-Run Mode') }}</span>
        </p>
      </div>
      <div class="flex flex-wrap gap-2.5">
        <button type="button" @click="openCreateDialog" class="hl-btn hl-btn-secondary">
          <Plus class="h-4 w-4 text-sky-400" aria-hidden="true" />
          <span>{{ L('新建自定义配置', 'New Custom Config') }}</span>
        </button>
        <button type="button" @click="runTest" class="hl-btn hl-btn-secondary">
          <CheckCircle2 class="h-4 w-4 text-emerald-400" aria-hidden="true" />
          <span>{{ L('执行 nginx -t', 'Run nginx -t') }}</span>
        </button>
        <button type="button" @click="runReload" class="hl-btn hl-btn-primary">
          <RefreshCw class="h-4 w-4" aria-hidden="true" />
          <span>{{ L('平滑重载 (reload)', 'Reload Nginx') }}</span>
        </button>
      </div>
    </div>

    <pre v-if="output" :role="isError ? 'alert' : 'status'" :class="['whitespace-pre-wrap rounded-xl border p-4 text-xs font-mono leading-relaxed', isError ? 'border-rose-500/35 bg-rose-500/10 text-rose-200' : 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200']">{{ output }}</pre>

    <div class="grid grid-cols-1 lg:grid-cols-12 gap-4 items-start">
      <!-- 左侧文件列表 -->
      <div class="lg:col-span-4 hl-card p-3 space-y-3">
        <div>
          <div class="px-2.5 py-1.5 text-xs font-semibold text-zinc-400">
            {{ L('应用托管配置', 'App Managed Configs') }} ({{ managedFiles.length }})
          </div>
          <div v-if="managedFiles.length === 0" class="px-2.5 py-4 text-xs text-zinc-500">
            {{ L('暂无应用生成的配置文件', 'No app-managed config files yet') }}
          </div>
          <div class="space-y-1">
            <button
              v-for="f in managedFiles"
              :key="f.path"
              type="button"
              @click="selectFile(f)"
              :aria-current="selected?.path === f.path ? 'true' : undefined"
              :class="[
                'w-full flex items-center justify-between gap-2 rounded-xl px-3 py-2.5 text-left text-[13px] transition-[background-color,color] duration-150 cursor-pointer',
                selected?.path === f.path ? 'bg-sky-400/15 text-sky-300' : 'text-zinc-300 hover:bg-white/[0.04]'
              ]"
            >
              <span class="min-w-0">
                <span class="flex items-center gap-2 font-mono text-xs">
                  <FileCode2 class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                  <span class="truncate">{{ f.name }}</span>
                </span>
                <span v-if="serviceLabelForFile(f)" class="block pl-5.5 mt-0.5 text-[11px] text-zinc-400 truncate">
                  {{ serviceLabelForFile(f) }}
                </span>
              </span>
              <span class="font-mono text-[11px] uppercase opacity-75 shrink-0">{{ f.layer }}</span>
            </button>
          </div>
        </div>

        <div class="border-t border-white/[0.06] pt-2">
          <div class="px-2.5 py-1.5 text-xs font-semibold text-zinc-400">
            {{ L('自定义配置', 'Custom Configs') }} ({{ customFiles.length }})
          </div>
          <div v-if="customFiles.length === 0" class="px-2.5 py-3 text-xs text-zinc-500">
            {{ L('点击右上角「新建自定义配置」可手动添加 conf', 'Click "New Custom Config" to add a manual conf') }}
          </div>
          <div class="space-y-1">
            <button
              v-for="f in customFiles"
              :key="f.path"
              type="button"
              @click="selectFile(f)"
              :aria-current="selected?.path === f.path ? 'true' : undefined"
              :class="[
                'w-full flex items-center justify-between gap-2 rounded-xl px-3 py-2 text-left text-[13px] transition-[background-color,color] duration-150 cursor-pointer',
                selected?.path === f.path ? 'bg-sky-400/15 text-sky-300' : 'text-zinc-300 hover:bg-white/[0.04]'
              ]"
            >
              <span class="flex items-center gap-2 font-mono text-xs min-w-0">
                <FileCode2 class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                <span class="truncate">{{ f.name }}</span>
              </span>
              <span class="font-mono text-[11px] uppercase opacity-75 shrink-0">{{ f.layer }}</span>
            </button>
          </div>
        </div>
      </div>

      <!-- 右侧编辑面板 -->
      <div class="lg:col-span-8 hl-card overflow-hidden flex flex-col">
        <template v-if="selected">
          <div class="flex flex-wrap items-center justify-between gap-3 border-b border-white/[0.07] bg-white/[0.02] px-4 py-3">
            <div class="min-w-0">
              <div class="flex items-center gap-2">
                <span class="font-mono text-xs font-semibold text-zinc-200 truncate">{{ selected.name }}</span>
                <span class="rounded px-1.5 py-0.5 font-mono text-[10px] uppercase bg-white/[0.06] text-zinc-300">{{ selected.layer }}</span>
                <span v-if="selectedService" class="text-xs text-sky-300 truncate">· {{ selectedService.name }}</span>
              </div>
              <div class="mt-0.5 truncate font-mono text-[11px] text-zinc-500">{{ selected.path }}</div>
            </div>

            <div class="flex flex-wrap items-center gap-2">
              <!-- 双模式切换（仅关联应用存在时展示可视化标签） -->
              <div v-if="hasLinkedService" class="inline-flex rounded-xl border border-white/[0.08] bg-[#09090b] p-0.5 text-xs">
                <button
                  type="button"
                  @click="editTab = 'visual'"
                  :class="[
                    'inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1 transition-colors cursor-pointer',
                    editTab === 'visual' ? 'bg-sky-400/20 text-sky-300 font-medium' : 'text-zinc-400 hover:text-zinc-200'
                  ]"
                >
                  <SlidersHorizontal class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ L('可视化配置', 'Visual Config') }}</span>
                </button>
                <button
                  type="button"
                  @click="editTab = 'raw'"
                  :class="[
                    'inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1 transition-colors cursor-pointer',
                    editTab === 'raw' ? 'bg-sky-400/20 text-sky-300 font-medium' : 'text-zinc-400 hover:text-zinc-200'
                  ]"
                >
                  <Code2 class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ L('源码手动编辑', 'Raw Editor') }}</span>
                </button>
              </div>

              <button type="button" @click="copyConfig" class="hl-btn hl-btn-secondary py-1 px-2.5 text-xs shrink-0">
                <Check v-if="copied" class="h-3.5 w-3.5 text-emerald-400" aria-hidden="true" />
                <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
                <span>{{ copied ? L('已复制', 'Copied') : L('复制', 'Copy') }}</span>
              </button>
            </div>
          </div>

          <!-- 模式 A：可视化配置（与图一一致，联动保存） -->
          <div v-if="hasLinkedService && editTab === 'visual' && selectedService" class="p-4 sm:p-5 space-y-5">
            <ProxyEndpointsEditor
              v-model="editableEndpoints"
              :service-id="selectedService.id"
              :services="services"
              :certs="certs"
              :routers="routers"
              :settings="settings"
              :lan-url="selectedService.lan_url"
              :external-url="selectedService.external_url"
              :preferred-layer="selected.layer"
              :preview-context="selectedService"
            />

            <div class="flex flex-wrap items-center justify-between gap-3 border-t border-white/[0.07] pt-4">
              <span class="text-xs text-zinc-400">
                {{ L('保存后将自动同步更新对应应用、SSL 证书、Nginx conf.d/stream.d 及 OPNsense 端口规则', 'Saving updates the linked service, SSL certs, Nginx configs, and OPNsense rules atomically') }}
              </span>
              <div class="flex items-center gap-2.5">
                <button type="button" @click="resetVisual" class="hl-btn hl-btn-secondary py-1.5 px-3 text-xs">
                  <RotateCcw class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ L('重置更改', 'Reset') }}</span>
                </button>
                <button type="button" @click="saveVisual" :disabled="savingVisual" class="hl-btn hl-btn-primary py-1.5 px-4 text-xs">
                  <Loader2 v-if="savingVisual" class="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                  <Save v-else class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ savingVisual ? L('正在联动生效...', 'Applying...') : L('保存并一键联动生效', 'Save & Apply Orchestration') }}</span>
                </button>
              </div>
            </div>
          </div>

          <!-- 模式 B：源码手动编辑（原子写盘 + nginx -t 预检 + reload + 失败回滚） -->
          <div v-else class="p-4 sm:p-5 space-y-4">
            <div v-if="selected.managed" class="flex items-start gap-2.5 rounded-xl border border-amber-400/25 bg-amber-400/8 px-3.5 py-2.5 text-xs text-amber-200/90">
              <AlertTriangle class="h-4 w-4 text-amber-300 shrink-0 mt-0.5" aria-hidden="true" />
              <div>
                {{ L('您正在直接修改应用托管生成的 Nginx 源码，保存时会自动执行 ', 'You are directly editing an app-managed Nginx config. Saving runs ') }}<span class="font-mono">nginx -t</span>{{ L(' 预检与重载（失败自动回滚）；若后续在「可视化配置」或「应用管理」重新保存，将按模板覆盖此文件，持久化指令建议填入「自定义 Nginx Server 指令」。', ' validation and reloads (reverts on failure). Re-saving from Visual Config or Services will regenerate this file; use "Custom Nginx Server Directives" for persistent snippets.') }}
              </div>
            </div>

            <div class="relative">
              <textarea
                v-model="rawDraft"
                @keydown="handleTextareaKeydown"
                rows="22"
                spellcheck="false"
                class="mwg-scroller w-full rounded-xl border border-white/[0.09] bg-[#07070a] p-4 font-mono text-xs text-sky-200/95 leading-relaxed focus:border-sky-400/50 focus:outline-none"
              ></textarea>
            </div>

            <div class="flex flex-wrap items-center justify-between gap-3 border-t border-white/[0.07] pt-4">
              <div class="flex items-center gap-2">
                <span v-if="rawDirty" class="text-xs font-medium text-amber-300">{{ L('● 有未保存修改', '● Unsaved changes') }}</span>
                <span v-else class="text-xs text-zinc-500">{{ L('保存时自动执行 nginx -t 预检，语法有误自动回滚原文件', 'Runs nginx -t before reload and automatically reverts on syntax error') }}</span>
              </div>
              <div class="flex flex-wrap items-center gap-2">
                <button
                  v-if="!selected.managed"
                  type="button"
                  @click="deleteCustomFile"
                  :disabled="deletingRaw"
                  class="hl-btn border border-rose-500/35 bg-rose-500/10 py-1.5 px-3 text-xs text-rose-300 hover:bg-rose-500/20"
                >
                  <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ deletingRaw ? L('删除中...', 'Deleting...') : L('删除配置', 'Delete') }}</span>
                </button>
                <button type="button" @click="resetRaw" :disabled="!rawDirty" class="hl-btn hl-btn-secondary py-1.5 px-3 text-xs">
                  <RotateCcw class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ L('还原', 'Revert') }}</span>
                </button>
                <button type="button" @click="saveRaw" :disabled="savingRaw" class="hl-btn hl-btn-primary py-1.5 px-4 text-xs">
                  <Loader2 v-if="savingRaw" class="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                  <Save v-else class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ savingRaw ? L('预检并重载中...', 'Validating & Reloading...') : L('预检并保存重载', 'Validate, Save & Reload') }}</span>
                </button>
              </div>
            </div>
          </div>
        </template>
        <div v-else class="py-24 text-center text-[13px] text-zinc-500">
          {{ L('请选择左侧配置文件进行可视化编辑或源码修改，也可点击右上角新建自定义配置', 'Select a config file on the left to edit visually or in raw mode, or create a new custom config') }}
        </div>
      </div>
    </div>

    <!-- 新建自定义配置文件弹窗 -->
    <BaseDialog
      :open="createOpen"
      :title="L('新建自定义 Nginx 配置文件', 'New Custom Nginx Config')"
      :subtitle="L('创建独立于应用编排的自定义 conf.d (L7) 或 stream.d (L4) 配置文件，写入后立即执行 nginx -t 校验', 'Create a standalone conf.d (L7) or stream.d (L4) file validated immediately with nginx -t')"
      max-width-class="max-w-lg"
      @close="createOpen = false"
    >
      <form @submit.prevent="handleCreateCustom" class="p-6 space-y-4">
        <pre v-if="createError" role="alert" class="whitespace-pre-wrap rounded-xl border border-rose-500/35 bg-rose-500/10 px-4 py-3 text-xs font-mono text-rose-200">{{ createError }}</pre>
        <div>
          <label class="hl-label">{{ L('配置层级', 'Config Layer') }}</label>
          <select v-model="createLayer" class="hl-select">
            <option value="l7">{{ L('L7 HTTP / HTTPS (conf.d)', 'L7 HTTP / HTTPS (conf.d)') }}</option>
            <option value="l4">{{ L('L4 Stream TCP/UDP (stream.d)', 'L4 Stream TCP/UDP (stream.d)') }}</option>
          </select>
        </div>
        <div>
          <label class="hl-label">{{ L('文件名 *', 'Filename *') }}</label>
          <input v-model="createName" required autofocus class="hl-input font-mono text-[13px]" placeholder="custom_site.conf" />
          <p class="mt-1 text-xs text-zinc-400">
            {{ L('不可使用 app_ 前缀（保留给应用编排）；如未写 .conf 后缀将自动补全。', 'Cannot start with app_ (reserved for managed apps); .conf extension is appended automatically.') }}
          </p>
        </div>
        <div class="flex justify-end gap-3 border-t pt-4" style="border-color: var(--hl-border);">
          <button type="button" @click="createOpen = false" class="hl-btn hl-btn-secondary">{{ L('取消', 'Cancel') }}</button>
          <button type="submit" :disabled="creating" class="hl-btn hl-btn-primary">
            <Loader2 v-if="creating" class="h-4 w-4 animate-spin" aria-hidden="true" />
            <span>{{ creating ? L('创建并预检中...', 'Creating...') : L('创建并进入编辑', 'Create & Edit') }}</span>
          </button>
        </div>
      </form>
    </BaseDialog>
  </div>
</template>
