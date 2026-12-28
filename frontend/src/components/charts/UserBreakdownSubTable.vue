<template>
  <div v-if="mobile" class="breakdown-cards">
    <div v-if="loading" class="breakdown-state">
      <LoadingSpinner />
    </div>
    <div v-else-if="items.length === 0" class="breakdown-state">
      {{ t('admin.dashboard.noDataAvailable') }}
    </div>
    <article v-for="user in displayItems" v-else :key="user.user_id" class="breakdown-card">
      <header class="breakdown-card-head">
        <div class="breakdown-user">
          <span class="breakdown-label">{{ t('admin.dashboard.spendingRankingUser') }}</span>
          <strong :title="user.email">{{ user.email || `User #${user.user_id}` }}</strong>
          <span class="breakdown-user-id">#{{ user.user_id }}</span>
        </div>
        <div class="breakdown-primary">
          <span>{{ t('admin.dashboard.actual') }}</span>
          <strong>${{ formatCost(user.actual_cost) }}</strong>
        </div>
      </header>
      <div class="breakdown-metrics">
        <div class="breakdown-metric">
          <span>{{ t('admin.dashboard.requests') }}</span>
          <strong>{{ user.requests.toLocaleString() }}</strong>
        </div>
        <div class="breakdown-metric">
          <span>{{ t('admin.dashboard.tokens') }}</span>
          <strong>{{ formatTokens(user.total_tokens) }}</strong>
        </div>
        <div v-if="showAccountCost" class="breakdown-metric">
          <span>{{ t('admin.dashboard.accountCost') }}</span>
          <strong class="is-account-cost">${{ formatCost(user.account_cost) }}</strong>
        </div>
        <div class="breakdown-metric">
          <span>{{ t('admin.dashboard.standard') }}</span>
          <strong>${{ formatCost(user.cost) }}</strong>
        </div>
      </div>
    </article>
  </div>
  <div v-else class="breakdown-table-wrap min-w-0 max-w-full">
    <div v-if="loading" class="flex items-center justify-center py-3">
      <LoadingSpinner />
    </div>
    <div v-else-if="items.length === 0" class="py-2 text-center text-xs text-gray-400 dark:text-dark-400">
      {{ t('admin.dashboard.noDataAvailable') }}
    </div>
    <table v-else class="breakdown-table w-full text-xs" :aria-label="t('admin.dashboard.spendingRankingUser')">
      <tbody>
        <tr
          v-for="user in displayItems"
          :key="user.user_id"
          class="breakdown-row"
        >
          <td class="breakdown-user-cell distribution-name py-1.5 pl-6" :title="user.email">
            {{ user.email || `User #${user.user_id}` }}
            <span class="breakdown-user-id">#{{ user.user_id }}</span>
          </td>
          <td class="breakdown-value py-1.5 text-right font-mono tabular-nums">
            {{ user.requests.toLocaleString() }}
          </td>
          <td class="breakdown-value py-1.5 text-right font-mono tabular-nums">
            {{ formatTokens(user.total_tokens) }}
          </td>
          <td class="breakdown-value is-actual py-1.5 text-right font-mono font-medium tabular-nums">
            ${{ formatCost(user.actual_cost) }}
          </td>
          <td v-if="showAccountCost" class="breakdown-value is-account-cost py-1.5 text-right font-mono tabular-nums">
            ${{ formatCost(user.account_cost) }}
          </td>
          <td class="breakdown-value is-standard py-1.5 pr-1 text-right font-mono tabular-nums">
            ${{ formatCost(user.cost) }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '@vueuse/core'
import { MOBILE_CONTENT_QUERY } from '@/utils/responsive'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import type { UserBreakdownItem } from '@/types'
import { distributionValue, sortDescending, type DistributionMetric } from '@/utils/chartDistribution'

const { t } = useI18n()
const mobile = useMediaQuery(MOBILE_CONTENT_QUERY)

const props = withDefaults(defineProps<{
  items: UserBreakdownItem[]
  loading?: boolean
  showAccountCost?: boolean
  metric?: DistributionMetric
}>(), {
  loading: false,
  showAccountCost: true,
  metric: 'tokens',
})

const showAccountCost = computed(() => props.showAccountCost)
const displayItems = computed(() => sortDescending(props.items, item => distributionValue(item, props.metric)))

const formatTokens = (value: number): string => {
  if (value >= 1_000_000_000) return `${(value / 1_000_000_000).toFixed(2)}B`
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(2)}M`
  if (value >= 1_000) return `${(value / 1_000).toFixed(2)}K`
  return value.toLocaleString()
}

const formatCost = (value: number | undefined | null): string => {
  if (value == null) return '0.0000'
  if (value >= 1000) return (value / 1000).toFixed(2) + 'K'
  if (value >= 1) return value.toFixed(2)
  if (value >= 0.01) return value.toFixed(3)
  return value.toFixed(4)
}
</script>

<style scoped>
.breakdown-cards {
  display: grid;
  gap: 10px;
  padding: 10px 12px 12px;
  background: color-mix(in srgb, var(--atelier-subtle) 62%, transparent);
}

.breakdown-card {
  min-width: 0;
  padding: 12px;
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-card);
  background: var(--atelier-surface);
  color: var(--atelier-ink);
  box-shadow: var(--atelier-shadow-xs);
}

.breakdown-card-head {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 12px;
  align-items: start;
}

.breakdown-user,
.breakdown-primary,
.breakdown-metric {
  min-width: 0;
}

.breakdown-user {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr) max-content;
  gap: 6px;
  align-items: baseline;
}

.breakdown-label,
.breakdown-primary span,
.breakdown-metric span {
  color: var(--atelier-ink-muted);
  font-size: 0.6875rem;
  font-weight: 650;
  letter-spacing: 0.035em;
}

.breakdown-user strong {
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--atelier-accent-text);
  font-size: 0.8125rem;
  font-weight: 650;
}

.breakdown-user-id {
  color: var(--atelier-ink-muted);
  font-size: 0.6875rem;
  font-variant-numeric: tabular-nums;
}

.breakdown-primary {
  display: grid;
  justify-items: end;
  gap: 2px;
}

.breakdown-primary strong {
  color: var(--atelier-accent-text);
  font: 650 0.8125rem/1.3 var(--font-mono);
  font-variant-numeric: tabular-nums;
}

.breakdown-metrics {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
  margin-top: 12px;
  padding-top: 10px;
  border-top: 1px solid var(--atelier-border-subtle);
}

.breakdown-metric {
  display: grid;
  gap: 3px;
}

.breakdown-metric strong {
  color: var(--atelier-ink-secondary);
  font: 600 0.75rem/1.3 var(--font-mono);
  font-variant-numeric: tabular-nums;
}

.breakdown-metric .is-account-cost { color: var(--atelier-warn-text); }
.breakdown-state { display: grid; min-height: 7rem; place-items: center; color: var(--atelier-ink-muted); }

.breakdown-table-wrap { background: color-mix(in srgb, var(--atelier-subtle) 62%, transparent); }
.breakdown-table { color: var(--atelier-ink); }
.breakdown-row { border-top: 1px solid var(--atelier-border-subtle); }
.breakdown-row:hover { background: var(--atelier-hover); }
.breakdown-user-cell { color: var(--atelier-ink-secondary); font-weight: 550; }
.breakdown-value { color: var(--atelier-ink-secondary); }
.breakdown-value.is-actual { color: var(--atelier-accent-text); }
.breakdown-value.is-account-cost { color: var(--atelier-warn-text); }
.breakdown-value.is-standard { color: var(--atelier-ink-muted); }

@media (max-width: 359px) {
  .breakdown-card-head { grid-template-columns: 1fr; }
  .breakdown-primary { justify-items: start; }
}
</style>
