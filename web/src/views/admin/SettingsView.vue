<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { Save } from 'lucide-vue-next'
import { api, type DNSCredential, type SystemSettings } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import { L } from '@/i18n'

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
    msg.value = L('全局系统设置已保存', 'Global settings saved')
  } catch (e: any) {
    errMsg.value = e.message
  }
}
</script>

<template>
  <div class="space-y-6 max-w-3xl">
    <div>
      <h1 class="text-xl font-bold text-white">{{ L('全局系统设置', 'Global System Settings') }}</h1>
      <p class="mt-1 text-xs text-slate-400">{{ L('配置家宽 DDNS 主域名、默认非标 HTTPS 端口、ACME 默认策略与管理面内网隔离规则', 'Configure DDNS domain, default WAN HTTPS port, ACME defaults, and admin LAN isolation') }}</p>
    </div>

    <div v-if="errMsg" role="alert" class="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-xs text-rose-200">{{ errMsg }}</div>
    <div v-if="msg" role="status" class="rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-xs text-emerald-200">{{ msg }}</div>

    <form @submit.prevent="handleSave" class="rounded-2xl border border-slate-800 bg-slate-900/70 p-6 space-y-5">
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <label for="set-site-title" class="block text-xs text-slate-300 mb-1">{{ L('门户标题', 'Portal Title') }}</label>
          <input id="set-site-title" v-model="form.site_title" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" />
        </div>
        <div>
          <label for="set-ddns" class="block text-xs text-slate-300 mb-1">{{ L('DDNS 主域名', 'DDNS Domain') }}</label>
          <input id="set-ddns" v-model="form.ddns_domain" spellcheck="false" autocapitalize="none" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" placeholder="home.example.com" />
        </div>
        <div>
          <label for="set-wan-port" class="block text-xs text-slate-300 mb-1">{{ L('默认外网 HTTPS 端口', 'Default WAN HTTPS Port') }}</label>
          <input id="set-wan-port" v-model.number="form.default_wan_https_port" type="number" min="1" max="65535" inputmode="numeric" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" />
        </div>
        <div>
          <label for="set-host-ip" class="block text-xs text-slate-300 mb-1">{{ L('宿主机（托管 Nginx）内网 IP', 'Host (Managed Nginx) LAN IP') }}</label>
          <input id="set-host-ip" v-model="form.host_lan_ip" spellcheck="false" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" placeholder="192.168.1.10" />
        </div>
      </div>

      <div class="border-t border-slate-800 pt-4 grid grid-cols-1 sm:grid-cols-3 gap-4">
        <div>
          <label for="set-acme-email" class="block text-xs text-slate-300 mb-1">{{ L('ACME 联系邮箱', 'ACME Email') }}</label>
          <input id="set-acme-email" v-model="form.acme_email" type="email" autocomplete="email" spellcheck="false" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" placeholder="admin@example.com" />
        </div>
        <div>
          <label for="set-acme-ca" class="block text-xs text-slate-300 mb-1">{{ L('默认 ACME CA', 'Default ACME CA') }}</label>
          <select id="set-acme-ca" v-model="form.acme_ca" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white">
            <option value="letsencrypt">Let's Encrypt</option>
            <option value="letsencrypt_staging">Let's Encrypt Staging</option>
            <option value="zerossl">ZeroSSL</option>
          </select>
        </div>
        <div>
          <label for="set-dns-cred" class="block text-xs text-slate-300 mb-1">{{ L('自动签发默认 DNS 凭证', 'Default Auto-Issue DNS Credential') }}</label>
          <select id="set-dns-cred" v-model.number="form.default_dns_credential_id" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white">
            <option :value="0">{{ L('未指定', 'None') }}</option>
            <option v-for="c in credentials" :key="c.id" :value="c.id">{{ c.name }}</option>
          </select>
        </div>
      </div>

      <div class="border-t border-slate-800 pt-4 space-y-3">
        <div class="flex items-center justify-between">
          <div>
            <label for="set-lan-only" class="text-xs font-semibold text-white cursor-pointer">{{ L('管理面内网隔离 (LAN Guard)', 'Admin LAN Isolation (LAN Guard)') }}</label>
            <p class="text-[11px] text-slate-400">{{ L('开启后仅允许下方白名单网段访问 /api/admin/* 管理接口', 'When enabled, only allowlisted CIDRs below may access /api/admin/* endpoints') }}</p>
          </div>
          <input id="set-lan-only" v-model="form.admin_lan_only" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950 text-sky-500" />
        </div>
        <div>
          <label for="set-cidrs" class="block text-xs text-slate-300 mb-1">{{ L('局域网 / 白名单 CIDR（逗号分隔）', 'LAN / Allowlist CIDRs (comma-separated)') }}</label>
          <input id="set-cidrs" v-model="form.admin_allow_cidrs" spellcheck="false" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs font-mono text-white" />
        </div>
        <div class="w-48">
          <label for="set-deny-status" class="block text-xs text-slate-300 mb-1">{{ L('外网访问拦截状态码', 'External Deny Status') }}</label>
          <select id="set-deny-status" v-model.number="form.admin_deny_status" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white">
            <option :value="403">403 Forbidden</option>
            <option :value="404">{{ L('404 Not Found（隐身模式）', '404 Not Found (Stealth)') }}</option>
          </select>
        </div>
      </div>

      <button type="submit" class="inline-flex items-center gap-2 rounded-xl bg-sky-500 px-5 py-2 text-xs font-medium text-white hover:bg-sky-400">
        <Save class="h-4 w-4" aria-hidden="true" /> {{ L('保存设置', 'Save Settings') }}
      </button>
    </form>
  </div>
</template>
