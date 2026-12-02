import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'portal', component: () => import('@/views/PortalView.vue') },
    { path: '/setup', name: 'setup', component: () => import('@/views/SetupView.vue') },
    { path: '/login', name: 'login', component: () => import('@/views/LoginView.vue') },
    { path: '/register', name: 'register', component: () => import('@/views/RegisterView.vue') },
    { path: '/forgot-password', name: 'forgot-password', component: () => import('@/views/ForgotPasswordView.vue') },
    {
      path: '/admin',
      component: () => import('@/components/AppLayout.vue'),
      meta: { requiresAdmin: true },
      children: [
        { path: '', redirect: '/admin/dashboard' },
        { path: 'dashboard', name: 'admin-dashboard', component: () => import('@/views/admin/DashboardView.vue') },
        { path: 'default-nav', name: 'admin-default-nav', component: () => import('@/views/admin/DefaultPortalView.vue') },
        { path: 'services', name: 'admin-services', component: () => import('@/views/admin/ServicesView.vue') },
        { path: 'certificates', name: 'admin-certs', component: () => import('@/views/admin/CertificatesView.vue') },
        { path: 'router', name: 'admin-router', component: () => import('@/views/admin/RouterView.vue') },
        { path: 'nginx', name: 'admin-nginx', component: () => import('@/views/admin/NginxView.vue') },
        { path: 'security', name: 'admin-security', component: () => import('@/views/admin/UsersSecurityView.vue') },
        { path: 'autoban', name: 'admin-autoban', component: () => import('@/views/admin/AutoBanView.vue') },
        { path: 'settings', name: 'admin-settings', component: () => import('@/views/admin/SettingsView.vue') },
        { path: 'backup', name: 'admin-backup', component: () => import('@/views/admin/BackupView.vue') },
        { path: 'access-logs', name: 'admin-access-logs', component: () => import('@/views/admin/AccessLogsView.vue') },
        { path: 'log-analytics', name: 'admin-log-analytics', component: () => import('@/views/admin/LogAnalyticsView.vue') },
        { path: 'audit', name: 'admin-audit', component: () => import('@/views/admin/AuditLogsView.vue') },
      ],
    },
  ],
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  if (!auth.loaded) {
    try {
      await auth.refresh()
    } catch {
      // ignore network boot error
    }
  }

  if (!auth.initialized && to.name !== 'setup') {
    if (auth.adminAllowed) {
      return { name: 'setup' }
    }
    if (to.name !== 'portal') {
      return { name: 'portal' }
    }
  }
  if (to.name === 'setup' && !auth.adminAllowed) {
    return { name: 'portal' }
  }
  if (auth.initialized && to.name === 'setup') {
    return { name: 'portal' }
  }
  if (auth.authenticated && (to.name === 'register' || to.name === 'forgot-password')) {
    return { name: 'portal' }
  }

  if (to.matched.some((r) => r.meta.requiresAdmin)) {
    if (!auth.adminAllowed) {
      return { name: 'portal' }
    }
    if (!auth.authenticated) {
      return { name: 'login', query: { redirect: to.fullPath } }
    }
    if (!auth.isAdmin) {
      return { name: 'portal' }
    }
  }
  return true
})

export default router
