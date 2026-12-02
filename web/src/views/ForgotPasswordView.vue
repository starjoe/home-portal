<script setup lang="ts">
import { onBeforeUnmount, reactive, ref } from 'vue'
import { useRouter, RouterLink } from 'vue-router'
import { ArrowLeft, Eye, EyeOff, KeyRound, MailCheck } from 'lucide-vue-next'
import { api } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import BrandMark from '@/components/BrandMark.vue'
import LanguageToggle from '@/components/LanguageToggle.vue'
import { L, displaySiteTitle } from '@/i18n'

const router = useRouter()
const auth = useAuthStore()

const form = reactive({
  email: '',
  code: '',
  new_password: '',
})

const showPassword = ref(false)
const loading = ref(false)
const sendingCode = ref(false)
const cooldown = ref(0)
const statusMsg = ref('')
const errorMsg = ref('')
let timer: ReturnType<typeof setInterval> | undefined

function startCooldown(sec: number) {
  cooldown.value = Math.max(1, sec)
  if (timer) clearInterval(timer)
  timer = setInterval(() => {
    cooldown.value -= 1
    if (cooldown.value <= 0) {
      cooldown.value = 0
      if (timer) {
        clearInterval(timer)
        timer = undefined
      }
    }
  }, 1000)
}

onBeforeUnmount(() => {
  if (timer) clearInterval(timer)
})

async function handleSendCode() {
  errorMsg.value = ''
  statusMsg.value = ''
  const email = form.email.trim()
  if (!email) {
    errorMsg.value = L('请先输入绑定的邮箱地址', 'Please enter your bound email address first')
    return
  }
  sendingCode.value = true
  try {
    const res = await api.sendPasswordResetCode(email)
    startCooldown(res.cooldown || 60)
    statusMsg.value = res.message || L('如果该邮箱已绑定可用账号，重置密码验证码已发送至您的邮箱', 'If the email matches an active account, a reset code has been sent.')
  } catch (e: any) {
    errorMsg.value = e.message || L('验证码发送失败', 'Failed to send reset code')
    if (e.data?.retry_after) {
      startCooldown(Number(e.data.retry_after))
    }
  } finally {
    sendingCode.value = false
  }
}

