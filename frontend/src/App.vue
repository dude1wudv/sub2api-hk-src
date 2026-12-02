<script setup lang="ts">
import { useRouter, useRoute } from 'vue-router'
import { computed, onMounted, onBeforeUnmount, provide, watch } from 'vue'
import Toast from '@/components/common/Toast.vue'
import NavigationProgress from '@/components/common/NavigationProgress.vue'
import WorkspaceHost from '@/hk/WorkspaceHost.vue'
import { useWorkspaceChrome, workspaceChromeKey } from '@/hk/useWorkspaceChrome'
import AdminComplianceDialog from '@/components/admin/AdminComplianceDialog.vue'
import { resolveRouteDocumentTitle } from '@/router/title'
import AnnouncementPopup from '@/components/common/AnnouncementPopup.vue'
import { useAppStore, useAuthStore, useSubscriptionStore, useAnnouncementStore, useAdminComplianceStore, useAdminSettingsStore } from '@/stores'
import { getSetupStatus } from '@/api/setup'
import { updateFavicon } from '@/utils/branding'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { resolveSiteBillingMode } from '@/utils/siteBillingMode'

const router = useRouter()
const route = useRoute()
const chrome = useWorkspaceChrome()
provide(workspaceChromeKey, chrome)
const appStore = useAppStore()
const authStore = useAuthStore()
const subscriptionStore = useSubscriptionStore()
const announcementStore = useAnnouncementStore()
const adminComplianceStore = useAdminComplianceStore()
const adminSettingsStore = useAdminSettingsStore()
const whiteLabel = computed(() => {
  const activeRoute = route.matched.length ? route : router.resolve(router.options.history.location)
  return activeRoute.meta.whiteLabel === true
})

function updateDocumentTitle() {
  if (whiteLabel.value) return
  const customMenuItems = [
    ...(appStore.cachedPublicSettings?.custom_menu_items ?? []),
    ...(authStore.isAdmin ? adminSettingsStore.customMenuItems : []),
  ]
  document.title = resolveRouteDocumentTitle(route, chrome.brandName.value, customMenuItems, {
    billingMode: resolveSiteBillingMode(appStore.cachedPublicSettings),
  })
}

// Watch for site settings changes and update favicon/title
watch(
  [() => appStore.siteLogo, chrome.userSurface, whiteLabel],
  ([newLogo, userSurface, isolated]) => {
    if (isolated) return
    updateFavicon(userSurface ? '/patrick-mark.svg' : (newLogo || '/logo.svg'))
  },
  { immediate: true }
)

watch(
  [
    () => route.fullPath,
    chrome.brandName,
    () => route.meta.title,
    () => route.meta.titleKey,
    () => appStore.siteName,
    () => appStore.cachedPublicSettings?.custom_menu_items,
    () => appStore.cachedPublicSettings?.subscription_enabled,
    () => appStore.cachedPublicSettings?.payment_balance_disabled,
    () => authStore.isAdmin,
    () => adminSettingsStore.customMenuItems,
  ],
  updateDocumentTitle,
  { deep: true }
)

// Watch for authentication state and manage subscription data + announcements
function onVisibilityChange() {
  if (!whiteLabel.value && document.visibilityState === 'visible' && authStore.isAuthenticated) {
    announcementStore.fetchAnnouncements()
  }
}

function onAdminComplianceRequired(event: Event) {
  const detail = (event as CustomEvent<Record<string, string>>).detail || {}
  adminComplianceStore.requireAcknowledgement(detail)
}

// 订阅功能开关（opt-out）。关闭后不再预加载/轮询订阅接口；开关在登录后才到达时补启动，反向则清空。
const subscriptionFeatureEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.subscription))

function startSubscriptionSync() {
  subscriptionStore.fetchActiveSubscriptions().catch((error) => {
    console.error('Failed to preload subscriptions:', error)
  })
  subscriptionStore.startPolling()
}

watch(subscriptionFeatureEnabled, (enabled) => {
  if (whiteLabel.value || !authStore.isAuthenticated) return
  if (enabled) {
    startSubscriptionSync()
  } else {
    subscriptionStore.clear()
  }
})

watch(
  [() => authStore.isAuthenticated, whiteLabel],
  ([isAuthenticated, isolated], [wasAuthenticated, wasIsolated]) => {
    if (isolated) {
      subscriptionStore.stopPolling()
      document.removeEventListener('visibilitychange', onVisibilityChange)
      return
    }
    if (isAuthenticated) {
      if (authStore.isAdmin) {
        adminComplianceStore.fetchStatus().catch((error) => {
          console.error('Failed to fetch admin compliance status:', error)
        })
      }

      // User logged in: preload subscriptions and start polling (skipped when the
      // subscription feature is switched off; see the flag watcher below)
      if (subscriptionFeatureEnabled.value) {
        startSubscriptionSync()
      }

      // Announcements: new login vs page refresh restore
      if (wasAuthenticated === false && !wasIsolated) {
        // New login: delay 3s then force fetch
        setTimeout(() => {
          if (!whiteLabel.value && authStore.isAuthenticated) announcementStore.fetchAnnouncements(true)
        }, 3000)
      } else {
        // Page refresh restore (oldValue was undefined)
        announcementStore.fetchAnnouncements()
      }

      // Register visibility change listener
      document.addEventListener('visibilitychange', onVisibilityChange)
    } else {
      // User logged out: clear data and stop polling
      subscriptionStore.clear()
      announcementStore.reset()
      adminComplianceStore.reset()
      document.removeEventListener('visibilitychange', onVisibilityChange)
    }
  },
  { immediate: true }
)

// Route change trigger (throttled by store)
const removeAnnouncementHook = router.afterEach((to) => {
  if (!to.meta.whiteLabel && authStore.isAuthenticated) {
    announcementStore.fetchAnnouncements()
  }
})

onBeforeUnmount(() => {
  removeAnnouncementHook()
  document.removeEventListener('visibilitychange', onVisibilityChange)
  window.removeEventListener('admin-compliance-required', onAdminComplianceRequired)
})

async function loadWorkspaceSettings() {
  // Check if setup is needed
  try {
    const status = await getSetupStatus()
    if (!whiteLabel.value && status.needs_setup && route.path !== '/setup') {
      router.replace('/setup')
      return
    }
  } catch {
    // If setup endpoint fails, assume normal mode and continue
  }

  // Load public settings into appStore (will be cached for other components)
  if (whiteLabel.value) return
  await appStore.fetchPublicSettings()

  // Re-resolve document title now that site settings are available
  updateDocumentTitle()
}

watch(whiteLabel, (isolated) => {
  if (!isolated && !appStore.publicSettingsLoaded) void loadWorkspaceSettings()
})

onMounted(() => {
  window.addEventListener('admin-compliance-required', onAdminComplianceRequired)
  if (!whiteLabel.value) void loadWorkspaceSettings()
})
</script>

<template>
  <NavigationProgress />
  <WorkspaceHost />
  <template v-if="!whiteLabel">
    <Toast />
    <AnnouncementPopup />
    <AdminComplianceDialog />
  </template>
</template>
