<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import {
  Download, Upload, HardDrive, Shield, Lock, Unlock,
  RefreshCw, Trash2, RotateCcw, Eye, EyeOff, AlertTriangle, CheckCircle2
} from 'lucide-vue-next'
import {
  api,
  type BackupExportOptions,
  type BackupInspectResult,
  type BackupRestoreOptions,
  type BackupRestoreResult,
  type LocalBackupItem,
} from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import { confirmAction } from '@/composables/useConfirm'
import BaseDialog from '@/components/BaseDialog.vue'
import { L, formatDateTime, isEn } from '@/i18n'

const auth = useAuthStore()

// 全局消息与恢复报告
const errMsg = ref('')
const okMsg = ref('')
const restoreReport = ref<BackupRestoreResult | null>(null)

// 导出表单状态
const exportForm = reactive<BackupExportOptions>({
  include_settings: true,
  include_users: true,
  include_portal_prefs: true,
  include_services: true,
  include_infra: true,
  include_certs_files: true,
  include_secrets: true,
  include_audit_logs: false,
  encrypt_mode: 'passphrase',
  passphrase: '',
  note: '',
})
const showExportPass = ref(false)
const exporting = ref(false)
const savingLocal = ref(false)

const requiresEncryption = computed(() => exportForm.include_secrets || exportForm.include_users)

watch(
  () => [exportForm.include_secrets, exportForm.include_users],
  ([sec, users]) => {
    if ((sec || users) && exportForm.encrypt_mode === 'none') {
      exportForm.encrypt_mode = 'passphrase'
    }
  }
)

watch(
  () => exportForm.include_infra,
  (val) => {
    if (!val) {
      exportForm.include_certs_files = false
    }
  }
)

watch(
  () => exportForm.include_certs_files,
  (val) => {
    if (val && !exportForm.include_infra) {
      exportForm.include_infra = true
    }
  }
)

// 导入表单状态
const importFileInput = ref<HTMLInputElement | null>(null)
const selectedFile = ref<File | null>(null)
const inspectResult = ref<BackupInspectResult | null>(null)
const inspecting = ref(false)
const importing = ref(false)
const importUnlockPass = ref('')
const showImportPass = ref(false)

const importForm = reactive<BackupRestoreOptions>({
  passphrase: '',
  mode: 'merge',
  restore_settings: true,
  restore_users: true,
  restore_portal_prefs: true,
  restore_services: true,
  restore_infra: true,
  restore_certs_files: true,
  restore_audit_logs: false,
  overwrite_existing: false,
  create_pre_backup: true,
  rebuild_nginx: true,
})

// 服务器本地快照列表 & 恢复弹窗
const localBackups = ref<LocalBackupItem[]>([])
const backupsDir = ref('')
const loadingBackups = ref(false)

const snapModalOpen = ref(false)
const snapTarget = ref<LocalBackupItem | null>(null)
const snapInspect = ref<BackupInspectResult | null>(null)
const snapInspecting = ref(false)
const snapRestoring = ref(false)
const snapUnlockPass = ref('')
const showSnapPass = ref(false)
const snapError = ref('')
const snapForm = reactive<BackupRestoreOptions>({
  passphrase: '',
  mode: 'merge',
  restore_settings: true,
  restore_users: true,
  restore_portal_prefs: true,
  restore_services: true,
  restore_infra: true,
  restore_certs_files: true,
  restore_audit_logs: false,
  overwrite_existing: true,
  create_pre_backup: true,
  rebuild_nginx: true,
})

