<template>
  <dl class="usage-metrics" :aria-label="t('usage.inSelectedRange')">
    <div data-metric="cost">
      <dt><Icon name="creditCard" size="sm" aria-hidden="true" />{{ t('usage.totalCost') }}</dt>
      <dd class="metric-value">${{ (stats?.total_actual_cost || 0).toFixed(4) }}</dd>
      <dd v-if="showAccountCost && totalAccountCost != null">{{ t('usage.accountCost') }} <span>${{ totalAccountCost.toFixed(4) }}</span></dd>
      <dd>{{ t('usage.standardCost') }} <span :class="{ 'line-through': strikeStandardCost }">${{ (stats?.total_cost || 0).toFixed(4) }}</span></dd>
    </div>
    <div data-metric="tokens">
      <dt><Icon name="cpu" size="sm" aria-hidden="true" />{{ t('usage.totalTokens') }}</dt>
      <dd class="metric-value">{{ formatTokens(stats?.total_tokens || 0) }}</dd>
      <dd class="flex flex-wrap gap-x-3">
        <span>{{ t('usage.in') }}: {{ formatTokens(stats?.total_input_tokens || 0) }}</span>
        <span>{{ t('usage.out') }}: {{ formatTokens(stats?.total_output_tokens || 0) }}</span>
      </dd>
      <dd class="relative">
        <span class="group inline-flex cursor-help items-center gap-1 focus-visible:outline-[var(--atelier-focus)]" tabindex="0">
          <span>{{ cacheLabel() }}: {{ formatTokens(stats?.total_cache_tokens || 0) }}</span>
          <Icon name="infoCircle" size="xs" class="shrink-0" />
          <span role="tooltip" class="pointer-events-none absolute right-0 top-full z-30 mt-2 hidden w-56 rounded-lg border border-[var(--atelier-border)] bg-[var(--atelier-surface)] p-3 shadow-[var(--atelier-shadow-md)] group-hover:block group-focus:block">
            <span class="mb-2 block font-semibold text-[var(--atelier-ink)]">{{ cacheDetailLabel() }}</span>
            <span class="flex justify-between gap-2"><span>{{ t('usage.cacheCreationTokensLabel') }}</span><span>{{ formatTokens(stats?.total_cache_creation_tokens || 0) }}</span></span>
            <span class="mt-1 flex justify-between gap-2"><span>{{ t('usage.cacheReadTokensLabel') }}</span><span>{{ formatTokens(stats?.total_cache_read_tokens || 0) }}</span></span>
          </span>
        </span>
      </dd>
    </div>
    <div data-metric="requests">
      <dt><Icon name="document" size="sm" aria-hidden="true" />{{ t('usage.totalRequests') }}</dt>
      <dd class="metric-value">{{ stats?.total_requests?.toLocaleString() || '0' }}</dd>
    </div>
    <div data-metric="latency">
      <dt><Icon name="clock" size="sm" aria-hidden="true" />{{ t('usage.avgDuration') }}</dt>
      <dd class="metric-value">{{ formatDuration(stats?.average_duration_ms || 0) }}</dd>
    </div>
  </dl>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AdminUsageStatsResponse } from '@/api/admin/usage'
import type { UsageStatsResponse } from '@/types'
import Icon from '@/components/icons/Icon.vue'

const props = withDefaults(defineProps<{
  stats: (AdminUsageStatsResponse | UsageStatsResponse) | null
  showAccountCost?: boolean
  strikeStandardCost?: boolean
}>(), {
  showAccountCost: true,
  strikeStandardCost: false,
})

const { t } = useI18n()

const totalAccountCost = computed(() => {
  const stats = props.stats as (AdminUsageStatsResponse & { total_account_cost?: number }) | null
  return stats?.total_account_cost ?? null
})
const showAccountCost = computed(() => props.showAccountCost)
const strikeStandardCost = computed(() => props.strikeStandardCost)

const formatDuration = (ms: number) =>
  ms < 1000 ? `${ms.toFixed(0)}ms` : `${(ms / 1000).toFixed(2)}s`

const formatTokens = (value: number) => {
  if (value >= 1e9) return (value / 1e9).toFixed(2) + 'B'
  if (value >= 1e6) return (value / 1e6).toFixed(2) + 'M'
  if (value >= 1e3) return (value / 1e3).toFixed(2) + 'K'
  return value.toLocaleString()
}

const cacheLabel = () => t('usage.cacheTotal')
const cacheDetailLabel = () => t('usage.cacheBreakdown')
</script>

<style scoped>
.usage-metrics {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  row-gap: 16px;
  container-type: inline-size;
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  color: var(--atelier-ink-secondary);
}
.usage-metrics > div {
  min-width: 0;
  overflow-wrap: anywhere;
  padding-inline: clamp(12px, 2cqi, 24px);
}
.usage-metrics > div:nth-child(odd) { padding-left: 0; }
.usage-metrics > div:nth-child(even) { padding-right: 0; border-left: 1px solid var(--atelier-border); }
dt { display: flex; align-items: center; gap: 6px; font-weight: 500; }
.metric-value {
  font: 600 clamp(20px, 3.5cqi, 26px)/1.25 var(--font-mono);
  letter-spacing: -.04em;
  color: var(--atelier-ink);
  margin: 4px 0;
}
[data-metric="cost"] .metric-value { color: var(--atelier-accent-text); }
@media (min-width: 768px) {
  .usage-metrics { grid-template-columns: 1.2fr 1.25fr 1fr .85fr; }
  .metric-value { font-size: clamp(19px, 2.7cqi, 26px); }
  .usage-metrics > div:nth-child(2) { padding-right: 16px; }
  .usage-metrics > div:nth-child(3) { padding-left: 16px; border-left: 1px solid var(--atelier-border); }
}
</style>
