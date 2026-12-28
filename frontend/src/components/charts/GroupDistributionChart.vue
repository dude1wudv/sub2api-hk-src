<template>
  <div class="chart-panel card min-w-0 max-w-full p-4 sm:p-5">
    <div class="mb-4 flex min-w-0 flex-wrap items-center justify-between gap-3">
      <h3 class="min-w-0 break-words text-sm font-semibold text-gray-900 dark:text-white">
        {{ t('admin.dashboard.groupDistribution') }}
      </h3>
      <div
        v-if="showMetricToggle"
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
    </div>
    <div v-if="loading" class="flex h-48 items-center justify-center">
      <LoadingSpinner />
    </div>
    <DistributionChartLayout v-else-if="displayGroupStats.length > 0 && chartData"
      :table-label="t('admin.dashboard.groupDistribution')" :columns="distributionColspan"
    >
      <template #chart>
        <Doughnut :data="chartData" :options="doughnutOptions" role="img" :aria-label="groupChartAriaLabel" />
      </template>
        <table class="distribution-stat-table w-full text-xs">
          <thead>
            <tr class="text-gray-400 dark:text-dark-400">
              <th class="pb-2 text-left font-medium">{{ t('admin.dashboard.group') }}</th>
              <th class="pb-2 text-right font-medium">{{ t('admin.dashboard.requests') }}</th>
              <th class="pb-2 text-right font-medium">{{ t('admin.dashboard.tokens') }}</th>
              <th class="pb-2 text-right font-medium">{{ t('admin.dashboard.actual') }}</th>
              <th v-if="showAccountCost" class="pb-2 text-right font-medium">{{ t('admin.dashboard.accountCost') }}</th>
              <th class="pb-2 text-right font-medium">{{ t('admin.dashboard.standard') }}</th>
            </tr>
          </thead>
          <tbody>
            <template v-for="group in displayGroupStats" :key="group.group_id">
              <tr
                class="distribution-data-row border-t border-gray-100 transition-colors dark:border-dark-700"
                :class="enableBreakdown && group.group_id > 0 ? 'cursor-pointer hover:bg-gray-50 dark:hover:bg-dark-700/40' : ''"
                :tabindex="enableBreakdown && group.group_id > 0 ? 0 : undefined"
                :role="enableBreakdown && group.group_id > 0 ? 'button' : undefined"
                :aria-expanded="enableBreakdown && group.group_id > 0 ? expandedKey === `group-${group.group_id}` : undefined"
                @click="enableBreakdown && group.group_id > 0 && toggleBreakdown('group', group.group_id)"
                @keydown.enter="enableBreakdown && group.group_id > 0 && toggleBreakdown('group', group.group_id)"
                @keydown.space.prevent="enableBreakdown && group.group_id > 0 && toggleBreakdown('group', group.group_id)"
              >
                <td
                  :data-label="t('admin.dashboard.group')"
                  class="distribution-name py-1.5 font-medium"
                  :class="enableBreakdown && group.group_id > 0 ? 'text-primary-600 hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300' : 'text-gray-900 dark:text-white'"
                  :title="group.group_name || String(group.group_id)"
                >
                  <span class="flex min-w-0 items-start gap-1.5">
                    <span class="mt-1.5 h-2 w-2 shrink-0 rounded-full" :style="{ backgroundColor: group.chartColor }" aria-hidden="true" />
                    <svg v-if="enableBreakdown && group.group_id > 0 && expandedKey === `group-${group.group_id}`" class="mt-0.5 h-3 w-3 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
                    <svg v-else-if="enableBreakdown && group.group_id > 0" class="mt-0.5 h-3 w-3 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7"/></svg>
                    <span class="min-w-0 [overflow-wrap:anywhere]">{{ group.group_name || t('admin.dashboard.noGroup') }}</span>
                  </span>
                </td>
                <td :data-label="t('admin.dashboard.requests')" class="py-1.5 text-right font-mono tabular-nums text-gray-600 dark:text-dark-200">
                  {{ formatNumber(group.requests) }}
                </td>
                <td :data-label="t('admin.dashboard.tokens')" class="py-1.5 text-right font-mono tabular-nums text-gray-600 dark:text-dark-200">
                  {{ formatTokens(group.total_tokens) }}
                </td>
                <td :data-label="t('admin.dashboard.actual')" class="py-1.5 text-right font-mono font-medium tabular-nums text-primary-700 dark:text-primary-300">
                  ${{ formatCost(group.actual_cost) }}
                </td>
                <td v-if="showAccountCost" :data-label="t('admin.dashboard.accountCost')" class="py-1.5 text-right font-mono tabular-nums text-amber-600 dark:text-amber-400">
                  ${{ formatCost(group.account_cost) }}
                </td>
                <td :data-label="t('admin.dashboard.standard')" class="py-1.5 text-right font-mono tabular-nums text-gray-400 dark:text-dark-400">
                  ${{ formatCost(group.cost) }}
                </td>
              </tr>
              <!-- User breakdown sub-rows -->
              <tr v-if="expandedKey === `group-${group.group_id}`" class="distribution-breakdown-row">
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
import type { GroupStat, UserBreakdownItem } from '@/types'
import { getUserBreakdown } from '@/api/admin/dashboard'
import { distributionValue, rankChartRows } from '@/utils/chartDistribution'

ChartJS.register(ArcElement, Tooltip, Legend)

const chartTheme = useChartTheme()
const { t } = useI18n()

type DistributionMetric = 'tokens' | 'actual_cost'

const props = withDefaults(defineProps<{
  groupStats: GroupStat[]
  loading?: boolean
  metric?: DistributionMetric
  showMetricToggle?: boolean
  enableBreakdown?: boolean
  showAccountCost?: boolean
  startDate?: string
  endDate?: string
  filters?: Record<string, any>
}>(), {
  loading: false,
  metric: 'tokens',
  showMetricToggle: false,
  enableBreakdown: true,
  showAccountCost: true,
})

const emit = defineEmits<{
  'update:metric': [value: DistributionMetric]
}>()

const expandedKey = ref<string | null>(null)
const breakdownItems = ref<UserBreakdownItem[]>([])
const breakdownLoading = ref(false)
const showAccountCost = computed(() => props.showAccountCost)
const distributionColspan = computed(() => showAccountCost.value ? 6 : 5)

const toggleBreakdown = async (type: string, id: number | string) => {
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
      group_id: Number(id),
    })
    breakdownItems.value = res.users || []
  } catch {
    breakdownItems.value = []
  } finally {
    breakdownLoading.value = false
  }
}

const chartColors = useChartPalette()

const displayGroupStats = computed(() => {
  if (!props.groupStats?.length) return []

  return rankChartRows(props.groupStats, row => distributionValue(row, props.metric), chartColors.value)
})

const groupChartAriaLabel = computed(() => `${t('admin.dashboard.groupDistribution')}, ${displayGroupStats.value.length} ${t('admin.dashboard.group')}`)

const chartData = computed(() => {
  if (!props.groupStats?.length) return null

  return {
    labels: displayGroupStats.value.map((g) => g.group_name || String(g.group_id)),
    datasets: [
      {
        data: displayGroupStats.value.map((g) => distributionValue(g, props.metric)),
        backgroundColor: displayGroupStats.value.map((g) => g.chartColor),
        borderColor: chartTheme.value.pointBorder,
        borderWidth: 2
      }
    ]
  }
})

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
.distribution-data-row:focus-visible {
  outline: 2px solid var(--atelier-focus);
  outline-offset: -2px;
  background: var(--atelier-accent-soft);
}
</style>
