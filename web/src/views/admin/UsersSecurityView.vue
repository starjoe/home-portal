<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { UserPlus, Trash2, KeyRound, Lock, Pencil } from 'lucide-vue-next'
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
const editModalOpen = ref(false)
const pwdModalOpen = ref(false)
const disable2FAModalOpen = ref(false)
const disablePwd = ref('')
const msg = ref('')
const errMsg = ref('')
const modalErr = ref('')

const newUser = reactive({
  username: '',
  display_name: '',
  email: '',
  password: '',
  role: 'member',
  enabled: true,
})

const editUserForm = reactive({
  id: 0,
  username: '',
  display_name: '',
  email: '',
  role: 'member' as 'admin' | 'member',
  enabled: true,
  new_password: '',
})

const pwdForm = reactive({ old_password: '', new_password: '' })

const currentInitial = computed(() => {
  const name = auth.user?.display_name || auth.user?.username || 'A'
  return name.trim().charAt(0).toUpperCase()
})

const editingSelf = computed(() => editUserForm.id === auth.user?.id)

async function loadUsers() {
  const res = await api.listUsers()
  users.value = res.users || []
}

function openCreateModal() {
  modalErr.value = ''
  newUser.username = ''
  newUser.display_name = ''
  newUser.email = ''
  newUser.password = ''
  newUser.role = 'member'
  newUser.enabled = true
  createModalOpen.value = true
}

function openEditModal(u: User) {
  modalErr.value = ''
  editUserForm.id = u.id
  editUserForm.username = u.username
  editUserForm.display_name = u.display_name
  editUserForm.email = u.email || ''
  editUserForm.role = u.role
  editUserForm.enabled = u.enabled
  editUserForm.new_password = ''
  editModalOpen.value = true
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
    await api.createUser({
      ...newUser,
      email: newUser.email.trim(),
    })
    msg.value = L(`用户「${newUser.username}」已创建`, `User "${newUser.username}" created`)
    createModalOpen.value = false
    await loadUsers()
  } catch (e: any) {
    modalErr.value = e.message
  }
}

