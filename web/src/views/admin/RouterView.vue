<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import {
  Router as RouterIcon, CheckCircle2, RefreshCw, Wrench, Trash2,
  HelpCircle, Upload, ChevronDown, Pencil, Lock, Plus
} from 'lucide-vue-next'
import { api, type RouterConfig, type ManagedRule, type DriftReport, type RemotePortForward } from '@/api/client'
import StatusBadge from '@/components/StatusBadge.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import { confirmAction } from '@/composables/useConfirm'

const routers = ref<RouterConfig[]>([])
const rules = ref<ManagedRule[]>([])
const allPortForwards = ref<RemotePortForward[]>([])
const selectedRouterId = ref<number>(0)
const pfLoading = ref(false)
const pfStats = ref({ managed: 0, external: 0 })
const driftReport = ref<DriftReport | null>(null)
const msg = ref('')
const errMsg = ref('')
const modalErr = ref('')
const busy = ref(false)
const modalOpen = ref(false)
const guideOpen = ref(true)
const keyFileInput = ref<HTMLInputElement | null>(null)

const form = reactive({
  id: 0,
  name: '主路由 OPNsense',
  type: 'opnsense',
  endpoint: 'http://192.168.10.1',
  api_key: '',
  api_secret: '',
  wan_interface: 'wan',
  insecure_skip_verify: true,
  enabled: true,
  is_default: true,
})

function parseOPNsenseKeyText(text: string): boolean {
  let foundKey = ''
  let foundSecret = ''
  for (const rawLine of text.split(/\r?\n/)) {
    const line = rawLine.trim()
    if (!line || line.startsWith('#')) continue
    const eqIdx = line.indexOf('=')
    if (eqIdx <= 0) continue
    const k = line.slice(0, eqIdx).trim().toLowerCase()
    const v = line.slice(eqIdx + 1).trim()
    if (k === 'key') foundKey = v
    if (k === 'secret') foundSecret = v
  }
  if (foundKey && foundSecret) {
    form.api_key = foundKey
    form.api_secret = foundSecret
    return true
  }
  return false
}

function handleKeyFileSelect(e: Event) {
  const target = e.target as HTMLInputElement
  const file = target.files?.[0]
  if (!file) return
  const reader = new FileReader()
  reader.onload = () => {
    modalErr.value = ''
    if (parseOPNsenseKeyText(String(reader.result || ''))) {
      msg.value = `已从 ${file.name} 自动解析并填入 API Key 与 API Secret`
    } else {
      modalErr.value = '未能识别文件内容，请确认是 OPNsense 下载的包含 key=... 与 secret=... 的 apikey.txt 文件'
    }
    target.value = ''
  }
  reader.readAsText(file)
}

function handleKeyPaste(e: ClipboardEvent) {
  const pasted = e.clipboardData?.getData('text') || ''
  if (pasted.includes('key=') && pasted.includes('secret=')) {
    if (parseOPNsenseKeyText(pasted)) {
      e.preventDefault()
      modalErr.value = ''
      msg.value = '已自动从剪贴板解析 OPNsense API Key 与 API Secret'
    }
  }
}

async function loadPortForwards(routerId = selectedRouterId.value) {
  if (!routerId) {
    allPortForwards.value = []
    pfStats.value = { managed: 0, external: 0 }
    return
  }
  pfLoading.value = true
  try {
    const res = await api.listRouterPortForwards(routerId)
    allPortForwards.value = res.rules || []
    pfStats.value = { managed: res.managed_count || 0, external: res.external_count || 0 }
  } catch (e: any) {
    errMsg.value = e.message
  } finally {
    pfLoading.value = false
  }
}

