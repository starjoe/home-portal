<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter, useRoute, RouterLink } from 'vue-router'
import { ShieldCheck, ArrowLeft, Eye, EyeOff } from 'lucide-vue-next'
import { api } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import BrandMark from '@/components/BrandMark.vue'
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

const resetSuccess = computed(() => route.query.reset === '1')

function resolvePostLoginRedirect(): string {
  const raw = (route.query.redirect as string) || ''
  if (raw.startsWith('/admin') && !auth.canAccessAdmin) {
    return '/'
  }
  return raw || (auth.canAccessAdmin ? '/admin/dashboard' : '/')
}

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
    router.push(resolvePostLoginRedirect())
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
    router.push(resolvePostLoginRedirect())
  } catch (e: any) {
    errorMsg.value = e.message || L('2FA 验证失败', '2FA verification failed')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <main class="hl-auth-backdrop min-h-screen flex items-center justify-center px-4 py-10">
    <div class="hl-card w-full max-w-[26rem] p-7 sm:p-8 space-y-6">
      <div class="flex items-center justify-between gap-2">
        <RouterLink
          to="/"
          class="inline-flex items-center gap-1.5 text-[13px] font-medium transition-colors duration-150 hover:text-white"
          style="color: var(--hl-text-secondary);"
        >
          <ArrowLeft class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ L('返回引导页', 'Back to Portal') }}</span>
        </RouterLink>
        <LanguageToggle compact />
      </div>

      <div class="flex items-center gap-3.5">
        <div
          v-if="require2FA"
          class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-sky-400/25 bg-sky-400/15 text-sky-300"
        >
          <ShieldCheck class="h-5 w-5" aria-hidden="true" />
        </div>
        <BrandMark v-else size="md" />

        <div class="min-w-0">
          <h1 class="text-lg font-bold tracking-tight" style="color: var(--hl-text);">
            {{ require2FA ? L('双因素安全验证', 'Two-Factor Verification') : displaySiteTitle(auth.siteTitle) }}
          </h1>
          <p class="mt-0.5 text-[13px]" style="color: var(--hl-text-secondary);">
            {{ require2FA ? L('请输入验证器动态口令或一次性恢复码', 'Enter authenticator code or one-time recovery code') : L('登录以查看家庭私有服务与管理后台', 'Sign in to access private home services and admin console') }}
          </p>
        </div>
      </div>

      <div v-if="resetSuccess && !errorMsg && !require2FA" role="status" class="rounded-xl border border-emerald-500/35 bg-emerald-500/10 px-3.5 py-2.5 text-[13px] text-emerald-200">
        {{ L('密码已重置，请使用新密码登录', 'Password reset successfully. Please sign in with your new password.') }}
      </div>

      <div v-if="errorMsg" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 px-3.5 py-2.5 text-[13px] text-rose-200">
        {{ errorMsg }}
      </div>

      <form v-if="!require2FA" @submit.prevent="handleLogin" class="space-y-4">
        <div>
          <label for="login-username" class="hl-label">{{ L('用户名 / 邮箱', 'Username / Email') }}</label>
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
            class="hl-input"
          />
          <span id="login-username-error" class="mwg-field-error">{{ L('请输入用户名或邮箱', 'Please enter your username or email') }}</span>
        </div>

        <div>
          <div class="flex items-center justify-between gap-2">
            <label for="login-password" class="hl-label">{{ L('密码', 'Password') }}</label>
            <RouterLink
              v-if="auth.passwordResetEnabled"
              to="/forgot-password"
              class="mb-1.5 text-xs font-medium text-sky-400 hover:text-sky-300 transition-colors duration-150"
            >
              {{ L('忘记密码？', 'Forgot password?') }}
            </RouterLink>
          </div>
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
              class="hl-input pr-10"
            />
            <button
              type="button"
              :aria-pressed="showPassword"
              :aria-label="showPassword ? L('隐藏密码', 'Hide password') : L('显示密码', 'Show password')"
              @click="showPassword = !showPassword"
              class="absolute inset-y-0 right-0 flex items-center px-3 text-zinc-400 hover:text-zinc-200 transition-colors duration-150 cursor-pointer"
            >
              <EyeOff v-if="showPassword" class="h-4 w-4" aria-hidden="true" />
              <Eye v-else class="h-4 w-4" aria-hidden="true" />
            </button>
          </div>
          <span id="login-password-error" class="mwg-field-error">{{ L('请输入登录密码', 'Please enter your password') }}</span>
        </div>

        <button type="submit" :disabled="loading" class="hl-btn hl-btn-primary w-full py-2.5 text-sm">
          {{ loading ? L('登录中...', 'Signing in...') : L('登录', 'Sign In') }}
        </button>

        <div v-if="auth.registrationEnabled" class="pt-1 text-center text-[13px]" style="color: var(--hl-text-secondary);">
          <span>{{ L('还没有账号？', "Don't have an account?") }}</span>
          <RouterLink to="/register" class="ml-1 font-medium text-sky-400 hover:text-sky-300 transition-colors duration-150">
            {{ L('立即注册', 'Create account') }}
          </RouterLink>
        </div>
      </form>

      <form v-else @submit.prevent="handleVerify2FA" class="space-y-4">
        <div>
          <label for="login-totp" class="hl-label">{{ L('6 位动态码 / 恢复码', '6-digit Code / Recovery Code') }}</label>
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
            class="hl-input text-center font-mono text-lg tracking-[0.25em] tabular-nums"
            placeholder="123456"
          />
          <span id="login-totp-error" class="mwg-field-error">{{ L('请输入有效的 6 位动态验证码或恢复码', 'Please enter a valid 6-digit code or recovery code') }}</span>
        </div>
        <button type="submit" :disabled="loading" class="hl-btn hl-btn-primary w-full py-2.5 text-sm">
          {{ loading ? L('校验中...', 'Verifying...') : L('验证并登录', 'Verify & Sign In') }}
        </button>
        <button
          type="button"
          @click="require2FA = false"
          class="w-full py-1 text-[13px] transition-colors duration-150 hover:text-white cursor-pointer"
          style="color: var(--hl-text-secondary);"
        >
          {{ L('使用其他账号登录', 'Sign in with another account') }}
        </button>
      </form>
    </div>
  </main>
</template>
