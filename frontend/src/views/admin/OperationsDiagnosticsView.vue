<template>
  <div class="admin-page space-y-5 text-[var(--atelier-ink)]" data-admin-page="diagnostics">
    <header class="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--atelier-border)] pb-4">
      <h1 class="text-xl font-semibold">{{ text('运营诊断', 'Operations diagnostics') }}</h1>
      <div class="flex flex-wrap items-center gap-2">
        <UiSegmented v-if="monitorMode === 'v2'" v-model="range" :options="rangeOptions" size="sm" :aria-label="text('观测时段', 'Observation range')" />
        <UiButton type="button" size="sm" variant="secondary" :disabled="loading" @click="refresh">
          {{ loading ? t('common.loading') : t('common.refresh') }}
        </UiButton>
      </div>
    </header>

    <section class="atelier-surface space-y-3 p-4 sm:p-5" aria-labelledby="diagnostics-upstream">
      <header class="flex flex-wrap items-center justify-between gap-2">
        <h2 id="diagnostics-upstream" class="font-semibold">{{ text('上游健康', 'Upstream health') }}</h2>
        <div class="flex flex-wrap gap-x-4 gap-y-1 text-sm">
          <RouterLink class="diagnostics-link" :to="monitorMode === 'v1' ? '/monitor' : { path: '/monitor', query: { range } }">{{ text('渠道监控', 'Channel monitor') }}</RouterLink>
          <RouterLink class="diagnostics-link" :to="{ path: '/admin/ops', query: { open_error_details: '1', error_type: 'upstream' } }">
            {{ text('上游错误记录', 'Upstream error records') }}
          </RouterLink>
        </div>
      </header>
      <template v-if="monitorMode === 'v1'">
        <p class="diagnostics-note">{{ text('当前使用主动探针，下方显示最近一次探测结果。', 'Active probes are in use. These are their latest results.') }}</p>
        <p v-if="probes.error" class="diagnostics-notice" role="status">{{ text('主动探针读取失败。', 'Active probes could not be loaded.') }}</p>
        <div v-if="probes.data?.items.length" class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
          <article v-for="probe in probes.data.items" :key="probe.id" class="min-w-0 rounded-xl border border-[var(--atelier-border)] p-3 [overflow-wrap:anywhere]">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <h3 class="break-words font-medium">{{ probe.name }}</h3>
              <span class="text-xs">{{ statusLabel(probe.primary_status) }}</span>
            </div>
            <p class="diagnostics-note mt-1 break-words">{{ providerLabel(probe.provider) }} · {{ probe.primary_model }}</p>
            <dl class="mt-2 grid grid-cols-3 gap-2 text-xs">
              <div><dt class="diagnostics-note">{{ text('探测延迟', 'Probe latency') }}</dt><dd>{{ formatMonitorMs(probe.primary_latency_ms) }}</dd></div>
              <div><dt class="diagnostics-note">{{ text('近 7 天可用率', '7-day availability') }}</dt><dd>{{ formatAvailability(probe) }}</dd></div>
              <div><dt class="diagnostics-note">{{ text('最近探测', 'Last probe') }}</dt><dd>{{ date(probe.last_checked_at) }}</dd></div>
            </dl>
          </article>
        </div>
        <p v-else-if="probes.data" class="diagnostics-note">{{ text('暂无已启用的主动探针。', 'No active probes are configured.') }}</p>
      </template>
      <p v-else-if="health.error" class="diagnostics-notice" role="status">{{ text('V2 监控数据读取失败，请检查渠道监控模式和权限。', 'V2 monitor data could not be loaded. Check the monitor mode and permissions.') }}</p>
      <template v-else-if="health.data">
        <p class="diagnostics-note">
          {{ text('数据截至', 'Data through') }} {{ date(health.data.coverage.data_through) }}
          <span v-if="!health.data.coverage.coverage_complete"> · {{ text('所选时段覆盖不完整', 'Partial coverage for this range') }}</span>
        </p>
        <div v-if="health.data.items.length" class="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
          <article v-for="row in health.data.items" :key="row.platform" class="rounded-xl border border-[var(--atelier-border)] p-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <RouterLink class="diagnostics-link font-medium" :to="{ path: '/monitor', query: { range, platform: row.platform } }">
                {{ providerLabel(row.platform) }}
              </RouterLink>
              <span class="text-xs">{{ healthName(row.health.overall) }}</span>
            </div>
            <dl class="mt-2 grid grid-cols-3 gap-2 text-xs">
              <div><dt class="diagnostics-note">{{ text('请求量', 'Requests') }}</dt><dd>{{ number(row.metrics.request_count) }}</dd></div>
              <div><dt class="diagnostics-note">{{ text('上游影响请求', 'Upstream affected') }}</dt><dd>{{ number(row.metrics.upstream_affected_requests) }}</dd></div>
              <div><dt class="diagnostics-note">{{ text('首字延迟 P50', 'TTFT P50') }}</dt><dd>{{ formatMonitorMs(row.metrics.ttft.p50_ms) }}</dd></div>
            </dl>
          </article>
        </div>
        <p v-else class="diagnostics-note">{{ text('该时段暂无上游样本。', 'No upstream samples in this range.') }}</p>
        <div v-if="recentUpstreamImpact.length" class="space-y-2 border-t border-[var(--atelier-border)] pt-3">
          <h3 class="text-sm font-semibold">{{ text('近期上游影响时段', 'Recent upstream impact windows') }}</h3>
          <table class="atelier-table diagnostics-table">
            <thead><tr><th>{{ text('时段起点', 'Window start') }}</th><th>{{ text('上游', 'Provider') }}</th><th>{{ text('受影响请求', 'Affected requests') }}</th></tr></thead>
            <tbody>
              <tr v-for="bucket in recentUpstreamImpact" :key="JSON.stringify([bucket.platform, bucket.start])">
                <td>{{ date(bucket.start) }}</td>
                <td>{{ providerLabel(bucket.platform) }}</td>
                <td>{{ number(bucket.affected) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </section>

    <section class="atelier-surface space-y-4 p-4 sm:p-5" aria-labelledby="diagnostics-accounts">
      <header class="flex flex-wrap items-center justify-between gap-2">
        <h2 id="diagnostics-accounts" class="font-semibold">{{ text('账号可用性与恢复告警', 'Account availability and recovery alerts') }}</h2>
        <div class="flex flex-wrap gap-x-4 gap-y-1 text-sm">
          <RouterLink class="diagnostics-link" to="/admin/accounts">{{ text('账号管理', 'Accounts') }}</RouterLink>
          <RouterLink class="diagnostics-link" :to="{ path: '/admin/ops', query: { open_alert_rules: '1' } }">
            {{ text('管理告警规则', 'Manage alert rules') }}
          </RouterLink>
        </div>
      </header>
      <p v-if="accounts.error" class="diagnostics-notice" role="status">{{ text('账号可用性读取失败。', 'Account availability could not be loaded.') }}</p>
      <template v-if="accounts.data?.enabled">
        <p class="diagnostics-note">
          {{ text('可用性采集于', 'Availability collected at') }} {{ date(accounts.data.timestamp) }}
          · {{ text('配额状态来自 HK 本地账号配额。', 'Quota status comes from HK’s local account quotas.') }}
        </p>
        <ul v-if="accounts.data.platforms.length" class="flex flex-wrap gap-2 text-sm">
          <li v-for="platform in accounts.data.platforms" :key="platform.platform" class="rounded-lg bg-[var(--atelier-subtle)] px-2.5 py-1">
            {{ providerLabel(platform.platform) }} · {{ text('可用', 'Available') }} {{ number(platform.available_count) }}/{{ number(platform.total_accounts) }}
          </li>
        </ul>
        <table v-if="accounts.data.affected.length" class="atelier-table diagnostics-table">
          <thead><tr><th>{{ text('账号', 'Account') }}</th><th>{{ text('当前状态', 'Current state') }}</th><th>{{ text('冷却结束时间', 'Cooldown ends') }}</th></tr></thead>
          <tbody>
            <tr v-for="account in accounts.data.affected.slice(0, 20)" :key="account.id">
              <td>{{ account.name || `#${account.id}` }} · {{ providerLabel(account.platform) }}</td>
              <td>{{ accountState(account) }}</td>
              <td>{{ latestTime(account.resetAt, account.overloadUntil, account.unscheduledUntil) }}</td>
            </tr>
          </tbody>
        </table>
        <p v-if="accounts.data.affected.length > 20" class="diagnostics-note">{{ text('显示前 20 个不可用账号。', 'Showing the first 20 unavailable accounts.') }}</p>
        <p v-else-if="!accounts.data.affected.length" class="diagnostics-note">{{ text('当前快照未发现不可用账号。', 'No unavailable accounts in the current snapshot.') }}</p>
      </template>
      <p v-else-if="accounts.data" class="diagnostics-note">{{ text('运营监控的账号可用性采集已关闭。', 'Account availability collection is disabled in Ops.') }}</p>

      <div class="space-y-2 border-t border-[var(--atelier-border)] pt-3">
        <h3 class="text-sm font-semibold">{{ text('账号告警规则与近 7 天记录', 'Account alert rules and recent 7-day history') }}</h3>
        <p v-if="alerts.error" class="diagnostics-notice" role="status">{{ text('告警规则或事件读取失败。', 'Alert rules or events could not be loaded.') }}</p>
        <template v-if="alerts.data">
          <ul v-if="alerts.data.rules.length" class="grid gap-x-4 gap-y-1 text-sm md:grid-cols-2">
            <li v-for="rule in alerts.data.rules" :key="rule.id" class="break-words">
              {{ rule.name }} · {{ metricName(rule.metric_type) }} {{ rule.operator }} {{ number(rule.threshold) }}
              <span class="diagnostics-note"> · {{ rule.enabled ? text('已启用', 'Enabled') : text('已停用', 'Disabled') }}<template v-if="rule.notify_email"> · {{ text('邮件', 'Email') }}</template></span>
            </li>
          </ul>
          <p v-else class="diagnostics-note">{{ text('尚未设置账号告警规则。', 'No account alert rules are configured.') }}</p>
          <p v-if="alerts.data.rules.length" class="diagnostics-note">{{ text('从最新 100 条运营告警中筛选账号事件。', 'Account events are selected from the latest 100 Ops alerts.') }}</p>
          <table v-if="alerts.data.events.length" class="atelier-table diagnostics-table">
            <thead><tr><th>{{ text('规则', 'Rule') }}</th><th>{{ text('状态', 'State') }}</th><th>{{ text('触发时间', 'Started') }}</th><th>{{ text('解除时间', 'Resolved') }}</th><th>{{ text('触发邮件', 'Trigger email') }}</th></tr></thead>
            <tbody>
              <tr v-for="event in alerts.data.events" :key="event.id">
                <td>{{ alerts.data.rules.find((rule) => rule.id === event.rule_id)?.name || `#${event.rule_id}` }}</td>
                <td>{{ alertState(event.status) }}</td>
                <td>{{ date(event.fired_at) }}</td>
                <td>{{ date(event.resolved_at) }}</td>
                <td>{{ event.email_sent ? text('已发送', 'Sent') : '—' }}</td>
              </tr>
            </tbody>
          </table>
          <p v-else-if="alerts.data.rules.length" class="diagnostics-note">{{ text('本次读取暂无账号告警记录。', 'No account events in this result.') }}</p>
        </template>
      </div>
    </section>

    <section class="atelier-surface space-y-3 p-4 sm:p-5" aria-labelledby="diagnostics-connectors">
      <header class="flex flex-wrap items-center justify-between gap-2">
        <h2 id="diagnostics-connectors" class="font-semibold">{{ text('插件连接器', 'Plugin connectors') }}</h2>
        <RouterLink class="diagnostics-link text-sm" to="/admin/plugins">{{ text('插件管理', 'Manage plugins') }}</RouterLink>
      </header>
      <p v-if="connectors.error" class="diagnostics-notice" role="status">{{ text('插件状态读取失败，请检查插件功能和权限。', 'Plugin status could not be loaded. Check plugin availability and permissions.') }}</p>
      <div v-if="connectors.data?.length" class="grid gap-2 sm:grid-cols-2">
        <article v-for="connector in connectors.data" :key="connector.id" class="min-w-0 rounded-xl border border-[var(--atelier-border)] p-3 text-sm">
          <h3 class="break-words font-medium">{{ connector.name }} <span class="diagnostics-note">{{ connector.version }}</span></h3>
          <p class="diagnostics-note">{{ connectorState(connector.state, connector.healthy) }} · {{ date(connector.updatedAt) }}</p>
          <ul v-if="connector.bindings.length" class="mt-2 space-y-1 text-xs">
            <li v-for="binding in connector.bindings" :key="binding.id" class="break-words">
              {{ providerLabel(binding.platform) }} · {{ binding.capability }} · {{ binding.enabled ? `${binding.rollout}%` : text('绑定已停用', 'Binding disabled') }}
            </li>
          </ul>
          <p v-else class="mt-2 text-xs">{{ text('暂无能力绑定。', 'No capability bindings.') }}</p>
        </article>
      </div>
      <p v-else-if="connectors.data" class="diagnostics-note">{{ text('暂无已安装插件。', 'No plugins are installed.') }}</p>
    </section>

    <section class="atelier-surface space-y-3 p-4 sm:p-5" aria-labelledby="diagnostics-manifest">
      <header class="flex flex-wrap items-center justify-between gap-2">
        <h2 id="diagnostics-manifest" class="font-semibold">{{ text('观测模型与监控配置', 'Observed and configured models') }}</h2>
        <RouterLink class="diagnostics-link text-sm" to="/admin/channels/monitor">{{ text('渠道监控设置', 'Channel monitor settings') }}</RouterLink>
      </header>
      <p v-if="monitorMode === 'v1'" class="diagnostics-note">{{ text('保留主动探针。切换到 V2 被动监控后，这里会显示实际流量中的模型与监控清单的差异。', 'Active probes stay in use. Switch to V2 passive monitoring to compare models observed in traffic with the monitor list.') }}</p>
      <p v-else class="diagnostics-note">{{ text('比较所选时段内 HK 记录的模型与 V2 监控清单。', 'Compares models observed by HK in the selected range with the V2 monitor list.') }}</p>
      <p v-if="health.data && !health.data.coverage.coverage_complete" class="diagnostics-note">
        {{ text('所选时段覆盖不完整，观测结果以已汇总的数据为准。', 'This range has partial coverage. Observations reflect the data collected so far.') }}
      </p>
      <p v-if="manifest.error" class="diagnostics-notice" role="status">{{ text('模型差异读取失败，请检查 V2 监控状态。', 'Model comparison could not be loaded. Check the V2 monitor status.') }}</p>
      <template v-if="manifest.data">
        <details v-for="platform in manifest.data" :key="platform.platform" class="rounded-xl border border-[var(--atelier-border)] p-3" open>
          <summary class="cursor-pointer text-sm font-medium">
            {{ providerLabel(platform.platform) }} · {{ manifestSummary(platform) }}
          </summary>
          <p v-if="platform.automatic" class="diagnostics-note mt-2">{{ text('监控该平台观测到的全部模型。', 'All models observed on this platform are monitored.') }}</p>
          <p v-if="platform.unidentified" class="diagnostics-note mt-2">{{ text('模型标识缺失的请求', 'Requests without a model identifier') }} {{ number(platform.unidentified) }}</p>
          <table v-if="platform.models.length" class="atelier-table diagnostics-table mt-2">
            <thead><tr><th>{{ text('模型', 'Model') }}</th><th>{{ text('对比结果', 'Comparison') }}</th><th>{{ text('观测请求', 'Observed requests') }}</th></tr></thead>
            <tbody>
              <tr v-for="model in platform.models" :key="model.name">
                <td>{{ model.name }}</td>
                <td>{{ modelState(model, platform.automatic) }}</td>
                <td>{{ number(model.requests) }}</td>
              </tr>
            </tbody>
          </table>
          <p v-else class="diagnostics-note mt-2">{{ text('该时段暂无具名模型。', 'No named models in this range.') }}</p>
        </details>
        <p v-if="!manifest.data.length" class="diagnostics-note">{{ text('当前没有启用监控的平台。', 'No platforms are enabled for monitoring.') }}</p>
      </template>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, shallowRef, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { list as listActiveProbes } from '@/api/admin/channelMonitor'
import type { MetricType } from '@/api/admin/ops'
import type { HealthState, MonitorRange } from '@/api/channelMonitorV2'
import { useChannelMonitorFormat } from '@/composables/useChannelMonitorFormat'
import { formatMonitorMs } from '@/features/channel-monitor-v2/monitorFormat'
import { UiButton, UiSegmented } from '@/ui'
import { getChannelMonitorMode } from '@/utils/featureFlags'
import { accountAlertLabels, loadAccountAlerts, loadAccountDiagnostics, loadConnectorEvidence, loadModelManifest, loadUpstreamHealth } from '@/features/operations-diagnostics/diagnostics'

const { t, locale } = useI18n()
const { providerLabel, statusLabel, formatAvailability } = useChannelMonitorFormat()
const monitorMode = computed(getChannelMonitorMode)
const range = ref<MonitorRange>('24h')
const rangeOptions = computed(() => (['90m', '24h', '7d', '30d'] as const).map((value) => ({
  value, label: t(`channelMonitorV2.ranges.${value}`),
})))
const loading = ref(false)
const health = requestState<Awaited<ReturnType<typeof loadUpstreamHealth>>>()
const probes = requestState<Awaited<ReturnType<typeof listActiveProbes>>>()
const accounts = requestState<Awaited<ReturnType<typeof loadAccountDiagnostics>>>()
const alerts = requestState<Awaited<ReturnType<typeof loadAccountAlerts>>>()
const connectors = requestState<Awaited<ReturnType<typeof loadConnectorEvidence>>>()
const manifest = requestState<Awaited<ReturnType<typeof loadModelManifest>>>()
const formatNumber = computed(() => new Intl.NumberFormat(locale.value))
const formatDate = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'short', timeStyle: 'short' }))
const recentUpstreamImpact = computed(() => (health.value.data?.items ?? [])
  .flatMap((row) => row.buckets.flatMap((bucket) => {
    const affected = bucket.metrics.upstream_affected_requests
    return affected ? [{ platform: row.platform, start: bucket.bucket_start, affected }] : []
  }))
  .sort((a, b) => Date.parse(b.start) - Date.parse(a.start))
  .slice(0, 10))
