<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref } from 'vue'
import { useRouter, RouterLink } from 'vue-router'
import { ArrowLeft, Eye, EyeOff, Lock, MailCheck } from 'lucide-vue-next'
import { api } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import BrandMark from '@/components/BrandMark.vue'
import LanguageToggle from '@/components/LanguageToggle.vue'
import { L, displaySiteTitle } from '@/i18n'

const router = useRouter()
const auth = useAuthStore()

const form = reactive({
  username: '',
  display_name: '',
  email: '',
  code: '',
  password: '',
})

const showPassword = ref(false)
const loading = ref(false)
const sendingCode = ref(false)
const cooldown = ref(0)
const statusMsg = ref('')
const errorMsg = ref('')
let timer: ReturnType<typeof setInterval> | undefined

const requiresEmailVerify = computed(() => auth.registrationRequireEmailVerify)
const smtpUnavailable = computed(() => requiresEmailVerify.value && !auth.emailVerificationEnabled)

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
    errorMsg.value = L('请先输入邮箱地址', 'Please enter your email address first')
    return
  }
  sendingCode.value = true
  try {
    const res = await api.sendRegisterCode(email)
    startCooldown(res.cooldown || 60)
    statusMsg.value = L('验证码已发送至您的邮箱，10 分钟内有效', 'Verification code sent to your email (valid for 10 minutes)')
  } catch (e: any) {
    errorMsg.value = e.message || L('验证码发送失败', 'Failed to send verification code')
    if (e.data?.retry_after) {
      startCooldown(Number(e.data.retry_after))
    }
  } finally {
    sendingCode.value = false
  }
}

