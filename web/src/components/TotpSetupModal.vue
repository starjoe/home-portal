<script setup lang="ts">
import { ref, watch } from 'vue'
import QRCode from 'qrcode'
import { ShieldCheck, Copy, Check } from 'lucide-vue-next'
import { api } from '@/api/client'
import BaseDialog from '@/components/BaseDialog.vue'
import { L } from '@/i18n'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'enabled'): void
}>()

const step = ref<'scan' | 'recovery'>('scan')
const secret = ref('')
const qrDataUrl = ref('')
const code = ref('')
const recoveryCodes = ref<string[]>([])
const errorMsg = ref('')
const loading = ref(false)
const copied = ref(false)

watch(
  () => props.open,
  async (val) => {
    if (!val) return
    step.value = 'scan'
    code.value = ''
    errorMsg.value = ''
    recoveryCodes.value = []
    loading.value = true
    try {
      const res = await api.setup2FA()
      secret.value = res.secret
      qrDataUrl.value = await QRCode.toDataURL(res.otpauth_url, { width: 200, margin: 1 })
    } catch (e: any) {
      errorMsg.value = e.message || L('初始化 2FA 失败', 'Failed to initialize 2FA')
    } finally {
      loading.value = false
    }
  }
)

async function confirmBind() {
  errorMsg.value = ''
  loading.value = true
  try {
    const res = await api.confirm2FA(code.value)
    recoveryCodes.value = res.recovery_codes
    step.value = 'recovery'
    emit('enabled')
  } catch (e: any) {
    errorMsg.value = e.message || L('验证失败', 'Verification failed')
  } finally {
    loading.value = false
  }
}

async function copyAllRecovery() {
  await navigator.clipboard.writeText(recoveryCodes.value.join('\n'))
  copied.value = true
  setTimeout(() => (copied.value = false), 1500)
}
</script>

<template>
  <BaseDialog :open="open" :title="L('绑定双因素认证 (TOTP 2FA)', 'Enable Two-Factor Authentication (TOTP 2FA)')" max-width-class="max-w-md" @close="emit('close')">
    <template #icon>
      <div class="flex h-9 w-9 items-center justify-center rounded-xl border border-sky-400/25 bg-sky-400/12 text-sky-300">
        <ShieldCheck class="h-4.5 w-4.5" aria-hidden="true" />
      </div>
    </template>

    <div class="p-6">
      <div v-if="errorMsg" role="alert" class="mb-4 rounded-xl border border-rose-500/35 bg-rose-500/10 p-3 text-[13px] text-rose-200">
        {{ errorMsg }}
      </div>

      <div v-if="step === 'scan'" class="space-y-4">
        <p class="text-[13px] text-zinc-400">{{ L('请使用 Google Authenticator、1Password 或 Bitwarden 扫描下方二维码，或手动输入密钥。', 'Scan the QR code below with Google Authenticator, 1Password, or Bitwarden, or enter the setup key manually.') }}</p>
        <div class="flex justify-center rounded-2xl bg-white p-4 shadow-inner">
          <img v-if="qrDataUrl" :src="qrDataUrl" alt="2FA QR Code" class="h-44 w-44" />
        </div>
        <div class="hl-card-subtle p-3.5 text-center">
          <div class="text-xs text-zinc-400 mb-1">{{ L('手动密钥', 'Manual Key') }}</div>
          <code class="text-[13px] font-mono text-sky-300 break-all">{{ secret }}</code>
        </div>
        <form @submit.prevent="confirmBind" class="space-y-3.5">
          <div>
            <label for="totp-activate-code" class="hl-label">{{ L('输入 6 位动态验证码完成激活', 'Enter 6-digit verification code to activate') }}</label>
            <input
              id="totp-activate-code"
              name="one-time-code"
              v-model="code"
              type="text"
              autocomplete="one-time-code"
              inputmode="numeric"
              maxlength="6"
              enterkeyhint="done"
              required
              autofocus
              class="hl-input text-center text-lg font-mono tracking-[0.25em] tabular-nums"
              placeholder="000000"
            />
          </div>
          <button type="submit" :disabled="loading" class="hl-btn hl-btn-primary w-full py-2.5 text-sm">
            {{ loading ? L('验证中...', 'Verifying...') : L('确认启用 2FA', 'Confirm & Enable 2FA') }}
          </button>
        </form>
      </div>

      <div v-else class="space-y-4">
        <div class="rounded-xl border border-amber-500/30 bg-amber-500/10 p-3.5 text-[13px] text-amber-200">
          {{ L('请立即妥善保存以下一次性恢复码（仅展示这一次）。当手机丢失时可使用恢复码登录并重置 2FA。', 'Save these one-time recovery codes now (shown only once). You can use them to sign in and reset 2FA if you lose your device.') }}
        </div>
        <div class="grid grid-cols-2 gap-2 rounded-xl border border-white/[0.08] bg-[#08080b] p-3.5 font-mono text-[13px] tabular-nums text-emerald-300">
          <div v-for="rc in recoveryCodes" :key="rc" class="text-center py-1">{{ rc }}</div>
        </div>
        <div class="flex gap-2.5">
          <button type="button" @click="copyAllRecovery" class="hl-btn hl-btn-secondary flex-1">
            <Check v-if="copied" class="h-4 w-4 text-emerald-400" aria-hidden="true" />
            <Copy v-else class="h-4 w-4" aria-hidden="true" />
            <span>{{ copied ? L('已复制', 'Copied') : L('复制全部恢复码', 'Copy All Recovery Codes') }}</span>
          </button>
          <button type="button" @click="emit('close')" class="hl-btn hl-btn-primary flex-1">{{ L('我已保存', 'I Saved Them') }}</button>
        </div>
      </div>
    </div>
  </BaseDialog>
</template>