let monitorRequest: AbortController | undefined
let refreshRequest: AbortController | undefined

function requestState<Result>() {
  return shallowRef<{ data?: Result; error?: boolean }>({})
}

async function load<Result>(
  state: ReturnType<typeof requestState<Result>>,
  request: () => Promise<Result>,
  signal: AbortSignal,
) {
  state.value = {}
  try {
    const data = await request()
    if (!signal.aborted) state.value = { data }
  } catch {
    if (!signal.aborted) state.value = { error: true }
  }
}

async function refreshMonitor(refreshProbes = false) {
  if (monitorMode.value === 'v1' && !refreshProbes) return
  monitorRequest?.abort()
  const request = new AbortController()
  monitorRequest = request
  if (monitorMode.value === 'v1') {
    health.value = {}
    manifest.value = {}
    await load(probes, () => listActiveProbes({ enabled: true, page_size: 50 }, { signal: request.signal }), request.signal)
    return
  }
  probes.value = {}
  const selected = range.value
  await Promise.all([
    load(health, () => loadUpstreamHealth(selected, request.signal), request.signal),
    load(manifest, () => loadModelManifest(selected, request.signal), request.signal),
  ])
}

async function refresh() {
  refreshRequest?.abort()
  const request = new AbortController()
  refreshRequest = request
  loading.value = true
  await Promise.all([
    refreshMonitor(true),
    load(accounts, loadAccountDiagnostics, request.signal),
    load(alerts, loadAccountAlerts, request.signal),
    load(connectors, loadConnectorEvidence, request.signal),
  ])
  if (!request.signal.aborted) loading.value = false
}