function formatBytes(bytes: number): string {
  if (!bytes || bytes < 1024) return `${bytes || 0} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}

function formatEncryptMode(mode: string, encrypted: boolean): string {
  if (!encrypted || mode === 'none') return L('明文 JSON（脱敏）', 'Plain JSON (Redacted)')
  if (mode === 'master-key') return L('本机主密钥加密', 'Master Key Encrypted')
  return L('密码加密 (Argon2id)', 'Passphrase Encrypted (Argon2id)')
}

function triggerBlobDownload(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}

function syncRestoreFlagsFromSummary(target: BackupRestoreOptions, res: BackupInspectResult) {
  target.restore_settings = res.summary.include_settings
  target.restore_users = res.summary.include_users
  target.restore_portal_prefs = res.summary.include_portal_prefs
  target.restore_services = res.summary.include_services
  target.restore_infra = res.summary.include_infra
  target.restore_certs_files = res.summary.include_certs_files
  target.restore_audit_logs = false
}

async function loadLocalBackups() {
  loadingBackups.value = true
  try {
    const res = await api.listLocalBackups()
    localBackups.value = res.backups || []
    backupsDir.value = res.backups_dir || ''
  } catch (e: any) {
    errMsg.value = e.message || L('加载本地快照列表失败', 'Failed to load local snapshots')
  } finally {
    loadingBackups.value = false
  }
}

onMounted(loadLocalBackups)

function validateExportBeforeSend(): boolean {
  errMsg.value = ''
  okMsg.value = ''
  if (
    !exportForm.include_settings &&
    !exportForm.include_users &&
    !exportForm.include_portal_prefs &&
    !exportForm.include_services &&
    !exportForm.include_infra &&
    !exportForm.include_audit_logs
  ) {
    errMsg.value = L('请至少选择一个需要备份的模块', 'Please select at least one module to back up')
    return false
  }
  if (exportForm.encrypt_mode === 'passphrase' && exportForm.passphrase.trim().length < 6) {
    errMsg.value = L('使用密码加密模式时，备份密码长度不能少于 6 个字符', 'Passphrase must be at least 6 characters')
    return false
  }
  return true
}

async function handleExportDownload() {
  if (!validateExportBeforeSend()) return
  exporting.value = true
  try {
    const { blob, filename } = await api.exportBackup({ ...exportForm })
    triggerBlobDownload(blob, filename)
    okMsg.value = L(`已导出备份文件：${filename}`, `Backup exported: ${filename}`)
  } catch (e: any) {
    errMsg.value = e.message || L('导出备份失败', 'Failed to export backup')
  } finally {
    exporting.value = false
  }
}

async function handleCreateLocalSnapshot() {
  if (!validateExportBeforeSend()) return
  savingLocal.value = true
  try {
    const res = await api.createLocalBackup({ ...exportForm })
    okMsg.value = L(`已保存服务器本地快照：${res.backup.filename}`, `Saved local snapshot: ${res.backup.filename}`)
    await loadLocalBackups()
  } catch (e: any) {
    errMsg.value = e.message || L('保存本地快照失败', 'Failed to save local snapshot')
  } finally {
    savingLocal.value = false
  }
}

async function onFileSelected(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0] || null
  selectedFile.value = file
  inspectResult.value = null
  importUnlockPass.value = ''
  importForm.passphrase = ''
  errMsg.value = ''
  okMsg.value = ''
  restoreReport.value = null

  if (!file) return
  await inspectUploadedFile('')
}

async function inspectUploadedFile(passphrase: string) {
  if (!selectedFile.value) return
  inspecting.value = true
  errMsg.value = ''
  try {
    const res = await api.inspectBackupFile(selectedFile.value, passphrase)
    inspectResult.value = res
    if (res.unlocked) {
      importForm.passphrase = passphrase
      syncRestoreFlagsFromSummary(importForm, res)
    }
  } catch (e: any) {
    errMsg.value = e.message || L('解析备份文件失败', 'Failed to inspect backup file')
  } finally {
    inspecting.value = false
  }
}

async function handleImportSubmit() {
  if (!selectedFile.value || !inspectResult.value) {
    errMsg.value = L('请先选择并解析需要导入的备份文件', 'Please select and inspect a backup file first')
    return
  }
  if (inspectResult.value.encrypted && !inspectResult.value.unlocked) {
    errMsg.value = L('该备份已加密，请先输入备份密码并点击「解密并预览」', 'Backup is encrypted; enter the passphrase and click "Unlock & Preview"')
    return
  }
  if (
    !importForm.restore_settings &&
    !importForm.restore_users &&
    !importForm.restore_portal_prefs &&
    !importForm.restore_services &&
    !importForm.restore_infra &&
    !importForm.restore_audit_logs
  ) {
    errMsg.value = L('请至少选择一个需要恢复的模块', 'Please select at least one module to restore')
    return
  }

  const isReplace = importForm.mode === 'replace'
  const confirmed = await confirmAction({
    title: isReplace ? L('高危确认：全量覆盖还原', 'Warning: Full Replace Restore') : L('确认导入备份数据', 'Confirm Backup Import'),
    message: isReplace
      ? L('全量覆盖还原将清空并替换所选模块的现有全部数据（系统会自动创建保护快照）。确定继续执行吗？', 'Full replace will overwrite all existing data in the selected modules (a protective snapshot will be created automatically). Continue?')
      : L('确定按「增量合并」模式导入所选模块吗？', 'Import selected modules using incremental merge mode?'),
    confirmText: isReplace ? L('确认全量还原', 'Confirm Replace') : L('确认导入', 'Import'),
    danger: isReplace,
  })
  if (!confirmed) return

  importing.value = true
  errMsg.value = ''
  okMsg.value = ''
  restoreReport.value = null
  try {
    const res = await api.importBackupFile(selectedFile.value, { ...importForm })
    restoreReport.value = res
    okMsg.value = L('数据导入恢复已完成', 'Backup restore completed')
    if (res.reauth_required) {
      await auth.refresh()
      okMsg.value = L('数据已还原，当前登录账号已变更，请重新登录', 'Data restored; current account changed, please sign in again')
    } else {
      await auth.refresh()
    }
    await loadLocalBackups()
  } catch (e: any) {
    errMsg.value = e.message || L('导入恢复失败', 'Restore failed')
  } finally {
    importing.value = false
  }
}

async function handleDownloadLocal(item: LocalBackupItem) {
  errMsg.value = ''
  try {
    const { blob, filename } = await api.downloadLocalBackup(item.filename)
    triggerBlobDownload(blob, filename || item.filename)
  } catch (e: any) {
    errMsg.value = e.message || L('下载本地快照失败', 'Failed to download local snapshot')
  }
}

async function handleDeleteLocal(item: LocalBackupItem) {
  const confirmed = await confirmAction({
    title: L('删除本地备份快照', 'Delete Local Snapshot'),
    message: L(`确定永久删除服务器本地快照「${item.filename}」吗？删除后无法恢复。`, `Permanently delete local snapshot "${item.filename}"? This cannot be undone.`),
    confirmText: L('删除快照', 'Delete Snapshot'),
    danger: true,
  })
  if (!confirmed) return
  errMsg.value = ''
  try {
    await api.deleteLocalBackup(item.filename)
    okMsg.value = L(`已删除本地快照：${item.filename}`, `Deleted local snapshot: ${item.filename}`)
    await loadLocalBackups()
  } catch (e: any) {
    errMsg.value = e.message || L('删除本地快照失败', 'Failed to delete local snapshot')
  }
}

async function openLocalRestoreDialog(item: LocalBackupItem) {
  snapTarget.value = item
  snapInspect.value = null
  snapUnlockPass.value = ''
  snapForm.passphrase = ''
  snapForm.mode = 'replace'
  snapForm.overwrite_existing = true
  snapForm.create_pre_backup = true
  snapForm.rebuild_nginx = true
  snapError.value = ''
  snapModalOpen.value = true
  await inspectLocalSnapshot('')
}

async function inspectLocalSnapshot(passphrase: string) {
  if (!snapTarget.value) return
  snapInspecting.value = true
  snapError.value = ''
  try {
    const res = await api.inspectLocalBackup(snapTarget.value.filename, passphrase)
    snapInspect.value = res
    if (res.unlocked) {
      snapForm.passphrase = passphrase
      syncRestoreFlagsFromSummary(snapForm, res)
    }
  } catch (e: any) {
    snapError.value = e.message || L('解析快照失败', 'Failed to inspect snapshot')
  } finally {
    snapInspecting.value = false
  }
}

async function handleLocalRestoreSubmit() {
  if (!snapTarget.value || !snapInspect.value) return
  if (snapInspect.value.encrypted && !snapInspect.value.unlocked) {
    snapError.value = L('请先输入解密密码解锁该快照', 'Please enter the passphrase to unlock this snapshot')
    return
  }

  const isReplace = snapForm.mode === 'replace'
  const confirmed = await confirmAction({
    title: isReplace ? L('高危确认：从快照全量回滚', 'Warning: Full Rollback from Snapshot') : L('确认从快照合并恢复', 'Confirm Merge Restore from Snapshot'),
    message: L(
      `确定使用快照「${snapTarget.value.filename}」执行${isReplace ? '全量覆盖还原' : '增量合并恢复'}吗？`,
      `Run ${isReplace ? 'full replace restore' : 'incremental merge restore'} from snapshot "${snapTarget.value.filename}"?`
    ),
    confirmText: L('确认执行', 'Confirm'),
    danger: isReplace,
  })
  if (!confirmed) return

  snapRestoring.value = true
  snapError.value = ''
  try {
    const res = await api.restoreLocalBackup(snapTarget.value.filename, { ...snapForm })
    snapModalOpen.value = false
    restoreReport.value = res
    okMsg.value = L(`已从快照「${snapTarget.value.filename}」恢复数据`, `Restored data from snapshot "${snapTarget.value.filename}"`)
    await auth.refresh()
    await loadLocalBackups()
  } catch (e: any) {
    snapError.value = e.message || L('快照恢复失败', 'Snapshot restore failed')
  } finally {
    snapRestoring.value = false
  }
}

function summarizeCounts(c: {
  services: number
  certificates: number
  dns_credentials: number
  routers: number
  users: number
}): string {
  return L(
    `服务 ${c.services} · 证书 ${c.certificates} · DNS ${c.dns_credentials} · 路由 ${c.routers} · 用户 ${c.users}`,
    `Services ${c.services} · Certs ${c.certificates} · DNS ${c.dns_credentials} · Routers ${c.routers} · Users ${c.users}`
  )
}
</script>

<template>
  <div class="space-y-6">
    <div>
      <h1 class="text-xl font-bold text-white">{{ L('数据备份与迁移', 'Backup & Migration') }}</h1>
      <p class="mt-1 text-xs text-slate-400">
        {{ L('支持全量数据导出、跨实例密码重加密迁移（自动重新加密 DNS/路由/2FA 密钥并重写证书路径）、安全增量合并或全量还原，以及服务器本地快照回滚', 'Export full backups, migrate across instances with passphrase re-encryption (DNS/router/2FA keys & cert paths), merge or replace restore, and roll back via local snapshots') }}
      </p>
    </div>

    <div v-if="errMsg" role="alert" class="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-xs text-rose-200 flex items-start gap-2">
      <AlertTriangle class="h-4 w-4 shrink-0 mt-0.5 text-rose-400" aria-hidden="true" />
      <span>{{ errMsg }}</span>
    </div>

    <div v-if="okMsg" role="status" class="rounded-2xl border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-xs text-emerald-100 space-y-2">
      <div class="flex items-center gap-2 font-medium text-emerald-200">
        <CheckCircle2 class="h-4 w-4 shrink-0 text-emerald-400" aria-hidden="true" />
        <span>{{ okMsg }}</span>
      </div>
      <div v-if="restoreReport" class="space-y-1.5 text-[11px] text-slate-200 pl-6">
        <div>
          {{ L('恢复模式：', 'Restore mode: ') }}<span class="font-mono text-sky-300">{{ restoreReport.mode === 'replace' ? L('全量覆盖还原', 'Full Replace') : L('增量合并', 'Incremental Merge') }}</span>
          <span v-if="restoreReport.pre_backup_filename">
            · {{ L('已自动创建保护快照：', 'Pre-restore snapshot: ') }}<span class="font-mono text-emerald-300">{{ restoreReport.pre_backup_filename }}</span>
          </span>
        </div>
        <div class="grid grid-cols-2 sm:grid-cols-4 gap-2 text-slate-300">
          <span>{{ L('系统设置：', 'Settings: ') }}{{ restoreReport.counts.settings_updated ? L('已更新', 'Updated') : L('未变更', 'Unchanged') }}</span>
          <span>{{ L('服务：', 'Services: ') }}+{{ restoreReport.counts.services.created }} / ~{{ restoreReport.counts.services.updated }}</span>
          <span>{{ L('证书：', 'Certs: ') }}+{{ restoreReport.counts.certificates.created }} / ~{{ restoreReport.counts.certificates.updated }} ({{ L('落盘', 'files') }} {{ restoreReport.cert_files_restored }})</span>
          <span>{{ L('Nginx 重建：', 'Nginx rebuilt: ') }}{{ restoreReport.nginx_applied }}</span>
          <span>{{ L('用户：', 'Users: ') }}+{{ restoreReport.counts.users.created }} / ~{{ restoreReport.counts.users.updated }}</span>
          <span>{{ L('DNS 凭证：', 'DNS Creds: ') }}+{{ restoreReport.counts.dns_credentials.created }} / ~{{ restoreReport.counts.dns_credentials.updated }}</span>
          <span>{{ L('路由器：', 'Routers: ') }}+{{ restoreReport.counts.routers.created }} / ~{{ restoreReport.counts.routers.updated }}</span>
          <span>{{ L('ACME 文件：', 'ACME files: ') }}{{ restoreReport.acme_files_restored }}</span>
        </div>
        <ul v-if="restoreReport.warnings?.length" class="list-disc pl-4 text-amber-300 space-y-0.5">
          <li v-for="(w, i) in restoreReport.warnings" :key="i">{{ w }}</li>
        </ul>
        <div v-for="(n, i) in restoreReport.notices" :key="i" class="text-sky-200">
          {{ n }}
          <RouterLink to="/admin/router" class="underline text-sky-300 hover:text-sky-200 ml-1">{{ L('前往路由联动与对账', 'Go to Router Sync') }}</RouterLink>
        </div>
      </div>
    </div>

    <div class="grid grid-cols-1 xl:grid-cols-2 gap-6 items-start">
      <!-- 导出与备份表单 -->
      <form
        @submit.prevent="handleExportDownload"
        aria-labelledby="export-section-heading"
        class="rounded-2xl border border-slate-800 bg-slate-900/70 p-6 space-y-5"
      >
        <div class="flex items-center gap-2.5 border-b border-slate-800 pb-4">
          <Download class="h-5 w-5 text-sky-400" aria-hidden="true" />
          <div>
            <h2 id="export-section-heading" class="text-base font-semibold text-white">{{ L('导出与创建备份', 'Export & Create Backup') }}</h2>
            <p class="text-[11px] text-slate-400">{{ L('跨容器或换新主机迁移时，请勾选敏感凭证与证书文件并使用「密码加密」', 'For cross-host/container migration, include secrets & cert files and use Passphrase encryption') }}</p>
          </div>
        </div>

        <fieldset class="space-y-2.5">
          <legend class="text-xs font-semibold text-slate-200 mb-2">{{ L('备份内容范围', 'Backup Scope') }}</legend>
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-2.5 text-xs">
            <div class="flex items-center gap-2">
              <input id="exp-settings" v-model="exportForm.include_settings" name="include_settings" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950" />
              <label for="exp-settings" class="text-slate-200 cursor-pointer">{{ L('全局系统设置（DDNS / ACME / LAN）', 'Global Settings (DDNS / ACME / LAN)') }}</label>
            </div>
            <div class="flex items-center gap-2">
              <input id="exp-services" v-model="exportForm.include_services" name="include_services" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950" />
              <label for="exp-services" class="text-slate-200 cursor-pointer">{{ L('应用与反代编排服务', 'Services & Proxy Configs') }}</label>
            </div>
            <div class="flex items-center gap-2">
              <input id="exp-infra" v-model="exportForm.include_infra" name="include_infra" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950" />
              <label for="exp-infra" class="text-slate-200 cursor-pointer">{{ L('基础设施（DNS / 证书 / 路由 / 规则）', 'Infrastructure (DNS / Certs / Routers)') }}</label>
            </div>
            <div class="flex items-center gap-2">
              <input id="exp-certs-files" v-model="exportForm.include_certs_files" name="include_certs_files" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950" />
              <label for="exp-certs-files" class="text-slate-200 cursor-pointer">{{ L('证书 PEM 与 ACME 账号文件', 'Cert PEMs & ACME Account Files') }}</label>
            </div>
            <div class="flex items-center gap-2">
              <input id="exp-users" v-model="exportForm.include_users" name="include_users" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950" />
              <label for="exp-users" class="text-slate-200 cursor-pointer">{{ L('用户账号与密码/2FA 状态', 'Users, Passwords & 2FA') }}</label>
            </div>
            <div class="flex items-center gap-2">
              <input id="exp-prefs" v-model="exportForm.include_portal_prefs" name="include_portal_prefs" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950" />
              <label for="exp-prefs" class="text-slate-200 cursor-pointer">{{ L('用户个人导航书签与壁纸偏好', 'User Portal Bookmarks & Preferences') }}</label>
            </div>
            <div class="flex items-center gap-2">
              <input id="exp-secrets" v-model="exportForm.include_secrets" name="include_secrets" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950" />
              <label for="exp-secrets" class="text-slate-200 cursor-pointer">{{ L('包含敏感密钥（API Token / 私钥 / 2FA）', 'Include Secrets (Tokens / Keys / 2FA)') }}</label>
            </div>
            <div class="flex items-center gap-2">
              <input id="exp-audit" v-model="exportForm.include_audit_logs" name="include_audit_logs" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950" />
              <label for="exp-audit" class="text-slate-200 cursor-pointer">{{ L('安全审计日志（最近 10000 条）', 'Audit Logs (latest 10,000)') }}</label>
            </div>
          </div>
        </fieldset>

        <fieldset class="border-t border-slate-800 pt-4 space-y-2.5">
          <legend class="text-xs font-semibold text-slate-200 mb-2">{{ L('加密保护方式', 'Encryption Mode') }}</legend>
          <div class="space-y-2 text-xs">
            <div class="flex items-start gap-2">
              <input id="enc-passphrase" v-model="exportForm.encrypt_mode" name="encrypt_mode" type="radio" value="passphrase" class="mt-0.5 h-4 w-4 border-slate-600 bg-slate-950" />
              <label for="enc-passphrase" class="text-slate-200 cursor-pointer">
                <span class="font-medium text-sky-300">{{ L('备份密码加密（推荐，支持跨实例迁移）', 'Passphrase Encryption (Recommended, portable)') }}</span>
                <span class="block text-[11px] text-slate-400">{{ L('使用 Argon2id + AES-256-GCM 加密，可在任意新机器或新容器中凭密码恢复并自动重加密', 'Argon2id + AES-256-GCM; restore and re-encrypt on any new host or container') }}</span>
              </label>
            </div>
            <div class="flex items-start gap-2">
              <input id="enc-master" v-model="exportForm.encrypt_mode" name="encrypt_mode" type="radio" value="master-key" class="mt-0.5 h-4 w-4 border-slate-600 bg-slate-950" />
              <label for="enc-master" class="text-slate-200 cursor-pointer">
                <span class="font-medium">{{ L('本机主密钥加密（同机免密快速还原）', 'Master Key Encryption (Same instance)') }}</span>
                <span class="block text-[11px] text-slate-400">{{ L('使用当前实例 master.key 加密，仅限当前主密钥实例解密，适合本机日常快照', 'Uses local master.key; decryptable only by this instance for local snapshots') }}</span>
              </label>
            </div>
            <div class="flex items-start gap-2">
              <input
                id="enc-none"
                v-model="exportForm.encrypt_mode"
                name="encrypt_mode"
                type="radio"
                value="none"
                :disabled="requiresEncryption"
                class="mt-0.5 h-4 w-4 border-slate-600 bg-slate-950 disabled:opacity-40"
              />
              <label for="enc-none" :class="['cursor-pointer', requiresEncryption ? 'text-slate-500' : 'text-slate-200']">
                <span class="font-medium">{{ L('不加密明文 JSON（仅限无密钥配置）', 'Plain JSON (No Secrets Only)') }}</span>
                <span class="block text-[11px] text-slate-400">
                  {{ requiresEncryption ? L('已勾选用户账号或敏感密钥，禁止明文导出', 'Plain export is disabled when users or secrets are included') : L('便于 Git 版本对比或审计查看非敏感服务结构', 'Useful for diffing or auditing non-sensitive service metadata') }}
                </span>
              </label>
            </div>
          </div>
        </fieldset>

        <div v-if="exportForm.encrypt_mode === 'passphrase'" class="space-y-1.5">
          <label for="export-passphrase" class="block text-xs text-slate-200">
            {{ L('备份加密密码', 'Backup Passphrase') }} <span aria-hidden="true" class="text-rose-400">*</span>
          </label>
          <p id="export-passphrase-hint" class="text-[11px] text-slate-400">{{ L('至少 6 个字符；请妥善保管，忘记密码将无法解密跨机备份。', 'At least 6 characters. Keep it safe—lost passphrases cannot be recovered.') }}</p>
          <div class="flex gap-2">
            <input
              id="export-passphrase"
              v-model="exportForm.passphrase"
              name="passphrase"
              :type="showExportPass ? 'text' : 'password'"
              autocomplete="new-password"
              autocapitalize="none"
              spellcheck="false"
              minlength="6"
              required
              aria-describedby="export-passphrase-hint"
              class="flex-1 rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
              :placeholder="L('输入 6 位以上备份密码', 'Enter passphrase (6+ chars)')"
            />
            <button
              type="button"
              @click="showExportPass = !showExportPass"
              :aria-pressed="showExportPass"
              :aria-label="showExportPass ? L('隐藏备份密码', 'Hide passphrase') : L('显示备份密码', 'Show passphrase')"
              class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-slate-300 hover:bg-slate-800"
            >
              <EyeOff v-if="showExportPass" class="h-4 w-4" aria-hidden="true" />
              <Eye v-else class="h-4 w-4" aria-hidden="true" />
            </button>
          </div>
        </div>

        <div class="space-y-1.5">
          <label for="export-note" class="block text-xs text-slate-200">{{ L('备份备注（可选）', 'Note (optional)') }}</label>
          <input
            id="export-note"
            v-model="exportForm.note"
            name="note"
            type="text"
            maxlength="120"
            class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
            :placeholder="L('例如：迁移至新 NAS 前全量备份', 'e.g. Pre-migration full backup')"
          />
        </div>

        <div class="flex flex-wrap gap-3 pt-1">
          <button
            type="submit"
            :disabled="exporting || savingLocal"
            class="inline-flex items-center gap-2 rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-white hover:bg-sky-400 disabled:opacity-50"
          >
            <Download class="h-4 w-4" aria-hidden="true" />
            {{ exporting ? L('正在打包导出...', 'Exporting...') : L('导出并下载备份文件', 'Export & Download') }}
          </button>
          <button
            type="button"
            :disabled="exporting || savingLocal"
            @click="handleCreateLocalSnapshot"
            class="inline-flex items-center gap-2 rounded-xl border border-slate-700 bg-slate-800/80 px-4 py-2 text-xs font-medium text-slate-100 hover:bg-slate-700 disabled:opacity-50"
          >
            <HardDrive class="h-4 w-4 text-sky-400" aria-hidden="true" />
            {{ savingLocal ? L('正在保存...', 'Saving...') : L('保存到服务器本地', 'Save Local Snapshot') }}
          </button>
        </div>
      </form>

      <!-- 导入与恢复表单 -->
      <form
        @submit.prevent="handleImportSubmit"
        aria-labelledby="import-section-heading"
        class="rounded-2xl border border-slate-800 bg-slate-900/70 p-6 space-y-5"
      >
        <div class="flex items-center gap-2.5 border-b border-slate-800 pb-4">
          <Upload class="h-5 w-5 text-emerald-400" aria-hidden="true" />
          <div>
            <h2 id="import-section-heading" class="text-base font-semibold text-white">{{ L('导入与恢复备份', 'Import & Restore Backup') }}</h2>
            <p class="text-[11px] text-slate-400">{{ L('上传 .json 备份文件后先自动检验内容摘要，再选择增量合并或全量还原', 'Upload a .json backup to inspect its summary, then choose merge or replace restore') }}</p>
          </div>
        </div>

        <div class="space-y-1.5">
          <label for="import-backup-file" class="block text-xs font-medium text-slate-200">{{ L('选择备份文件 (.json)', 'Select Backup File (.json)') }}</label>
          <input
            ref="importFileInput"
            id="import-backup-file"
            name="backup_file"
            type="file"
            accept=".json,application/json"
            @change="onFileSelected"
            class="block w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-slate-300 file:mr-3 file:rounded-lg file:border-0 file:bg-slate-800 file:px-3 file:py-1 file:text-xs file:font-medium file:text-slate-100 hover:file:bg-slate-700"
          />
        </div>

        <div v-if="inspecting" class="text-xs text-sky-300">{{ L('正在解析校验备份文件...', 'Inspecting backup file...') }}</div>

        <!-- 解析结果与解锁框 -->
        <div v-if="inspectResult" class="rounded-xl border border-slate-800 bg-slate-950/70 p-4 space-y-3">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2 text-xs font-medium text-white">
              <Lock v-if="inspectResult.encrypted && !inspectResult.unlocked" class="h-4 w-4 text-amber-400" aria-hidden="true" />
              <Unlock v-else class="h-4 w-4 text-emerald-400" aria-hidden="true" />
              <span>{{ formatEncryptMode(inspectResult.encrypt_mode, inspectResult.encrypted) }}</span>
            </div>
            <span class="text-[11px] text-slate-400">{{ L('导出于', 'Exported at') }} {{ formatDateTime(inspectResult.exported_at) }}</span>
          </div>

          <div v-if="inspectResult.note" class="text-xs text-slate-300">{{ L('备注：', 'Note: ') }}{{ inspectResult.note }}</div>
          <div class="text-[11px] text-slate-400">
            {{ L('内容统计：', 'Summary: ') }}{{ summarizeCounts(inspectResult.summary.counts) }}
          </div>

          <div v-if="inspectResult.encrypted && !inspectResult.unlocked" class="border-t border-slate-800 pt-3 space-y-2">
            <label for="import-unlock-pass" class="block text-xs text-amber-200">{{ L('该备份已加密，请输入解密密码以预览并继续', 'Encrypted backup: enter passphrase to preview and continue') }}</label>
            <div class="flex gap-2">
              <input
                id="import-unlock-pass"
                v-model="importUnlockPass"
                name="unlock_passphrase"
                :type="showImportPass ? 'text' : 'password'"
                autocomplete="current-password"
                autocapitalize="none"
                spellcheck="false"
                class="flex-1 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-white"
                :placeholder="L('输入备份密码', 'Enter passphrase')"
              />
              <button
                type="button"
                @click="showImportPass = !showImportPass"
                :aria-pressed="showImportPass"
                :aria-label="showImportPass ? L('隐藏解密密码', 'Hide passphrase') : L('显示解密密码', 'Show passphrase')"
                class="rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-slate-300 hover:bg-slate-800"
              >
                <EyeOff v-if="showImportPass" class="h-4 w-4" aria-hidden="true" />
                <Eye v-else class="h-4 w-4" aria-hidden="true" />
              </button>
              <button
                type="button"
                @click="inspectUploadedFile(importUnlockPass)"
                :disabled="!importUnlockPass || inspecting"
                class="rounded-xl bg-amber-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-amber-400 disabled:opacity-50"
              >
                {{ L('解密并预览', 'Unlock & Preview') }}
              </button>
            </div>
          </div>

          <div v-if="inspectResult.unlocked && inspectResult.preview" class="border-t border-slate-800 pt-3 space-y-1.5 text-[11px] text-slate-300">
            <div v-if="inspectResult.preview.site_title">{{ L('门户名称：', 'Portal: ') }}{{ inspectResult.preview.site_title }} <span v-if="inspectResult.preview.ddns_domain" class="text-slate-400">({{ inspectResult.preview.ddns_domain }})</span></div>
            <div v-if="inspectResult.preview.service_names?.length">{{ L('包含服务：', 'Services: ') }}{{ inspectResult.preview.service_names.join(isEn ? ', ' : '、') }}</div>
            <div v-if="inspectResult.preview.usernames?.length">{{ L('包含用户：', 'Users: ') }}{{ inspectResult.preview.usernames.join(isEn ? ', ' : '、') }}</div>
            <div v-if="inspectResult.preview.cert_names?.length">{{ L('包含证书：', 'Certificates: ') }}{{ inspectResult.preview.cert_names.join(isEn ? ', ' : '、') }}</div>
            <div v-if="inspectResult.preview.router_names?.length">{{ L('包含路由器：', 'Routers: ') }}{{ inspectResult.preview.router_names.join(isEn ? ', ' : '、') }}</div>
            <ul v-if="inspectResult.preview.warnings?.length" class="list-disc pl-4 text-amber-300">
              <li v-for="(w, idx) in inspectResult.preview.warnings" :key="idx">{{ w }}</li>
            </ul>
          </div>
        </div>

        <template v-if="inspectResult?.unlocked">
          <fieldset class="border-t border-slate-800 pt-4 space-y-2">
            <legend class="text-xs font-semibold text-slate-200 mb-2">{{ L('恢复模式', 'Restore Mode') }}</legend>
            <div class="space-y-2 text-xs">
              <div class="flex items-start gap-2">
                <input id="mode-merge" v-model="importForm.mode" name="restore_mode" type="radio" value="merge" class="mt-0.5 h-4 w-4 border-slate-600 bg-slate-950" />
                <label for="mode-merge" class="text-slate-200 cursor-pointer">
                  <span class="font-medium text-emerald-300">{{ L('增量合并（推荐）', 'Incremental Merge (Recommended)') }}</span>
                  <span class="block text-[11px] text-slate-400">{{ L('按名称/域名自动匹配重映射 ID，不删除现有数据，跳过当前登录管理员', 'Matches by name/domain & remaps IDs without deleting existing data') }}</span>
                </label>
              </div>
              <div class="flex items-start gap-2">
                <input id="mode-replace" v-model="importForm.mode" name="restore_mode" type="radio" value="replace" class="mt-0.5 h-4 w-4 border-slate-600 bg-slate-950" />
                <label for="mode-replace" class="text-slate-200 cursor-pointer">
                  <span class="font-medium text-rose-300">{{ L('全量覆盖还原', 'Full Replace Restore') }}</span>
                  <span class="block text-[11px] text-slate-400">{{ L('清空并完全替换为备份中的所选模块（包含防自锁检验，并保持当前管理员会话）', 'Clears and replaces selected modules (with anti-lockout guard)') }}</span>
                </label>
              </div>
            </div>
          </fieldset>

          <fieldset class="border-t border-slate-800 pt-4 space-y-2.5">
            <legend class="text-xs font-semibold text-slate-200 mb-2">{{ L('恢复模块与联动选项', 'Modules & Post-Restore Actions') }}</legend>
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-2 text-xs">
              <div class="flex items-center gap-2">
                <input id="imp-settings" v-model="importForm.restore_settings" :disabled="!inspectResult.summary.include_settings" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950 disabled:opacity-40" />
                <label for="imp-settings" class="text-slate-200 cursor-pointer">{{ L('全局系统设置', 'Global Settings') }}</label>
              </div>
              <div class="flex items-center gap-2">
                <input id="imp-services" v-model="importForm.restore_services" :disabled="!inspectResult.summary.include_services" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950 disabled:opacity-40" />
                <label for="imp-services" class="text-slate-200 cursor-pointer">{{ L('应用与反代服务', 'Services & Proxy') }}</label>
              </div>
              <div class="flex items-center gap-2">
                <input id="imp-infra" v-model="importForm.restore_infra" :disabled="!inspectResult.summary.include_infra" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950 disabled:opacity-40" />
                <label for="imp-infra" class="text-slate-200 cursor-pointer">{{ L('基础设施（DNS/证书/路由）', 'Infrastructure (DNS/Certs/Routers)') }}</label>
              </div>
              <div class="flex items-center gap-2">
                <input id="imp-certs-files" v-model="importForm.restore_certs_files" :disabled="!importForm.restore_infra || !inspectResult.summary.include_certs_files" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950 disabled:opacity-40" />
                <label for="imp-certs-files" class="text-slate-200 cursor-pointer">{{ L('证书 PEM 与 ACME 文件', 'Cert PEM & ACME Files') }}</label>
              </div>
              <div class="flex items-center gap-2">
                <input id="imp-users" v-model="importForm.restore_users" :disabled="!inspectResult.summary.include_users" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950 disabled:opacity-40" />
                <label for="imp-users" class="text-slate-200 cursor-pointer">{{ L('用户账号与 2FA', 'Users & 2FA') }}</label>
              </div>
              <div class="flex items-center gap-2">
                <input id="imp-prefs" v-model="importForm.restore_portal_prefs" :disabled="!inspectResult.summary.include_portal_prefs" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950 disabled:opacity-40" />
                <label for="imp-prefs" class="text-slate-200 cursor-pointer">{{ L('个人导航与壁纸偏好', 'Portal Bookmarks & Prefs') }}</label>
              </div>
              <div class="flex items-center gap-2">
                <input id="imp-audit" v-model="importForm.restore_audit_logs" :disabled="!inspectResult.summary.include_audit_logs" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950 disabled:opacity-40" />
                <label for="imp-audit" class="text-slate-200 cursor-pointer">{{ L('安全审计日志', 'Audit Logs') }}</label>
              </div>
              <div v-if="importForm.mode === 'merge'" class="flex items-center gap-2">
                <input id="imp-overwrite" v-model="importForm.overwrite_existing" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950" />
                <label for="imp-overwrite" class="text-amber-200 cursor-pointer">{{ L('覆盖同名已有记录', 'Overwrite existing items') }}</label>
              </div>
            </div>

            <div class="pt-2 space-y-2 text-xs">
              <div class="flex items-center gap-2">
                <input id="imp-pre-backup" v-model="importForm.create_pre_backup" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950" />
                <label for="imp-pre-backup" class="text-slate-200 cursor-pointer">{{ L('导入前自动创建本机保护快照（推荐，可一键回滚）', 'Create automatic local safety snapshot before import (recommended)') }}</label>
              </div>
              <div class="flex items-center gap-2">
                <input id="imp-rebuild-nginx" v-model="importForm.rebuild_nginx" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950" />
                <label for="imp-rebuild-nginx" class="text-slate-200 cursor-pointer">{{ L('恢复后自动同步重建托管 Nginx 配置并热重载', 'Rebuild & reload managed Nginx configs after restore') }}</label>
              </div>
            </div>
          </fieldset>

          <button
            type="submit"
            :disabled="importing"
            :class="[
              'inline-flex items-center gap-2 rounded-xl px-4 py-2 text-xs font-medium text-white disabled:opacity-50',
              importForm.mode === 'replace' ? 'bg-rose-600 hover:bg-rose-500' : 'bg-emerald-600 hover:bg-emerald-500'
            ]"
          >
            <Upload class="h-4 w-4" aria-hidden="true" />
            {{ importing ? L('正在执行恢复...', 'Restoring...') : L('执行导入恢复', 'Run Import & Restore') }}
          </button>
        </template>
      </form>
    </div>

    <!-- 服务器本地快照管理列表 -->
    <section aria-labelledby="snapshots-section-heading" class="rounded-2xl border border-slate-800 bg-slate-900/70 p-6 space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2.5">
          <Shield class="h-5 w-5 text-sky-400" aria-hidden="true" />
          <div>
            <h2 id="snapshots-section-heading" class="text-base font-semibold text-white">{{ L('服务器本地备份快照', 'Local Server Snapshots') }}</h2>
            <p class="text-[11px] text-slate-400">
              {{ L('存储目录：', 'Directory: ') }}<span class="font-mono text-slate-300">{{ backupsDir || './data/backups' }}</span>
            </p>
          </div>
        </div>
        <button
          type="button"
          @click="loadLocalBackups"
          :disabled="loadingBackups"
          class="inline-flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-800/80 px-3 py-1.5 text-xs text-slate-200 hover:bg-slate-700 disabled:opacity-50"
        >
          <RefreshCw :class="['h-3.5 w-3.5', loadingBackups ? 'animate-spin' : '']" aria-hidden="true" />
          {{ L('刷新列表', 'Refresh') }}
        </button>
      </div>

      <div tabindex="0" role="region" :aria-label="L('服务器本地备份快照列表', 'Local server snapshots')" class="mwg-table-wrap rounded-xl border border-slate-800 bg-slate-950/60">
        <table class="w-full text-left text-xs">
          <caption class="visually-hidden">{{ L('服务器本地备份快照列表', 'Local server snapshots') }}</caption>
          <thead class="border-b border-slate-800 text-slate-400 whitespace-nowrap">
            <tr>
              <th scope="col" class="px-4 py-3">{{ L('快照文件与备注', 'Snapshot & Note') }}</th>
              <th scope="col" class="px-4 py-3">{{ L('创建时间', 'Created') }}</th>
              <th scope="col" class="px-4 py-3">{{ L('保护方式', 'Protection') }}</th>
              <th scope="col" class="px-4 py-3">{{ L('包含数据摘要', 'Contents') }}</th>
              <th scope="col" class="px-4 py-3">{{ L('大小', 'Size') }}</th>
              <th scope="col" class="px-4 py-3 text-right">{{ L('操作', 'Actions') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-800/80">
            <tr v-if="localBackups.length === 0">
              <td colspan="6" class="px-4 py-8 text-center text-slate-500">
                {{ L('暂无本地快照，可点击上方「保存到服务器本地」或在导入前自动生成', 'No local snapshots yet. Save one above or generate automatically before restore.') }}
              </td>
            </tr>
            <tr v-for="item in localBackups" :key="item.filename">
              <td class="px-4 py-3">
                <div class="font-mono text-slate-100">{{ item.filename }}</div>
                <div v-if="item.note" class="text-[11px] text-slate-400 mt-0.5">{{ item.note }}</div>
              </td>
              <td class="px-4 py-3 text-slate-400 whitespace-nowrap">{{ formatDateTime(item.exported_at) }}</td>
              <td class="px-4 py-3 whitespace-nowrap">
                <span class="inline-flex items-center rounded-lg border border-slate-700 bg-slate-900 px-2 py-0.5 text-[11px] text-slate-300">
                  {{ formatEncryptMode(item.encrypt_mode, item.encrypted) }}
                </span>
              </td>
              <td class="px-4 py-3 text-[11px] text-slate-300">{{ summarizeCounts(item.summary.counts) }}</td>
              <td class="px-4 py-3 text-slate-400 whitespace-nowrap">{{ formatBytes(item.size_bytes) }}</td>
              <td class="px-4 py-3 text-right whitespace-nowrap">
                <div class="inline-flex items-center gap-1.5">
                  <button
                    type="button"
                    @click="handleDownloadLocal(item)"
                    :aria-label="L(`下载快照 ${item.filename}`, `Download snapshot ${item.filename}`)"
                    class="inline-flex items-center gap-1 rounded-lg border border-slate-700 px-2.5 py-1 text-[11px] text-slate-200 hover:bg-slate-800"
                  >
                    <Download class="h-3.5 w-3.5" aria-hidden="true" /> {{ L('下载', 'Download') }}
                  </button>
                  <button
                    type="button"
                    @click="openLocalRestoreDialog(item)"
                    :aria-label="L(`从快照 ${item.filename} 恢复`, `Restore from snapshot ${item.filename}`)"
                    class="inline-flex items-center gap-1 rounded-lg border border-sky-500/40 bg-sky-500/10 px-2.5 py-1 text-[11px] text-sky-300 hover:bg-sky-500/20"
                  >
                    <RotateCcw class="h-3.5 w-3.5" aria-hidden="true" /> {{ L('恢复', 'Restore') }}
                  </button>
                  <button
                    type="button"
                    @click="handleDeleteLocal(item)"
                    :aria-label="L(`删除快照 ${item.filename}`, `Delete snapshot ${item.filename}`)"
                    class="inline-flex items-center gap-1 rounded-lg border border-rose-500/40 bg-rose-500/10 px-2.5 py-1 text-[11px] text-rose-300 hover:bg-rose-500/20"
                  >
                    <Trash2 class="h-3.5 w-3.5" aria-hidden="true" /> {{ L('删除', 'Delete') }}
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <!-- 本地快照恢复弹窗 -->
    <BaseDialog
      :open="snapModalOpen"
      :title="L('从本地快照恢复数据', 'Restore from Local Snapshot')"
      :subtitle="snapTarget?.filename || ''"
      max-width-class="max-w-xl"
      @close="snapModalOpen = false"
    >
      <template #icon>
        <RotateCcw class="h-5 w-5 text-sky-400" aria-hidden="true" />
      </template>

      <form @submit.prevent="handleLocalRestoreSubmit" class="p-6 space-y-4">
        <div v-if="snapError" role="alert" class="rounded-xl border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
          {{ snapError }}
        </div>

        <div v-if="snapInspecting" class="text-xs text-sky-300">{{ L('正在读取快照详情...', 'Loading snapshot details...') }}</div>

        <div v-if="snapInspect && snapInspect.encrypted && !snapInspect.unlocked" class="space-y-2 rounded-xl border border-slate-800 bg-slate-950/70 p-4">
          <label for="snap-unlock-pass" class="block text-xs text-amber-200">{{ L('该快照使用密码加密，请输入解密密码', 'Snapshot is passphrase-encrypted; enter passphrase') }}</label>
          <div class="flex gap-2">
            <input
              id="snap-unlock-pass"
              v-model="snapUnlockPass"
              :type="showSnapPass ? 'text' : 'password'"
              autocomplete="current-password"
              autocapitalize="none"
              spellcheck="false"
              class="flex-1 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-white"
              :placeholder="L('输入备份密码', 'Enter passphrase')"
            />
            <button
              type="button"
              @click="showSnapPass = !showSnapPass"
              :aria-pressed="showSnapPass"
              :aria-label="showSnapPass ? L('隐藏快照密码', 'Hide passphrase') : L('显示快照密码', 'Show passphrase')"
              class="rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-slate-300 hover:bg-slate-800"
            >
              <EyeOff v-if="showSnapPass" class="h-4 w-4" aria-hidden="true" />
              <Eye v-else class="h-4 w-4" aria-hidden="true" />
            </button>
            <button
              type="button"
              @click="inspectLocalSnapshot(snapUnlockPass)"
              :disabled="!snapUnlockPass || snapInspecting"
              class="rounded-xl bg-amber-500 px-3 py-2 text-xs font-medium text-slate-950 hover:bg-amber-400 disabled:opacity-50"
            >
              {{ L('解锁', 'Unlock') }}
            </button>
          </div>
        </div>

        <template v-if="snapInspect?.unlocked">
          <div v-if="snapInspect.preview" class="rounded-xl border border-slate-800 bg-slate-950/60 p-3 text-[11px] text-slate-300 space-y-1">
            <div>{{ L('摘要：', 'Summary: ') }}{{ summarizeCounts(snapInspect.summary.counts) }}</div>
            <div v-if="snapInspect.preview.service_names?.length">{{ L('服务：', 'Services: ') }}{{ snapInspect.preview.service_names.join(isEn ? ', ' : '、') }}</div>
            <div v-if="snapInspect.preview.usernames?.length">{{ L('用户：', 'Users: ') }}{{ snapInspect.preview.usernames.join(isEn ? ', ' : '、') }}</div>
          </div>

          <fieldset class="space-y-2">
            <legend class="text-xs font-semibold text-slate-200 mb-1">{{ L('恢复模式', 'Restore Mode') }}</legend>
            <div class="flex flex-wrap gap-4 text-xs">
              <div class="flex items-center gap-2">
                <input id="snap-mode-replace" v-model="snapForm.mode" name="snap_mode" type="radio" value="replace" class="h-4 w-4 border-slate-600 bg-slate-950" />
                <label for="snap-mode-replace" class="text-rose-300 cursor-pointer">{{ L('全量覆盖回滚', 'Full Replace Rollback') }}</label>
              </div>
              <div class="flex items-center gap-2">
                <input id="snap-mode-merge" v-model="snapForm.mode" name="snap_mode" type="radio" value="merge" class="h-4 w-4 border-slate-600 bg-slate-950" />
                <label for="snap-mode-merge" class="text-emerald-300 cursor-pointer">{{ L('增量合并', 'Incremental Merge') }}</label>
              </div>
            </div>
          </fieldset>

          <div class="space-y-2 text-xs">
            <div class="flex items-center gap-2">
              <input id="snap-pre-backup" v-model="snapForm.create_pre_backup" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950" />
              <label for="snap-pre-backup" class="text-slate-200 cursor-pointer">{{ L('执行前再创建一份保护快照', 'Create safety snapshot before restore') }}</label>
            </div>
            <div class="flex items-center gap-2">
              <input id="snap-rebuild-nginx" v-model="snapForm.rebuild_nginx" type="checkbox" class="h-4 w-4 rounded border-slate-600 bg-slate-950" />
              <label for="snap-rebuild-nginx" class="text-slate-200 cursor-pointer">{{ L('恢复后重建托管 Nginx 并热重载', 'Rebuild & reload managed Nginx after restore') }}</label>
            </div>
          </div>

          <div class="flex justify-end gap-2 pt-2 border-t border-slate-800">
            <button type="button" @click="snapModalOpen = false" class="rounded-xl border border-slate-700 px-4 py-2 text-xs text-slate-300 hover:bg-slate-800">
              {{ L('取消', 'Cancel') }}
            </button>
            <button
              type="submit"
              :disabled="snapRestoring"
              class="rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-white hover:bg-sky-400 disabled:opacity-50"
            >
              {{ snapRestoring ? L('正在恢复...', 'Restoring...') : L('确认恢复快照', 'Restore Snapshot') }}
            </button>
          </div>
        </template>
      </form>
    </BaseDialog>
  </div>
</template>
