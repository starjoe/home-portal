<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { CheckCircle2, RefreshCw, FileCode2, Copy, Check } from 'lucide-vue-next'
import { api, type NginxConfigFile } from '@/api/client'
import { L } from '@/i18n'

const dryRun = ref(false)
const files = ref<NginxConfigFile[]>([])
const selected = ref<NginxConfigFile | null>(null)
const output = ref('')
const isError = ref(false)
const copied = ref(false)

async function loadConfigs() {
  const res = await api.nginxConfigs()
  dryRun.value = res.dry_run
  files.value = res.files || []
  if (!selected.value && files.value.length > 0) {
    selected.value = files.value[0]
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
  if (!selected.value?.content) return
  try {
    await navigator.clipboard.writeText(selected.value.content)
    copied.value = true
    setTimeout(() => (copied.value = false), 1500)
  } catch {
    // ignore
  }
}

onMounted(loadConfigs)
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-xl font-bold tracking-tight text-zinc-100">{{ L('托管 Nginx 反向代理', 'Managed Nginx Reverse Proxy') }}</h1>
        <p class="mt-1 text-[13px] text-zinc-400">
          {{ L('每个服务独立生成 conf.d / stream.d 文件，变更前自动执行预检并支持失败回滚', 'Generates isolated conf.d / stream.d files per service with pre-flight validation and rollback') }}
          <span v-if="dryRun" class="ml-2 text-amber-300 font-medium">· {{ L('Dry-Run 模式', 'Dry-Run Mode') }}</span>
        </p>
      </div>
      <div class="flex flex-wrap gap-2.5">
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

    <pre v-if="output" :role="isError ? 'alert' : 'status'" :class="['rounded-xl border p-4 text-xs font-mono leading-relaxed', isError ? 'border-rose-500/35 bg-rose-500/10 text-rose-200' : 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200']">{{ output }}</pre>

    <div class="grid grid-cols-1 lg:grid-cols-3 gap-4">
      <div class="hl-card p-3 space-y-1">
        <div class="px-2.5 py-2 text-xs font-semibold text-zinc-400">
          {{ L('托管配置文件', 'Managed Config Files') }} ({{ files.length }})
        </div>
        <div v-if="files.length === 0" class="px-2 py-8 text-center text-[13px] text-zinc-500">
          {{ L('暂无生成的 Nginx 配置文件', 'No generated Nginx configs yet') }}
        </div>
        <button
          v-for="f in files"
          :key="f.path"
          type="button"
          @click="selected = f"
          :aria-current="selected?.path === f.path ? 'true' : undefined"
          :class="[
            'w-full flex items-center justify-between gap-2 rounded-xl px-3 py-2.5 text-left text-[13px] transition-[background-color,color] duration-150 cursor-pointer',
            selected?.path === f.path ? 'bg-sky-400/15 text-sky-300' : 'text-zinc-300 hover:bg-white/[0.04]'
          ]"
        >
          <span class="flex items-center gap-2 font-mono text-xs min-w-0">
            <FileCode2 class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
            <span class="truncate">{{ f.name }}</span>
          </span>
          <span class="font-mono text-[11px] uppercase opacity-70 shrink-0">{{ f.layer }}</span>
        </button>
      </div>

      <div class="lg:col-span-2 hl-card overflow-hidden flex flex-col">
        <template v-if="selected">
          <div class="flex items-center justify-between gap-3 border-b border-white/[0.07] bg-white/[0.02] px-4 py-2.5">
            <span class="truncate font-mono text-xs text-zinc-400">{{ selected.path }}</span>
            <button type="button" @click="copyConfig" class="hl-btn hl-btn-secondary py-1 px-2.5 text-xs shrink-0">
              <Check v-if="copied" class="h-3.5 w-3.5 text-emerald-400" aria-hidden="true" />
              <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ copied ? L('已复制', 'Copied') : L('复制', 'Copy') }}</span>
            </button>
          </div>
          <pre class="mwg-scroller max-h-[560px] overflow-auto bg-[#07070a] p-4 text-xs font-mono text-sky-200/95 leading-relaxed">{{ selected.content }}</pre>
        </template>
        <div v-else class="py-20 text-center text-[13px] text-zinc-500">
          {{ L('请选择托管配置文件查看内容', 'Select a managed config file to inspect') }}
        </div>
      </div>
    </div>
  </div>
</template>
