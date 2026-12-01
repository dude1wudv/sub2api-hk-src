<template>
  <div class="flex min-h-screen flex-col items-center justify-center bg-slate-50 px-4 py-10 text-slate-900 dark:bg-slate-950 dark:text-slate-100">
    <div class="w-full max-w-md rounded-2xl border border-slate-200 bg-white p-7 shadow-lg dark:border-slate-800 dark:bg-slate-900">
      <div class="mb-6 flex items-center justify-between gap-2">
        <div class="flex items-center gap-2.5">
          <span class="inline-flex h-9 w-9 items-center justify-center rounded-xl bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-900">
            <Icon name="chartBar" size="sm" aria-hidden="true" />
          </span>
          <div>
            <h1 class="text-lg font-semibold tracking-tight text-slate-900 dark:text-slate-100">
              {{ title || copy('API 用量控制台', 'API Usage Console') }}
            </h1>
            <p class="text-xs text-slate-500 dark:text-slate-400">
              {{ copy('专属凭证用量与请求账单查询', 'Dedicated key usage & billing console') }}
            </p>
          </div>
        </div>
        <div class="flex items-center gap-1.5">
          <button
            type="button"
            class="rounded-lg border border-slate-200 px-2 py-1 text-xs font-medium text-slate-600 hover:bg-slate-100 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
            @click="emit('toggle-locale')"
          >
            {{ zh ? 'EN' : '中文' }}
          </button>
          <button
            type="button"
            class="rounded-lg border border-slate-200 p-1.5 text-slate-600 hover:bg-slate-100 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
            :aria-label="copy('切换深浅色主题', 'Toggle theme')"
            @click="emit('toggle-theme')"
          >
            <Icon :name="dark ? 'sun' : 'moon'" size="xs" aria-hidden="true" />
          </button>
        </div>
      </div>

      <form class="space-y-4" @submit.prevent="submit">
        <label class="block space-y-1.5">
          <span class="text-xs font-medium text-slate-700 dark:text-slate-300">{{ copy('登录账号', 'Username') }}</span>
          <input
            v-model.trim="username"
            type="text"
            autocomplete="username"
            required
            :disabled="submitting"
            :placeholder="copy('请输入账号', 'Enter username')"
            class="w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2.5 text-sm text-slate-900 outline-none transition focus:border-slate-900 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100 dark:focus:border-slate-400"
          />
        </label>

        <label class="block space-y-1.5">
          <span class="text-xs font-medium text-slate-700 dark:text-slate-300">{{ copy('登录密码', 'Password') }}</span>
          <input
            v-model="password"
            type="password"
            autocomplete="current-password"
            required
            :disabled="submitting"
            :placeholder="copy('请输入密码', 'Enter password')"
            class="w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2.5 text-sm text-slate-900 outline-none transition focus:border-slate-900 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100 dark:focus:border-slate-400"
          />
        </label>

        <p v-if="error" role="alert" class="rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs text-rose-700 dark:border-rose-900/60 dark:bg-rose-950/40 dark:text-rose-300">
          {{ error }}
        </p>

        <button
          type="submit"
          :disabled="submitting || !username || !password"
          class="inline-flex w-full items-center justify-center rounded-xl bg-slate-900 px-4 py-2.5 text-sm font-medium text-white transition hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-50 dark:bg-slate-100 dark:text-slate-900 dark:hover:bg-white"
        >
          {{ submitting ? copy('登录中…', 'Signing in…') : copy('登录查看用量', 'Sign in') }}
        </button>
      </form>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{
  title: string
  submitting: boolean
  error: string
  zh: boolean
  dark: boolean
}>()

const emit = defineEmits<{
  submit: [payload: { username: string; password: string }]
  'toggle-locale': []
  'toggle-theme': []
}>()

const copy = (zhText: string, enText: string) => (props.zh ? zhText : enText)
const username = ref('')
const password = ref('')

function submit() {
  if (!username.value || !password.value || props.submitting) return
  emit('submit', { username: username.value, password: password.value })
}
</script>
