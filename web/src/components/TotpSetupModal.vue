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
      <ShieldCheck class="h-5 w-5 text-sky-400" aria-hidden="true" />
    </template>

    <div class="p-6">
      <div v-if="errorMsg" role="alert" class="mb-4 rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-200">
        {{ errorMsg }}
      </div>

      <div v-if="step === 'scan'" class="space-y-4">
        <p class="text-xs text-slate-400">{{ L('请使用 Google Authenticator、1Password 或 Bitwarden 扫描下方二维码，或手动输入密钥。', 'Scan the QR code below with Google Authenticator, 1Password, or Bitwarden, or enter the setup key manually.') }}</p>
        <div class="flex justify-center rounded-2xl bg-white p-4">
          <img v-if="qrDataUrl" :src="qrDataUrl" alt="2FA QR Code" class="h-44 w-44" />
        </div>
        <div class="rounded-xl bg-slate-950 p-3 text-center">
          <div class="text-[11px] text-slate-400 mb-1">{{ L('手动密钥', 'Manual Key') }}</div>
          <code class="text-xs font-mono text-sky-300 break-all">{{ secret }}</code>
        </div>
        <form @submit.prevent="confirmBind" class="space-y-3">
          <div>
            <label for="totp-activate-code" class="block text-xs text-slate-300 mb-1">{{ L('输入 6 位动态验证码完成激活', 'Enter 6-digit verification code to activate') }}</label>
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
              class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-center text-lg font-mono tracking-widest text-white focus:border-sky-500 focus:outline-none"
              placeholder="000000"
            />
          </div>
          <button type="submit" :disabled="loading" class="w-full rounded-xl bg-sky-500 py-2.5 text-sm font-medium text-white hover:bg-sky-400 disabled:opacity-50">
            {{ loading ? L('验证中...', 'Verifying...') : L('确认启用 2FA', 'Confirm & Enable 2FA') }}
          </button>
        </form>
      </div>

      <div v-else class="space-y-4">
        <div class="rounded-xl border border-amber-500/30 bg-amber-500/10 p-3 text-xs text-amber-200">
          {{ L('请立即妥善保存以下一次性恢复码（仅展示这一次）。当手机丢失时可使用恢复码登录并重置 2FA。', 'Save these one-time recovery codes now (shown only once). You can use them to sign in and reset 2FA if you lose your device.') }}
        </div>
        <div class="grid grid-cols-2 gap-2 rounded-xl bg-slate-950 p-3 font-mono text-xs text-emerald-300">
          <div v-for="rc in recoveryCodes" :key="rc" class="text-center py-1">{{ rc }}</div>
        </div>
        <div class="flex gap-2">
          <button type="button" @click="copyAllRecovery" class="flex-1 inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-700 py-2 text-xs text-slate-200 hover:bg-slate-800">
            <Check v-if="copied" class="h-3.5 w-3.5 text-emerald-400" aria-hidden="true" />
            <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ copied ? L('已复制', 'Copied') : L('复制全部恢复码', 'Copy All Recovery Codes') }}</span>
          </button>
          <button type="button" @click="emit('close')" class="flex-1 rounded-xl bg-sky-500 py-2 text-xs font-medium text-white hover:bg-sky-400">{{ L('我已保存', 'I Saved Them') }}</button>
        </div>
      </div>
    </div>
  </BaseDialog>
</template>