function text(zh: string, en: string) {
  return locale.value.startsWith('zh') ? zh : en
}

function date(value?: string | null) {
  const timestamp = value ? Date.parse(value) : NaN
  return Number.isFinite(timestamp) ? formatDate.value.format(timestamp) : '—'
}

function latestTime(...values: Array<string | undefined>) {
  const timestamps = values.flatMap((value) => value && Number.isFinite(Date.parse(value)) ? [Date.parse(value)] : [])
  return timestamps.length ? formatDate.value.format(Math.max(...timestamps)) : '—'
}

function number(value?: number) {
  return value == null ? '—' : formatNumber.value.format(value)
}

function healthName(state: HealthState) {
  return { healthy: text('正常', 'Healthy'), warning: text('有波动', 'Degraded'), critical: text('严重异常', 'Critical'), unknown: text('样本不足', 'Insufficient samples') }[state]
}

function accountState(account: { limited: boolean; quotaExceeded: boolean; overloaded: boolean; failed: boolean; unscheduledUntil?: string }) {
  const states = [
    account.quotaExceeded && text('配额耗尽', 'Quota exhausted'),
    account.limited && text('限流', 'Rate limited'),
    account.overloaded && text('过载', 'Overloaded'),
    account.failed && text('异常', 'Failed'),
    account.unscheduledUntil && text('冷却中', 'Cooling down'),
  ].filter(Boolean)
  return states.join(' · ') || text('不可调度', 'Unavailable for scheduling')
}

