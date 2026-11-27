<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { Globe, Wand2, Loader2, Save } from 'lucide-vue-next'
import BaseDialog from '@/components/BaseDialog.vue'
import { api } from '@/api/client'
import { displayBookmarkGroup, normalizeHttpUrl, type NavBookmark } from '@/utils/portalNav'
import { L } from '@/i18n'

const props = defineProps<{
  open: boolean
  bookmark: NavBookmark | null
  existingGroups: string[]
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (
    e: 'save',
    payload: {
      id?: string
      name: string
      url: string
      group: string
      description: string
      icon?: string
    }
  ): void
}>()

const form = reactive({
  url: '',
  name: '',
  group: '常用导航',
  description: '',
  icon: '',
})

const fetchingMeta = ref(false)
const metaMsg = ref('')
const formError = ref('')

watch(
  () => [props.open, props.bookmark] as const,
  ([isOpen, bm]) => {
    if (!isOpen) return
    formError.value = ''
    metaMsg.value = ''
    if (bm) {
      form.url = bm.url
      form.name = bm.name
      form.group = bm.group || '常用导航'
      form.description = bm.description || ''
      form.icon = bm.icon || ''
    } else {
      form.url = ''
      form.name = ''
      form.group = props.existingGroups[0] || '常用导航'
      form.description = ''
      form.icon = ''
    }
  },
  { immediate: true }
)

function handleUrlBlur() {
  if (!form.url.trim()) return
  const norm = normalizeHttpUrl(form.url)
  if (norm) {
    form.url = norm
  }
}

async function fetchSiteMeta() {
  const norm = normalizeHttpUrl(form.url)
  if (!norm) {
    formError.value = L('请先输入合法的 http:// 或 https:// 网址', 'Please enter a valid http:// or https:// URL first')
    return
  }
  form.url = norm
  formError.value = ''
  metaMsg.value = ''
  fetchingMeta.value = true
  try {
    const meta = await api.portalSiteMeta(norm)
    if (meta.title) {
      form.name = meta.title.slice(0, 80)
    }
    if (meta.description) {
      form.description = meta.description.slice(0, 160)
    }
    metaMsg.value = L('已自动获取网页标题与简介', 'Fetched page title and description')
  } catch (err: any) {
    metaMsg.value = err?.message || L('自动获取失败，可手动填写名称', 'Failed to fetch metadata; please enter manually')
  } finally {
    fetchingMeta.value = false
  }
}

function handleSubmit() {
  const normUrl = normalizeHttpUrl(form.url)
  if (!normUrl) {
    formError.value = L('请输入有效的 http:// 或 https:// 网址', 'Please enter a valid http:// or https:// URL')
    return
  }
  const name = form.name.trim()
  if (!name) {
    formError.value = L('请输入网站名称', 'Please enter a site name')
    return
  }
  let icon: string | undefined
  if (form.icon.trim()) {
    const normIcon = normalizeHttpUrl(form.icon)
    if (!normIcon) {
      formError.value = L('自定义图标地址必须是合法的 http:// 或 https:// 链接', 'Custom icon URL must be a valid http:// or https:// link')
      return
    }
    icon = normIcon
  }
  formError.value = ''
  emit('save', {
    id: props.bookmark?.id,
    name: name.slice(0, 80),
    url: normUrl,
    group: form.group.trim().slice(0, 32) || '常用导航',
    description: form.description.trim().slice(0, 160),
    icon,
  })
}
</script>

