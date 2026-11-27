<script setup lang="ts">
import { ref, computed } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import {
  LayoutDashboard, Layers, ShieldCheck, Router as RouterIcon, FileCode2,
  Users, Settings, Database, ScrollText, Home, LogOut, Menu, X
} from 'lucide-vue-next'
import { useAuthStore } from '@/stores/auth'
import LanguageToggle from '@/components/LanguageToggle.vue'
import { L, displaySiteTitle } from '@/i18n'

const auth = useAuthStore()
const route = useRoute()
const router = useRouter()
const mobileOpen = ref(false)

const navItems = computed(() => [
  { to: '/admin/dashboard', label: L('概览仪表盘', 'Dashboard'), icon: LayoutDashboard },
  { to: '/admin/services', label: L('应用与编排中心', 'Services & Proxy'), icon: Layers },
  { to: '/admin/certificates', label: L('SSL 证书与 DNS', 'SSL & DNS'), icon: ShieldCheck },
  { to: '/admin/router', label: L('路由联动与对账', 'Router & Sync'), icon: RouterIcon },
  { to: '/admin/nginx', label: L('托管 Nginx', 'Managed Nginx'), icon: FileCode2 },
  { to: '/admin/security', label: L('用户与 2FA 安全', 'Users & 2FA'), icon: Users },
  { to: '/admin/settings', label: L('全局系统设置', 'Settings'), icon: Settings },
  { to: '/admin/backup', label: L('数据备份与迁移', 'Backup & Restore'), icon: Database },
  { to: '/admin/audit', label: L('安全审计日志', 'Audit Logs'), icon: ScrollText },
])

async function handleLogout() {
  await auth.logout()
  router.push('/login')
}
</script>

<template>
  <div class="min-h-screen bg-slate-950 text-slate-100 flex">
    <a href="#admin-main-content" class="skip-link">{{ L('跳至主内容', 'Skip to main content') }}</a>

    <!-- 侧边栏（桌面端） -->
    <aside class="hidden lg:flex lg:w-64 lg:flex-col lg:fixed lg:inset-y-0 border-r border-slate-800/80 bg-slate-900/60 backdrop-blur">
      <div class="flex h-16 items-center gap-3 px-5 border-b border-slate-800/80">
        <div class="flex h-9 w-9 items-center justify-center rounded-xl bg-sky-500/20 text-sky-400 font-bold">HL</div>
        <div class="min-w-0">
          <div class="truncate text-sm font-semibold">{{ displaySiteTitle(auth.siteTitle) }}</div>
          <div class="text-[11px] text-slate-400">{{ L('基础设施控制面', 'Infrastructure Console') }}</div>
        </div>
      </div>

      <nav :aria-label="L('后台主导航', 'Admin navigation')" class="flex-1 space-y-1 p-3 overflow-y-auto">
        <RouterLink
          v-for="item in navItems"
          :key="item.to"
          :to="item.to"
          :aria-current="route.path === item.to ? 'page' : undefined"
          :class="[
            'flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium transition',
            route.path === item.to
              ? 'bg-sky-500/15 text-sky-300 border border-sky-500/30'
              : 'text-slate-400 hover:bg-slate-800/70 hover:text-slate-100 border border-transparent'
          ]"
        >
          <component :is="item.icon" class="h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{{ item.label }}</span>
        </RouterLink>
      </nav>

      <div class="border-t border-slate-800/80 p-3 space-y-2">
        <div class="flex items-center gap-2">
          <RouterLink
            to="/"
            class="flex-1 flex items-center gap-2.5 rounded-xl px-3 py-2 text-sm text-slate-300 hover:bg-slate-800/70 transition min-w-0"
          >
            <Home class="h-4 w-4 shrink-0 text-sky-400" aria-hidden="true" />
            <span class="truncate">{{ L('返回家庭引导页', 'Back to Portal') }}</span>
          </RouterLink>
          <LanguageToggle compact />
        </div>
        <div class="flex items-center justify-between rounded-xl bg-slate-800/50 px-3 py-2">
          <div class="min-w-0">
            <div class="truncate text-xs font-medium text-slate-200">{{ auth.user?.display_name || auth.user?.username }}</div>
            <div class="text-[11px] text-slate-400">{{ auth.user?.totp_enabled ? L('2FA 已开启', '2FA Enabled') : L('未启用 2FA', '2FA Disabled') }}</div>
          </div>
          <button
            type="button"
            @click="handleLogout"
            class="rounded-lg p-1.5 text-slate-400 hover:bg-slate-700 hover:text-rose-300 transition"
            :aria-label="L('退出登录', 'Sign out')"
            :title="L('退出登录', 'Sign out')"
          >
            <LogOut class="h-4 w-4" aria-hidden="true" />
          </button>
        </div>
      </div>
    </aside>

    <!-- 移动端顶栏 -->
    <div class="flex-1 lg:pl-64 flex flex-col min-w-0">
      <header class="sticky top-0 z-30 flex h-14 items-center justify-between border-b border-slate-800/80 bg-slate-950/90 px-4 backdrop-blur lg:hidden">
        <span class="font-semibold text-sm truncate">{{ displaySiteTitle(auth.siteTitle) }} · {{ L('管理后台', 'Admin') }}</span>
        <div class="flex items-center gap-2">
          <LanguageToggle compact />
          <button
            type="button"
            :aria-expanded="mobileOpen"
            :aria-label="mobileOpen ? L('关闭导航菜单', 'Close navigation menu') : L('打开导航菜单', 'Open navigation menu')"
            @click="mobileOpen = !mobileOpen"
            class="rounded-lg p-2 text-slate-300 hover:bg-slate-800"
          >
            <X v-if="mobileOpen" class="h-5 w-5" aria-hidden="true" />
            <Menu v-else class="h-5 w-5" aria-hidden="true" />
          </button>
        </div>
      </header>

      <nav v-if="mobileOpen" :aria-label="L('移动端后台导航', 'Mobile admin navigation')" class="lg:hidden border-b border-slate-800 bg-slate-900 p-3 space-y-1">
        <RouterLink
          v-for="item in navItems"
          :key="item.to"
          :to="item.to"
          :aria-current="route.path === item.to ? 'page' : undefined"
          @click="mobileOpen = false"
          class="flex items-center gap-3 rounded-lg px-3 py-2 text-sm text-slate-200 hover:bg-slate-800"
        >
          <component :is="item.icon" class="h-4 w-4" aria-hidden="true" />
          <span>{{ item.label }}</span>
        </RouterLink>
        <RouterLink to="/" @click="mobileOpen = false" class="flex items-center gap-3 rounded-lg px-3 py-2 text-sm text-sky-400 hover:bg-slate-800">
          <Home class="h-4 w-4" aria-hidden="true" />
          <span>{{ L('返回家庭引导页', 'Back to Portal') }}</span>
        </RouterLink>
      </nav>

      <main id="admin-main-content" tabindex="-1" class="flex-1 p-4 sm:p-6 lg:p-8 max-w-7xl w-full mx-auto focus:outline-none">
        <RouterView />
      </main>
    </div>
  </div>
</template>
