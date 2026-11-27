<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ShieldCheck, UserPlus, Trash2, KeyRound, Lock } from 'lucide-vue-next'
import { api, type User } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import TotpSetupModal from '@/components/TotpSetupModal.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import { confirmAction } from '@/composables/useConfirm'
import { L } from '@/i18n'

const auth = useAuthStore()
const users = ref<User[]>([])
const totpModalOpen = ref(false)
const createModalOpen = ref(false)
const pwdModalOpen = ref(false)
const disable2FAModalOpen = ref(false)
const disablePwd = ref('')
const msg = ref('')
const errMsg = ref('')
const modalErr = ref('')

const newUser = reactive({
  username: '',
  display_name: '',
  password: '',
  role: 'member',
  enabled: true,
})

const pwdForm = reactive({ old_password: '', new_password: '' })

async function loadUsers() {
  const res = await api.listUsers()
  users.value = res.users || []
}

function openCreateModal() {
  modalErr.value = ''
  newUser.username = ''
  newUser.display_name = ''
  newUser.password = ''
  newUser.role = 'member'
  newUser.enabled = true
  createModalOpen.value = true
}

function openPwdModal() {
  modalErr.value = ''
  pwdForm.old_password = ''
  pwdForm.new_password = ''
  pwdModalOpen.value = true
}

function openDisable2FAModal() {
  modalErr.value = ''
  disablePwd.value = ''
  disable2FAModalOpen.value = true
}

async function handleCreateUser() {
  modalErr.value = ''
  errMsg.value = ''
  msg.value = ''
  try {
    await api.createUser(newUser)
    msg.value = L(`用户「${newUser.username}」已创建`, `User "${newUser.username}" created`)
    createModalOpen.value = false
    await loadUsers()
  } catch (e: any) {
    modalErr.value = e.message
  }
}

async function toggleUser(u: User) {
  await api.updateUser(u.id, { display_name: u.display_name, role: u.role, enabled: !u.enabled })
  await loadUsers()
}

async function deleteUser(u: User) {
  const ok = await confirmAction({
    title: L('删除用户账号', 'Delete User Account'),
    message: L(`确认删除用户「${u.username}」？删除后该账号将无法登录引导页或管理后台。`, `Delete user "${u.username}"? They will no longer be able to sign in.`),
    confirmText: L('确认删除', 'Delete'),
    danger: true,
  })
  if (!ok) return
  try {
    await api.deleteUser(u.id)
    await loadUsers()
  } catch (e: any) {
    errMsg.value = e.message
  }
}

async function changeMyPwd() {
  modalErr.value = ''
  errMsg.value = ''
  msg.value = ''
  try {
    await api.changePassword(pwdForm.old_password, pwdForm.new_password)
    pwdModalOpen.value = false
    msg.value = L('登录密码已更新', 'Password updated')
  } catch (e: any) {
    modalErr.value = e.message
  }
}

async function disable2FA() {
  modalErr.value = ''
  errMsg.value = ''
  try {
    await api.disable2FA(disablePwd.value)
    disable2FAModalOpen.value = false
    await auth.refresh()
    await loadUsers()
    msg.value = L('已关闭当前账号的 2FA', 'Two-factor authentication disabled for current account')
  } catch (e: any) {
    modalErr.value = e.message
  }
}

onMounted(loadUsers)
</script>

