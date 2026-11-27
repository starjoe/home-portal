<script setup lang="ts">
import { ref } from 'vue'
import { useRouter, useRoute, RouterLink } from 'vue-router'
import { Lock, ShieldCheck, ArrowLeft, Eye, EyeOff } from 'lucide-vue-next'
import { api } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import LanguageToggle from '@/components/LanguageToggle.vue'
import { L, displaySiteTitle } from '@/i18n'

const router = useRouter()
const route = useRoute()
const auth = useAuthStore()

const username = ref('')
const password = ref('')
const showPassword = ref(false)
const totpCode = ref('')
const require2FA = ref(auth.pending2FA)
const loading = ref(false)
const errorMsg = ref('')

async function handleLogin() {
  loading.value = true
  errorMsg.value = ''
  try {
    const res = await api.login({ username: username.value, password: password.value })
    if (res.require_2fa) {
      require2FA.value = true
      return
    }
    await auth.refresh()
    const redirect = (route.query.redirect as string) || (auth.isAdmin ? '/admin/dashboard' : '/')
    router.push(redirect)
  } catch (e: any) {
    errorMsg.value = e.message || L('登录失败', 'Sign in failed')
  } finally {
    loading.value = false
  }
}

async function handleVerify2FA() {
  loading.value = true
  errorMsg.value = ''
  try {
    await api.verify2FA(totpCode.value)
    await auth.refresh()
    const redirect = (route.query.redirect as string) || (auth.isAdmin ? '/admin/dashboard' : '/')
    router.push(redirect)
  } catch (e: any) {
    errorMsg.value = e.message || L('2FA 验证失败', '2FA verification failed')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <main class="min-h-screen flex items-center justify-center bg-slate-950 p-4">
    <div class="w-full max-w-sm rounded-3xl border border-slate-800 bg-slate-900/80 p-7 shadow-2xl">
      <div class="flex items-center justify-between gap-2 mb-5">
        <RouterLink to="/" class="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-white">
          <ArrowLeft class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ L('返回引导页', 'Back to Portal') }}</span>
        </RouterLink>
        <LanguageToggle compact />
      </div>

      <div class="flex items-center gap-3 mb-6">
        <div class="flex h-10 w-10 items-center justify-center rounded-2xl bg-sky-500/20 text-sky-400">
          <ShieldCheck v-if="require2FA" class="h-5 w-5" aria-hidden="true" />
          <Lock v-else class="h-5 w-5" aria-hidden="true" />
        </div>
        <div>
          <h1 class="text-lg font-bold text-white">{{ require2FA ? L('双因素安全验证', 'Two-Factor Verification') : displaySiteTitle(auth.siteTitle) }}</h1>
          <p class="text-xs text-slate-400">{{ require2FA ? L('请输入验证器动态口令或一次性恢复码', 'Enter authenticator code or one-time recovery code') : L('登录以查看家庭私有服务与管理后台', 'Sign in to access private home services and admin console') }}</p>
        </div>
      </div>

      <div v-if="errorMsg" role="alert" class="mb-4 rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-200">
        {{ errorMsg }}
      </div>

      <form v-if="!require2FA" @submit.prevent="handleLogin" class="space-y-4">
        <div>
          <label for="login-username" class="block text-xs text-slate-300 mb-1">{{ L('用户名', 'Username') }}</label>
          <input
            id="login-username"
            name="username"
            v-model="username"
            type="text"
            autocomplete="username"
            spellcheck="false"
            autocapitalize="none"
            autocorrect="off"
            enterkeyhint="next"
            required
            autofocus
            data-error="login-username-error"
            class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-sky-500 focus:outline-none"
          />
          <span id="login-username-error" class="mwg-field-error">{{ L('请输入用户名', 'Please enter your username') }}</span>
        </div>
        <div>
          <label for="login-password" class="block text-xs text-slate-300 mb-1">{{ L('密码', 'Password') }}</label>
          <div class="relative">
            <input
              id="login-password"
              name="password"
              v-model="password"
              :type="showPassword ? 'text' : 'password'"
              autocomplete="current-password"
              enterkeyhint="done"
              required
              data-error="login-password-error"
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
          <span id="login-password-error" class="mwg-field-error">{{ L('请输入登录密码', 'Please enter your password') }}</span>
        </div>
        <button type="submit" :disabled="loading" class="w-full rounded-xl bg-sky-500 py-2.5 text-sm font-medium text-white hover:bg-sky-400 disabled:opacity-50 transition">
          {{ loading ? L('登录中...', 'Signing in...') : L('登录', 'Sign In') }}
        </button>
      </form>

      <form v-else @submit.prevent="handleVerify2FA" class="space-y-4">
        <div>
          <label for="login-totp" class="block text-xs text-slate-300 mb-1">{{ L('6 位动态码 / 恢复码', '6-digit Code / Recovery Code') }}</label>
          <input
            id="login-totp"
            name="one-time-code"
            v-model="totpCode"
            type="text"
            autocomplete="one-time-code"
            inputmode="numeric"
            spellcheck="false"
            enterkeyhint="done"
            required
            autofocus
            data-error="login-totp-error"
            class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-center font-mono text-base tracking-widest text-white focus:border-sky-500 focus:outline-none"
            placeholder="123456"
          />
          <span id="login-totp-error" class="mwg-field-error">{{ L('请输入有效的 6 位动态验证码或恢复码', 'Please enter a valid 6-digit code or recovery code') }}</span>
        </div>
        <button type="submit" :disabled="loading" class="w-full rounded-xl bg-sky-500 py-2.5 text-sm font-medium text-white hover:bg-sky-400 disabled:opacity-50 transition">
          {{ loading ? L('校验中...', 'Verifying...') : L('验证并登录', 'Verify & Sign In') }}
        </button>
        <button type="button" @click="require2FA = false" class="w-full text-xs text-slate-400 hover:text-slate-200">
          {{ L('使用其他账号登录', 'Sign in with another account') }}
        </button>
      </form>
    </div>
  </main>
</template>
