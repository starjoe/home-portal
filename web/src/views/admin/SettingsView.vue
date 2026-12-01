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
  <div class="space-y-6 max-w-4xl">
    <div>
      <h1 class="text-xl font-bold tracking-tight text-zinc-100">{{ L('全局系统设置', 'Global System Settings') }}</h1>
      <p class="mt-1 text-[13px] text-zinc-400">{{ L('配置家宽 DDNS 主域名、默认非标 HTTPS 端口、ACME 默认策略与管理面内网隔离规则', 'Configure DDNS domain, default WAN HTTPS port, ACME defaults, and admin LAN isolation') }}</p>
    </div>

    <div v-if="errMsg" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 px-4 py-3 text-[13px] text-rose-200">{{ errMsg }}</div>
    <div v-if="msg" role="status" class="rounded-xl border border-emerald-500/35 bg-emerald-500/10 px-4 py-3 text-[13px] text-emerald-200">{{ msg }}</div>

    <form @submit.prevent="handleSave" class="space-y-5">
      <!-- 基础与 DDNS 网络参数 -->
      <section class="hl-card p-6 space-y-4">
        <div>
          <h2 class="text-base font-semibold text-zinc-100">{{ L('基础与家宽网络参数', 'Portal & DDNS Network') }}</h2>
          <p class="mt-0.5 text-xs text-zinc-400">{{ L('用于门户展示及服务编排时的默认外网域名与宿主机地址', 'Default DDNS domain, port, and host LAN IP used during service orchestration') }}</p>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label for="set-site-title" class="hl-label">{{ L('门户标题', 'Portal Title') }}</label>
            <input id="set-site-title" v-model="form.site_title" class="hl-input" />
          </div>
          <div>
            <label for="set-ddns" class="hl-label">{{ L('DDNS 主域名', 'DDNS Domain') }}</label>
            <input id="set-ddns" v-model="form.ddns_domain" spellcheck="false" autocapitalize="none" class="hl-input font-mono text-[13px]" placeholder="home.example.com" />
          </div>
          <div>
            <label for="set-wan-port" class="hl-label">{{ L('默认外网 HTTPS 端口', 'Default WAN HTTPS Port') }}</label>
            <input id="set-wan-port" v-model.number="form.default_wan_https_port" type="number" min="1" max="65535" inputmode="numeric" class="hl-input tabular-nums" />
          </div>
          <div>
            <label for="set-host-ip" class="hl-label">{{ L('宿主机（托管 Nginx）内网 IP', 'Host (Managed Nginx) LAN IP') }}</label>
            <input id="set-host-ip" v-model="form.host_lan_ip" spellcheck="false" class="hl-input font-mono text-[13px]" placeholder="192.168.1.10" />
          </div>
        </div>
      </section>

      <!-- ACME 证书默认策略 -->
      <section class="hl-card p-6 space-y-4">
        <div>
          <h2 class="text-base font-semibold text-zinc-100">{{ L('ACME 证书默认策略', 'ACME Certificate Defaults') }}</h2>
          <p class="mt-0.5 text-xs text-zinc-400">{{ L('新增应用开启外网访问且未匹配现有证书时自动使用的签发参数', 'Default ACME parameters used when auto-issuing certificates for new services') }}</p>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <div>
            <label for="set-acme-email" class="hl-label">{{ L('ACME 联系邮箱', 'ACME Email') }}</label>
            <input id="set-acme-email" v-model="form.acme_email" type="email" autocomplete="email" spellcheck="false" class="hl-input" placeholder="admin@example.com" />
          </div>
          <div>
            <label for="set-acme-ca" class="hl-label">{{ L('默认 ACME CA', 'Default ACME CA') }}</label>
            <select id="set-acme-ca" v-model="form.acme_ca" class="hl-select">
              <option value="letsencrypt">Let's Encrypt</option>
              <option value="letsencrypt_staging">Let's Encrypt Staging</option>
              <option value="zerossl">ZeroSSL</option>
            </select>
          </div>
          <div>
            <label for="set-dns-cred" class="hl-label">{{ L('默认 DNS 凭证', 'Default DNS Credential') }}</label>
            <select id="set-dns-cred" v-model.number="form.default_dns_credential_id" class="hl-select">
              <option :value="0">{{ L('未指定', 'None') }}</option>
              <option v-for="c in credentials" :key="c.id" :value="c.id">{{ c.name }}</option>
            </select>
          </div>
        </div>
      </section>

      <!-- 管理面安全隔离 -->
      <section class="hl-card p-6 space-y-4">
        <div class="flex items-center justify-between gap-4">
          <div>
            <label for="set-lan-only" class="text-base font-semibold text-zinc-100 cursor-pointer">{{ L('管理面内网隔离 (LAN Guard)', 'Admin LAN Isolation (LAN Guard)') }}</label>
            <p class="mt-0.5 text-xs text-zinc-400">{{ L('开启后仅允许下方白名单网段访问 /api/admin/* 管理接口', 'When enabled, only allowlisted CIDRs below may access /api/admin/* endpoints') }}</p>
          </div>
          <label class="relative inline-flex cursor-pointer items-center shrink-0">
            <input id="set-lan-only" v-model="form.admin_lan_only" type="checkbox" class="peer sr-only" />
            <div class="h-6 w-11 rounded-full bg-zinc-700 peer-checked:bg-sky-400 after:content-[''] after:absolute after:top-0.5 after:left-[2px] after:h-5 after:w-5 after:rounded-full after:bg-white after:transition-transform after:duration-150 peer-checked:after:translate-x-5"></div>
          </label>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-3 gap-4 border-t border-white/[0.07] pt-4">
          <div class="sm:col-span-2">
            <label for="set-cidrs" class="hl-label">{{ L('局域网 / 白名单 CIDR（逗号分隔）', 'LAN / Allowlist CIDRs (comma-separated)') }}</label>
            <input id="set-cidrs" v-model="form.admin_allow_cidrs" spellcheck="false" class="hl-input font-mono text-[13px]" />
          </div>
          <div>
            <label for="set-deny-status" class="hl-label">{{ L('外网访问拦截状态码', 'External Deny Status') }}</label>
            <select id="set-deny-status" v-model.number="form.admin_deny_status" class="hl-select">
              <option :value="403">403 Forbidden</option>
              <option :value="404">{{ L('404 Not Found（隐身模式）', '404 Not Found (Stealth)') }}</option>
            </select>
          </div>
        </div>
      </section>

      <div class="flex justify-end">
        <button type="submit" class="hl-btn hl-btn-primary px-6 py-2.5 text-sm">
          <Save class="h-4 w-4" aria-hidden="true" />
          <span>{{ L('保存设置', 'Save Settings') }}</span>
        </button>
      </div>
    </form>
  </div>
</template>
