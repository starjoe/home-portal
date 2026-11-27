<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { Save } from 'lucide-vue-next'
import { api, type DNSCredential, type SystemSettings } from '@/api/client'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
const credentials = ref<DNSCredential[]>([])
const msg = ref('')
const errMsg = ref('')

const form = reactive<SystemSettings>({
  site_title: '家庭网络门户',
  ddns_domain: '',
  default_wan_https_port: 8443,
  host_lan_ip: '',
  lan_probe_enabled: true,
  admin_lan_only: true,
  admin_allow_cidrs: '',
  admin_deny_status: 403,
  acme_email: '',
  acme_ca: 'letsencrypt',
  default_dns_credential_id: 0,
})

onMounted(async () => {
  const [setRes, credRes] = await Promise.all([api.getSettings(), api.listDNSCredentials()])
  Object.assign(form, setRes.settings)
  credentials.value = credRes.credentials || []
})

async function handleSave() {
  errMsg.value = ''
  msg.value = ''
  try {
    await api.saveSettings({ ...form })
    await auth.refresh()
    msg.value = '全局系统设置已保存'
  } catch (e: any) {
    errMsg.value = e.message
  }
}
</script>

<template>
  <div class="space-y-6 max-w-3xl">
    <div>
      <h1 class="text-xl font-bold text-white">全局系统设置</h1>
      <p class="mt-1 text-xs text-slate-400">配置家宽 DDNS 主域名、默认非标 HTTPS 端口、ACME 默认策略与管理面内网隔离规则</p>
    </div>

    <div v-if="errMsg" role="alert" class="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-xs text-rose-200">{{ errMsg }}</div>
    <div v-if="msg" role="status" class="rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-xs text-emerald-200">{{ msg }}</div>

    <form @submit.prevent="handleSave" class="rounded-2xl border border-slate-800 bg-slate-900/70 p-6 space-y-5">
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <label for="set-site-title" class="block text-xs text-slate-300 mb-1">门户标题</label>
          <input id="set-site-title" v-model="form.site_title" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" />
        </div>
        <div>
          <label for="set-ddns" class="block text-xs text-slate-300 mb-1">DDNS 主域名</label>
          <input id="set-ddns" v-model="form.ddns_domain" spellcheck="false" autocapitalize="none" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" placeholder="home.example.com" />
        </div>
        <div>
          <label for="set-wan-port" class="block text-xs text-slate-300 mb-1">默认外网 HTTPS 端口</label>
          <input id="set-wan-port" v-model.number="form.default_wan_https_port" type="number" min="1" max="65535" inputmode="numeric" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" />
        </div>
        <div>
          <label for="set-host-ip" class="block text-xs text-slate-300 mb-1">宿主机（托管 Nginx）内网 IP</label>
          <input id="set-host-ip" v-model="form.host_lan_ip" spellcheck="false" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" placeholder="192.168.1.10" />
        </div>
      </div>

      <div class="border-t border-slate-800 pt-4 grid grid-cols-1 sm:grid-cols-3 gap-4">
        <div>
          <label for="set-acme-email" class="block text-xs text-slate-300 mb-1">ACME 联系邮箱</label>
          <input id="set-acme-email" v-model="form.acme_email" type="email" autocomplete="email" spellcheck="false" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" placeholder="admin@example.com" />
        </div>
        <div>
          <label for="set-acme-ca" class="block text-xs text-slate-300 mb-1">默认 ACME CA</label>
          <select id="set-acme-ca" v-model="form.acme_ca" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white">
            <option value="letsencrypt">Let's Encrypt</option>
            <option value="letsencrypt_staging">Let's Encrypt Staging</option>
            <option value="zerossl">ZeroSSL</option>
          </select>
        </div>
        <div>
          <label for="set-dns-cred" class="block text-xs text-slate-300 mb-1">自动签发默认 DNS 凭证</label>
          <select id="set-dns-cred" v-model.number="form.default_dns_credential_id" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white">
            <option :value="0">未指定</option>
            <option v-for="c in credentials" :key="c.id" :value="c.id">{{ c.name }}</option>
          </select>
        </div>
      </div>

      <div class="border-t border-slate-800 pt-4 space-y-3">
        <div class="flex items-center justify-between">
          <div>
            <label for="set-lan-only" class="text-xs font-semibold text-white cursor-pointer">管理面内网隔离 (LAN Guard)</label>
            <p class="text-[11px] text-slate-400">开启后仅允许下方白名单网段访问 /api/admin/* 管理接口</p>
          </div>
          <input id="set-lan-only" v-model="form.admin_lan_only" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950 text-sky-500" />
        </div>
        <div>
          <label for="set-cidrs" class="block text-xs text-slate-300 mb-1">局域网 / 白名单 CIDR（逗号分隔）</label>
          <input id="set-cidrs" v-model="form.admin_allow_cidrs" spellcheck="false" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs font-mono text-white" />
        </div>
        <div class="w-48">
          <label for="set-deny-status" class="block text-xs text-slate-300 mb-1">外网访问拦截状态码</label>
          <select id="set-deny-status" v-model.number="form.admin_deny_status" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white">
            <option :value="403">403 Forbidden</option>
            <option :value="404">404 Not Found（隐身模式）</option>
          </select>
        </div>
      </div>

      <button type="submit" class="inline-flex items-center gap-2 rounded-xl bg-sky-500 px-5 py-2 text-xs font-medium text-white hover:bg-sky-400">
        <Save class="h-4 w-4" aria-hidden="true" /> 保存设置
      </button>
    </form>
  </div>
</template>
