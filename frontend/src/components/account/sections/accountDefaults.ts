import { apiClient } from '@/api/client'
import { reactive } from 'vue'
import { useI18n } from 'vue-i18n'

export interface CreateDefaults {
  pool_mode_enabled: boolean
  pool_mode_retry_count: number
  upstream_billing_probe_enabled: boolean | null
  upstream_billing_rate_sync_enabled: boolean
}
export interface ModelSettings {
  enabled: boolean
  default_enabled: boolean
  default_interval_hours: number
}
export interface ProbeSettings {
  enabled: boolean
  interval_minutes: number
  balance_interval_minutes: number
}
export const root = '/admin/accounts/'
export const createPath = root + 'create-defaults'
export const modelsPath = root + 'model-whitelist-auto-sync/settings'
export const probePath = root + 'upstream-billing-probe/settings'
export const getCreateDefaults = async () => (await apiClient.get<CreateDefaults>(createPath)).data
export const getModelSettings = async () => (await apiClient.get<ModelSettings>(modelsPath)).data

export function useAccountText() {
  const { locale } = useI18n()
  return (zh: string, en: string) => locale?.value?.startsWith('en') ? en : zh
}

export function readSyncOptions(extra?: Record<string, unknown>) {
  const models = extra?.model_whitelist_auto_sync as Record<string, unknown> | undefined
  return {
    whitelist: models ? models.enabled ? 'on' : 'off' : 'inherit',
    hours: (models?.interval_hours ?? '') as number | '',
    rateMinutes: (extra?.upstream_billing_probe_interval_minutes ?? '') as number | '',
    balanceMinutes: (extra?.upstream_billing_probe_balance_interval_minutes ?? '') as number | '',
    fallback: String(extra?.count_tokens_rate_limit_fallback ?? 'off')
  }
}
export type SyncOptions = ReturnType<typeof readSyncOptions>
export function syncExtra(options: SyncOptions, anthropic: boolean, original?: Record<string, unknown>) {
  const updates: Record<string, unknown> = {}
  const before = readSyncOptions(original)
  if (options.whitelist !== before.whitelist || options.hours !== before.hours) {
    updates.model_whitelist_auto_sync = options.whitelist === 'inherit' ? null : {
      enabled: options.whitelist === 'on', mode: 'whitelist',
      ...(options.hours === '' ? { use_global_default_interval: true } : { interval_hours: options.hours })
    }
  }
  if (options.rateMinutes !== before.rateMinutes) updates.upstream_billing_probe_interval_minutes = options.rateMinutes === '' ? null : options.rateMinutes
  if (options.balanceMinutes !== before.balanceMinutes) updates.upstream_billing_probe_balance_interval_minutes = options.balanceMinutes === '' ? null : options.balanceMinutes
  if (anthropic && options.fallback !== before.fallback) updates.count_tokens_rate_limit_fallback = options.fallback
  return updates
}

export function useSyncIntervals() {
  const values = reactive({ models: null as ModelSettings | null, probe: null as ProbeSettings | null, failed: false })
  Promise.all([getModelSettings(), apiClient.get<ProbeSettings>(probePath)]).then(([models, probe]) => {
    values.models = models
    values.probe = probe.data
  }).catch(() => { values.failed = true })
  return values
}
