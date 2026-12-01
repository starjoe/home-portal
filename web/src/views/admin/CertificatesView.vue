<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { KeyRound, ShieldPlus, RefreshCw, Trash2, ShieldCheck, Loader2, AlertTriangle, CheckCircle2 } from 'lucide-vue-next'
import { api, type DNSProviderMeta, type DNSCredential, type Certificate } from '@/api/client'
import StatusBadge from '@/components/StatusBadge.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import { confirmAction } from '@/composables/useConfirm'
import { L, locale } from '@/i18n'

const providers = ref<DNSProviderMeta[]>([])
const credentials = ref<DNSCredential[]>([])
const certificates = ref<Certificate[]>([])
const ddnsDomain = ref('')
const loading = ref(false)
const testingDNS = ref(false)
const errMsg = ref('')
const okMsg = ref('')
const modalErr = ref('')
const modalOk = ref('')

const dnsModalOpen = ref(false)
const certModalOpen = ref(false)

const dnsForm = reactive({
  name: '',
  provider: 'cloudflare',
  config: {} as Record<string, string>,
})

const certForm = reactive({
  name: '',
  domainsText: '',
  dns_credential_id: 0,
  ca_provider: 'letsencrypt',
  auto_renew: true,
})

const activeProviderMeta = computed(() => providers.value.find((p) => p.code === dnsForm.provider))

function openDNSModal() {
  modalErr.value = ''
  modalOk.value = ''
  dnsForm.name = ''
  dnsForm.provider = 'cloudflare'
  dnsForm.config = {}
  dnsModalOpen.value = true
}

function openCertModal() {
  modalErr.value = ''
  modalOk.value = ''
  certForm.name = ddnsDomain.value ? `*.${ddnsDomain.value}` : ''
  certForm.domainsText = ddnsDomain.value ? `*.${ddnsDomain.value}, ${ddnsDomain.value}` : ''
  if (certForm.dns_credential_id === 0 && credentials.value.length > 0) {
    certForm.dns_credential_id = credentials.value[0].id
  }
  certModalOpen.value = true
}

async function loadAll() {
  const [pRes, cRes, certRes, setRes] = await Promise.all([
    api.listDNSProviders(),
    api.listDNSCredentials(),
    api.listCertificates(),
    api.getSettings().catch(() => null),
  ])
  providers.value = pRes.providers || []
  credentials.value = cRes.credentials || []
  certificates.value = certRes.certificates || []
  if (setRes?.settings?.ddns_domain) {
    ddnsDomain.value = setRes.settings.ddns_domain
  }
  if (certForm.dns_credential_id === 0 && credentials.value.length > 0) {
    certForm.dns_credential_id = credentials.value[0].id
  }
}

async function testDraftDNS() {
  modalErr.value = ''
  modalOk.value = ''
  testingDNS.value = true
  try {
    const res = await api.testDNSCredentialDraft({ provider: dnsForm.provider, config: { ...dnsForm.config } })
    modalOk.value = res.message
  } catch (e: any) {
    modalErr.value = e.message
  } finally {
    testingDNS.value = false
  }
}

async function testSavedDNS(c: DNSCredential) {
  errMsg.value = ''
  okMsg.value = ''
  testingDNS.value = true
  try {
    const res = await api.testDNSCredential(c.id)
    okMsg.value = `[${c.name}] ${res.message}`
  } catch (e: any) {
    errMsg.value = `[${c.name}] ${e.message}`
  } finally {
    testingDNS.value = false
  }
}

async function submitDNS() {
  modalErr.value = ''
  modalOk.value = ''
  errMsg.value = ''
  okMsg.value = ''
  try {
    await api.createDNSCredential({ name: dnsForm.name, provider: dnsForm.provider, config: { ...dnsForm.config } })
    okMsg.value = L('DNS-01 凭证已加密保存', 'DNS-01 credential encrypted and saved')
    dnsModalOpen.value = false
    await loadAll()
  } catch (e: any) {
    modalErr.value = e.message
  }
}

