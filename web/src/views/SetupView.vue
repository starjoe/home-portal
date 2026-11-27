<script setup lang="ts">
import { ref, reactive } from 'vue'
import { useRouter } from 'vue-router'
import { Server, Eye, EyeOff } from 'lucide-vue-next'
import { api } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import LanguageToggle from '@/components/LanguageToggle.vue'
import { L, isEn } from '@/i18n'

const router = useRouter()
const auth = useAuthStore()
const loading = ref(false)
const showPassword = ref(false)
const errorMsg = ref('')

const form = reactive({
  username: 'admin',
  display_name: isEn.value ? 'Home Admin' : '家庭管理员',
  password: '',
  site_title: isEn.value ? 'HomeLab Portal' : '家庭网络门户',
  ddns_domain: '',
  default_wan_https_port: 8443,
  host_lan_ip: '',
})

async function handleSetup() {
  loading.value = true
  errorMsg.value = ''
  try {
    await api.setup(form)
    await auth.refresh()
    router.push('/admin/dashboard')
  } catch (e: any) {
    errorMsg.value = e.message || L('初始化失败', 'Setup failed')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <main class="min-h-screen flex items-center justify-center bg-slate-950 p-4">
    <div class="w-full max-w-lg rounded-3xl border border-slate-800 bg-slate-900/80 p-8 shadow-2xl backdrop-blur">
      <div class="flex items-start justify-between gap-3 mb-6">
        <div class="flex items-center gap-3">
          <div class="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-sky-500/20 text-sky-400">
            <Server class="h-6 w-6" aria-hidden="true" />
          </div>
          <div>
            <h1 class="text-xl font-bold text-white">{{ L('初始化家庭网络门户', 'Initialize HomeLab Portal') }}</h1>
            <p class="text-xs text-slate-400">{{ L('首次启动向导：创建管理员账号并配置家宽 DDNS 基础参数', 'First-run wizard: create an admin account and configure basic DDNS settings') }}</p>
          </div>
        </div>
        <LanguageToggle compact />
      </div>

      <div v-if="errorMsg" role="alert" class="mb-4 rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-sm text-rose-200">
        {{ errorMsg }}
      </div>

      <form @submit.prevent="handleSetup" class="space-y-4">
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label for="setup-username" class="block text-xs text-slate-300 mb-1">{{ L('管理员用户名 *', 'Admin Username *') }}</label>
            <input
              id="setup-username"
              name="username"
              v-model="form.username"
              type="text"
              autocomplete="username"
              spellcheck="false"
              autocapitalize="none"
              autocorrect="off"
              enterkeyhint="next"
              required
              data-error="setup-username-error"
              class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-sky-500 focus:outline-none"
            />
            <span id="setup-username-error" class="mwg-field-error">{{ L('请填写管理员用户名', 'Please enter an admin username') }}</span>
          </div>
          <div>
            <label for="setup-display-name" class="block text-xs text-slate-300 mb-1">{{ L('显示名称', 'Display Name') }}</label>
            <input
              id="setup-display-name"
              name="display_name"
              v-model="form.display_name"
              type="text"
              autocomplete="name"
              enterkeyhint="next"
              class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-sky-500 focus:outline-none"
            />
          </div>
        </div>
        <div>
          <label for="setup-password" class="block text-xs text-slate-300 mb-1">{{ L('管理员密码 *', 'Admin Password *') }}</label>
          <span id="setup-password-hint" class="block text-[11px] text-slate-400 mb-1">{{ L('至少 6 位字符，建议使用浏览器生成的强密码', 'At least 6 characters; a strong browser-generated password is recommended') }}</span>
          <div class="relative">
            <input
              id="setup-password"
              name="new-password"
              v-model="form.password"
              :type="showPassword ? 'text' : 'password'"
              autocomplete="new-password"
              minlength="6"
              enterkeyhint="next"
              required
              aria-describedby="setup-password-hint"
              data-error="setup-password-error"
              class="w-full rounded-xl border border-slate-700 bg-slate-950 pl-3 pr-10 py-2 text-sm text-white focus:border-sky-500 focus:outline-none"
            />
            <button
              type="button"
              :aria-pressed="showPassword"
              :aria-label="showPassword ? L('隐藏密码', 'Hide password') : L('显示密码', 'Show password')"
              @click="showPassword = !showPassword"
              class="absolute inset-y-0 right-0 flex items-center px-3 text-slate-400 hover:text-slate-200"
            >
              <EyeOff v-if="showPassword" class="h-4 w-4" aria-hidden="true" />
              <Eye v-else class="h-4 w-4" aria-hidden="true" />
            </button>
          </div>
          <span id="setup-password-error" class="mwg-field-error">{{ L('管理员密码长度至少为 6 位', 'Admin password must be at least 6 characters') }}</span>
        </div>
        <div class="border-t border-slate-800 pt-4 grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label for="setup-site-title" class="block text-xs text-slate-300 mb-1">{{ L('门户标题', 'Portal Title') }}</label>
            <input id="setup-site-title" name="site_title" v-model="form.site_title" enterkeyhint="next" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-sky-500 focus:outline-none" />
          </div>
          <div>
            <label for="setup-ddns" class="block text-xs text-slate-300 mb-1">{{ L('DDNS 主域名', 'DDNS Domain') }}</label>
            <input id="setup-ddns" name="ddns_domain" v-model="form.ddns_domain" spellcheck="false" autocapitalize="none" enterkeyhint="next" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-sky-500 focus:outline-none" placeholder="home.example.com" />
          </div>
          <div>
            <label for="setup-wan-port" class="block text-xs text-slate-300 mb-1">{{ L('默认外网 HTTPS 端口', 'Default WAN HTTPS Port') }}</label>
            <input id="setup-wan-port" name="default_wan_https_port" v-model.number="form.default_wan_https_port" type="number" min="1" max="65535" inputmode="numeric" enterkeyhint="next" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-sky-500 focus:outline-none" />
          </div>
          <div>
            <label for="setup-host-ip" class="block text-xs text-slate-300 mb-1">{{ L('本机（Nginx 宿主机）内网 IP', 'Host (Nginx) LAN IP') }}</label>
            <input id="setup-host-ip" name="host_lan_ip" v-model="form.host_lan_ip" spellcheck="false" enterkeyhint="done" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-sky-500 focus:outline-none" placeholder="192.168.1.10" />
          </div>
        </div>
        <button type="submit" :disabled="loading" class="mt-2 w-full rounded-xl bg-sky-500 py-2.5 text-sm font-semibold text-white hover:bg-sky-400 disabled:opacity-50 transition">
          {{ loading ? L('正在初始化...', 'Initializing...') : L('完成初始化并进入后台', 'Finish Setup & Open Console') }}
        </button>
      </form>
    </div>
  </main>
</template>
