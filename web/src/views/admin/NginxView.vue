<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { CheckCircle2, RefreshCw, FileCode2 } from 'lucide-vue-next'
import { api, type NginxConfigFile } from '@/api/client'
import { L } from '@/i18n'

const dryRun = ref(false)
const files = ref<NginxConfigFile[]>([])
const selected = ref<NginxConfigFile | null>(null)
const output = ref('')
const isError = ref(false)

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

onMounted(loadConfigs)
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-bold text-white">{{ L('托管 Nginx 反向代理', 'Managed Nginx Reverse Proxy') }}</h1>
        <p class="mt-1 text-xs text-slate-400">
          {{ L('每个服务独立生成 conf.d / stream.d 文件，变更前自动执行预检并支持失败回滚', 'Generates isolated conf.d / stream.d files per service with pre-flight validation and rollback') }}
          <span v-if="dryRun" class="ml-2 rounded bg-amber-500/20 px-2 py-0.5 text-amber-300">{{ L('当前处于 Dry-Run 模式', 'Dry-Run Mode') }}</span>
        </p>
      </div>
      <div class="flex gap-2">
        <button type="button" @click="runTest" class="inline-flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3.5 py-2 text-xs text-slate-200 hover:bg-slate-800">
          <CheckCircle2 class="h-4 w-4 text-emerald-400" aria-hidden="true" /> {{ L('执行 nginx -t', 'Run nginx -t') }}
        </button>
        <button type="button" @click="runReload" class="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-medium text-white hover:bg-sky-400">
          <RefreshCw class="h-4 w-4" aria-hidden="true" /> {{ L('平滑重载 (reload)', 'Reload Nginx') }}
        </button>
      </div>
    </div>

    <pre v-if="output" :role="isError ? 'alert' : 'status'" :class="['rounded-xl border p-3.5 text-xs font-mono', isError ? 'border-rose-500/40 bg-rose-500/10 text-rose-200' : 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200']">{{ output }}</pre>

    <div class="grid grid-cols-1 lg:grid-cols-3 gap-4">
      <div class="rounded-2xl border border-slate-800 bg-slate-900/70 p-3 space-y-1">
        <div class="px-2 py-1.5 text-xs font-semibold text-slate-400">{{ L('托管配置文件', 'Managed Config Files') }} ({{ files.length }})</div>
        <div v-if="files.length === 0" class="px-2 py-6 text-center text-xs text-slate-500">{{ L('暂无生成的 Nginx 配置文件', 'No generated Nginx configs yet') }}</div>
        <button
          v-for="f in files"
          :key="f.path"
          type="button"
          @click="selected = f"
          :aria-current="selected?.path === f.path ? 'true' : undefined"
          :class="[
            'w-full flex items-center justify-between rounded-xl px-3 py-2 text-left text-xs transition',
            selected?.path === f.path ? 'bg-sky-500/15 text-sky-300' : 'text-slate-300 hover:bg-slate-800/70'
          ]"
        >
          <span class="flex items-center gap-2 font-mono"><FileCode2 class="h-3.5 w-3.5" aria-hidden="true" /> {{ f.name }}</span>
          <span class="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] uppercase">{{ f.layer }}</span>
        </button>
      </div>

      <div class="lg:col-span-2 rounded-2xl border border-slate-800 bg-slate-950 p-4">
        <div v-if="selected">
          <div class="mb-2 text-xs font-mono text-slate-400">{{ selected.path }}</div>
          <pre class="max-h-[540px] overflow-auto text-xs font-mono text-sky-200 leading-relaxed">{{ selected.content }}</pre>
        </div>
        <div v-else class="py-16 text-center text-xs text-slate-500">{{ L('请选择左侧配置文件查看内容', 'Select a config file on the left to inspect') }}</div>
      </div>
    </div>
  </div>
</template>
