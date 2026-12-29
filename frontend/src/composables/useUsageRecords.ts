import { computed, onBeforeUnmount, onMounted, shallowRef } from 'vue'
import { isUsageAbort } from '@/utils/portalUsage'

const STALE_AFTER_MS = 60_000

type UsagePage<T> = { items: T[]; total: number }

export function useUsageRecords<T>(onError?: (cause: unknown) => void) {
  const result = shallowRef<UsagePage<T> | null>(null)
  const error = shallowRef<{ cause: unknown } | null>(null)
  const pending = shallowRef<{ key: string; controller: AbortController } | null>(null)
  const loading = computed(() => pending.value !== null && result.value === null)
  const refreshing = computed(() => pending.value !== null && result.value !== null)
  let loadedKey: string | undefined
  let loadedAt = 0

  function isStale() {
    return loadedKey === undefined || Date.now() - loadedAt >= STALE_AFTER_MS
  }

  function cancel() {
    pending.value?.controller.abort()
    pending.value = null
  }

  function clear() {
    cancel()
    loadedKey = undefined
    result.value = null
    error.value = null
  }

  async function load<P extends object>(
    params: P,
    request: (params: P, signal: AbortSignal) => Promise<UsagePage<T>>,
    staleOnly = false,
    keepPrevious = false,
  ) {
    const key = JSON.stringify(params, Object.keys(params).sort())
    if (pending.value?.key === key) return
    if (staleOnly && key === loadedKey && !isStale()) return

    cancel()
    if (key !== loadedKey) {
      loadedKey = undefined
      if (!keepPrevious) result.value = null
    }
    error.value = null
    const current = { key, controller: new AbortController() }
    pending.value = current

    try {
      const page = await request(params, current.controller.signal)
      if (pending.value !== current) return
      loadedKey = key
      loadedAt = Date.now()
      result.value = page
    } catch (cause) {
      if (pending.value !== current || isUsageAbort(cause)) return
      error.value = { cause }
      onError?.(cause)
    } finally {
      if (pending.value === current) pending.value = null
    }
  }

  onBeforeUnmount(cancel)
  return { result, error, loading, refreshing, isStale, load, cancel, clear }
}

export function useUsageRecordsResume(refresh: () => void) {
  function resume() {
    if (document.visibilityState === 'visible') refresh()
  }

  onMounted(() => {
    document.addEventListener('visibilitychange', resume)
    window.addEventListener('focus', resume)
    window.addEventListener('pageshow', resume)
  })
  onBeforeUnmount(() => {
    document.removeEventListener('visibilitychange', resume)
    window.removeEventListener('focus', resume)
    window.removeEventListener('pageshow', resume)
  })
}