async function handleRegister() {
  loading.value = true
  errorMsg.value = ''
  try {
    await api.register({
      username: form.username.trim(),
      display_name: form.display_name.trim(),
      email: form.email.trim(),
      password: form.password,
      code: form.code.trim(),
    })
    await auth.refresh()
    router.push('/')
  } catch (e: any) {
    errorMsg.value = e.message || L('注册失败', 'Sign up failed')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <main class="hl-auth-backdrop min-h-screen flex items-center justify-center px-4 py-10">
    <div class="hl-card w-full max-w-[28rem] p-7 sm:p-8 space-y-6">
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
            {{ L('注册新账号', 'Create Account') }}
          </h1>
          <p class="mt-0.5 text-[13px]" style="color: var(--hl-text-secondary);">
            {{ displaySiteTitle(auth.siteTitle) }} · {{ L('家庭成员自助注册', 'Member self-registration') }}
          </p>
        </div>
      </div>

      <!-- 管理员关闭注册时的提示 -->
      <div v-if="!auth.registrationEnabled" class="space-y-4">
        <div class="rounded-xl border border-amber-500/35 bg-amber-500/10 p-4 flex items-start gap-3 text-[13px] text-amber-200">
          <Lock class="h-4.5 w-4.5 shrink-0 mt-0.5 text-amber-300" aria-hidden="true" />
          <div>
            <p class="font-semibold">{{ L('当前已关闭用户注册', 'User registration is currently disabled') }}</p>
            <p class="mt-1 text-amber-200/80">{{ L('管理员已关闭自助注册功能，如需账号请联系家庭管理员在后台创建。', 'Self-registration is turned off by the administrator. Please contact your admin for an account.') }}</p>
          </div>
        </div>
        <RouterLink to="/login" class="hl-btn hl-btn-primary w-full py-2.5 text-sm">
          {{ L('返回登录页面', 'Go to Sign In') }}
        </RouterLink>
      </div>

      <!-- 注册表单 -->
      <template v-else>
        <div v-if="smtpUnavailable" role="alert" class="rounded-xl border border-amber-500/35 bg-amber-500/10 px-3.5 py-2.5 text-[13px] text-amber-200">
          {{ L('已开启注册邮箱验证，但管理员尚未配置可用的 SMTP 发信服务。', 'Email verification is required, but SMTP is not configured yet.') }}
        </div>

        <div v-if="statusMsg" role="status" class="rounded-xl border border-emerald-500/35 bg-emerald-500/10 px-3.5 py-2.5 text-[13px] text-emerald-200">
          {{ statusMsg }}
        </div>

        <div v-if="errorMsg" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 px-3.5 py-2.5 text-[13px] text-rose-200">
          {{ errorMsg }}
        </div>

        <form @submit.prevent="handleRegister" class="space-y-4">
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label for="reg-username" class="hl-label">{{ L('用户名 *', 'Username *') }}</label>
              <span id="reg-username-hint" class="block text-[11px] mb-1" style="color: var(--hl-text-muted);">{{ L('3~32 位字母/数字/._-', '3-32 chars: letters, digits, ._-') }}</span>
              <input
                id="reg-username"
                name="username"
                v-model="form.username"
                type="text"
                autocomplete="username"
                spellcheck="false"
                autocapitalize="none"
                autocorrect="off"
                pattern="[A-Za-z0-9._\-]{3,32}"
                enterkeyhint="next"
                required
                autofocus
                aria-describedby="reg-username-hint"
                data-error="reg-username-error"
                class="hl-input"
              />
              <span id="reg-username-error" class="mwg-field-error">{{ L('用户名需为 3~32 位字母、数字、点、下划线或短横线', 'Use 3-32 characters (letters, numbers, ., _, -)') }}</span>
            </div>

            <div>
              <label for="reg-display-name" class="hl-label">{{ L('显示名称', 'Display Name') }}</label>
              <span class="block text-[11px] mb-1" style="color: var(--hl-text-muted);">{{ L('用于门户昵称展示', 'Shown in portal') }}</span>
              <input
                id="reg-display-name"
                name="name"
                v-model="form.display_name"
                type="text"
                autocomplete="name"
                enterkeyhint="next"
                class="hl-input"
              />
            </div>
          </div>

          <div>
            <label for="reg-email" class="hl-label">
              {{ requiresEmailVerify ? L('邮箱地址 *', 'Email Address *') : L('邮箱地址（可选）', 'Email Address (optional)') }}
            </label>
            <span id="reg-email-hint" class="block text-[11px] mb-1" style="color: var(--hl-text-muted);">
              {{ requiresEmailVerify ? L('需接收 6 位验证码完成验证，格式如 you@example.com', 'Used for verification code, e.g. you@example.com') : L('绑定邮箱后可用于后续密码找回，格式如 you@example.com', 'Optional, enables email sign-in and password reset') }}
            </span>
            <input
              id="reg-email"
              name="email"
              v-model="form.email"
              type="email"
              autocomplete="email"
              spellcheck="false"
              enterkeyhint="next"
              :required="requiresEmailVerify"
              aria-describedby="reg-email-hint"
              data-error="reg-email-error"
              placeholder="you@example.com"
              class="hl-input"
            />
            <span id="reg-email-error" class="mwg-field-error">{{ L('请输入格式正确的邮箱地址，例如 you@example.com', 'Enter an email address in the format you@example.com') }}</span>
          </div>

          <div v-if="requiresEmailVerify">
            <label for="reg-code" class="hl-label">{{ L('邮箱验证码 *', 'Email Verification Code *') }}</label>
            <div class="flex items-stretch gap-2">
              <div class="flex-1 min-w-0">
                <input
                  id="reg-code"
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
                  placeholder="6 位数字"
                  data-error="reg-code-error"
                  class="hl-input font-mono tracking-[0.2em] tabular-nums"
                />
                <span id="reg-code-error" class="mwg-field-error">{{ L('请输入 6 位数字验证码', 'Please enter the 6-digit verification code') }}</span>
              </div>
              <button
                type="button"
                @click="handleSendCode"
                :disabled="sendingCode || cooldown > 0 || smtpUnavailable"
                class="hl-btn hl-btn-secondary shrink-0 px-3.5 text-xs whitespace-nowrap h-[38px]"
              >
                <MailCheck class="h-3.5 w-3.5 text-sky-300" aria-hidden="true" />
                <span v-if="cooldown > 0">{{ cooldown }}s</span>
                <span v-else>{{ sendingCode ? L('发送中...', 'Sending...') : L('发送验证码', 'Send Code') }}</span>
              </button>
            </div>
          </div>

          <div>
            <label for="reg-password" class="hl-label">{{ L('设置密码 *', 'Password *') }}</label>
            <span id="reg-password-hint" class="block text-[11px] mb-1" style="color: var(--hl-text-muted);">{{ L('至少 6 位字符，支持浏览器自动生成强密码', 'At least 6 characters; password managers supported') }}</span>
            <div class="relative">
              <input
                id="reg-password"
                name="new-password"
                v-model="form.password"
                :type="showPassword ? 'text' : 'password'"
                autocomplete="new-password"
                minlength="6"
                enterkeyhint="done"
                required
                aria-describedby="reg-password-hint"
                data-error="reg-password-error"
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
            <span id="reg-password-error" class="mwg-field-error">{{ L('密码长度至少为 6 位', 'Password must be at least 6 characters') }}</span>
          </div>

          <button type="submit" :disabled="loading || smtpUnavailable" class="hl-btn hl-btn-primary w-full py-2.5 text-sm">
            {{ loading ? L('创建账号中...', 'Creating account...') : L('创建账号', 'Create Account') }}
          </button>

          <div class="pt-1 text-center text-[13px]" style="color: var(--hl-text-secondary);">
            <span>{{ L('已有账号？', 'Already have an account?') }}</span>
            <RouterLink to="/login" class="ml-1 font-medium text-sky-400 hover:text-sky-300 transition-colors duration-150">
              {{ L('立即登录', 'Sign In') }}
            </RouterLink>
          </div>
        </form>
      </template>
    </div>
  </main>
</template>