async function deletePortForward(rule: RemotePortForward) {
  if (!rule.managed) return
  const ok = await confirmAction({
    title: '删除托管端口转发规则',
    message: `确认从路由器删除本系统托管的端口转发 ${rule.wan_port_text || rule.wan_port}/${rule.proto}？`,
    confirmText: '确认删除',
    danger: true,
  })
  if (!ok) return
  errMsg.value = ''
  msg.value = ''
  try {
    await api.deleteRouterPortForward(selectedRouterId.value, rule.uuid)
    msg.value = `已从路由器删除托管规则 ${rule.wan_port_text || rule.wan_port}/${rule.proto}`
    await Promise.all([loadPortForwards(selectedRouterId.value), loadAll()])
  } catch (e: any) {
    errMsg.value = e.message
  }
}

async function loadAll() {
  const [rRes, ruleRes] = await Promise.all([api.listRouters(), api.listManagedRules(0)])
  routers.value = rRes.routers || []
  rules.value = ruleRes.rules || []
  if (routers.value.length > 0) {
    guideOpen.value = false
    if (!selectedRouterId.value || !routers.value.some((r) => r.id === selectedRouterId.value)) {
      const def = routers.value.find((r) => r.enabled && r.is_default) || routers.value.find((r) => r.enabled) || routers.value[0]
      selectedRouterId.value = def.id
    }
    await loadPortForwards(selectedRouterId.value)
  } else {
    selectedRouterId.value = 0
    allPortForwards.value = []
  }
}

function resetForm() {
  form.id = 0
  form.name = '主路由 OPNsense'
  form.type = 'opnsense'
  form.endpoint = 'http://192.168.10.1'
  form.api_key = ''
  form.api_secret = ''
  form.wan_interface = 'wan'
  form.insecure_skip_verify = true
  form.enabled = true
  form.is_default = true
}

function openCreateModal() {
  modalErr.value = ''
  resetForm()
  guideOpen.value = routers.value.length === 0
  modalOpen.value = true
}

function editRouter(r: RouterConfig) {
  modalErr.value = ''
  errMsg.value = ''
  msg.value = ''
  form.id = r.id
  form.name = r.name
  form.type = r.type
  form.endpoint = r.endpoint
  form.api_key = ''
  form.api_secret = ''
  form.wan_interface = r.wan_interface || 'wan'
  form.insecure_skip_verify = r.insecure_skip_verify
  form.enabled = r.enabled
  form.is_default = r.is_default
  guideOpen.value = false
  modalOpen.value = true
}

async function saveRouter() {
  modalErr.value = ''
  errMsg.value = ''
  msg.value = ''
  try {
    await api.saveRouter(form)
    msg.value = form.id > 0 ? '路由器配置已更新' : '路由器配置已加密保存'
    modalOpen.value = false
    resetForm()
    await loadAll()
  } catch (e: any) {
    modalErr.value = e.message
  }
}

async function testConn(id: number) {
  errMsg.value = ''
  msg.value = ''
  try {
    const res = await api.testRouter(id)
    msg.value = res.message
  } catch (e: any) {
    errMsg.value = e.message
  }
}

async function scanDrift(id: number) {
  busy.value = true
  errMsg.value = ''
  try {
    driftReport.value = await api.detectDrift(id)
    await loadAll()
  } catch (e: any) {
    errMsg.value = e.message
  } finally {
    busy.value = false
  }
}

async function reconcile(id: number) {
  busy.value = true
  errMsg.value = ''
  try {
    driftReport.value = await api.reconcileDrift(id)
    msg.value = '配置漂移修复完成并已同步至路由器'
    await loadAll()
  } catch (e: any) {
    errMsg.value = e.message
  } finally {
    busy.value = false
  }
}

async function removeRouter(r: RouterConfig) {
  const ok = await confirmAction({
    title: '删除路由器节点',
    message: `确认删除路由器配置「${r.name}」？请确保无关联服务仍在使用该节点。`,
    confirmText: '确认删除',
    danger: true,
  })
  if (!ok) return
  await api.deleteRouter(r.id)
  await loadAll()
}

onMounted(loadAll)
</script>

