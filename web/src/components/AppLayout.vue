<script setup lang="ts">
import { ref, computed } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import {
  LayoutDashboard, Compass, Layers, ShieldCheck, ShieldBan, Router as RouterIcon, FileCode2,
  Users, Settings, Database, ScrollText, Activity, BarChart3, Home, LogOut, Menu, X
} from 'lucide-vue-next'
import { useAuthStore } from '@/stores/auth'
import BrandMark from '@/components/BrandMark.vue'
import LanguageToggle from '@/components/LanguageToggle.vue'
import { L, displaySiteTitle } from '@/i18n'

const auth = useAuthStore()
const route = useRoute()
const router = useRouter()
const mobileOpen = ref(false)

const navGroups = computed(() => [
  {
    title: L('概览与门户', 'Overview & Portal'),
    items: [
      { to: '/admin/dashboard', label: L('概览仪表盘', 'Dashboard'), icon: LayoutDashboard },
      { to: '/admin/default-nav', label: L('默认导航页配置', 'Default Portal'), icon: Compass },
    ],
  },
  {
    title: L('网络与编排', 'Infrastructure'),
    items: [
      { to: '/admin/services', label: L('应用与编排中心', 'Services & Proxy'), icon: Layers },
      { to: '/admin/certificates', label: L('SSL 证书与 DNS', 'SSL & DNS'), icon: ShieldCheck },
      { to: '/admin/router', label: L('路由联动与对账', 'Router & Sync'), icon: RouterIcon },
      { to: '/admin/nginx', label: L('托管 Nginx', 'Managed Nginx'), icon: FileCode2 },
    ],
  },
  {
    title: L('系统与安全', 'System'),
    items: [
      { to: '/admin/security', label: L('用户与 2FA 安全', 'Users & 2FA'), icon: Users },
      { to: '/admin/autoban', label: L('自动拉黑与防护', 'Auto-Ban & Firewall'), icon: ShieldBan },
      { to: '/admin/settings', label: L('全局系统设置', 'Settings'), icon: Settings },
      { to: '/admin/backup', label: L('数据备份与迁移', 'Backup & Restore'), icon: Database },
      { to: '/admin/access-logs', label: L('访问日志', 'Access Logs'), icon: Activity },
      { to: '/admin/log-analytics', label: L('日志分析', 'Log Analytics'), icon: BarChart3 },
      { to: '/admin/audit', label: L('安全审计日志', 'Audit Logs'), icon: ScrollText },
    ],
  },
])

const userInitial = computed(() => {
  const name = auth.user?.display_name || auth.user?.username || 'A'
  return name.trim().charAt(0).toUpperCase()
})

async function handleLogout() {
  await auth.logout()
  router.push('/login')
}
</script>

