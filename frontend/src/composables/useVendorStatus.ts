import { computed, onUnmounted, ref } from 'vue'
import { vendorStatusAPI, type VendorStatusItem, type VendorStatusSnapshot } from '@/api/vendorStatus'

const REFRESH_COOLDOWN_MS = 30_000

export function useVendorStatus() {
  const snapshot = ref<VendorStatusSnapshot | null>(null)
  const loading = ref(false)
  const refreshing = ref(false)
  const error = ref('')
  const cooldownSeconds = ref(0)
  let cooldownTimer: ReturnType<typeof setInterval> | null = null

  const vendors = computed<VendorStatusItem[]>(() => snapshot.value?.vendors ?? [])
  const activeIncidentCount = computed(() => snapshot.value?.active_incident_count ?? 0)
  const affectedVendors = computed(() =>
    vendors.value.filter(v => v.status === 'degraded' || v.status === 'outage' || v.status === 'maintenance'),
  )

  function startCooldown() {
    if (cooldownTimer) clearInterval(cooldownTimer)
    const until = Date.now() + REFRESH_COOLDOWN_MS
    cooldownSeconds.value = Math.ceil(REFRESH_COOLDOWN_MS / 1000)
    cooldownTimer = setInterval(() => {
      const remaining = Math.max(0, Math.ceil((until - Date.now()) / 1000))
      cooldownSeconds.value = remaining
      if (remaining === 0 && cooldownTimer) {
        clearInterval(cooldownTimer)
        cooldownTimer = null
      }
    }, 1000)
  }

  async function load(forceRefresh = false) {
    if (forceRefresh && (refreshing.value || cooldownSeconds.value > 0)) return
    if (!forceRefresh && loading.value) return
    error.value = ''
    if (forceRefresh) refreshing.value = true
    else loading.value = true
    try {
      snapshot.value = await vendorStatusAPI.getSnapshot(forceRefresh)
      if (forceRefresh) startCooldown()
    } catch {
      error.value = 'load_failed'
    } finally {
      loading.value = false
      refreshing.value = false
    }
  }

  onUnmounted(() => {
    if (cooldownTimer) {
      clearInterval(cooldownTimer)
      cooldownTimer = null
    }
  })

  return {
    snapshot,
    vendors,
    affectedVendors,
    activeIncidentCount,
    loading,
    refreshing,
    error,
    cooldownSeconds,
    load,
  }
}
