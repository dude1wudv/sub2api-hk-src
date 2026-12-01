<template>
  <div v-if="metaLoading" class="flex min-h-screen items-center justify-center bg-slate-50 text-sm text-slate-500 dark:bg-slate-950 dark:text-slate-400">
    {{ copy('正在加载控制台…', 'Loading console…') }}
  </div>

  <div v-else-if="unavailable || metaFailed" class="flex min-h-screen items-center justify-center bg-slate-50 px-4 dark:bg-slate-950">
    <div class="w-full max-w-md rounded-2xl border border-slate-200 bg-white p-7 text-center shadow-sm dark:border-slate-800 dark:bg-slate-900">
      <h1 class="text-lg font-semibold text-slate-900 dark:text-slate-100">
        {{ copy('专属查询门户暂不可用', 'Usage console unavailable') }}
      </h1>
      <p class="mt-2 text-sm text-slate-500 dark:text-slate-400">
        {{ metaFailed
          ? copy('加载失败，请重试。', 'Loading failed. Please try again.')
          : copy('该链接可能已失效、密钥已被禁用或已过期。请联系密钥提供方获取最新链接。', 'This link may be invalid, or the API key has been disabled or expired. Please contact your provider.') }}
      </p>
      <button v-if="metaFailed" type="button" class="btn btn-secondary mt-4" @click="initPortal">
        {{ copy('重试', 'Retry') }}
      </button>
    </div>
  </div>

  <DownstreamLoginCard
    v-else-if="!authenticated"
    :key="`login-${slug}`"
    :title="portalTitle"
    :submitting="loggingIn"
    :error="loginError"
    :zh="zh"
    :dark="dark"
    @submit="handleLogin"
    @toggle-locale="toggleLocale"
    @toggle-theme="toggleTheme"
  />

  <DownstreamDashboard
    v-else
    :key="`dashboard-${slug}`"
    :slug="slug"
    :title="portalTitle"
    :zh="zh"
    :dark="dark"
    @session-expired="handleSessionExpired"
    @logout="handleLogout"
    @toggle-locale="toggleLocale"
    @toggle-theme="toggleTheme"
  />
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { downstreamAPI, DownstreamApiError } from '@/api/downstream'
import { useColorMode } from '@/composables/useColorMode'
import { setLocale } from '@/i18n'
import { updateDownstreamBranding } from '@/utils/branding'
import DownstreamLoginCard from './DownstreamLoginCard.vue'
import DownstreamDashboard from './DownstreamDashboard.vue'

const route = useRoute()
const { locale } = useI18n()

const slug = computed(() => String(route.params.slug || '').trim())
const zh = computed(() => String(locale.value || '').startsWith('zh'))
const copy = (zhText: string, enText: string) => (zh.value ? zhText : enText)

const { isDark: dark, toggleMode: toggleTheme } = useColorMode()
const metaLoading = ref(true)
const unavailable = ref(false)
const metaFailed = ref(false)
const title = ref('')
const portalTitle = computed(() => title.value && title.value !== 'API Usage Console'
  ? title.value
  : copy('API 用量控制台', 'API Usage Console'))
const authenticated = ref(false)
const loggingIn = ref(false)
const loginFailure = ref<'credentials' | 'expired' | 'rate' | 'request' | ''>('')
const retryAfter = ref<number>()
const loginError = computed(() => {
  switch (loginFailure.value) {
    case 'credentials': return copy('账号或密码错误', 'Invalid username or password')
    case 'expired': return copy('登录状态已失效，请重新登录', 'Session expired, please sign in again')
    case 'rate': return retryAfter.value
      ? copy(`尝试次数过多，请在约 ${retryAfter.value} 秒后重试`, `Too many attempts. Try again in about ${retryAfter.value}s.`)
      : copy('尝试次数过多，请稍后重试', 'Too many attempts. Try again later.')
    case 'request': return copy('登录失败，请稍后重试', 'Sign-in failed. Try again later.')
    default: return ''
  }
})
let portalRequest: AbortController | undefined

function toggleLocale() {
  return setLocale(zh.value ? 'en' : 'zh')
}

async function initPortal() {
  portalRequest?.abort()
  const controller = new AbortController()
  portalRequest = controller
  const currentSlug = slug.value
  metaLoading.value = true
  unavailable.value = false
  metaFailed.value = false
  title.value = ''
  loginFailure.value = ''
  loggingIn.value = false
  authenticated.value = false
  try {
    const meta = await downstreamAPI.getMeta(currentSlug, controller.signal)
    if (controller.signal.aborted) return
    if (!meta?.available) {
      unavailable.value = true
      downstreamAPI.clearToken(currentSlug)
      return
    }
    title.value = meta.title
    authenticated.value = Boolean(downstreamAPI.getToken(currentSlug))
  } catch {
    if (!controller.signal.aborted) metaFailed.value = true
  } finally {
    if (!controller.signal.aborted) metaLoading.value = false
  }
}

async function handleLogin(payload: { username: string; password: string }) {
  const signal = portalRequest?.signal
  if (!signal || signal.aborted || loggingIn.value) return
  const currentSlug = slug.value
  loggingIn.value = true
  loginFailure.value = ''
  try {
    const res = await downstreamAPI.login(currentSlug, payload.username, payload.password, signal)
    if (signal.aborted) return
    if (!res?.token) throw new Error('Missing downstream token')
    downstreamAPI.setToken(currentSlug, res.token)
    if (res.title) title.value = res.title
    authenticated.value = true
  } catch (err) {
    if (signal.aborted) return
    if (err instanceof DownstreamApiError) {
      if (err.status === 429) {
        retryAfter.value = err.retryAfterSeconds
        loginFailure.value = 'rate'
      } else if (err.code === 'DOWNSTREAM_PORTAL_UNAVAILABLE') {
        downstreamAPI.clearToken(currentSlug)
        title.value = ''
        unavailable.value = true
      } else {
        loginFailure.value = err.code === 'DOWNSTREAM_INVALID_CREDENTIALS' ? 'credentials' : 'request'
      }
    } else {
      loginFailure.value = 'request'
    }
  } finally {
    if (!signal.aborted) loggingIn.value = false
  }
}

function handleSessionExpired(status: number) {
  downstreamAPI.clearToken(slug.value)
  authenticated.value = false
  if (status === 403) {
    title.value = ''
    unavailable.value = true
  } else {
    loginFailure.value = 'expired'
  }
}

function handleLogout() {
  downstreamAPI.clearToken(slug.value)
  authenticated.value = false
  loginFailure.value = ''
}

watch(slug, initPortal, { immediate: true, flush: 'sync' })
watch(portalTitle, (currentTitle) => updateDownstreamBranding(currentTitle), { immediate: true })
onBeforeUnmount(() => portalRequest?.abort())
</script>