<template>
  <div class="min-h-screen bg-[#09090b] text-zinc-100 flex">
    <a href="#admin-main-content" class="skip-link">{{ L('跳至主内容', 'Skip to main content') }}</a>

    <!-- 侧边栏（桌面端） -->
    <aside class="hidden lg:flex lg:w-64 lg:flex-col lg:fixed lg:inset-y-0 border-r border-white/[0.07] bg-[#0c0c0f]">
      <div class="flex h-16 items-center gap-3 px-5 border-b border-white/[0.07]">
        <BrandMark size="md" />
        <div class="min-w-0">
          <div class="truncate text-sm font-semibold tracking-tight text-zinc-100">{{ displaySiteTitle(auth.siteTitle) }}</div>
          <div class="text-xs text-zinc-500">{{ L('基础设施控制台', 'Infrastructure Console') }}</div>
        </div>
      </div>

      <nav :aria-label="L('后台主导航', 'Admin navigation')" class="flex-1 space-y-5 px-3 py-4 overflow-y-auto">
        <div v-for="grp in navGroups" :key="grp.title" class="space-y-1">
          <div class="px-3 pb-1 text-xs font-medium text-zinc-500">{{ grp.title }}</div>
          <RouterLink
            v-for="item in grp.items"
            :key="item.to"
            :to="item.to"
            :aria-current="route.path === item.to ? 'page' : undefined"
            :class="[
              'relative flex items-center gap-3 rounded-xl px-3 py-2 text-[13px] font-medium transition-[background-color,color] duration-150',
              route.path === item.to
                ? 'bg-sky-400/12 text-sky-300 before:absolute before:left-0 before:top-1.5 before:bottom-1.5 before:w-[3px] before:rounded-r before:bg-sky-400'
                : 'text-zinc-400 hover:bg-white/[0.04] hover:text-zinc-100'
            ]"
          >
            <component :is="item.icon" class="h-4 w-4 shrink-0" aria-hidden="true" />
            <span class="truncate">{{ item.label }}</span>
          </RouterLink>
        </div>
      </nav>

      <div class="border-t border-white/[0.07] p-3 space-y-2.5">
        <div class="flex items-center gap-2">
          <RouterLink
            to="/"
            class="flex-1 flex items-center gap-2.5 rounded-xl border border-white/[0.07] bg-white/[0.03] px-3 py-2 text-[13px] font-medium text-zinc-300 hover:bg-white/[0.07] hover:text-white transition-[background-color,color] duration-150 min-w-0"
          >
            <Home class="h-4 w-4 shrink-0 text-sky-400" aria-hidden="true" />
            <span class="truncate">{{ L('返回引导页', 'Back to Portal') }}</span>
          </RouterLink>
          <LanguageToggle compact />
        </div>

        <div class="flex items-center justify-between gap-2 rounded-xl border border-white/[0.06] bg-white/[0.025] px-3 py-2.5">
          <div class="flex items-center gap-2.5 min-w-0">
            <div class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-sky-500/15 border border-sky-400/20 text-xs font-semibold text-sky-300">
              {{ userInitial }}
            </div>
            <div class="min-w-0">
              <div class="truncate text-[13px] font-medium text-zinc-100">{{ auth.user?.display_name || auth.user?.username }}</div>
              <div class="flex items-center gap-1.5 text-xs text-zinc-400">
                <span :class="['h-1.5 w-1.5 rounded-full', auth.user?.totp_enabled ? 'bg-emerald-400' : 'bg-amber-400']" aria-hidden="true" />
                <span>{{ auth.user?.totp_enabled ? L('2FA 已启用', '2FA Enabled') : L('未启用 2FA', '2FA Off') }}</span>
              </div>
            </div>
          </div>
          <button
            type="button"
            @click="handleLogout"
            class="rounded-lg p-1.5 text-zinc-400 hover:bg-rose-500/15 hover:text-rose-300 transition-[background-color,color] duration-150 cursor-pointer"
            :aria-label="L('退出登录', 'Sign out')"
            :title="L('退出登录', 'Sign out')"
          >
            <LogOut class="h-4 w-4" aria-hidden="true" />
          </button>
        </div>
      </div>
    </aside>

    <!-- 右侧主内容区 -->
    <div class="flex-1 lg:pl-64 flex flex-col min-w-0">
      <header class="sticky top-0 z-30 flex h-14 items-center justify-between border-b border-white/[0.07] bg-[#09090b]/85 px-4 backdrop-blur-xl lg:hidden">
        <div class="flex items-center gap-2.5 min-w-0">
          <BrandMark size="sm" />
          <span class="font-semibold text-sm truncate text-zinc-100">{{ displaySiteTitle(auth.siteTitle) }}</span>
        </div>
        <div class="flex items-center gap-2">
          <LanguageToggle compact />
          <button
            type="button"
            :aria-expanded="mobileOpen"
            :aria-label="mobileOpen ? L('关闭导航菜单', 'Close navigation menu') : L('打开导航菜单', 'Open navigation menu')"
            @click="mobileOpen = !mobileOpen"
            class="rounded-xl border border-white/10 bg-white/[0.04] p-2 text-zinc-200 hover:bg-white/[0.08]"
          >
            <X v-if="mobileOpen" class="h-4.5 w-4.5" aria-hidden="true" />
            <Menu v-else class="h-4.5 w-4.5" aria-hidden="true" />
          </button>
        </div>
      </header>

      <nav v-if="mobileOpen" :aria-label="L('移动端后台导航', 'Mobile admin navigation')" class="lg:hidden border-b border-white/[0.07] bg-[#0e0e12] p-3 space-y-3">
        <div v-for="grp in navGroups" :key="grp.title" class="space-y-1">
          <div class="px-3 text-xs font-medium text-zinc-500">{{ grp.title }}</div>
          <RouterLink
            v-for="item in grp.items"
            :key="item.to"
            :to="item.to"
            :aria-current="route.path === item.to ? 'page' : undefined"
            @click="mobileOpen = false"
            :class="[
              'flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium',
              route.path === item.to ? 'bg-sky-400/15 text-sky-300' : 'text-zinc-200 hover:bg-white/[0.05]'
            ]"
          >
            <component :is="item.icon" class="h-4 w-4" aria-hidden="true" />
            <span>{{ item.label }}</span>
          </RouterLink>
        </div>
        <div class="border-t border-white/[0.07] pt-2 flex items-center justify-between gap-2">
          <RouterLink to="/" @click="mobileOpen = false" class="flex items-center gap-2.5 rounded-xl px-3 py-2 text-sm text-sky-400 hover:bg-white/[0.05]">
            <Home class="h-4 w-4" aria-hidden="true" />
            <span>{{ L('返回家庭引导页', 'Back to Portal') }}</span>
          </RouterLink>
          <button type="button" @click="handleLogout" class="hl-btn hl-btn-danger">
            <LogOut class="h-4 w-4" aria-hidden="true" />
            <span>{{ L('退出', 'Sign out') }}</span>
          </button>
        </div>
      </nav>

      <main id="admin-main-content" tabindex="-1" class="flex-1 p-4 sm:p-6 lg:p-8 max-w-7xl w-full mx-auto focus:outline-none">
        <RouterView />
      </main>
    </div>
  </div>
</template>