async function handleReset() {
  loading.value = true
  errorMsg.value = ''
  try {
    await api.confirmPasswordReset({
      email: form.email.trim(),
      code: form.code.trim(),
      new_password: form.new_password,
    })
    router.push({ path: '/login', query: { reset: '1' } })
  } catch (e: any) {
    errorMsg.value = e.message || L('密码重置失败', 'Password reset failed')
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
          to="/login"
          class="inline-flex items-center gap-1.5 text-[13px] font-medium transition-colors duration-150 hover:text-white"
          style="color: var(--hl-text-secondary);"
        >
          <ArrowLeft class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ L('返回登录', 'Back to Sign In') }}</span>
        </RouterLink>
        <LanguageToggle compact />
      </div>

      <div class="flex items-center gap-3.5">
        <BrandMark size="md" />
        <div class="min-w-0">
          <h1 class="text-lg font-bold tracking-tight" style="color: var(--hl-text);">
            {{ L('找回登录密码', 'Reset Password') }}
          </h1>
          <p class="mt-0.5 text-[13px]" style="color: var(--hl-text-secondary);">
            {{ displaySiteTitle(auth.siteTitle) }} · {{ L('通过绑定邮箱验证码重置密码', 'Verify your bound email to set a new password') }}
          </p>
        </div>
      </div>

      <div v-if="!auth.passwordResetEnabled" class="space-y-4">
        <div class="rounded-xl border border-amber-500/35 bg-amber-500/10 p-4 flex items-start gap-3 text-[13px] text-amber-200">
          <KeyRound class="h-4.5 w-4.5 shrink-0 mt-0.5 text-amber-300" aria-hidden="true" />
          <div>
            <p class="font-semibold">{{ L('暂未开启邮箱找回密码', 'Email password recovery is unavailable') }}</p>
            <p class="mt-1 text-amber-200/80">{{ L('系统尚未开启找回密码或未配置 SMTP 邮件服务，请联系管理员在后台为您重置密码。', 'Password recovery or SMTP mail service is not enabled. Please ask your admin to reset your password.') }}</p>
          </div>
        </div>
        <RouterLink to="/login" class="hl-btn hl-btn-primary w-full py-2.5 text-sm">
          {{ L('返回登录页面', 'Go to Sign In') }}
        </RouterLink>
      </div>

      <template v-else>
        <div v-if="statusMsg" role="status" class="rounded-xl border border-emerald-500/35 bg-emerald-500/10 px-3.5 py-2.5 text-[13px] text-emerald-200">
          {{ statusMsg }}
        </div>

        <div v-if="errorMsg" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 px-3.5 py-2.5 text-[13px] text-rose-200">
          {{ errorMsg }}
        </div>

        <form @submit.prevent="handleReset" class="space-y-4">
          <div>
            <label for="reset-email" class="hl-label">{{ L('绑定邮箱地址 *', 'Bound Email Address *') }}</label>
            <span id="reset-email-hint" class="block text-[11px] mb-1" style="color: var(--hl-text-muted);">{{ L('格式如 you@example.com', 'Format: you@example.com') }}</span>
            <input
              id="reset-email"
              name="email"
              v-model="form.email"
              type="email"
              autocomplete="email"
              spellcheck="false"
              enterkeyhint="next"
              required
              autofocus
              aria-describedby="reset-email-hint"
              data-error="reset-email-error"
              placeholder="you@example.com"
              class="hl-input"
            />
            <span id="reset-email-error" class="mwg-field-error">{{ L('请输入格式正确的邮箱地址', 'Enter a valid email address') }}</span>
          </div>

          <div>
            <label for="reset-code" class="hl-label">{{ L('6 位邮箱验证码 *', '6-digit Verification Code *') }}</label>
            <div class="flex items-stretch gap-2">
              <div class="flex-1 min-w-0">
                <input
                  id="reset-code"
                  name="one-time-code"
                  v-model="form.code"
                  type="text"
                  inputmode="numeric"
                  autocomplete="one-time-code"
                  maxlength="6"
                  pattern="\d{6}"
                  spellcheck="false"
                  enterkeyhint="next"
                  required
                  placeholder="123456"
                  data-error="reset-code-error"
                  class="hl-input font-mono tracking-[0.2em] tabular-nums"
                />
                <span id="reset-code-error" class="mwg-field-error">{{ L('请输入 6 位数字验证码', 'Please enter the 6-digit verification code') }}</span>
              </div>
              <button
                type="button"
                @click="handleSendCode"
                :disabled="sendingCode || cooldown > 0"
                class="hl-btn hl-btn-secondary shrink-0 px-3.5 text-xs whitespace-nowrap h-[38px]"
              >
                <MailCheck class="h-3.5 w-3.5 text-sky-300" aria-hidden="true" />
                <span v-if="cooldown > 0">{{ cooldown }}s</span>
                <span v-else>{{ sendingCode ? L('发送中...', 'Sending...') : L('发送验证码', 'Send Code') }}</span>
              </button>
            </div>
          </div>

          <div>
            <label for="reset-new-password" class="hl-label">{{ L('新密码 *', 'New Password *') }}</label>
            <span id="reset-password-hint" class="block text-[11px] mb-1" style="color: var(--hl-text-muted);">{{ L('至少 6 位字符，重置后其他已登录设备将自动下线', 'At least 6 characters; all existing sessions will be signed out') }}</span>
            <div class="relative">
              <input
                id="reset-new-password"
                name="new-password"
                v-model="form.new_password"
                :type="showPassword ? 'text' : 'password'"
                autocomplete="new-password"
                minlength="6"
                enterkeyhint="done"
                required
                aria-describedby="reset-password-hint"
                data-error="reset-password-error"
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
            <span id="reset-password-error" class="mwg-field-error">{{ L('新密码长度至少为 6 位', 'New password must be at least 6 characters') }}</span>
          </div>

          <button type="submit" :disabled="loading" class="hl-btn hl-btn-primary w-full py-2.5 text-sm">
            {{ loading ? L('提交重置中...', 'Resetting...') : L('确认重置密码', 'Reset Password') }}
          </button>
        </form>
      </template>
    </div>
  </main>
</template>
