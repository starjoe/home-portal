<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { Save, Send, AlertTriangle } from 'lucide-vue-next'
import { api, type DNSCredential, type SystemSettings } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import { L } from '@/i18n'

const auth = useAuthStore()
const credentials = ref<DNSCredential[]>([])
const msg = ref('')
const errMsg = ref('')
const smtpPassword = ref('')
const clearSmtpPassword = ref(false)
const testEmail = ref('')
const testingSmtp = ref(false)
const testMsg = ref('')
const testErr = ref('')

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
  registration_enabled: false,
  registration_require_email_verify: false,
  password_reset_enabled: true,
  smtp_enabled: false,
  smtp_host: '',
  smtp_port: 587,
  smtp_encryption: 'starttls',
  smtp_username: '',
  has_smtp_password: false,
  smtp_from_email: '',
  smtp_from_name: '',
  smtp_skip_tls_verify: false,
})

const needsSmtpWarning = computed(() =>
  ((form.registration_enabled && form.registration_require_email_verify) || form.password_reset_enabled) && !form.smtp_enabled
)

function onEncryptionChange() {
  if (form.smtp_encryption === 'ssl' && (form.smtp_port === 587 || form.smtp_port === 25 || !form.smtp_port)) {
    form.smtp_port = 465
  } else if (form.smtp_encryption === 'starttls' && (form.smtp_port === 465 || form.smtp_port === 25 || !form.smtp_port)) {
    form.smtp_port = 587
  } else if (form.smtp_encryption === 'none' && (form.smtp_port === 465 || form.smtp_port === 587 || !form.smtp_port)) {
    form.smtp_port = 25
  }
}

onMounted(async () => {
  const [setRes, credRes] = await Promise.all([api.getSettings(), api.listDNSCredentials()])
  Object.assign(form, setRes.settings)
  credentials.value = credRes.credentials || []
  if (auth.user?.email) {
    testEmail.value = auth.user.email
  }
})

async function handleSave() {
  errMsg.value = ''
  msg.value = ''
  try {
    const res = await api.saveSettings({
      ...form,
      smtp_password: smtpPassword.value,
      clear_smtp_password: clearSmtpPassword.value,
    })
    Object.assign(form, res.settings)
    smtpPassword.value = ''
    clearSmtpPassword.value = false
    await auth.refresh()
    msg.value = L('全局系统设置已保存', 'Global settings saved')
  } catch (e: any) {
    errMsg.value = e.message
  }
}

async function handleTestSMTP() {
  testMsg.value = ''
  testErr.value = ''
  if (!testEmail.value.trim()) {
    testErr.value = L('请填写用于接收测试邮件的邮箱地址', 'Please enter a recipient email address for testing')
    return
  }
  testingSmtp.value = true
  try {
    const res = await api.testSMTP({
      site_title: form.site_title,
      smtp_host: form.smtp_host,
      smtp_port: form.smtp_port,
      smtp_encryption: form.smtp_encryption,
      smtp_username: form.smtp_username,
      smtp_password: smtpPassword.value,
      clear_smtp_password: clearSmtpPassword.value,
      smtp_from_email: form.smtp_from_email,
      smtp_from_name: form.smtp_from_name,
      smtp_skip_tls_verify: form.smtp_skip_tls_verify,
      to_email: testEmail.value.trim(),
    })
    testMsg.value = res.message || L('测试邮件发送成功', 'Test email sent')
  } catch (e: any) {
    testErr.value = e.message || L('发送测试邮件失败', 'Failed to send test email')
  } finally {
    testingSmtp.value = false
  }
}
</script>