<template>
  <div class="space-y-6">
    <!-- 顶部栏 -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-bold text-white">{{ L('用户权限与双因素认证 (2FA)', 'Users & Two-Factor Authentication (2FA)') }}</h1>
        <p class="mt-1 text-xs text-slate-400">{{ L('管理家庭成员与管理员账号，建议所有管理员开启 TOTP 二次验证', 'Manage member and admin accounts; TOTP 2FA is recommended for all admins') }}</p>
      </div>
      <button type="button" @click="openCreateModal" class="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-white hover:bg-sky-400 transition">
        <UserPlus class="h-4 w-4" aria-hidden="true" />
        <span>{{ L('新增成员 / 管理员', 'Add User') }}</span>
      </button>
    </div>

    <div v-if="errMsg" role="alert" class="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-xs text-rose-200">{{ errMsg }}</div>
    <div v-if="msg" role="status" class="rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-xs text-emerald-200">{{ msg }}</div>

    <!-- 当前账号安全状态横条 -->
    <div class="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-slate-800 bg-slate-900/70 p-5">
      <div class="flex items-center gap-3.5">
        <div class="flex h-11 w-11 items-center justify-center rounded-2xl bg-sky-500/15 text-sky-400 border border-sky-500/20">
          <ShieldCheck class="h-5 w-5" aria-hidden="true" />
        </div>
        <div>
          <div class="flex items-center gap-2">
            <span class="text-sm font-semibold text-white">{{ L('当前账号：', 'Signed in as: ') }}{{ auth.user?.display_name || auth.user?.username }}</span>
            <span class="rounded bg-slate-800 px-2 py-0.5 text-[11px] font-mono text-slate-300">@{{ auth.user?.username }}</span>
            <span :class="['rounded-full px-2.5 py-0.5 text-[11px] font-medium', auth.user?.totp_enabled ? 'bg-emerald-500/15 text-emerald-300 border border-emerald-500/30' : 'bg-amber-500/15 text-amber-300 border border-amber-500/30']">
              {{ auth.user?.totp_enabled ? L('2FA 已启用', '2FA Enabled') : L('2FA 未开启', '2FA Disabled') }}
            </span>
          </div>
          <p class="mt-1 text-xs text-slate-400">{{ L('保护路由器与反向代理控制权限，建议开启基于 TOTP 验证器的动态口令保护', 'Protect router and reverse proxy controls with TOTP authenticator codes') }}</p>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2.5">
        <button type="button" @click="openPwdModal" class="inline-flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-800/80 px-3.5 py-2 text-xs text-slate-200 hover:bg-slate-700 transition">
          <KeyRound class="h-3.5 w-3.5 text-sky-300" aria-hidden="true" />
          <span>{{ L('修改密码', 'Change Password') }}</span>
        </button>
        <button v-if="!auth.user?.totp_enabled" type="button" @click="totpModalOpen = true" class="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-medium text-white hover:bg-sky-400 transition">
          <Lock class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ L('绑定 TOTP 验证器', 'Enable TOTP 2FA') }}</span>
        </button>
        <button v-else type="button" @click="openDisable2FAModal" class="inline-flex items-center gap-1.5 rounded-xl border border-rose-500/40 bg-rose-500/10 px-3.5 py-2 text-xs text-rose-300 hover:bg-rose-500/20 transition">
          <span>{{ L('关闭 2FA', 'Disable 2FA') }}</span>
        </button>
      </div>
    </div>

    <!-- 用户列表 -->
    <div class="rounded-2xl border border-slate-800 bg-slate-900/70 overflow-hidden">
      <div class="border-b border-slate-800 px-4 py-3 text-sm font-semibold text-white">{{ L('账号列表', 'Accounts') }} ({{ users.length }})</div>
      <div tabindex="0" role="region" :aria-label="L('系统用户账号列表', 'User accounts list')" class="mwg-table-wrap">
        <table class="w-full text-left text-xs">
          <thead class="border-b border-slate-800 text-slate-400 whitespace-nowrap">
            <tr>
              <th scope="col" class="px-4 py-3">{{ L('用户名', 'Username') }}</th>
              <th scope="col" class="px-4 py-3">{{ L('显示名称', 'Display Name') }}</th>
              <th scope="col" class="px-4 py-3">{{ L('角色', 'Role') }}</th>
              <th scope="col" class="px-4 py-3">{{ L('2FA 状态', '2FA Status') }}</th>
              <th scope="col" class="px-4 py-3">{{ L('账号状态', 'Status') }}</th>
              <th scope="col" class="px-4 py-3 text-right">{{ L('操作', 'Actions') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-800/80">
            <tr v-for="u in users" :key="u.id" class="hover:bg-slate-800/35">
              <td class="px-4 py-3 font-medium text-white whitespace-nowrap">{{ u.username }}</td>
              <td class="px-4 py-3 text-slate-300 whitespace-nowrap">{{ u.display_name }}</td>
              <td class="px-4 py-3 whitespace-nowrap">
                <span :class="['rounded-full border px-2 py-0.5 text-[11px]', u.role === 'admin' ? 'border-sky-500/30 bg-sky-500/15 text-sky-300' : 'border-slate-700 bg-slate-800 text-slate-300']">
                  {{ u.role === 'admin' ? L('管理员', 'Admin') : L('家庭成员', 'Member') }}
                </span>
              </td>
              <td class="px-4 py-3 whitespace-nowrap">
                <span :class="u.totp_enabled ? 'text-emerald-300' : 'text-slate-400'">{{ u.totp_enabled ? L('已开启', 'Enabled') : L('未开启', 'Disabled') }}</span>
              </td>
              <td class="px-4 py-3 whitespace-nowrap">
                <span :class="u.enabled ? 'text-emerald-300' : 'text-rose-300'">{{ u.enabled ? L('正常', 'Active') : L('已禁用', 'Disabled') }}</span>
              </td>
              <td class="px-4 py-3 text-right whitespace-nowrap space-x-2">
                <span v-if="u.id === auth.user?.id" class="text-[11px] text-slate-500">{{ L('当前登录', 'Current') }}</span>
                <template v-else>
                  <button type="button" @click="toggleUser(u)" class="rounded-lg bg-slate-800 px-2.5 py-1 text-slate-200 hover:bg-slate-700">
                    {{ u.enabled ? L('禁用', 'Disable') : L('启用', 'Enable') }}
                  </button>
                  <button type="button" @click="deleteUser(u)" class="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-rose-400" :aria-label="L(`删除用户 ${u.username}`, `Delete user ${u.username}`)" :title="L('删除用户', 'Delete user')">
                    <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
                  </button>
                </template>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- 原生弹窗：新增用户 -->
    <BaseDialog :open="createModalOpen" :title="L('新增家庭成员 / 管理员', 'Add Member / Admin')" max-width-class="max-w-md" @close="createModalOpen = false">
      <template #icon>
        <UserPlus class="h-4 w-4 text-sky-400" aria-hidden="true" />
      </template>

      <form @submit.prevent="handleCreateUser" autocomplete="off" class="p-6 space-y-4">
        <div v-if="modalErr" role="alert" class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-200">{{ modalErr }}</div>

        <div>
          <label for="new-user-name" class="block text-xs text-slate-300 mb-1">{{ L('用户名 *', 'Username *') }}</label>
          <input id="new-user-name" v-model="newUser.username" name="new_member_username" autocomplete="off" spellcheck="false" autocapitalize="none" required autofocus :placeholder="L('输入新账号用户名', 'Enter username')" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" />
        </div>
        <div>
          <label for="new-user-display" class="block text-xs text-slate-300 mb-1">{{ L('显示名称', 'Display Name') }}</label>
          <input id="new-user-display" v-model="newUser.display_name" name="new_member_display" autocomplete="off" :placeholder="L('例如 家人A', 'e.g. Alex')" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" />
        </div>
        <div>
          <label for="new-user-pass" class="block text-xs text-slate-300 mb-1">{{ L('初始密码（至少 6 位） *', 'Initial Password (min 6 chars) *') }}</label>
          <input id="new-user-pass" v-model="newUser.password" name="new_member_pass" autocomplete="new-password" type="password" minlength="6" required :placeholder="L('设置初始登录密码', 'Set initial password')" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" />
        </div>
        <div>
          <label for="new-user-role" class="block text-xs text-slate-300 mb-1">{{ L('角色权限', 'Role') }}</label>
          <select id="new-user-role" v-model="newUser.role" class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white">
            <option value="member">{{ L('家庭成员 (Member) · 仅访问前台引导页', 'Member · Portal access only') }}</option>
            <option value="admin">{{ L('管理员 (Admin) · 完整后台运维权限', 'Admin · Full admin console access') }}</option>
          </select>
        </div>
        <div class="flex justify-end gap-2.5 border-t border-slate-800 pt-4">
          <button type="button" @click="createModalOpen = false" class="rounded-xl border border-slate-700 px-4 py-2 text-xs text-slate-300 hover:bg-slate-800">{{ L('取消', 'Cancel') }}</button>
          <button type="submit" class="rounded-xl bg-sky-500 px-5 py-2 text-xs font-medium text-white hover:bg-sky-400">{{ L('创建账号', 'Create User') }}</button>
        </div>
      </form>
    </BaseDialog>

    <!-- 原生弹窗：修改登录密码 -->
    <BaseDialog :open="pwdModalOpen" :title="L('修改当前登录密码', 'Change Password')" max-width-class="max-w-sm" @close="pwdModalOpen = false">
      <form @submit.prevent="changeMyPwd" class="p-6 space-y-4">
        <div v-if="modalErr" role="alert" class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-200">{{ modalErr }}</div>
        <div>
          <label for="pwd-old" class="block text-xs text-slate-300 mb-1">{{ L('原密码', 'Current Password') }}</label>
          <input id="pwd-old" name="current-password" v-model="pwdForm.old_password" type="password" autocomplete="current-password" required autofocus class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" />
        </div>
        <div>
          <label for="pwd-new" class="block text-xs text-slate-300 mb-1">{{ L('新密码（至少 6 位）', 'New Password (min 6 chars)') }}</label>
          <input id="pwd-new" name="new-password" v-model="pwdForm.new_password" type="password" autocomplete="new-password" minlength="6" required class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" />
        </div>
        <div class="flex justify-end gap-2.5 border-t border-slate-800 pt-4">
          <button type="button" @click="pwdModalOpen = false" class="rounded-xl border border-slate-700 px-4 py-2 text-xs text-slate-300 hover:bg-slate-800">{{ L('取消', 'Cancel') }}</button>
          <button type="submit" class="rounded-xl bg-sky-500 px-5 py-2 text-xs font-medium text-white hover:bg-sky-400">{{ L('确认修改', 'Update Password') }}</button>
        </div>
      </form>
    </BaseDialog>

    <!-- 原生弹窗：关闭 2FA -->
    <BaseDialog :open="disable2FAModalOpen" :title="L('关闭双因素认证 (2FA)', 'Disable Two-Factor Authentication')" max-width-class="max-w-sm" @close="disable2FAModalOpen = false">
      <form @submit.prevent="disable2FA" class="p-6 space-y-4">
        <div v-if="modalErr" role="alert" class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-200">{{ modalErr }}</div>
        <div>
          <label for="disable-2fa-pwd" class="block text-xs text-slate-300 mb-1">{{ L('请输入当前登录密码确认关闭', 'Enter your current password to confirm') }}</label>
          <input id="disable-2fa-pwd" name="current-password" v-model="disablePwd" type="password" autocomplete="current-password" required autofocus class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" />
        </div>
        <div class="flex justify-end gap-2.5 border-t border-slate-800 pt-4">
          <button type="button" @click="disable2FAModalOpen = false" class="rounded-xl border border-slate-700 px-4 py-2 text-xs text-slate-300 hover:bg-slate-800">{{ L('取消', 'Cancel') }}</button>
          <button type="submit" class="rounded-xl bg-rose-600 px-5 py-2 text-xs font-medium text-white hover:bg-rose-500">{{ L('确认关闭', 'Disable 2FA') }}</button>
        </div>
      </form>
    </BaseDialog>

    <TotpSetupModal :open="totpModalOpen" @close="totpModalOpen = false" @enabled="auth.refresh(); loadUsers()" />
  </div>
</template>
