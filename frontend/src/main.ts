import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router'
import { isRouteLoadError } from './router/routeLoadError'
import i18n, { initI18n } from './i18n'
import { useAppStore } from '@/stores/app'
import { updateDownstreamBranding, updateFavicon } from '@/utils/branding'
import { isIOSDevice } from '@/utils/device'
import { initHkFrontend } from './hk/bootstrap'
import './style.css'

function initIOSViewportZoomFix() {
  // iOS Safari 在输入框字号小于 16px 时聚焦会自动放大页面，且失焦后不会恢复。
  // 仅在 iOS 设备上注入，避免影响 Android Chrome 的手动缩放能力。
  if (!isIOSDevice()) return

  const viewport = document.querySelector('meta[name="viewport"]')
  if (!viewport) return

  const content = viewport.getAttribute('content') || ''
  if (/maximum-scale/i.test(content)) return
  viewport.setAttribute('content', content + ', maximum-scale=1.0')
}

function initVitePreloadErrorRecovery() {
  // 热升级后，旧标签页按需加载被替换的静态资源时自动刷新一次。
  window.addEventListener('vite:preloadError', (event) => {
    const reloadKey = 'chunk_reload_attempted'
    const lastReload = sessionStorage.getItem(reloadKey)
    const now = Date.now()
    if (!lastReload || now - parseInt(lastReload, 10) > 10000) {
      event.preventDefault()
      sessionStorage.setItem(reloadKey, now.toString())
      window.location.reload()
    }
  })
}

async function bootstrap() {
  // Apply theme class globally before app mount to keep all routes consistent.
  initHkFrontend()
  initIOSViewportZoomFix()
  initVitePreloadErrorRecovery()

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