async function handleEditUser() {
  modalErr.value = ''
  errMsg.value = ''
  msg.value = ''
  try {
    const payload: Record<string, any> = {
      display_name: editUserForm.display_name.trim(),
      email: editUserForm.email.trim(),
      role: editUserForm.role,
      enabled: editUserForm.enabled,
    }
    if (!editingSelf.value && editUserForm.new_password.trim()) {
      payload.new_password = editUserForm.new_password
    }
    await api.updateUser(editUserForm.id, payload)
    editModalOpen.value = false
    await auth.refresh()
    await loadUsers()
    msg.value = L(`用户「${editUserForm.username}」资料已更新`, `User "${editUserForm.username}" updated`)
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
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-xl font-bold tracking-tight text-zinc-100">{{ L('用户权限与双因素认证 (2FA)', 'Users & Two-Factor Authentication (2FA)') }}</h1>
        <p class="mt-1 text-[13px] text-zinc-400">{{ L('管理家庭成员与管理员账号、绑定邮箱用于密码找回，建议所有管理员开启 TOTP 二次验证', 'Manage member and admin accounts, bind recovery emails, and enable TOTP 2FA for admins') }}</p>
      </div>
      <button type="button" @click="openCreateModal" class="hl-btn hl-btn-primary">
        <UserPlus class="h-4 w-4" aria-hidden="true" />
        <span>{{ L('新增成员 / 管理员', 'Add User') }}</span>
      </button>
    </div>

    <div v-if="errMsg" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 px-4 py-3 text-[13px] text-rose-200">{{ errMsg }}</div>
    <div v-if="msg" role="status" class="rounded-xl border border-emerald-500/35 bg-emerald-500/10 px-4 py-3 text-[13px] text-emerald-200">{{ msg }}</div>

    <!-- 当前账号安全状态横条 -->
    <div class="hl-card flex flex-wrap items-center justify-between gap-4 p-5 sm:p-6">
      <div class="flex items-center gap-4">
        <div class="flex h-12 w-12 shrink-0 items-center justify-center rounded-2xl border border-sky-400/25 bg-sky-400/15 text-base font-bold text-sky-300">
          {{ currentInitial }}
        </div>
        <div>
          <div class="flex flex-wrap items-center gap-2.5">
            <span class="text-base font-semibold text-zinc-100">{{ auth.user?.display_name || auth.user?.username }}</span>
            <span class="font-mono text-xs text-zinc-400">@{{ auth.user?.username }}</span>
            <span v-if="auth.user?.email" class="font-mono text-xs text-zinc-300">· {{ auth.user.email }}</span>
            <span :class="['inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium', auth.user?.totp_enabled ? 'border-emerald-500/30 bg-emerald-500/12 text-emerald-300' : 'border-amber-500/30 bg-amber-500/12 text-amber-300']">
              <span :class="['h-1.5 w-1.5 rounded-full', auth.user?.totp_enabled ? 'bg-emerald-400' : 'bg-amber-400']" aria-hidden="true" />
              {{ auth.user?.totp_enabled ? L('2FA 已启用', '2FA Enabled') : L('2FA 未开启', '2FA Disabled') }}
            </span>
          </div>
          <p class="mt-1 text-[13px] text-zinc-400">{{ L('保护路由器与反向代理控制权限，建议绑定安全邮箱并开启 TOTP 验证器', 'Protect router and reverse proxy controls; bind a recovery email and enable TOTP 2FA') }}</p>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2.5">
        <button v-if="auth.user" type="button" @click="openEditModal(auth.user)" class="hl-btn hl-btn-secondary">
          <Pencil class="h-4 w-4 text-sky-300" aria-hidden="true" />
          <span>{{ L('编辑邮箱/资料', 'Edit Profile') }}</span>
        </button>
        <button type="button" @click="openPwdModal" class="hl-btn hl-btn-secondary">
          <KeyRound class="h-4 w-4 text-sky-300" aria-hidden="true" />
          <span>{{ L('修改密码', 'Change Password') }}</span>
        </button>
        <button v-if="!auth.user?.totp_enabled" type="button" @click="totpModalOpen = true" class="hl-btn hl-btn-primary">
          <Lock class="h-4 w-4" aria-hidden="true" />
          <span>{{ L('绑定 TOTP 验证器', 'Enable TOTP 2FA') }}</span>
        </button>
        <button v-else type="button" @click="openDisable2FAModal" class="hl-btn hl-btn-danger">
          <span>{{ L('关闭 2FA', 'Disable 2FA') }}</span>
        </button>
      </div>
    </div>

    <!-- 用户列表 -->
    <div class="hl-card overflow-hidden">
      <div class="border-b border-white/[0.07] px-5 py-3.5 text-sm font-semibold text-zinc-100">
        {{ L('账号列表', 'Accounts') }} ({{ users.length }})
      </div>
      <div tabindex="0" role="region" :aria-label="L('系统用户账号列表', 'User accounts list')" class="mwg-table-wrap">
        <table class="hl-table w-full text-left">
          <thead class="whitespace-nowrap">
            <tr>
              <th scope="col">{{ L('用户名', 'Username') }}</th>
              <th scope="col">{{ L('显示名称', 'Display Name') }}</th>
              <th scope="col">{{ L('邮箱', 'Email') }}</th>
              <th scope="col">{{ L('角色', 'Role') }}</th>
              <th scope="col">{{ L('2FA 状态', '2FA Status') }}</th>
              <th scope="col">{{ L('账号状态', 'Status') }}</th>
              <th scope="col" class="text-right">{{ L('操作', 'Actions') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-white/[0.06]">
            <tr v-for="u in users" :key="u.id">
              <td class="font-semibold text-zinc-100 whitespace-nowrap">{{ u.username }}</td>
              <td class="text-zinc-300 whitespace-nowrap">{{ u.display_name }}</td>
              <td class="whitespace-nowrap text-xs">
                <span v-if="u.email" class="font-mono text-zinc-300">{{ u.email }}</span>
                <span v-else class="text-zinc-500">{{ L('未绑定', 'Unbound') }}</span>
              </td>
              <td class="whitespace-nowrap">
                <span :class="['text-xs font-medium', u.role === 'admin' ? 'text-sky-300' : 'text-zinc-400']">
                  {{ u.role === 'admin' ? L('管理员', 'Admin') : L('家庭成员', 'Member') }}
                </span>
              </td>
              <td class="whitespace-nowrap text-xs">
                <span :class="u.totp_enabled ? 'text-emerald-300' : 'text-zinc-400'">{{ u.totp_enabled ? L('已开启', 'Enabled') : L('未开启', 'Disabled') }}</span>
              </td>
              <td class="whitespace-nowrap text-xs">
                <span :class="u.enabled ? 'text-emerald-300' : 'text-rose-300'">{{ u.enabled ? L('正常', 'Active') : L('已禁用', 'Disabled') }}</span>
              </td>
              <td class="text-right whitespace-nowrap">
                <div class="inline-flex items-center gap-1.5">
                  <button type="button" @click="openEditModal(u)" class="hl-btn hl-btn-secondary py-1 px-2.5 text-xs">
                    {{ L('编辑', 'Edit') }}
                  </button>
                  <template v-if="u.id !== auth.user?.id">
                    <button type="button" @click="toggleUser(u)" class="hl-btn hl-btn-secondary py-1 px-2.5 text-xs">
                      {{ u.enabled ? L('禁用', 'Disable') : L('启用', 'Enable') }}
                    </button>
                    <button type="button" @click="deleteUser(u)" class="rounded-lg p-1.5 text-zinc-400 hover:bg-rose-500/15 hover:text-rose-400 transition-colors duration-150 cursor-pointer" :aria-label="L(`删除用户 ${u.username}`, `Delete user ${u.username}`)" :title="L('删除用户', 'Delete user')">
                      <Trash2 class="h-4 w-4" aria-hidden="true" />
                    </button>
                  </template>
                  <span v-else class="text-xs text-zinc-500 pl-1">{{ L('当前登录', 'Current') }}</span>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- 原生弹窗：新增用户 -->
    <BaseDialog :open="createModalOpen" :title="L('新增家庭成员 / 管理员', 'Add Member / Admin')" max-width-class="max-w-md" @close="createModalOpen = false">
      <template #icon>
        <div class="flex h-9 w-9 items-center justify-center rounded-xl border border-sky-400/25 bg-sky-400/12 text-sky-300">
          <UserPlus class="h-4.5 w-4.5" aria-hidden="true" />
        </div>
      </template>

      <form @submit.prevent="handleCreateUser" autocomplete="off" class="p-6 space-y-4">
        <div v-if="modalErr" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 p-3 text-[13px] text-rose-200">{{ modalErr }}</div>

        <div>
          <label for="new-user-name" class="hl-label">{{ L('用户名 *', 'Username *') }}</label>
          <input id="new-user-name" v-model="newUser.username" name="new_member_username" autocomplete="off" spellcheck="false" autocapitalize="none" required autofocus :placeholder="L('输入新账号用户名', 'Enter username')" class="hl-input" />
        </div>
        <div>
          <label for="new-user-display" class="hl-label">{{ L('显示名称', 'Display Name') }}</label>
          <input id="new-user-display" v-model="newUser.display_name" name="new_member_display" autocomplete="off" :placeholder="L('例如 家人A', 'e.g. Alex')" class="hl-input" />
        </div>
        <div>
          <label for="new-user-email" class="hl-label">{{ L('邮箱（可选）', 'Email (optional)') }}</label>
          <input id="new-user-email" v-model="newUser.email" name="new_member_email" type="email" autocomplete="off" spellcheck="false" placeholder="member@example.com" class="hl-input" />
        </div>
        <div>
          <label for="new-user-pass" class="hl-label">{{ L('初始密码（至少 6 位） *', 'Initial Password (min 6 chars) *') }}</label>
          <input id="new-user-pass" v-model="newUser.password" name="new_member_pass" autocomplete="new-password" type="password" minlength="6" required :placeholder="L('设置初始登录密码', 'Set initial password')" class="hl-input" />
        </div>
        <div>
          <label for="new-user-role" class="hl-label">{{ L('角色权限', 'Role') }}</label>
          <select id="new-user-role" v-model="newUser.role" class="hl-select">
            <option value="member">{{ L('家庭成员 (Member) · 仅访问前台引导页', 'Member · Portal access only') }}</option>
            <option value="admin">{{ L('管理员 (Admin) · 完整后台运维权限', 'Admin · Full admin console access') }}</option>
          </select>
        </div>
        <div class="flex justify-end gap-2.5 border-t pt-4" style="border-color: var(--hl-border);">
          <button type="button" @click="createModalOpen = false" class="hl-btn hl-btn-secondary">{{ L('取消', 'Cancel') }}</button>
          <button type="submit" class="hl-btn hl-btn-primary">{{ L('创建账号', 'Create User') }}</button>
        </div>
      </form>
    </BaseDialog>

    <!-- 原生弹窗：编辑用户资料 -->
    <BaseDialog :open="editModalOpen" :title="L(`编辑账号 · ${editUserForm.username}`, `Edit User · ${editUserForm.username}`)" max-width-class="max-w-md" @close="editModalOpen = false">
      <form @submit.prevent="handleEditUser" autocomplete="off" class="p-6 space-y-4">
        <div v-if="modalErr" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 p-3 text-[13px] text-rose-200">{{ modalErr }}</div>

        <div>
          <label for="edit-user-display" class="hl-label">{{ L('显示名称', 'Display Name') }}</label>
          <input id="edit-user-display" v-model="editUserForm.display_name" autocomplete="off" autofocus class="hl-input" />
        </div>
        <div>
          <label for="edit-user-email" class="hl-label">{{ L('绑定邮箱（留空则解绑）', 'Email (leave empty to unbind)') }}</label>
          <input id="edit-user-email" v-model="editUserForm.email" type="email" autocomplete="off" spellcheck="false" placeholder="you@example.com" class="hl-input" />
        </div>
        <div v-if="!editingSelf">
          <label for="edit-user-role" class="hl-label">{{ L('角色权限', 'Role') }}</label>
          <select id="edit-user-role" v-model="editUserForm.role" class="hl-select">
            <option value="member">{{ L('家庭成员 (Member)', 'Member') }}</option>
            <option value="admin">{{ L('管理员 (Admin)', 'Admin') }}</option>
          </select>
        </div>
        <div v-if="!editingSelf">
          <label for="edit-user-pwd" class="hl-label">{{ L('重置登录密码（可选，留空不变）', 'Reset Password (optional)') }}</label>
          <input id="edit-user-pwd" v-model="editUserForm.new_password" type="password" minlength="6" autocomplete="new-password" :placeholder="L('输入至少 6 位新密码', 'Min 6 chars')" class="hl-input" />
        </div>
        <div class="flex justify-end gap-2.5 border-t pt-4" style="border-color: var(--hl-border);">
          <button type="button" @click="editModalOpen = false" class="hl-btn hl-btn-secondary">{{ L('取消', 'Cancel') }}</button>
          <button type="submit" class="hl-btn hl-btn-primary">{{ L('保存修改', 'Save Changes') }}</button>
        </div>
      </form>
    </BaseDialog>

    <!-- 原生弹窗：修改登录密码 -->
    <BaseDialog :open="pwdModalOpen" :title="L('修改当前登录密码', 'Change Password')" max-width-class="max-w-sm" @close="pwdModalOpen = false">
      <form @submit.prevent="changeMyPwd" class="p-6 space-y-4">
        <div v-if="modalErr" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 p-3 text-[13px] text-rose-200">{{ modalErr }}</div>
        <div>
          <label for="pwd-old" class="hl-label">{{ L('原密码', 'Current Password') }}</label>
          <input id="pwd-old" name="current-password" v-model="pwdForm.old_password" type="password" autocomplete="current-password" required autofocus class="hl-input" />
        </div>
        <div>
          <label for="pwd-new" class="hl-label">{{ L('新密码（至少 6 位）', 'New Password (min 6 chars)') }}</label>
          <input id="pwd-new" name="new-password" v-model="pwdForm.new_password" type="password" autocomplete="new-password" minlength="6" required class="hl-input" />
        </div>
        <div class="flex justify-end gap-2.5 border-t pt-4" style="border-color: var(--hl-border);">
          <button type="button" @click="pwdModalOpen = false" class="hl-btn hl-btn-secondary">{{ L('取消', 'Cancel') }}</button>
          <button type="submit" class="hl-btn hl-btn-primary">{{ L('确认修改', 'Update Password') }}</button>
        </div>
      </form>
    </BaseDialog>

    <!-- 原生弹窗：关闭 2FA -->
    <BaseDialog :open="disable2FAModalOpen" :title="L('关闭双因素认证 (2FA)', 'Disable Two-Factor Authentication')" max-width-class="max-w-sm" @close="disable2FAModalOpen = false">
      <form @submit.prevent="disable2FA" class="p-6 space-y-4">
        <div v-if="modalErr" role="alert" class="rounded-xl border border-rose-500/35 bg-rose-500/10 p-3 text-[13px] text-rose-200">{{ modalErr }}</div>
        <div>
          <label for="disable-2fa-pwd" class="hl-label">{{ L('请输入当前登录密码确认关闭', 'Enter your current password to confirm') }}</label>
          <input id="disable-2fa-pwd" name="current-password" v-model="disablePwd" type="password" autocomplete="current-password" required autofocus class="hl-input" />
        </div>
        <div class="flex justify-end gap-2.5 border-t pt-4" style="border-color: var(--hl-border);">
          <button type="button" @click="disable2FAModalOpen = false" class="hl-btn hl-btn-secondary">{{ L('取消', 'Cancel') }}</button>
          <button type="submit" class="hl-btn bg-rose-600 text-white hover:bg-rose-500 border border-rose-500/40">{{ L('确认关闭', 'Disable 2FA') }}</button>
        </div>
      </form>
    </BaseDialog>

    <TotpSetupModal :open="totpModalOpen" @close="totpModalOpen = false" @enabled="auth.refresh(); loadUsers()" />
  </div>
</template>