function metricName(metric: MetricType) {
  const label = accountAlertLabels[metric]
  return label ? text(...label) : metric
}

function alertState(status: string) {
  return ({
    firing: text('告警中', 'Firing'),
    resolved: text('已恢复', 'Recovered'),
    manual_resolved: text('人工解除', 'Manually resolved'),
  } as Record<string, string>)[status] ?? status
}

function connectorState(state: string, healthy: boolean) {
  return ({
    enabled: healthy ? text('运行正常', 'Running') : text('运行异常', 'Unhealthy'),
    starting: text('正在启动', 'Starting'),
    disabled: text('已停用', 'Disabled'),
    error: text('异常', 'Error'),
    incompatible: text('不兼容', 'Incompatible'),
  } as Record<string, string>)[state] ?? state
}

function modelState(model: { requests: number; configured: boolean }, automatic: boolean) {
  if (automatic) return text('自动纳入', 'Automatically included')
  if (!model.configured) return text('仅观测', 'Observed only')
  return model.requests ? text('已配置且有流量', 'Configured and observed') : text('已配置，暂无流量', 'Configured, no traffic')
}

function manifestSummary(platform: NonNullable<typeof manifest.value.data>[number]) {
  const observedOnly = platform.models.filter((model) => !model.configured).length
  const configuredOnly = platform.models.filter((model) => model.configured && !model.requests).length
  if (platform.automatic) return text(`自动纳入 ${number(observedOnly)} 个模型`, `${number(observedOnly)} models automatically included`)
  return text(`仅观测 ${number(observedOnly)} · 已配置无流量 ${number(configuredOnly)}`, `${number(observedOnly)} observed only · ${number(configuredOnly)} configured with no traffic`)
}

onMounted(refresh)
watch(range, () => { void refreshMonitor() })
watch(monitorMode, () => { void refreshMonitor(true) })
onBeforeUnmount(() => {
  monitorRequest?.abort()
  refreshRequest?.abort()
})
</script>

<style scoped>
.diagnostics-link {
  color: var(--atelier-ink);
  text-decoration: underline;
  text-underline-offset: 0.2em;
}
.diagnostics-note {
  color: var(--atelier-ink-secondary);
  font-size: 0.8125rem;
}
.diagnostics-notice {
  color: var(--atelier-ink-secondary);
  padding-block: 0.35rem;
  font-size: 0.875rem;
}
.diagnostics-table {
  width: 100%;
  table-layout: fixed;
  font-size: 0.8125rem;
  overflow-wrap: anywhere;
}
@media (max-width: 639px) {
  .diagnostics-table :is(th, td) {
    padding-inline: 0.35rem;
  }
}
</style>