<template>
  <div class="space-y-6 max-w-4xl">
    <div>
      <h1 class="text-xl font-bold tracking-tight text-zinc-100">{{ L('全局系统设置', 'Global System Settings') }}</h1>
      <p class="mt-1 text-[13px] text-zinc-400">{{ L('配置家宽 DDNS 主域名、默认非标 HTTPS 端口、注册与邮箱验证策略及管理面内网隔离规则', 'Configure DDNS domain, default WAN HTTPS port, registration & SMTP email verification, and admin LAN isolation') }}</p>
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

      <!-- 用户注册与密码找回策略 -->
      <section class="hl-card p-6 space-y-4">
        <div>
          <h2 class="text-base font-semibold text-zinc-100">{{ L('用户注册与邮箱验证策略', 'User Registration & Recovery') }}</h2>
          <p class="mt-0.5 text-xs text-zinc-400">{{ L('控制是否开放自助注册（仅授予普通家庭成员角色）、注册是否强制邮箱验证以及是否允许邮箱重置密码', 'Control public self-registration (member role only), email verification requirement, and password reset via email') }}</p>
        </div>

        <div class="space-y-4 divide-y divide-white/[0.06]">
          <div class="flex items-center justify-between gap-4">
            <div>
              <label for="set-reg-enabled" class="text-sm font-medium text-zinc-100 cursor-pointer">{{ L('开放新用户注册', 'Allow User Registration') }}</label>
              <p class="mt-0.5 text-xs text-zinc-400">{{ L('关闭后登录页不再显示注册入口，且后端拒绝公开注册请求', 'When disabled, sign-up is hidden and public registration API requests are rejected') }}</p>
            </div>
            <label class="relative inline-flex cursor-pointer items-center shrink-0">
              <input id="set-reg-enabled" v-model="form.registration_enabled" type="checkbox" class="peer sr-only" />
              <div class="h-6 w-11 rounded-full bg-zinc-700 peer-checked:bg-sky-400 after:content-[''] after:absolute after:top-0.5 after:left-[2px] after:h-5 after:w-5 after:rounded-full after:bg-white after:transition-transform after:duration-150 peer-checked:after:translate-x-5"></div>
            </label>
          </div>

          <div class="flex items-center justify-between gap-4 pt-4">
            <div>
              <label for="set-reg-verify" class="text-sm font-medium text-zinc-100 cursor-pointer">{{ L('注册强制邮箱验证', 'Require Email Verification on Sign-Up') }}</label>
              <p class="mt-0.5 text-xs text-zinc-400">{{ L('开启后新用户注册必须输入邮箱并校验 6 位邮件验证码（需先启用 SMTP）', 'Requires users to verify a 6-digit email code during registration (requires SMTP)') }}</p>
            </div>
            <label class="relative inline-flex cursor-pointer items-center shrink-0">
              <input id="set-reg-verify" v-model="form.registration_require_email_verify" type="checkbox" class="peer sr-only" />
              <div class="h-6 w-11 rounded-full bg-zinc-700 peer-checked:bg-sky-400 after:content-[''] after:absolute after:top-0.5 after:left-[2px] after:h-5 after:w-5 after:rounded-full after:bg-white after:transition-transform after:duration-150 peer-checked:after:translate-x-5"></div>
            </label>
          </div>

          <div class="flex items-center justify-between gap-4 pt-4">
            <div>
              <label for="set-pwd-reset" class="text-sm font-medium text-zinc-100 cursor-pointer">{{ L('允许邮箱找回 / 重置密码', 'Allow Password Reset via Email') }}</label>
              <p class="mt-0.5 text-xs text-zinc-400">{{ L('开启且 SMTP 可用时，登录页显示「忘记密码？」入口', 'Shows the Forgot Password flow on the sign-in page when SMTP is configured') }}</p>
            </div>
            <label class="relative inline-flex cursor-pointer items-center shrink-0">
              <input id="set-pwd-reset" v-model="form.password_reset_enabled" type="checkbox" class="peer sr-only" />
              <div class="h-6 w-11 rounded-full bg-zinc-700 peer-checked:bg-sky-400 after:content-[''] after:absolute after:top-0.5 after:left-[2px] after:h-5 after:w-5 after:rounded-full after:bg-white after:transition-transform after:duration-150 peer-checked:after:translate-x-5"></div>
            </label>
          </div>
        </div>

        <div v-if="needsSmtpWarning" class="flex items-start gap-2.5 rounded-xl border border-amber-500/35 bg-amber-500/10 px-3.5 py-2.5 text-xs text-amber-200">
          <AlertTriangle class="h-4 w-4 shrink-0 mt-0.5 text-amber-300" aria-hidden="true" />
          <span>{{ L('当前策略依赖邮件验证码，请在下方配置并启用 SMTP 发信服务。', 'Email verification features require SMTP to be configured and enabled below.') }}</span>
        </div>
      </section>

      <!-- SMTP 邮件发信服务 -->
      <section class="hl-card p-6 space-y-4">
        <div class="flex items-center justify-between gap-4">
          <div>
            <label for="set-smtp-enabled" class="text-base font-semibold text-zinc-100 cursor-pointer">{{ L('SMTP 邮件发信服务', 'SMTP Mail Service') }}</label>
            <p class="mt-0.5 text-xs text-zinc-400">{{ L('用于发送注册验证及找回密码一次性验证码，授权码采用 AES-256-GCM 加密存储', 'Sends registration and password reset verification codes; password is stored encrypted with AES-256-GCM') }}</p>
          </div>
          <label class="relative inline-flex cursor-pointer items-center shrink-0">
            <input id="set-smtp-enabled" v-model="form.smtp_enabled" type="checkbox" class="peer sr-only" />
            <div class="h-6 w-11 rounded-full bg-zinc-700 peer-checked:bg-sky-400 after:content-[''] after:absolute after:top-0.5 after:left-[2px] after:h-5 after:w-5 after:rounded-full after:bg-white after:transition-transform after:duration-150 peer-checked:after:translate-x-5"></div>
          </label>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-3 gap-4 border-t border-white/[0.07] pt-4">
          <div class="sm:col-span-2">
            <label for="set-smtp-host" class="hl-label">{{ L('SMTP 服务器地址', 'SMTP Host') }}</label>
            <input id="set-smtp-host" v-model="form.smtp_host" spellcheck="false" autocapitalize="none" class="hl-input font-mono text-[13px]" placeholder="smtp.example.com" />
          </div>
          <div>
            <label for="set-smtp-port" class="hl-label">{{ L('端口', 'Port') }}</label>
            <input id="set-smtp-port" v-model.number="form.smtp_port" type="number" min="1" max="65535" inputmode="numeric" class="hl-input tabular-nums" />
          </div>

          <div>
            <label for="set-smtp-enc" class="hl-label">{{ L('加密方式', 'Encryption') }}</label>
            <select id="set-smtp-enc" v-model="form.smtp_encryption" @change="onEncryptionChange" class="hl-select">
              <option value="starttls">STARTTLS (587)</option>
              <option value="ssl">SSL / TLS (465)</option>
              <option value="none">{{ L('无加密 / 明文 (25)', 'None / Plain (25)') }}</option>
            </select>
          </div>
          <div>
            <label for="set-smtp-user" class="hl-label">{{ L('认证用户名', 'SMTP Username') }}</label>
            <input id="set-smtp-user" v-model="form.smtp_username" autocomplete="off" spellcheck="false" autocapitalize="none" class="hl-input" placeholder="noreply@example.com" />
          </div>
          <div>
            <div class="flex items-center justify-between gap-2">
              <label for="set-smtp-pass" class="hl-label">{{ L('密码 / 授权码', 'Password / App Token') }}</label>
              <label v-if="form.has_smtp_password" class="mb-1.5 inline-flex items-center gap-1 text-[11px] text-zinc-400 cursor-pointer">
                <input v-model="clearSmtpPassword" type="checkbox" class="rounded border-zinc-600 bg-zinc-800" />
                <span>{{ L('清空', 'Clear') }}</span>
              </label>
            </div>
            <input
              id="set-smtp-pass"
              v-model="smtpPassword"
              type="password"
              autocomplete="new-password"
              :disabled="clearSmtpPassword"
              :placeholder="form.has_smtp_password ? L('留空保持已保存密码', 'Leave blank to keep saved password') : L('输入 SMTP 密码或授权码', 'Enter SMTP password')"
              class="hl-input"
            />
          </div>

          <div>
            <label for="set-smtp-from-email" class="hl-label">{{ L('发件人邮箱', 'From Email') }}</label>
            <input id="set-smtp-from-email" v-model="form.smtp_from_email" type="email" spellcheck="false" class="hl-input" placeholder="noreply@example.com" />
          </div>
          <div>
            <label for="set-smtp-from-name" class="hl-label">{{ L('发件人名称（可选）', 'From Name (optional)') }}</label>
            <input id="set-smtp-from-name" v-model="form.smtp_from_name" class="hl-input" :placeholder="form.site_title || 'HomeLab Portal'" />
          </div>
          <div class="flex items-end pb-2">
            <label class="inline-flex items-center gap-2 text-xs text-zinc-300 cursor-pointer">
              <input v-model="form.smtp_skip_tls_verify" type="checkbox" class="rounded border-zinc-600 bg-zinc-800" />
              <span>{{ L('跳过 TLS 证书校验（自签内网邮局）', 'Skip TLS cert verification') }}</span>
            </label>
          </div>
        </div>

        <!-- 连通性测试 -->
        <div class="border-t border-white/[0.07] pt-4 space-y-2.5">
          <div class="flex flex-col sm:flex-row sm:items-center gap-2.5">
            <label for="set-smtp-test-email" class="visually-hidden">{{ L('测试收件邮箱', 'Test recipient email') }}</label>
            <input
              id="set-smtp-test-email"
              v-model="testEmail"
              type="email"
              spellcheck="false"
              class="hl-input sm:max-w-xs"
              :placeholder="L('输入测试收件邮箱，如 you@example.com', 'Test recipient email, e.g. you@example.com')"
            />
            <button type="button" @click="handleTestSMTP" :disabled="testingSmtp" class="hl-btn hl-btn-secondary shrink-0">
              <Send class="h-3.5 w-3.5 text-sky-300" aria-hidden="true" />
              <span>{{ testingSmtp ? L('发送中...', 'Sending...') : L('发送测试邮件', 'Send Test Email') }}</span>
            </button>
          </div>
          <div v-if="testErr" role="alert" class="rounded-lg border border-rose-500/35 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">{{ testErr }}</div>
          <div v-if="testMsg" role="status" class="rounded-lg border border-emerald-500/35 bg-emerald-500/10 px-3 py-2 text-xs text-emerald-200">{{ testMsg }}</div>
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