async function submitCert() {
  modalErr.value = ''
  errMsg.value = ''
  okMsg.value = ''
  loading.value = true
  try {
    const domains = certForm.domainsText.split(',').map((s) => s.trim()).filter(Boolean)
    await api.issueCertificate({
      name: certForm.name || domains[0] || L('证书', 'Certificate'),
      domains,
      dns_credential_id: certForm.dns_credential_id,
      ca_provider: certForm.ca_provider,
      auto_renew: certForm.auto_renew,
    })
    okMsg.value = L('SSL 证书签发成功！', 'SSL certificate issued successfully!')
    certModalOpen.value = false
    await loadAll()
  } catch (e: any) {
    modalErr.value = e.message
    await loadAll()
  } finally {
    loading.value = false
  }
}

async function handleRenew(id: number) {
  loading.value = true
  errMsg.value = ''
  okMsg.value = ''
  try {
    await api.renewCertificate(id)
    okMsg.value = L('证书续期并重载 Nginx 成功', 'Certificate renewed and Nginx reloaded')
    await loadAll()
  } catch (e: any) {
    errMsg.value = e.message
    await loadAll()
  } finally {
    loading.value = false
  }
}

async function handleDeleteCred(c: DNSCredential) {
  const ok = await confirmAction({
    title: L('删除 DNS-01 凭证', 'Delete DNS-01 Credential'),
    message: L(`确认删除 DNS 凭证「${c.name}」？若有证书继续续期，系统会自动尝试回退到其他可用凭证。`, `Delete DNS credential "${c.name}"? Certificate renewals will fall back to other available credentials if needed.`),
    confirmText: L('确认删除', 'Delete'),
    danger: true,
  })
  if (!ok) return
  await api.deleteDNSCredential(c.id)
  await loadAll()
}

async function handleDeleteCert(cert: Certificate) {
  const ok = await confirmAction({
    title: L('删除 SSL 证书记录', 'Delete SSL Certificate'),
    message: L(`确认删除证书「${cert.name}」？请确保无在线 HTTPS 服务正在依赖此证书。`, `Delete certificate "${cert.name}"? Make sure no active HTTPS service depends on it.`),
    confirmText: L('确认删除', 'Delete'),
    danger: true,
  })
  if (!ok) return
  await api.deleteCertificate(cert.id)
  await loadAll()
}

function daysLeftMeta(expiresAt: string | null): { text: string; cls: string } {
  if (!expiresAt) return { text: '-', cls: 'text-zinc-400' }
  const diff = Math.ceil((new Date(expiresAt).getTime() - Date.now()) / (1000 * 60 * 60 * 24))
  const dateStr = new Date(expiresAt).toLocaleDateString(locale.value === 'en-US' ? 'en-US' : 'zh-CN')
  if (diff <= 0) return { text: `${dateStr} (${L('已过期', 'Expired')})`, cls: 'text-rose-400 font-medium' }
  if (diff <= 30) return { text: `${dateStr} (${L(`剩余 ${diff} 天`, `${diff}d left`)})`, cls: 'text-amber-300 font-medium' }
  return { text: `${dateStr} (${L(`剩余 ${diff} 天`, `${diff}d left`)})`, cls: 'text-zinc-300' }
}

onMounted(loadAll)
</script>

