import { apiClient } from '@/api/client'
import { getMatrix, type MonitorDimensions, type MonitorRange } from '@/api/channelMonitorV2'
import {
  getAccountAvailabilityStats,
  listAlertEvents,
  listAlertRules,
  type MetricType,
} from '@/api/admin/ops'
import { list as listPlugins } from '@/api/admin/plugins'

export const accountAlertLabels: Partial<Record<MetricType, [string, string]>> = {
  account_rate_limited_count: ['限流账号数', 'Rate-limited accounts'],
  account_quota_exceeded_count: ['配额耗尽账号数', 'Quota-exhausted accounts'],
  account_error_count: ['异常账号数', 'Failed accounts'],
  account_error_ratio: ['异常账号比例', 'Failed account ratio'],
  account_temp_unscheduled_count: ['临时停用账号数', 'Temporarily unscheduled accounts'],
  overload_account_count: ['过载账号数', 'Overloaded accounts'],
  group_available_accounts: ['分组可用账号数', 'Available accounts in group'],
  group_available_ratio: ['分组可用账号比例', 'Available account ratio in group'],
  group_rate_limit_ratio: ['分组限流比例', 'Rate-limited account ratio in group'],
}

export async function loadAccountDiagnostics() {
  const data = await getAccountAvailabilityStats()
  return {
    enabled: data.enabled,
    timestamp: data.timestamp,
    platforms: Object.values(data.platform ?? {}),
    affected: Object.values(data.account ?? {})
      .filter((account) => !account.is_available)
      .map((account) => ({
        id: account.account_id,
        name: account.account_name,
        platform: account.platform,
        limited: account.is_rate_limited,
        quotaExceeded: account.is_quota_exceeded === true,
        resetAt: account.is_rate_limited ? account.rate_limit_reset_at : undefined,
        overloaded: account.is_overloaded,
        overloadUntil: account.overload_until,
        unscheduledUntil: account.temp_unschedulable_until,
        failed: account.has_error,
      })),
  }
}

export async function loadConnectorEvidence() {
  return (await listPlugins() ?? []).map((plugin) => ({
    id: plugin.id,
    name: plugin.name,
    version: plugin.version,
    state: plugin.state,
    healthy: plugin.runtime_healthy,
    updatedAt: plugin.updated_at,
    bindings: (plugin.bindings ?? []).map((binding) => ({
      id: binding.id,
      platform: binding.platform,
      enabled: binding.enabled,
      capability: binding.capability,
      rollout: binding.rollout_percent,
    })),
  }))
}

export async function loadAccountAlerts() {
  const [ruleData, eventData] = await Promise.all([
    listAlertRules(),
    listAlertEvents({ limit: 100, time_range: '7d' }),
  ])
  const rules = (ruleData ?? []).filter((rule) => accountAlertLabels[rule.metric_type])
  const ruleIds = new Set(rules.map((rule) => rule.id))
  return {
    rules: rules.map(({ id, name, enabled, metric_type, operator, threshold, notify_email }) => ({
      id, name, enabled, metric_type, operator, threshold, notify_email,
    })),
    events: (eventData ?? [])
      .filter((event) => ruleIds.has(event.rule_id))
      .map(({ id, rule_id, status, severity, fired_at, resolved_at, email_sent }) => ({
        id, rule_id, status, severity, fired_at, resolved_at, email_sent,
      })),
  }
}

export async function loadUpstreamHealth(range: MonitorRange, signal: AbortSignal) {
  return getMatrix({ range, groupIds: [], platforms: [], models: [] }, 'platform', true, signal)
}

interface ModelManifest {
  platforms: Array<{ platform: string; models: string[] | null }>
  observed: MonitorDimensions['models']
}

export async function loadModelManifest(range: MonitorRange, signal: AbortSignal) {
  const { data } = await apiClient.get<ModelManifest>('/admin/channel-monitor-v2/model-manifest', {
    params: { range },
    signal,
  })
  const byPlatform = new Map<string, Map<string, number>>()
  for (const model of data.observed) {
    if (!model.platform) continue
    const observed = byPlatform.get(model.platform) ?? new Map<string, number>()
    observed.set(model.value, model.request_count)
    byPlatform.set(model.platform, observed)
  }
  return data.platforms.map(({ platform, models }) => {
    const configured = new Set(models)
    const observed = byPlatform.get(platform) ?? new Map<string, number>()
    const unidentified = observed.get('__other__') ?? 0
    observed.delete('__other__')
    const modelNames = [...new Set([...configured, ...observed.keys()])].sort((a, b) => a.localeCompare(b))
    return {
      platform,
      automatic: configured.size === 0,
      unidentified,
      models: modelNames.map((name) => ({
        name,
        configured: configured.has(name),
        requests: observed.get(name) ?? 0,
      })),
    }
  })
}