<template>
  <div class="space-y-6">
    <!-- 顶部栏 -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-bold text-white">路由器联动与配置漂移对账</h1>
        <p class="mt-1 text-xs text-slate-400">所有自动化规则均注入 [HomePortal:managed:...] 标识，严禁修改或误删您的手工防火墙策略</p>
      </div>
      <button
        type="button"
        @click="openCreateModal"
        class="inline-flex items-center gap-2 rounded-xl bg-sky-500 px-4 py-2 text-sm font-medium text-white hover:bg-sky-400 transition"
      >
        <Plus class="h-4 w-4" aria-hidden="true" />
        <span>添加路由器</span>
      </button>
    </div>

    <div v-if="errMsg" role="alert" class="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-xs text-rose-200">{{ errMsg }}</div>
    <div v-if="msg" role="status" class="rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-xs text-emerald-200">{{ msg }}</div>

    <!-- 已连接路由器全宽列表 -->
    <div class="rounded-2xl border border-slate-800 bg-slate-900/70 p-5 space-y-3">
      <div class="flex items-center justify-between">
        <div class="flex items-center gap-2 text-sm font-semibold text-white">
          <RouterIcon class="h-4 w-4 text-sky-400" aria-hidden="true" />
          <span>已连接路由器</span>
        </div>
        <span class="text-xs text-slate-400">共 {{ routers.length }} 个节点</span>
      </div>

      <div v-if="routers.length === 0" class="rounded-xl border border-dashed border-slate-800 py-8 text-center space-y-3">
        <p class="text-xs text-slate-400">尚未添加任何路由器节点</p>
        <button type="button" @click="openCreateModal" class="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-medium text-white hover:bg-sky-400">
          <Plus class="h-3.5 w-3.5" aria-hidden="true" /> 添加主路由 (OPNsense)
        </button>
      </div>

      <div v-for="r in routers" :key="r.id" class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-950/70 p-3.5 text-xs">
        <div>
          <div class="flex items-center gap-2 font-semibold text-white">
            <span>{{ r.name }}</span>
            <span class="rounded bg-slate-800 px-1.5 py-0.5 text-[11px] text-sky-300">{{ r.type }}</span>
            <span v-if="r.is_default" class="rounded bg-emerald-500/15 px-1.5 py-0.5 text-[11px] text-emerald-300">默认</span>
            <span v-if="!r.enabled" class="rounded bg-slate-800 px-1.5 py-0.5 text-[11px] text-slate-400">已禁用</span>
          </div>
          <div class="mt-1 font-mono text-slate-400">{{ r.endpoint }} · 接口 {{ r.wan_interface }} · Key {{ r.auth_masked }}</div>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <button type="button" @click="editRouter(r)" class="inline-flex items-center gap-1 rounded-lg bg-slate-800 px-2.5 py-1.5 text-slate-200 hover:bg-slate-700">
            <Pencil class="h-3.5 w-3.5 text-sky-300" aria-hidden="true" /> 编辑
          </button>
          <button type="button" @click="testConn(r.id)" class="inline-flex items-center gap-1 rounded-lg bg-slate-800 px-2.5 py-1.5 text-slate-200 hover:bg-slate-700">
            <CheckCircle2 class="h-3.5 w-3.5 text-emerald-400" aria-hidden="true" /> 测试连通性
          </button>
          <button type="button" @click="scanDrift(r.id)" :disabled="busy" class="inline-flex items-center gap-1 rounded-lg bg-slate-800 px-2.5 py-1.5 text-sky-300 hover:bg-slate-700">
            <RefreshCw class="h-3.5 w-3.5" aria-hidden="true" /> 漂移检测
          </button>
          <button type="button" @click="reconcile(r.id)" :disabled="busy" class="inline-flex items-center gap-1 rounded-lg bg-amber-500/20 px-2.5 py-1.5 text-amber-300 hover:bg-amber-500/30">
            <Wrench class="h-3.5 w-3.5" aria-hidden="true" /> 一键修复
          </button>
          <button type="button" @click="removeRouter(r)" class="p-1.5 text-slate-500 hover:text-rose-400" :aria-label="`删除路由器 ${r.name}`" title="删除路由器配置">
            <Trash2 class="h-4 w-4" aria-hidden="true" />
          </button>
        </div>
      </div>
    </div>

    <!-- 漂移对账结果 -->
    <div v-if="driftReport" class="rounded-2xl border border-slate-800 bg-slate-900/70 p-5 space-y-3">
      <div class="flex items-center justify-between">
        <span class="text-sm font-semibold text-white">漂移对账结果 ({{ driftReport.router_name }})</span>
        <span class="text-xs text-slate-400">发现 {{ driftReport.items.length }} 处差异</span>
      </div>
      <div v-if="driftReport.items.length === 0" class="text-xs text-emerald-300">路由器托管规则与本地完全一致，无配置漂移。</div>
      <div v-for="(item, idx) in driftReport.items" :key="idx" class="rounded-xl border border-amber-500/30 bg-amber-500/10 p-3 text-xs text-amber-100">
        <div class="font-semibold">{{ item.kind }} · 端口 {{ item.wan_port }}/{{ item.proto }}</div>
        <div class="mt-1 text-amber-200/80">{{ item.reason }}</div>
      </div>
    </div>

    <!-- 路由器实时全部端口转发 -->
    <div class="rounded-2xl border border-slate-800 bg-slate-900/70 overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-800 px-4 py-3">
        <div>
          <div class="text-sm font-semibold text-white">路由器全部端口转发（实时拉取）</div>
          <div class="text-[11px] text-slate-400">
            共 {{ allPortForwards.length }} 条 ·
            <span class="text-sky-300">本程序托管 {{ pfStats.managed }} 条</span> ·
            <span class="text-slate-500">外部规则只读 {{ pfStats.external }} 条</span>
          </div>
        </div>
        <div class="flex items-center gap-2">
          <label for="pf-router-select" class="visually-hidden">选择要查询的路由器</label>
          <select
            v-if="routers.length > 0"
            id="pf-router-select"
            v-model.number="selectedRouterId"
            @change="loadPortForwards(selectedRouterId)"
            class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-1.5 text-xs text-white"
          >
            <option v-for="r in routers" :key="r.id" :value="r.id">{{ r.name }}</option>
          </select>
          <button
            type="button"
            @click="loadPortForwards(selectedRouterId)"
            :disabled="pfLoading || !selectedRouterId"
            class="inline-flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-800 px-3 py-1.5 text-xs text-slate-200 hover:bg-slate-700 disabled:opacity-50"
          >
            <RefreshCw :class="['h-3.5 w-3.5', pfLoading ? 'animate-spin' : '']" aria-hidden="true" /> 刷新端口列表
          </button>
        </div>
      </div>

      <div tabindex="0" role="region" aria-label="路由器全部端口转发规则表" class="mwg-table-wrap">
        <table class="w-full text-left text-xs">
          <thead class="border-b border-slate-800 text-slate-400 whitespace-nowrap">
            <tr>
              <th scope="col" class="px-4 py-2.5">来源归属</th>
              <th scope="col" class="px-4 py-2.5">接口</th>
              <th scope="col" class="px-4 py-2.5">WAN 端口 / 协议</th>
              <th scope="col" class="px-4 py-2.5">内网转发目标</th>
              <th scope="col" class="px-4 py-2.5">状态</th>
              <th scope="col" class="px-4 py-2.5">规则描述</th>
              <th scope="col" class="px-4 py-2.5 text-right">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-800/80">
            <tr v-if="!pfLoading && allPortForwards.length === 0">
              <td colspan="7" class="px-4 py-6 text-center text-slate-500">
                {{ selectedRouterId ? '该路由器暂无端口转发规则（或尚未连通）' : '请先点击右上角「添加路由器」并连接路由器' }}
              </td>
            </tr>
            <tr
              v-for="pf in allPortForwards"
              :key="pf.uuid || `${pf.wan_port}-${pf.proto}`"
              :class="pf.managed ? 'hover:bg-slate-800/40' : 'bg-slate-950/35 text-slate-500 opacity-60'"
            >
              <td class="px-4 py-2.5 whitespace-nowrap">
                <span
                  v-if="pf.managed"
                  class="inline-flex items-center rounded-full border border-sky-500/30 bg-sky-500/15 px-2 py-0.5 text-[11px] font-medium text-sky-300"
                >
                  HomePortal 托管
                </span>
                <span
                  v-else
                  class="inline-flex items-center gap-1 rounded-full border border-slate-700 bg-slate-800/70 px-2 py-0.5 text-[11px] text-slate-400"
                >
                  <Lock class="h-3 w-3" aria-hidden="true" /> 外部规则 · 只读
                </span>
              </td>
              <td class="px-4 py-2.5 whitespace-nowrap font-mono">{{ pf.interface || 'wan' }}</td>
              <td :class="['px-4 py-2.5 whitespace-nowrap font-mono', pf.managed ? 'text-sky-300' : 'text-slate-400']">
                {{ pf.wan_port_text || pf.wan_port || '*' }} / {{ pf.proto || 'tcp' }}
              </td>
              <td :class="['px-4 py-2.5 whitespace-nowrap font-mono', pf.managed ? 'text-slate-200' : 'text-slate-500']">
                {{ pf.target_ip ? `${pf.target_ip}:${pf.target_port_text || pf.target_port || '*'}` : '-' }}
              </td>
              <td class="px-4 py-2.5 whitespace-nowrap">
                <span :class="pf.enabled ? (pf.managed ? 'text-emerald-300' : 'text-slate-400') : 'text-slate-500'">
                  {{ pf.enabled ? '已启用' : '已禁用' }}
                </span>
              </td>
              <td class="px-4 py-2.5 max-w-xs truncate" :title="pf.description">{{ pf.description || '-' }}</td>
              <td class="px-4 py-2.5 text-right whitespace-nowrap">
                <button
                  v-if="pf.managed"
                  type="button"
                  @click="deletePortForward(pf)"
                  class="inline-flex items-center gap-1 rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-rose-300"
                  :aria-label="`删除托管规则 ${pf.wan_port_text || pf.wan_port}/${pf.proto}`"
                  title="删除本程序托管的端口转发"
                >
                  <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
                </button>
                <button
                  v-else
                  type="button"
                  disabled
                  class="inline-flex cursor-not-allowed items-center gap-1 rounded-lg px-2 py-1 text-[11px] text-slate-600"
                  title="非本程序添加，禁止删除"
                >
                  <Lock class="h-3 w-3" aria-hidden="true" /> 禁止删除
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- 本地托管规则表 -->
    <div class="rounded-2xl border border-slate-800 bg-slate-900/70 overflow-hidden">
      <div class="border-b border-slate-800 px-4 py-3 text-sm font-semibold text-white">本系统本地规则映射（端口引用计数账本）</div>
      <div tabindex="0" role="region" aria-label="本地端口引用计数账本" class="mwg-table-wrap">
        <table class="w-full text-left text-xs">
          <thead class="border-b border-slate-800 text-slate-400 whitespace-nowrap">
            <tr>
              <th scope="col" class="px-4 py-2.5">WAN 端口 / 协议</th>
              <th scope="col" class="px-4 py-2.5">转发目标</th>
              <th scope="col" class="px-4 py-2.5">OPNsense UUID</th>
              <th scope="col" class="px-4 py-2.5">规则标识</th>
              <th scope="col" class="px-4 py-2.5">同步状态</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-800/80">
            <tr v-if="rules.length === 0">
              <td colspan="5" class="px-4 py-6 text-center text-slate-500">暂无托管路由器规则</td>
            </tr>
            <tr v-for="rule in rules" :key="rule.id">
              <td class="px-4 py-2.5 whitespace-nowrap font-mono text-sky-300">{{ rule.wan_port }} / {{ rule.proto }}</td>
              <td class="px-4 py-2.5 whitespace-nowrap font-mono text-slate-200">{{ rule.target_ip }}:{{ rule.target_port }}</td>
              <td class="px-4 py-2.5 font-mono text-[11px] text-slate-400">DNAT: {{ rule.dnat_rule_id }}<br />Filter: {{ rule.filter_rule_id }}</td>
              <td class="px-4 py-2.5 text-slate-300">{{ rule.description }}</td>
              <td class="px-4 py-2.5 whitespace-nowrap"><StatusBadge :status="rule.sync_status" /></td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- 原生弹窗：新增 / 编辑路由器 -->
    <BaseDialog
      :open="modalOpen"
      :title="form.id > 0 ? `编辑路由器 #${form.id}` : '添加路由器节点'"
      max-width-class="max-w-lg"
      @close="modalOpen = false"
    >
      <template #icon>
        <RouterIcon class="h-4 w-4 text-sky-400" aria-hidden="true" />
      </template>

      <form @submit.prevent="saveRouter" class="p-6 space-y-4">
        <div v-if="modalErr" role="alert" class="rounded-xl border border-rose-500/40 bg-rose-500/10 px-3.5 py-2.5 text-xs text-rose-200">
          {{ modalErr }}
        </div>

        <div>
          <label for="router-name" class="block text-xs text-slate-300 mb-1">节点名称</label>
          <input id="router-name" v-model="form.name" required autofocus class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" />
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div>
            <label for="router-type" class="block text-xs text-slate-300 mb-1">驱动类型</label>
            <select id="router-type" v-model="form.type" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white">
              <option value="opnsense">OPNsense</option>
              <option value="openwrt">OpenWrt (Phase 4 预留)</option>
            </select>
          </div>
          <div>
            <label for="router-wan-iface" class="block text-xs text-slate-300 mb-1">WAN 接口名称</label>
            <input id="router-wan-iface" v-model="form.wan_interface" spellcheck="false" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" placeholder="wan" />
          </div>
        </div>
        <div>
          <label for="router-endpoint" class="block text-xs text-slate-300 mb-1">管理 API 地址</label>
          <input id="router-endpoint" v-model="form.endpoint" type="url" required spellcheck="false" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" placeholder="http://192.168.10.1 或 https://192.168.10.1" />
          <p class="mt-1 text-[11px] text-slate-500">若 OPNsense 后台使用 HTTP 访问（未开启 HTTPS），请填写 <code class="text-slate-300">http://</code> 开头地址</p>
        </div>
        <div v-if="form.type === 'opnsense'" class="flex items-center justify-between gap-3 rounded-xl border border-dashed border-slate-700 bg-slate-950/60 px-3 py-2">
          <span class="text-[11px] text-slate-400">支持导入 OPNsense 下载的 <code class="text-sky-300">apikey.txt</code></span>
          <input ref="keyFileInput" type="file" accept=".txt,text/plain" class="hidden" @change="handleKeyFileSelect" />
          <button type="button" @click="keyFileInput?.click()" class="inline-flex shrink-0 whitespace-nowrap items-center gap-1 rounded-lg bg-slate-800 px-3 py-1.5 text-[11px] font-medium text-sky-300 hover:bg-slate-700">
            <Upload class="h-3 w-3" aria-hidden="true" /> 导入文件
          </button>
        </div>
        <div>
          <label for="router-api-key" class="block text-xs text-slate-300 mb-1">API Key {{ form.id > 0 ? '（留空则保留原密钥）' : '' }}</label>
          <input id="router-api-key" v-model="form.api_key" @paste="handleKeyPaste" autocomplete="off" spellcheck="false" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs font-mono text-white" placeholder="可粘贴 apikey.txt 全文自动识别" />
        </div>
        <div>
          <label for="router-api-secret" class="block text-xs text-slate-300 mb-1">API Secret {{ form.id > 0 ? '（留空则保留原密钥）' : '' }}</label>
          <input id="router-api-secret" v-model="form.api_secret" type="password" autocomplete="new-password" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs font-mono text-white" placeholder="填入 secret= 后面的密钥" />
        </div>
        <div class="flex flex-wrap gap-4 text-xs text-slate-300">
          <label class="flex items-center gap-1.5"><input v-model="form.insecure_skip_verify" type="checkbox" /> 忽略自签名证书</label>
          <label class="flex items-center gap-1.5"><input v-model="form.enabled" type="checkbox" /> 启用</label>
          <label class="flex items-center gap-1.5"><input v-model="form.is_default" type="checkbox" /> 设为默认</label>
        </div>

        <!-- 原生 <details> 手风琴：OPNsense API 密钥获取指引（支持页内查找 Ctrl+F 自动展开与平滑动画） -->
        <details v-if="form.type === 'opnsense'" :open="guideOpen" class="mwg-details border-t border-slate-800 pt-3">
          <summary class="flex w-full items-center justify-between text-xs font-medium text-sky-300 hover:text-sky-200">
            <span class="inline-flex items-center gap-1.5">
              <HelpCircle class="h-3.5 w-3.5" aria-hidden="true" />
              <span>如何获取 OPNsense API 密钥？</span>
            </span>
            <ChevronDown class="mwg-chevron h-3.5 w-3.5" aria-hidden="true" />
          </summary>
          <div class="mt-2.5 space-y-2 rounded-xl bg-slate-950/80 p-3 text-[11px] leading-relaxed text-slate-300">
            <p><span class="font-semibold text-white">1. 创建专用用户：</span>登录 OPNsense 后台，进入 <code class="text-sky-300">System → Access → Users</code>，点击右上角 <b>+</b> 新建用户（如 <code class="text-sky-300">homeportal</code>）。</p>
            <p><span class="font-semibold text-white">2. 分配权限：</span>在用户的 <b>Effective Privileges</b> 中点击编辑，勾选：</p>
            <ul class="list-disc pl-4 space-y-0.5 text-slate-400 font-mono text-[10px]">
              <li>Firewall: Automation: Destination NAT</li>
              <li>Firewall: Automation: Filter</li>
              <li>Firewall: Apply（或 System: All）</li>
            </ul>
            <p><span class="font-semibold text-white">3. 生成密钥：</span>保存后重新编辑该用户，滑到底部 <b>API keys</b> 点击 <b>+</b>，浏览器会下载一个 <code class="text-sky-300">*_apikey.txt</code> 文件（内含 <code class="text-amber-300">key=</code> 与 <code class="text-amber-300">secret=</code>，仅下载一次）。</p>
            <p><span class="font-semibold text-white">4. 填入与验证：</span>点击上方「导入文件」直接选择该 <code class="text-sky-300">.txt</code>（或全选文本粘贴到 API Key 框），保存后点击「测试连通性」。</p>
            <p class="text-slate-400">提示：多拨/PPPoE 若外网出口不是默认 <code class="text-slate-300">wan</code>，可在 OPNsense <code class="text-slate-300">Interfaces → Assignments</code> 确认逻辑接口名（如 <code class="text-slate-300">opt1</code>）。</p>
          </div>
        </details>

        <div class="flex justify-end gap-2.5 border-t border-slate-800 pt-4">
          <button type="button" @click="modalOpen = false" class="rounded-xl border border-slate-700 px-4 py-2 text-xs text-slate-300 hover:bg-slate-800">取消</button>
          <button type="submit" class="rounded-xl bg-sky-500 px-5 py-2 text-xs font-medium text-white hover:bg-sky-400">保存路由器</button>
        </div>
      </form>
    </BaseDialog>
  </div>
</template>
