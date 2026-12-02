import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router'
import { isRouteLoadError } from './router/routeLoadError'
import i18n, { initI18n } from './i18n'
import { useAppStore } from '@/stores/app'
import { updateDownstreamBranding, updateFavicon } from '@/utils/branding'
import { initHkFrontend } from './hk/bootstrap'
import './style.css'

async function bootstrap() {
  // Apply theme class globally before app mount to keep all routes consistent.
  initHkFrontend()

  const app = createApp(App)
  const pinia = createPinia()
  app.use(pinia)

  // Initialize settings from injected config BEFORE mounting (prevents flash)
  // This must happen after pinia is installed but before router and i18n
  const appStore = useAppStore()
  appStore.initFromInjectedConfig()

  // Set document title immediately after config is loaded
  if (router.resolve(router.options.history.location).meta.whiteLabel) {
    updateDownstreamBranding()
  } else {
    if (appStore.siteName && appStore.siteName !== 'Sub2API') {
      document.title = `${appStore.siteName} - AI API Gateway`
    }
    updateFavicon(appStore.siteLogo)
  }

  await initI18n()

  app.use(router)
  app.use(i18n)

  // 等待路由器完成初始导航后再挂载，避免竞态条件导致的空白渲染
  try {
    await router.isReady()
  } catch (error) {
    if (!isRouteLoadError(error)) throw error
    // Mount the recovery control even when the first route could not load.
  }
  app.mount('#app')
}

bootstrap()
