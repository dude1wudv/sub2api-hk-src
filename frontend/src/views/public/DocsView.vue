<template>
  <DocsLayout
    :pages="pages"
    :locale="locale"
    :site-name="app.siteName || 'patrickapi'"
    :site-logo="app.siteLogo"
    :home-href="homeHref"
    :console-href="consoleHref"
    :console-label="consoleLabel"
    :models-href="modelsHref"
    :key-href="keyHref"
    :authenticated="auth.isAuthenticated"
    :dark="isDark"
    :legacy-sections="legacySections"
    :route-path="route.fullPath"
    :push-route="pushRoute"
    @toggle-theme="toggleMode"
  >
    <template v-if="!app.siteLogo" #brand-mark>
      <PatrickBrand compact />
    </template>
    <template #locale>
      <LocaleSwitcher />
    </template>
  </DocsLayout>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { getAPIBaseURL } from '@/api/url'
import PatrickBrand from '@/components/brand/PatrickBrand.vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import DocsLayout from '@/components/docs/DocsLayout.vue'
import { useColorMode } from '@/composables/useColorMode'
import { usePatrickApiBase } from '@/composables/usePatrickApiBase'
import { getApiDocs } from '@/data/apiDocs'
import { useAppStore, useAuthStore } from '@/stores'

const app = useAppStore()
const auth = useAuthStore()
const route = useRoute()
const router = useRouter()
const { locale } = useI18n()
const { apiRoot } = usePatrickApiBase()
const { isDark, toggleMode } = useColorMode()

const legacySections = {
  quickstart: 'quick-start',
  connection: 'quick-start#connection',
  models: 'models',
  integrations: 'integrations',
  troubleshooting: 'troubleshooting',
}

const homeHref = router.resolve('/home').href
const consoleHref = computed(() => {
  if (!auth.isAuthenticated) return router.resolve('/login').href
  return router.resolve(auth.isAdmin ? '/admin/dashboard' : '/dashboard').href
})
const consoleLabel = computed(() => auth.isAuthenticated
  ? undefined
  : (locale.value.startsWith('zh') ? '登录' : 'Sign in'))
const keyHref = computed(() => auth.isAuthenticated
  ? router.resolve('/keys').href
  : router.resolve({ path: '/login', query: { redirect: '/keys' } }).href)
const modelsHref = computed(() => {
  const settings = app.cachedPublicSettings
  if (settings?.model_plaza_enabled && (auth.isAuthenticated || !settings.model_plaza_require_auth)) {
    return router.resolve('/model-plaza').href
  }
  return undefined
})

function pushRoute(href: string) {
  void router.push(href)
}

const consoleBase = new URL(getAPIBaseURL(), window.location.origin).href
const pages = computed(() => getApiDocs(locale.value, apiRoot.value, {
  consoleBase,
  modelsHref: modelsHref.value,
  usageHref: auth.isAuthenticated ? router.resolve('/usage').href : undefined,
}))
</script>