<template>
  <div class="space-y-6">
    <!-- 顶部栏 -->
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-xl font-bold tracking-tight text-zinc-100">{{ L('SSL 证书与 DNS-01 自动化', 'SSL Certificates & DNS-01 Automation') }}</h1>
        <p class="mt-1 text-[13px] text-zinc-400">{{ L('内置 lego ACME 引擎，支持无 80/443 端口的 DNS-01 泛域名签发与到期自动续期', 'Built-in lego ACME engine for DNS-01 wildcard issuance and auto-renewal without port 80/443') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-2.5">
        <button type="button" @click="openDNSModal" class="hl-btn hl-btn-secondary">
          <KeyRound class="h-4 w-4 text-sky-400" aria-hidden="true" />
          <span>{{ L('添加 DNS 凭证', 'Add DNS Credential') }}</span>
        </button>
        <button type="button" @click="openCertModal" class="hl-btn bg-emerald-500 text-zinc-950 font-semibold hover:bg-emerald-400 border border-emerald-400/30">
          <ShieldPlus class="h-4 w-4" aria-hidden="true" />
          <span>{{ L('申请 SSL 证书', 'Issue Certificate') }}</span>
        </button>
      </div>
    </div>

    <div v-if="errMsg" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 px-4 py-3 text-[13px] text-rose-200">{{ errMsg }}</div>
    <div v-if="okMsg" role="status" class="rounded-xl border border-emerald-500/35 bg-emerald-500/10 px-4 py-3 text-[13px] text-emerald-200">{{ okMsg }}</div>

    <!-- SSL 证书列表 -->
    <div class="hl-card overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-white/[0.07] px-5 py-3.5">
        <div class="flex items-center gap-2 text-sm font-semibold text-zinc-100">
          <ShieldCheck class="h-4 w-4 text-emerald-400" aria-hidden="true" />
          <span>{{ L('SSL 证书管理', 'SSL Certificates') }} ({{ certificates.length }})</span>
        </div>
        <span class="text-xs text-zinc-400">{{ L('支持泛域名证书跨服务自动复用', 'Wildcard certs are auto-reused across services') }}</span>
      </div>

      <div tabindex="0" role="region" :aria-label="L('SSL 证书列表', 'SSL certificates list')" class="mwg-table-wrap">
        <table class="hl-table w-full text-left">
          <thead class="whitespace-nowrap">
            <tr>
              <th scope="col">{{ L('证书名称', 'Name') }}</th>
              <th scope="col">{{ L('覆盖域名', 'Domains') }}</th>
              <th scope="col">{{ L('签发商 / CA', 'Issuer / CA') }}</th>
              <th scope="col">{{ L('有效期', 'Expires') }}</th>
              <th scope="col">{{ L('状态', 'Status') }}</th>
              <th scope="col" class="text-right">{{ L('操作', 'Actions') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-white/[0.06]">
            <tr v-if="certificates.length === 0">
              <td colspan="6" class="py-10 text-center text-[13px] text-zinc-500">
                {{ L('尚未申请任何 SSL 证书，请先添加 DNS-01 凭证后点击右上角「申请 SSL 证书」。', 'No SSL certificates yet. Add a DNS-01 credential first, then click "Issue Certificate".') }}
              </td>
            </tr>
            <tr v-for="cert in certificates" :key="cert.id">
              <td class="font-semibold text-zinc-100 whitespace-nowrap">{{ cert.name }}</td>
              <td class="font-mono text-xs text-sky-300">{{ cert.domains.join(', ') }}</td>
              <td class="text-zinc-300 whitespace-nowrap">{{ cert.issuer || cert.ca_provider }}</td>
              <td :class="['whitespace-nowrap tabular-nums text-xs', daysLeftMeta(cert.expires_at).cls]">{{ daysLeftMeta(cert.expires_at).text }}</td>
              <td>
                <StatusBadge :status="cert.status" />
                <div v-if="cert.last_error" class="mt-1 flex items-start gap-1 text-xs text-rose-300 max-w-md break-all">
                  <AlertTriangle class="h-3.5 w-3.5 shrink-0 mt-0.5" aria-hidden="true" />
                  <span>{{ cert.last_error }}</span>
                </div>
              </td>
              <td class="text-right whitespace-nowrap">
                <div class="inline-flex items-center gap-1.5">
                  <button type="button" @click="handleRenew(cert.id)" :disabled="loading" class="hl-btn hl-btn-secondary py-1.5 px-2.5 text-xs text-sky-300">
                    <RefreshCw :class="['h-3.5 w-3.5', loading ? 'animate-spin' : '']" aria-hidden="true" />
                    <span>{{ L('续期', 'Renew') }}</span>
                  </button>
                  <button type="button" @click="handleDeleteCert(cert)" class="rounded-lg p-1.5 text-zinc-400 hover:bg-rose-500/15 hover:text-rose-300 transition-colors duration-150 cursor-pointer" :aria-label="L(`删除证书 ${cert.name}`, `Delete certificate ${cert.name}`)" :title="L('删除证书', 'Delete certificate')">
                    <Trash2 class="h-4 w-4" aria-hidden="true" />
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- 已保存 DNS-01 凭证 -->
    <div class="hl-card p-5 sm:p-6 space-y-4">
      <div class="flex items-center justify-between">
        <div class="flex items-center gap-2 text-sm font-semibold text-zinc-100">
          <KeyRound class="h-4 w-4 text-sky-400" aria-hidden="true" />
          <span>{{ L('DNS-01 API 凭证（AES-256-GCM 加密存储）', 'DNS-01 API Credentials (AES-256-GCM Encrypted)') }}</span>
        </div>
        <span class="text-xs tabular-nums text-zinc-400">{{ L(`共 ${credentials.length} 组`, `${credentials.length} total`) }}</span>
      </div>

      <div v-if="credentials.length === 0" class="rounded-xl border border-dashed border-white/10 py-8 text-center text-[13px] text-zinc-500">
        {{ L('尚未添加 DNS-01 API 凭证，点击右上角「添加 DNS 凭证」进行配置', 'No DNS-01 API credentials added yet. Click "Add DNS Credential" above.') }}
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3.5">
        <div v-for="c in credentials" :key="c.id" class="hl-card-subtle flex items-start justify-between gap-3 p-4">
          <div class="min-w-0 space-y-1.5">
            <div class="flex items-center gap-2">
              <span class="text-sm font-semibold text-zinc-100 truncate">{{ c.name }}</span>
              <span class="text-xs font-mono text-sky-300 shrink-0">{{ c.provider }}</span>
            </div>
            <div v-for="(val, key) in c.config_masked" :key="key" class="font-mono text-xs text-zinc-400 truncate">
              {{ key }}: {{ val }}
            </div>
          </div>
          <div class="flex items-center gap-1 shrink-0">
            <button type="button" @click="testSavedDNS(c)" :disabled="testingDNS" class="hl-btn hl-btn-secondary py-1 px-2.5 text-xs text-emerald-300" :title="L('测试凭证连通性与权限', 'Test credential connectivity & permissions')">
              <CheckCircle2 class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ L('验证', 'Test') }}</span>
            </button>
            <button type="button" @click="handleDeleteCred(c)" class="rounded-lg p-1.5 text-zinc-500 hover:bg-rose-500/15 hover:text-rose-400 transition-colors duration-150 cursor-pointer" :aria-label="L(`删除凭证 ${c.name}`, `Delete credential ${c.name}`)" :title="L('删除凭证', 'Delete credential')">
              <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- 原生弹窗：添加 DNS-01 凭证 -->
    <BaseDialog :open="dnsModalOpen" :title="L('添加 DNS-01 API 凭证', 'Add DNS-01 API Credential')" max-width-class="max-w-lg" @close="dnsModalOpen = false">
      <template #icon>
        <div class="flex h-9 w-9 items-center justify-center rounded-xl border border-sky-400/25 bg-sky-400/12 text-sky-300">
          <KeyRound class="h-4.5 w-4.5" aria-hidden="true" />
        </div>
      </template>

      <form @submit.prevent="submitDNS" autocomplete="off" class="p-6 space-y-4">
        <div v-if="modalErr" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 p-3 text-[13px] text-rose-200 break-all">{{ modalErr }}</div>
        <div v-if="modalOk" role="status" class="rounded-xl border border-emerald-500/35 bg-emerald-500/10 p-3 text-[13px] text-emerald-200 break-all">{{ modalOk }}</div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
          <div>
            <label for="dns-cred-name" class="hl-label">{{ L('凭证别名 *', 'Alias *') }}</label>
            <input id="dns-cred-name" v-model="dnsForm.name" name="dns_cred_alias" autocomplete="off" required autofocus class="hl-input" :placeholder="L('例如 cf_main', 'e.g. cf_main')" />
          </div>
          <div>
            <label for="dns-cred-provider" class="hl-label">{{ L('DNS 服务商 *', 'DNS Provider *') }}</label>
            <select id="dns-cred-provider" v-model="dnsForm.provider" @change="dnsForm.config = {}" class="hl-select">
              <option v-for="p in providers" :key="p.code" :value="p.code">{{ p.display_name }}</option>
            </select>
          </div>
        </div>

        <p v-if="activeProviderMeta" class="text-xs text-zinc-400">{{ activeProviderMeta.description }}</p>

        <div v-for="f in activeProviderMeta?.fields || []" :key="f.env_key">
          <label :for="`dns-field-${f.env_key}`" class="hl-label">{{ f.label }} <span class="text-zinc-500 font-mono">({{ f.env_key }})</span></label>
          <input
            :id="`dns-field-${f.env_key}`"
            v-model="dnsForm.config[f.env_key]"
            :name="f.env_key"
            :type="f.secret ? 'password' : 'text'"
            :autocomplete="f.secret ? 'new-password' : 'off'"
            :required="f.required"
            :placeholder="f.placeholder"
            class="hl-input font-mono text-[13px]"
          />
        </div>

        <div class="flex flex-wrap items-center justify-between gap-2.5 border-t pt-4" style="border-color: var(--hl-border);">
          <button type="button" @click="testDraftDNS" :disabled="testingDNS" class="hl-btn border border-emerald-500/35 bg-emerald-500/12 text-emerald-300 hover:bg-emerald-500/20">
            <Loader2 v-if="testingDNS" class="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
            <CheckCircle2 v-else class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ testingDNS ? L('验证中...', 'Testing...') : L('测试验证', 'Test Draft') }}</span>
          </button>
          <div class="flex gap-2.5">
            <button type="button" @click="dnsModalOpen = false" class="hl-btn hl-btn-secondary">{{ L('取消', 'Cancel') }}</button>
            <button type="submit" class="hl-btn hl-btn-primary">{{ L('加密保存凭证', 'Save Encrypted') }}</button>
          </div>
        </div>
      </form>
    </BaseDialog>

    <!-- 原生弹窗：申请 SSL 证书 -->
    <BaseDialog :open="certModalOpen" :title="L('申请 SSL 证书（DNS-01 泛域名优先）', 'Issue SSL Certificate (DNS-01 Wildcard)')" max-width-class="max-w-lg" closed-by="closerequest" @close="certModalOpen = false">
      <template #icon>
        <div class="flex h-9 w-9 items-center justify-center rounded-xl border border-emerald-400/25 bg-emerald-400/12 text-emerald-300">
          <ShieldPlus class="h-4.5 w-4.5" aria-hidden="true" />
        </div>
      </template>

      <form @submit.prevent="submitCert" autocomplete="off" class="p-6 space-y-4">
        <div v-if="modalErr" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 p-3 text-[13px] text-rose-200 break-all">{{ modalErr }}</div>

        <div>
          <label for="cert-name" class="hl-label">{{ L('证书名称', 'Certificate Name') }}</label>
          <input id="cert-name" v-model="certForm.name" autofocus class="hl-input" :placeholder="L('家庭泛域名证书', 'Home Wildcard Cert')" />
        </div>
        <div>
          <label for="cert-domains" class="hl-label">{{ L('域名列表（逗号分隔） *', 'Domains (comma-separated) *') }}</label>
          <input id="cert-domains" v-model="certForm.domainsText" required spellcheck="false" class="hl-input font-mono text-[13px]" placeholder="*.home.example.com, home.example.com" />
        </div>
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
          <div>
            <label for="cert-cred" class="hl-label">{{ L('DNS 验证凭证 *', 'DNS Credential *') }}</label>
            <select id="cert-cred" v-model.number="certForm.dns_credential_id" required class="hl-select">
              <option :value="0" disabled>{{ L('请先添加 DNS 凭证', 'Add a DNS credential first') }}</option>
              <option v-for="c in credentials" :key="c.id" :value="c.id">{{ c.name }} ({{ c.provider }})</option>
            </select>
          </div>
          <div>
            <label for="cert-ca" class="hl-label">ACME CA</label>
            <select id="cert-ca" v-model="certForm.ca_provider" class="hl-select">
              <option value="letsencrypt">{{ L("Let's Encrypt 正式", "Let's Encrypt Production") }}</option>
              <option value="letsencrypt_staging">{{ L("Let's Encrypt 测试 (Staging)", "Let's Encrypt Staging") }}</option>
              <option value="zerossl">ZeroSSL</option>
            </select>
          </div>
        </div>
        <label class="flex items-center gap-2.5 text-[13px] text-zinc-300 cursor-pointer">
          <input v-model="certForm.auto_renew" type="checkbox" class="h-4 w-4 rounded border-zinc-600" />
          {{ L('到期前 30 天自动续期并热加载 Nginx', 'Auto-renew 30 days before expiry & reload Nginx') }}
        </label>

        <div class="flex justify-end gap-2.5 border-t pt-4" style="border-color: var(--hl-border);">
          <button type="button" @click="certModalOpen = false" class="hl-btn hl-btn-secondary">{{ L('取消', 'Cancel') }}</button>
          <button type="submit" :disabled="loading" class="hl-btn bg-emerald-500 text-zinc-950 font-semibold hover:bg-emerald-400 border border-emerald-400/30">
            <Loader2 v-if="loading" class="h-4 w-4 animate-spin" aria-hidden="true" />
            <span>{{ loading ? L('正在执行 DNS-01 签发...', 'Issuing via DNS-01...') : L('立即申请证书', 'Issue Now') }}</span>
          </button>
        </div>
      </form>
    </BaseDialog>
  </div>
</template>
