<template>
  <div class="chart-panel card min-w-0 max-w-full p-4 sm:p-5">
    <div class="mb-4 flex min-w-0 flex-wrap items-center justify-between gap-3">
      <h3 class="min-w-0 break-words text-sm font-semibold text-gray-900 dark:text-white">
        {{ !enableRankingView || activeView === 'model_distribution'
          ? t('admin.dashboard.modelDistribution')
          : t('admin.dashboard.spendingRankingTitle') }}
      </h3>
      <div class="flex min-w-0 max-w-full flex-wrap items-center justify-end gap-2">
        <div
          v-if="showSourceToggle"
          class="inline-flex max-w-full flex-wrap rounded-lg border border-gray-200 bg-gray-100/80 p-0.5 [&>button]:min-h-11 sm:[&>button]:min-h-9 dark:border-dark-700 dark:bg-dark-900/60"
        >
          <button
            type="button"
            class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
            :class="source === 'requested'
              ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
              : 'text-gray-500 hover:text-gray-700 dark:text-dark-300 dark:hover:text-white'"
            @click="emit('update:source', 'requested')"
          >
            {{ t('usage.requestedModel') }}
          </button>
          <button
            type="button"
            class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
            :class="source === 'upstream'
              ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
              : 'text-gray-500 hover:text-gray-700 dark:text-dark-300 dark:hover:text-white'"
            @click="emit('update:source', 'upstream')"
          >
            {{ t('usage.upstreamModel') }}
          </button>
          <button
            type="button"
            class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
            :class="source === 'mapping'
              ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
              : 'text-gray-500 hover:text-gray-700 dark:text-dark-300 dark:hover:text-white'"
            @click="emit('update:source', 'mapping')"
          >
            {{ t('usage.mapping') }}
          </button>
        </div>
        <div
          v-if="showMetricToggle && activeView === 'model_distribution'"
          class="inline-flex max-w-full flex-wrap rounded-lg border border-gray-200 bg-gray-100/80 p-0.5 [&>button]:min-h-11 sm:[&>button]:min-h-9 dark:border-dark-700 dark:bg-dark-900/60"
        >
          <button
            type="button"
            class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
            :class="metric === 'tokens'
              ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
              : 'text-gray-500 hover:text-gray-700 dark:text-dark-300 dark:hover:text-white'"
            @click="emit('update:metric', 'tokens')"
          >
            {{ t('admin.dashboard.metricTokens') }}
          </button>
          <button
            type="button"
            class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
            :class="metric === 'actual_cost'
              ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
              : 'text-gray-500 hover:text-gray-700 dark:text-dark-300 dark:hover:text-white'"
            @click="emit('update:metric', 'actual_cost')"
          >
            {{ t('admin.dashboard.metricActualCost') }}
          </button>
        </div>
        <div v-if="enableRankingView" class="inline-flex max-w-full flex-wrap rounded-lg border border-gray-200 bg-gray-100/80 p-0.5 [&>button]:min-h-11 sm:[&>button]:min-h-9 dark:border-dark-700 dark:bg-dark-900/60">
          <button
            type="button"
            class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
            :class="
              activeView === 'model_distribution'
                ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                : 'text-gray-500 hover:text-gray-700 dark:text-dark-300 dark:hover:text-white'
            "
            @click="activeView = 'model_distribution'"
          >
            {{ t('admin.dashboard.viewModelDistribution') }}
          </button>
          <button
            type="button"
            class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
            :class="
              activeView === 'spending_ranking'
                ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                : 'text-gray-500 hover:text-gray-700 dark:text-dark-300 dark:hover:text-white'
            "
            @click="activeView = 'spending_ranking'"
          >
            {{ t('admin.dashboard.viewSpendingRanking') }}
          </button>
        </div>
      </div>
    </div>

    <div v-if="activeView === 'model_distribution' && loading" class="flex h-48 items-center justify-center">
      <LoadingSpinner />
    </div>
    <DistributionChartLayout
      v-else-if="activeView === 'model_distribution' && displayModelStats.length > 0 && chartData"
      :table-label="t('admin.dashboard.modelDistribution')" :columns="distributionColspan"
    >
      <template #chart>
        <Doughnut :data="chartData" :options="doughnutOptions" role="img" :aria-label="modelChartAriaLabel" />
      </template>
        <table class="distribution-stat-table w-full text-xs">
          <thead>
            <tr class="text-gray-400 dark:text-dark-400">
              <th class="pb-2 text-left font-medium">{{ t('admin.dashboard.model') }}</th>
              <th class="pb-2 text-right font-medium">{{ t('admin.dashboard.requests') }}</th>
              <th class="pb-2 text-right font-medium">{{ t('admin.dashboard.tokens') }}</th>
              <th class="pb-2 text-right font-medium">{{ t('admin.dashboard.actual') }}</th>
              <th v-if="showAccountCost" class="pb-2 text-right font-medium">{{ t('admin.dashboard.accountCost') }}</th>
              <th class="pb-2 text-right font-medium">{{ t('admin.dashboard.standard') }}</th>
            </tr>
          </thead>
          <tbody>
            <template v-for="model in displayModelStats" :key="model.model">
              <tr
                class="distribution-data-row border-t border-gray-100 transition-colors dark:border-dark-700"
                :class="enableBreakdown ? 'cursor-pointer hover:bg-gray-50 dark:hover:bg-dark-700/40' : ''"
                :tabindex="enableBreakdown ? 0 : undefined"
                :role="enableBreakdown ? 'button' : undefined"
                :aria-expanded="enableBreakdown ? expandedKey === `model-${model.model}` : undefined"
                @click="enableBreakdown && toggleBreakdown('model', model.model)"
                @keydown.enter="enableBreakdown && toggleBreakdown('model', model.model)"
                @keydown.space.prevent="enableBreakdown && toggleBreakdown('model', model.model)"
              >
                <td
                  :data-label="t('admin.dashboard.model')"
                  class="distribution-name py-1.5 font-mono font-medium"
                  :class="enableBreakdown ? 'text-primary-600 hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300' : 'text-gray-900 dark:text-white'"
                  :title="model.model"
                >
                  <span class="flex min-w-0 items-start gap-1.5">
                    <span class="mt-1.5 h-2 w-2 shrink-0 rounded-full" :style="{ backgroundColor: model.chartColor }" aria-hidden="true" />
                    <svg v-if="enableBreakdown && expandedKey === `model-${model.model}`" class="mt-0.5 h-3 w-3 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
                    <svg v-else-if="enableBreakdown" class="mt-0.5 h-3 w-3 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7"/></svg>
                    <span class="min-w-0 [overflow-wrap:anywhere]">{{ model.model }}</span>
                  </span>
                </td>
                <td :data-label="t('admin.dashboard.requests')" class="py-1.5 text-right font-mono tabular-nums text-gray-600 dark:text-dark-200">
                  {{ formatNumber(model.requests) }}
                </td>
                <td :data-label="t('admin.dashboard.tokens')" class="py-1.5 text-right font-mono tabular-nums text-gray-600 dark:text-dark-200">
                  {{ formatTokens(model.total_tokens) }}
                </td>
                <td :data-label="t('admin.dashboard.actual')" class="py-1.5 text-right font-mono font-medium tabular-nums text-primary-700 dark:text-primary-300">
                  ${{ formatCost(model.actual_cost) }}
                </td>
                <td v-if="showAccountCost" :data-label="t('admin.dashboard.accountCost')" class="py-1.5 text-right font-mono tabular-nums text-amber-600 dark:text-amber-400">
                  ${{ formatCost(model.account_cost) }}
                </td>
                <td :data-label="t('admin.dashboard.standard')" class="py-1.5 text-right font-mono tabular-nums text-gray-400 dark:text-dark-400">
                  ${{ formatCost(model.cost) }}
                </td>
              </tr>
              <tr v-if="expandedKey === `model-${model.model}`" class="distribution-breakdown-row">
                <td :colspan="distributionColspan" class="p-0">
                  <UserBreakdownSubTable
                    :items="breakdownItems"
                    :loading="breakdownLoading"
                    :show-account-cost="showAccountCost"
                    :metric="metric"
                  />
                </td>
              </tr>
            </template>
          </tbody>
        </table>
    </DistributionChartLayout>
    <div
      v-else-if="activeView === 'model_distribution'"
      class="flex h-48 items-center justify-center text-xs text-gray-400 dark:text-dark-400"
    >
      {{ t('admin.dashboard.noDataAvailable') }}
    </div>

    <div v-else-if="rankingLoading" class="flex h-48 items-center justify-center">
      <LoadingSpinner />
    </div>
    <div
      v-else-if="rankingError"
      class="flex h-48 items-center justify-center text-xs text-err-600 dark:text-err-400"
    >
      {{ t('admin.dashboard.failedToLoad') }}
    </div>
    <DistributionChartLayout v-else-if="rankingDisplayItems.length > 0 && rankingChartData"
      :table-label="t('admin.dashboard.spendingRankingTitle')" :columns="4"
    >
      <template #chart>
        <Doughnut :data="rankingChartData" :options="rankingDoughnutOptions" role="img" :aria-label="rankingChartAriaLabel" />
      </template>
        <table class="distribution-stat-table w-full text-xs">
          <thead>
            <tr class="text-gray-400 dark:text-dark-400">
              <th class="pb-2 text-left font-medium">{{ t('admin.dashboard.spendingRankingUser') }}</th>
              <th class="pb-2 text-right font-medium">{{ t('admin.dashboard.spendingRankingRequests') }}</th>
              <th class="pb-2 text-right font-medium">{{ t('admin.dashboard.spendingRankingTokens') }}</th>
              <th class="pb-2 text-right font-medium">{{ t('admin.dashboard.spendingRankingSpend') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="(item, index) in rankingDisplayItems"
              :key="item.isOther ? 'others' : `${item.user_id}-${index}`"
              class="distribution-data-row border-t border-gray-100 transition-colors dark:border-dark-700"
              :class="item.isOther
                ? 'bg-gray-50/70 dark:bg-dark-700/20'
                : 'cursor-pointer hover:bg-gray-50 dark:hover:bg-dark-700/40'"
              :tabindex="item.isOther ? undefined : 0"
              :role="item.isOther ? undefined : 'button'"
              @click="item.isOther ? undefined : emit('ranking-click', item)"
                @keydown.enter="!item.isOther && emit('ranking-click', item)"
                @keydown.space.prevent="!item.isOther && emit('ranking-click', item)"
            >
              <td :data-label="t('admin.dashboard.spendingRankingUser')" class="py-1.5">
                <div class="flex min-w-0 items-center gap-2">
                  <span
                    class="h-2 w-2 shrink-0 rounded-full"
                    :style="{ backgroundColor: getRankingItemColor(item) }"
                    aria-hidden="true"
                  />
                  <span
                    class="dashboard-ranking-rank shrink-0 font-mono text-[11px] font-semibold tabular-nums"
                    :class="item.isOther ? 'is-other' : index < 3 ? `is-${index + 1}` : 'is-default'"
                  >
                    {{ item.isOther ? 'Σ' : `#${index + 1}` }}
                  </span>
                  <span
                    class="distribution-name block font-medium text-gray-900 dark:text-white"
                    :title="getRankingRowLabel(item)"
                  >
                    {{ getRankingRowLabel(item) }}
                  </span>
                </div>
              </td>
              <td :data-label="t('admin.dashboard.spendingRankingRequests')" class="py-1.5 text-right font-mono tabular-nums text-gray-600 dark:text-dark-200">
                {{ formatNumber(item.requests) }}
              </td>
              <td :data-label="t('admin.dashboard.spendingRankingTokens')" class="py-1.5 text-right font-mono tabular-nums text-gray-600 dark:text-dark-200">
                {{ formatTokens(item.tokens) }}
              </td>
              <td :data-label="t('admin.dashboard.spendingRankingSpend')" class="py-1.5 text-right font-mono font-medium tabular-nums text-primary-700 dark:text-primary-300">
                ${{ formatCost(item.actual_cost) }}
              </td>
            </tr>
          </tbody>
        </table>
    </DistributionChartLayout>
    <div
      v-else
      class="flex h-48 items-center justify-center text-xs text-gray-400 dark:text-dark-400"
    >
      {{ t('admin.dashboard.noDataAvailable') }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { useChartPalette, useChartTheme } from '@/composables/useChartPalette'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Chart as ChartJS, ArcElement, Tooltip, Legend } from 'chart.js'
import { Doughnut } from 'vue-chartjs'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import UserBreakdownSubTable from './UserBreakdownSubTable.vue'
import DistributionChartLayout from './DistributionChartLayout.vue'
import type { ModelStat, UserSpendingRankingItem, UserBreakdownItem } from '@/types'
import { getUserBreakdown } from '@/api/admin/dashboard'
import { distributionValue, rankChartRows, sortDescending } from '@/utils/chartDistribution'

ChartJS.register(ArcElement, Tooltip, Legend)

const chartTheme = useChartTheme()
const { t } = useI18n()

type DistributionMetric = 'tokens' | 'actual_cost'
type ModelSource = 'requested' | 'upstream' | 'mapping'
type RankingDisplayItem = UserSpendingRankingItem & { isOther?: boolean }
const props = withDefaults(defineProps<{
  modelStats: ModelStat[]
  upstreamModelStats?: ModelStat[]
  mappingModelStats?: ModelStat[]
  source?: ModelSource
  enableRankingView?: boolean
  rankingItems?: UserSpendingRankingItem[]
  rankingTotalActualCost?: number
  rankingTotalRequests?: number
  rankingTotalTokens?: number
  loading?: boolean
  metric?: DistributionMetric
  showSourceToggle?: boolean
  showMetricToggle?: boolean
  enableBreakdown?: boolean
  showAccountCost?: boolean
  rankingLoading?: boolean
  rankingError?: boolean
  startDate?: string
  endDate?: string
  filters?: Record<string, any>
}>(), {
  upstreamModelStats: () => [],
  mappingModelStats: () => [],
  source: 'requested',
  enableRankingView: false,
  rankingItems: () => [],
  rankingTotalActualCost: 0,
  rankingTotalRequests: 0,
  rankingTotalTokens: 0,
  loading: false,
  metric: 'tokens',
  showSourceToggle: false,
  showMetricToggle: false,
  enableBreakdown: true,
  showAccountCost: true,
  rankingLoading: false,
  rankingError: false
})

const expandedKey = ref<string | null>(null)
const breakdownItems = ref<UserBreakdownItem[]>([])
const breakdownLoading = ref(false)

const toggleBreakdown = async (type: string, id: string) => {
  const key = `${type}-${id}`
  if (expandedKey.value === key) {
    expandedKey.value = null
    return
  }
  expandedKey.value = key
  breakdownLoading.value = true
  breakdownItems.value = []
  try {
    const res = await getUserBreakdown({
      ...props.filters,
      start_date: props.startDate,
      end_date: props.endDate,
      model: id,
      model_source: props.source,
    })
    breakdownItems.value = res.users || []
  } catch {
    breakdownItems.value = []
  } finally {
    breakdownLoading.value = false
  }
}

const emit = defineEmits<{
  'update:metric': [value: DistributionMetric]
  'update:source': [value: ModelSource]
  'ranking-click': [item: UserSpendingRankingItem]
}>()

const enableRankingView = computed(() => props.enableRankingView)
const showAccountCost = computed(() => props.showAccountCost)
const distributionColspan = computed(() => showAccountCost.value ? 6 : 5)
const activeView = ref<'model_distribution' | 'spending_ranking'>('model_distribution')

const chartColors = useChartPalette()

const displayModelStats = computed(() => {
  const sourceStats = props.source === 'upstream'
    ? props.upstreamModelStats
    : props.source === 'mapping'
      ? props.mappingModelStats
      : props.modelStats
  if (!sourceStats?.length) return []

  return rankChartRows(sourceStats, row => distributionValue(row, props.metric), chartColors.value)
})

const chartData = computed(() => {
  if (!displayModelStats.value.length) return null

  return {
    labels: displayModelStats.value.map((m) => m.model),
    datasets: [
      {
        data: displayModelStats.value.map((m) => distributionValue(m, props.metric)),
        backgroundColor: displayModelStats.value.map((m) => m.chartColor),
        borderColor: chartTheme.value.pointBorder,
        borderWidth: 2
      }
    ]
  }
})

const getRankingItemColor = (item: RankingDisplayItem): string => {
  if (item.isOther) return chartTheme.value.text
  const sourceIndex = props.rankingItems.indexOf(item)
  return chartColors.value[(sourceIndex >= 0 ? sourceIndex : 0) % chartColors.value.length]
}

const rankingChartData = computed(() => {
  if (!props.rankingItems?.length) return null

  return {
    labels: rankingDisplayItems.value.map((item, index) => item.isOther
      ? t('admin.dashboard.spendingRankingOther')
      : `#${index + 1} ${getRankingUserLabel(item)}`),
    datasets: [
      {
        data: rankingDisplayItems.value.map(item => toFiniteNumber(item.actual_cost)),
        backgroundColor: rankingDisplayItems.value.map(item => getRankingItemColor(item)),
        borderColor: chartTheme.value.pointBorder,
        borderWidth: 2
      }
    ]
  }
})

const otherRankingItem = computed<RankingDisplayItem | null>(() => {
  if (!props.rankingItems?.length) return null

  const rankedActualCost = props.rankingItems.reduce((sum, item) => sum + toFiniteNumber(item.actual_cost), 0)
  const rankedRequests = props.rankingItems.reduce((sum, item) => sum + toFiniteNumber(item.requests), 0)
  const rankedTokens = props.rankingItems.reduce((sum, item) => sum + toFiniteNumber(item.tokens), 0)

  const otherActualCost = Math.max((props.rankingTotalActualCost || 0) - rankedActualCost, 0)
  const otherRequests = Math.max((props.rankingTotalRequests || 0) - rankedRequests, 0)
  const otherTokens = Math.max((props.rankingTotalTokens || 0) - rankedTokens, 0)

  if (otherActualCost <= 0.000001 && otherRequests <= 0 && otherTokens <= 0) return null

  return {
    user_id: 0,
    email: '',
    username: '',
    actual_cost: otherActualCost,
    requests: otherRequests,
    tokens: otherTokens,
    isOther: true
  }
})

const rankingDisplayItems = computed<RankingDisplayItem[]>(() => {
  if (!props.rankingItems?.length) return []
  const rankedItems = sortDescending(props.rankingItems, item => item.actual_cost)
  return otherRankingItem.value
    ? [...rankedItems, otherRankingItem.value]
    : rankedItems
})

const modelChartAriaLabel = computed(() => `${t('admin.dashboard.modelDistribution')}, ${displayModelStats.value.length} ${t('admin.dashboard.model')}`)
const rankingChartAriaLabel = computed(() => `${t('admin.dashboard.spendingRankingTitle')}, ${rankingDisplayItems.value.length} ${t('admin.dashboard.spendingRankingUser')}`)

const doughnutOptions = computed(() => ({
  responsive: true,
  animation: false as const,
  maintainAspectRatio: false,
  cutout: '66%',
  plugins: {
    legend: {
      display: false
    },
    tooltip: {
      ...chartTheme.value.tooltip,
      callbacks: {
        label: (context: any) => {
          const value = context.raw as number
          const total = context.dataset.data.reduce((a: number, b: number) => a + b, 0)
          const percentage = total > 0 ? ((value / total) * 100).toFixed(1) : '0.0'
          const formattedValue = props.metric === 'actual_cost'
            ? `$${formatCost(value)}`
            : formatTokens(value)
          return `${context.label}: ${formattedValue} (${percentage}%)`
        }
      }
    }
  }
}))

const rankingDoughnutOptions = computed(() => ({
  responsive: true,
  animation: false as const,
  maintainAspectRatio: false,
  cutout: '66%',
  plugins: {
    legend: {
      display: false
    },
    tooltip: {
      ...chartTheme.value.tooltip,
      callbacks: {
        label: (context: any) => {
          const value = context.raw as number
          const total = context.dataset.data.reduce((a: number, b: number) => a + b, 0)
          const percentage = total > 0 ? ((value / total) * 100).toFixed(1) : '0.0'
          return `${context.label}: $${formatCost(value)} (${percentage}%)`
        }
      }
    }
  }
}))

const formatTokens = (value: number): string => {
  if (value >= 1_000_000_000) {
    return `${(value / 1_000_000_000).toFixed(2)}B`
  } else if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(2)}M`
  } else if (value >= 1_000) {
    return `${(value / 1_000).toFixed(2)}K`
  }
  return value.toLocaleString()
}

const formatNumber = (value: number): string => {
  return toFiniteNumber(value).toLocaleString()
}

const getRankingUserLabel = (item: UserSpendingRankingItem): string => {
  if (item.username?.trim()) return item.username.trim()
  if (item.email?.trim()) return item.email.trim()
  return t('admin.redeem.userPrefix', { id: item.user_id })
}

const getRankingRowLabel = (item: RankingDisplayItem): string => {
  if (item.isOther) return t('admin.dashboard.spendingRankingOther')
  return getRankingUserLabel(item)
}

const toFiniteNumber = (value: unknown): number => {
  const numberValue = Number(value)
  return Number.isFinite(numberValue) ? numberValue : 0
}

const formatCost = (value: number | null | undefined): string => {
  const safeValue = toFiniteNumber(value)
  if (safeValue >= 1000) {
    return (safeValue / 1000).toFixed(2) + 'K'
  } else if (safeValue >= 1) {
    return safeValue.toFixed(2)
  } else if (safeValue >= 0.01) {
    return safeValue.toFixed(3)
  }
  return safeValue.toFixed(4)
}
</script>

<style scoped>
.dashboard-ranking-rank {
  display: inline-grid;
  min-width: 28px;
  height: 24px;
  place-items: center;
  padding-inline: 5px;
  border: 1px solid var(--atelier-border-strong);
  border-radius: 999px;
  background: var(--atelier-subtle);
  color: var(--atelier-ink-muted);
  line-height: 1;
}

.dashboard-ranking-rank.is-1 {
  border-color: color-mix(in srgb, #d99a21 42%, var(--atelier-border));
  background: color-mix(in srgb, #f4c95d 30%, var(--atelier-surface));
  color: #8b5a08;
}

.dashboard-ranking-rank.is-2 {
  border-color: color-mix(in srgb, #9b9b9b 48%, var(--atelier-border));
  background: color-mix(in srgb, #d7d7d7 42%, var(--atelier-surface));
  color: #5d6267;
}

.dashboard-ranking-rank.is-3 {
  border-color: color-mix(in srgb, #c97832 46%, var(--atelier-border));
  background: color-mix(in srgb, #e8ad7c 34%, var(--atelier-surface));
  color: #8a4c20;
}

.dashboard-ranking-rank.is-other {
  border-style: dashed;
  color: var(--atelier-ink-secondary);
}

:global(.dark) .dashboard-ranking-rank.is-1 { color: #f4ce72; }
:global(.dark) .dashboard-ranking-rank.is-2 { color: #d7d9dc; }
:global(.dark) .dashboard-ranking-rank.is-3 { color: #f0ad7b; }

.distribution-data-row:focus-visible {
  outline: 2px solid var(--atelier-focus);
  outline-offset: -2px;
  background: var(--atelier-accent-soft);
}
</style>
