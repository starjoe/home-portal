<script setup lang="ts">
import { watchEffect } from 'vue'
import { RouterView } from 'vue-router'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import { useAuthStore } from '@/stores/auth'
import { displaySiteTitle, isEn } from '@/i18n'

const auth = useAuthStore()

watchEffect(() => {
  if (typeof document === 'undefined') return
  const title = displaySiteTitle(auth.siteTitle)
  document.title = title === 'HomeLab Portal' ? title : `${title} · ${isEn.value ? 'HomeLab Portal' : 'HomeLab Portal'}`
})
</script>

<template>
  <RouterView />
  <ConfirmDialog />
</template>
