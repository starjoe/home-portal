import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { api, type User } from '@/api/client'

export const useAuthStore = defineStore('auth', () => {
  const loaded = ref(false)
  const initialized = ref(true)
  const authenticated = ref(false)
  const pending2FA = ref(false)
  const user = ref<User | null>(null)
  const siteTitle = ref('家庭网络门户')
  const isLAN = ref(true)
  const adminLanOnly = ref(true)
  const adminAllowed = ref(true)
  const registrationEnabled = ref(false)
  const registrationRequireEmailVerify = ref(false)
  const emailVerificationEnabled = ref(false)
  const passwordResetEnabled = ref(false)

  const isAdmin = computed(() => authenticated.value && user.value?.role === 'admin')
  const canAccessAdmin = computed(() => isAdmin.value && adminAllowed.value)

  async function refresh() {
    const status = await api.authStatus()
    initialized.value = status.initialized
    authenticated.value = status.authenticated
    pending2FA.value = status.pending_2fa
    user.value = status.user
    siteTitle.value = status.site_title || '家庭网络门户'
    isLAN.value = status.is_lan
    adminLanOnly.value = status.admin_lan_only ?? true
    adminAllowed.value = status.admin_allowed ?? (!adminLanOnly.value || status.is_lan)
    registrationEnabled.value = status.registration_enabled ?? false
    registrationRequireEmailVerify.value = status.registration_require_email_verify ?? false
    emailVerificationEnabled.value = status.email_verification_enabled ?? false
    passwordResetEnabled.value = status.password_reset_enabled ?? false
    loaded.value = true
    return status
  }

  async function logout() {
    await api.logout()
    authenticated.value = false
    pending2FA.value = false
    user.value = null
  }

  return {
    loaded,
    initialized,
    authenticated,
    pending2FA,
    user,
    siteTitle,
    isLAN,
    adminLanOnly,
    adminAllowed,
    registrationEnabled,
    registrationRequireEmailVerify,
    emailVerificationEnabled,
    passwordResetEnabled,
    isAdmin,
    canAccessAdmin,
    refresh,
    logout,
  }
})