<template>
  <BaseDialog
    :open="open"
    :title="bookmark ? L('编辑导航网址', 'Edit Bookmark') : L('添加导航网址', 'Add Bookmark')"
    :subtitle="L('添加到首页快捷导航区；未登录本地保存，登录后自动云同步', 'Add to portal quick links; saved locally when signed out, synced to cloud when signed in')"
    max-width-class="max-w-lg"
    @close="emit('close')"
  >
    <template #icon>
      <div class="flex h-9 w-9 items-center justify-center rounded-xl bg-sky-500/15 text-sky-400">
        <Globe class="h-5 w-5" aria-hidden="true" />
      </div>
    </template>

    <form @submit.prevent="handleSubmit" class="p-6 space-y-4">
      <div>
        <label for="bm-url" class="mb-1 block text-xs font-medium text-slate-300">{{ L('网址 URL *', 'Website URL *') }}</label>
        <div class="flex gap-2">
          <input
            id="bm-url"
            v-model="form.url"
            type="url"
            required
            data-error="bm-url-err"
            placeholder="https://github.com"
            @blur="handleUrlBlur"
            class="flex-1 rounded-xl border border-slate-800 bg-slate-950 px-3 py-2 text-xs text-white placeholder:text-slate-500 focus:border-sky-500 focus:outline-none"
          />
          <button
            type="button"
            :disabled="fetchingMeta"
            @click="fetchSiteMeta"
            class="inline-flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-800 px-3 py-2 text-xs font-medium text-slate-200 hover:border-sky-500/50 hover:text-white disabled:opacity-50 transition shrink-0"
            :title="L('自动拉取网站标题与简介', 'Auto-fetch site title and description')"
          >
            <Loader2 v-if="fetchingMeta" class="h-3.5 w-3.5 animate-spin text-sky-400" aria-hidden="true" />
            <Wand2 v-else class="h-3.5 w-3.5 text-sky-400" aria-hidden="true" />
            <span>{{ L('自动获取', 'Auto Fetch') }}</span>
          </button>
        </div>
        <p id="bm-url-err" class="mwg-field-error">{{ L('请输入合法的网址（例如 https://example.com）', 'Please enter a valid URL (e.g. https://example.com)') }}</p>
        <p v-if="metaMsg" class="mt-1 text-[11px] text-sky-400">{{ metaMsg }}</p>
      </div>

      <div>
        <label for="bm-name" class="mb-1 block text-xs font-medium text-slate-300">{{ L('显示名称 *', 'Display Name *') }}</label>
        <input
          id="bm-name"
          v-model="form.name"
          type="text"
          required
          maxlength="80"
          data-error="bm-name-err"
          :placeholder="L('例如：GitHub', 'e.g. GitHub')"
          class="w-full rounded-xl border border-slate-800 bg-slate-950 px-3 py-2 text-xs text-white placeholder:text-slate-500 focus:border-sky-500 focus:outline-none"
        />
        <p id="bm-name-err" class="mwg-field-error">{{ L('请填写网站显示名称', 'Please enter a site name') }}</p>
      </div>

      <div>
        <label for="bm-group" class="mb-1 block text-xs font-medium text-slate-300">{{ L('所属分组', 'Group') }}</label>
        <input
          id="bm-group"
          v-model="form.group"
          type="text"
          maxlength="32"
          :placeholder="L('常用导航', 'Quick Links')"
          class="w-full rounded-xl border border-slate-800 bg-slate-950 px-3 py-2 text-xs text-white placeholder:text-slate-500 focus:border-sky-500 focus:outline-none"
        />
        <div v-if="existingGroups.length > 0" class="mt-2 flex flex-wrap gap-1.5">
          <button
            v-for="g in existingGroups"
            :key="g"
            type="button"
            @click="form.group = g"
            :class="[
              'rounded-lg border px-2 py-0.5 text-[11px] transition',
              form.group === g
                ? 'border-sky-500/50 bg-sky-500/15 text-sky-300'
                : 'border-slate-800 bg-slate-950 text-slate-400 hover:text-slate-200'
            ]"
          >
            {{ displayBookmarkGroup(g) }}
          </button>
        </div>
      </div>

      <div>
        <label for="bm-desc" class="mb-1 block text-xs font-medium text-slate-300">{{ L('简短描述（选填）', 'Description (optional)') }}</label>
        <input
          id="bm-desc"
          v-model="form.description"
          type="text"
          maxlength="160"
          :placeholder="L('例如：代码托管与开源项目平台', 'e.g. Code hosting and open-source platform')"
          class="w-full rounded-xl border border-slate-800 bg-slate-950 px-3 py-2 text-xs text-white placeholder:text-slate-500 focus:border-sky-500 focus:outline-none"
        />
      </div>

      <div>
        <label for="bm-icon" class="mb-1 block text-xs font-medium text-slate-300">{{ L('自定义图标链接（选填，留空自动抓取站点 Favicon）', 'Custom Icon URL (optional; leave blank to auto-fetch favicon)') }}</label>
        <input
          id="bm-icon"
          v-model="form.icon"
          type="url"
          placeholder="https://example.com/favicon.png"
          class="w-full rounded-xl border border-slate-800 bg-slate-950 px-3 py-2 text-xs text-white placeholder:text-slate-500 focus:border-sky-500 focus:outline-none"
        />
      </div>

      <p v-if="formError" class="rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-300">
        {{ formError }}
      </p>

      <div class="flex items-center justify-end gap-2 border-t border-slate-800 pt-4">
        <button
          type="button"
          @click="emit('close')"
          class="rounded-xl border border-slate-700 bg-slate-800 px-4 py-2 text-xs font-medium text-slate-300 hover:text-white transition"
        >
          {{ L('取消', 'Cancel') }}
        </button>
        <button
          type="submit"
          class="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-white hover:bg-sky-400 transition"
        >
          <Save class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ L('保存网址', 'Save Bookmark') }}</span>
        </button>
      </div>
    </form>
  </BaseDialog>
</template>
