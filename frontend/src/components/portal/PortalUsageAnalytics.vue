<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useChartPalette, useChartTheme } from '@/composables/useChartPalette'
import { useI18n } from 'vue-i18n'
import { Chart as ChartJS, CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Legend, type ChartOptions } from 'chart.js'
import { Line } from 'vue-chartjs'
import { usageAPI } from '@/api'
import type { TrendParams } from '@/api/usage'
import type { UsageStatsResponse, ModelStat, GroupStat, TrendDataPoint } from '@/types'
import Icon from '@/components/icons/Icon.vue'
import type { UsageDrilldown } from '@/views/portal/usageRoute'
import { validUsageDate, validUsageRange } from '@/views/portal/usageRoute'
import { finiteChartValue } from '@/utils/chartDistribution'
import { calculateCacheHitRate, formatCacheHitRateValue } from '@/utils/formatters'
import { formatUsageMoney, localDate as dateText, usageLast24Hours, usagePeriodLabel } from '@/utils/portalUsage'
import { BrandModelIcon, UiButton, UiSegmented, UiSelect, type UiSelectOption } from '@/ui'

ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Legend)
const { locale, t } = useI18n()
const props = defineProps<{ filters?: TrendParams }>()
const emit = defineEmits<{ refreshRolling: [range: { start: string; end: string }]; drilldown: [value: UsageDrilldown]; rangeChange: [value: { start: string; end: string }] }>()
const tx = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const now = new Date()
const start = ref(dateText(new Date(now.getFullYear(), now.getMonth(), 1)))
const end = ref(dateText(now))
const preset = ref('month')
const granularity = ref<'day' | 'hour'>('day')
const applied = ref({ start: start.value, end: end.value })
const scopeLabel = computed(() => {
  const { start, end } = applied.value
  if (start.includes('T')) return tx('近 24 小时', 'Last 24 hours')
  const today = new Date()
  if (end === dateText(today)) {
    if (start === end) return tx('今日', 'Today')
    if (start === dateText(new Date(today.getFullYear(), today.getMonth(), 1))) return tx('本月至今', 'Month to date')
  }
  return tx('所选时段', 'Selected period')
})
const rangeError = ref('')
const summaryLoading = ref(false)
const snapshotLoading = ref(false)
const loading = computed(() => summaryLoading.value || snapshotLoading.value)
const stats = ref<UsageStatsResponse | null>(null)
const models = ref<ModelStat[]>([])
const groups = ref<GroupStat[]>([])
const trend = ref<TrendDataPoint[]>([])
const errors = ref({ stats: false, models: false, snapshot: false })
const hitRate = computed(() => formatCacheHitRateValue({
  input_tokens: stats.value?.total_input_tokens,
  cache_creation_tokens: stats.value?.total_cache_creation_tokens,
  cache_read_tokens: stats.value?.total_cache_read_tokens,
}))
const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone
let summarySequence = 0
let snapshotSequence = 0
const colors = useChartPalette()
const chartTheme = useChartTheme()
const number = (value: number) => !Number.isFinite(value) ? '—' : value >= 1e9 ? `${(value / 1e9).toFixed(2)}B` : value >= 1e6 ? `${(value / 1e6).toFixed(2)}M` : value >= 1e3 ? `${(value / 1e3).toFixed(2)}K` : value.toLocaleString()
const money = (value: number) => formatUsageMoney(value, 4)
const duration = (value: number) => Number.isFinite(value) ? `${(value / 1000).toFixed(2)}s` : '—'
const selectedDay = ref('')
const availableDays = computed(() => [...new Set(trend.value.map(item => item.date.slice(0, 10)).filter(validUsageDate))])

const presetOptions = computed<UiSelectOption[]>(() => [
  { value: '24h', label: tx('近 24 小时', 'Last 24 hours') },
  { value: 'month', label: tx('本月', 'This month') },
  { value: 'today', label: tx('今天', 'Today') },
  { value: '7', label: tx('近 7 天', 'Last 7 days') },
  { value: '30', label: tx('近 30 天', 'Last 30 days') },
  { value: 'custom', label: tx('自定义', 'Custom') },
])
const granularityOptions = computed<UiSelectOption[]>(() => [
  { value: 'day', label: tx('按天', 'Daily') },
  { value: 'hour', label: tx('按小时', 'Hourly') },
])
const daySelectOptions = computed<UiSelectOption[]>(() =>
  availableDays.value.map(day => ({ value: day, label: day }))
)
function openModel(model: string) { emit('drilldown', { ...applied.value, model }) }
function openDate(date: string) {
  const day = date.slice(0, 10)
  if (validUsageDate(day)) emit('drilldown', { start: day, end: day })
}

function presetDates(value: string) {
  if (value === '24h') return usageLast24Hours()
  const today = new Date()
  const first = new Date(today)
  if (value === 'month') first.setDate(1)
  else if (value === '7' || value === '30') first.setDate(first.getDate() - Number(value) + 1)
  return { start: dateText(first), end: dateText(today) }
}

function restoreRange(range: { start: string; end: string }) {
  start.value = range.start
  end.value = range.end
  const sliding = range.start.includes('T') && applied.value.start.includes('T')
  applied.value = range
  rangeError.value = ''
  preset.value = range.start.includes('T') ? '24h' : ['month', 'today', '7', '30'].find(key => {
    const dates = presetDates(key)
    return range.start === dates.start && range.end === dates.end
  }) ?? 'custom'
  if (!sliding) granularity.value = ['24h', 'today'].includes(preset.value) ? 'hour' : 'day'
}

function applyRange() {
  if (!validUsageRange(start.value, end.value)) {
    rangeError.value = tx('请选择有效的起止日期。', 'Choose a valid date range.')
    return
  }
  rangeError.value = ''
  if (start.value === applied.value.start && end.value === applied.value.end) return
  const range = { start: start.value, end: end.value }
  if (props.filters?.start_date && props.filters.end_date) emit('rangeChange', range)
  else restoreRange(range)
}

function changePreset(value: string | number | boolean | null) {
  preset.value = String(value ?? 'month')
  if (preset.value === 'custom') {
    start.value = applied.value.start.slice(0, 10)
    end.value = applied.value.end.slice(0, 10)
    return
  }
  const range = presetDates(preset.value)
  start.value = range.start
  end.value = range.end
  applyRange()
}

watch(() => [props.filters?.start_date, props.filters?.end_date] as const, ([from, to]) => {
  if (from && to && (applied.value.start !== from || applied.value.end !== to)) {
    restoreRange({ start: from, end: to })
  }
}, { immediate: true })

const params = computed(() => ({
  ...props.filters, start_date: applied.value.start, end_date: applied.value.end, timezone,
}))

async function loadSummary() {
  const sequence = ++summarySequence
  summaryLoading.value = true
  errors.value.stats = errors.value.models = false
  stats.value = null
  models.value = []
  const [summary, modelResult] = await Promise.allSettled([
    usageAPI.getStats(params.value),
    usageAPI.getDashboardModels({ ...params.value, model_source: 'requested' }),
  ])
  if (sequence !== summarySequence) return
  if (summary.status === 'fulfilled') stats.value = summary.value
  else errors.value.stats = true
  if (modelResult.status === 'fulfilled') models.value = modelResult.value.models ?? []
  else errors.value.models = true
  summaryLoading.value = false
}

async function loadSnapshot() {
  const sequence = ++snapshotSequence
  snapshotLoading.value = true
  errors.value.snapshot = false
  groups.value = []
  trend.value = []
  try {
    const snapshot = await usageAPI.getDashboardSnapshotV2({
      ...params.value, granularity: granularity.value, include_trend: true,
      include_model_stats: false, include_group_stats: true,
    })
    if (sequence !== snapshotSequence) return
    groups.value = snapshot.groups ?? []
    trend.value = snapshot.trend ?? []
    if (!availableDays.value.includes(selectedDay.value)) selectedDay.value = availableDays.value[availableDays.value.length - 1] || ''
  } catch {
    if (sequence === snapshotSequence) errors.value.snapshot = true
  } finally {
    if (sequence === snapshotSequence) snapshotLoading.value = false
  }
}

function refresh() {
  if (applied.value.start.includes('T')) {
    const range = usageLast24Hours()
    if (range.end !== applied.value.end) {
      if (props.filters?.start_date && props.filters.end_date) emit('refreshRolling', range)
      else restoreRange(range)
      return
    }
  }
  void loadSummary()
  void loadSnapshot()
}

// Error-only filters and repeated drilldowns can recreate the same aggregate query.
const queryKey = computed(() => JSON.stringify(params.value))
watch(queryKey, loadSummary, { immediate: true })
watch([queryKey, granularity], loadSnapshot, { immediate: true })
onBeforeUnmount(() => { summarySequence++; snapshotSequence++ })

type Metric = 'requests' | 'total_tokens' | 'actual_cost' | 'cost'
const activeSection = ref('models')
const sort = ref<Record<string, { by: Metric; ascending: boolean }>>({})
const columns = computed<{ key: Metric; label: string }[]>(() => [
  { key: 'requests', label: tx('请求', 'Requests') },
  { key: 'total_tokens', label: 'Token' },
  { key: 'actual_cost', label: tx('实际', 'Actual') },
  { key: 'cost', label: tx('标准', 'Standard') },
])
function sortBy(id: string, by: Metric) {
  const current = sort.value[id]
  sort.value[id] = { by, ascending: (current?.by ?? 'total_tokens') === by && !current?.ascending }
}

type DistributionItem = { id: string; name: string; requests: number; total_tokens: number; actual_cost: number; cost: number }
const sections = computed(() => [
  { id: 'models', title: tx('模型', 'Models'), column: tx('请求模型', 'Requested model'), error: errors.value.models, rows: models.value.map(item => ({ ...item, name: item.model, id: item.model })) },
  { id: 'groups', title: tx('分组', 'Groups'), column: tx('分组', 'Group'), error: errors.value.snapshot, rows: groups.value.map(item => ({ ...item, name: item.group_name || `#${item.group_id}`, id: String(item.group_id) })) },
  { id: 'endpoints', title: tx('端点', 'Endpoints'), column: tx('请求端点', 'Request endpoint'), error: errors.value.stats, rows: (stats.value?.endpoints ?? []).map(item => ({ ...item, name: item.endpoint || t('common.unknown'), id: item.endpoint || '' })) },
].map(section => {
  const { by = 'total_tokens', ascending = false } = sort.value[section.id] ?? {}
  const rows: DistributionItem[] = section.rows
  const value = (row: DistributionItem) => finiteChartValue(row[by])
  rows.sort((a, b) => ascending ? value(a) - value(b) : value(b) - value(a))
  return {
    ...section, by, ascending, rows, zero: rows.every(row => !value(row)),
    pending: section.id === 'groups' ? snapshotLoading.value : summaryLoading.value,
  }
}))
const sectionOptions = computed(() => sections.value.map(({ id, title }) => ({ value: id, label: title })))
const trendData = computed(() => ({
  labels: trend.value.map(item => item.date),
  datasets: [
    { label: tx('输入', 'Input'), data: trend.value.map(item => item.input_tokens), borderColor: colors.value[0], fill: false },
    { label: tx('输出', 'Output'), data: trend.value.map(item => item.output_tokens), borderColor: colors.value[1], fill: false },
    { label: tx('缓存写入', 'Cache creation'), data: trend.value.map(item => item.cache_creation_tokens), borderColor: colors.value[2], fill: false },
    { label: tx('缓存读取', 'Cache read'), data: trend.value.map(item => item.cache_read_tokens), borderColor: colors.value[5], fill: false },
    { label: t('usage.cacheHitRate'), data: trend.value.map(item => calculateCacheHitRate(item)), borderColor: colors.value[3], backgroundColor: colors.value[3], borderDash: [5, 5], yAxisID: 'percentage', fill: false },
  ],
}))
const lineOptions = computed<ChartOptions<'line'>>(() => ({
  responsive: true, maintainAspectRatio: false, animation: false,
  onClick: (_event, items) => { const item = trend.value[items[0]?.index ?? -1]; if (item) openDate(item.date) },
  interaction: { intersect: false, mode: 'index' },
  elements: { point: { radius: trend.value.length > 1 ? 0 : 2, hoverRadius: 5 }, line: { borderWidth: 2, tension: 0.2 } },
  plugins: { legend: { position: 'bottom', labels: { color: chartTheme.value.text, boxHeight: 2, boxWidth: 12, font: { size: 12 } } }, tooltip: { ...chartTheme.value.tooltip, callbacks: {
    label: context => `${context.dataset.label}: ${context.dataset.yAxisID === 'percentage' ? `${Number(context.raw).toFixed(2)}%` : number(Number(context.raw))}`,
    footer: items => { const item = trend.value[items[0]?.dataIndex ?? -1]; return item ? `${tx('实际', 'Actual')} ${money(item.actual_cost)} / ${tx('标准', 'Standard')} ${money(item.cost)}` : '' },
  } } },
  scales: {
    x: { grid: { display: false }, ticks: { color: chartTheme.value.text, maxTicksLimit: 7, maxRotation: 0, callback(value) { return this.getLabelForValue(Number(value)).replace(/^\d{4}-/, '') }, font: { size: 12 } } },
    y: { beginAtZero: true, grid: { color: chartTheme.value.grid }, ticks: { color: chartTheme.value.text, callback: value => number(Number(value)), font: { size: 12 } } },
    percentage: { position: 'right', min: 0, max: 100, grid: { drawOnChartArea: false }, ticks: { color: colors.value[3], callback: value => `${value}%`, font: { size: 12 } } },
  },
}))
</script>

<template>
  <section class="analytics" :aria-label="tx('用量分析', 'Usage analytics')" :aria-busy="loading">
    <div class="desk-toolbar analysis-tools">
      <div class="w-32" data-testid="analytics-preset">
        <UiSelect :model-value="preset" :options="presetOptions" :aria-label="tx('时间范围', 'Period')" @update:model-value="changePreset" />
      </div>
      <slot name="actions" />
      <UiButton variant="ghost" :aria-label="tx('刷新用量分析', 'Refresh usage analytics')" :disabled="loading" @click="refresh">
        <Icon name="refresh" size="sm" />
      </UiButton>
      <span class="scope" data-testid="analytics-scope">{{ scopeLabel }}</span>
      <span class="period" data-testid="analytics-range">{{ usagePeriodLabel(applied.start) }} {{ tx('至', 'to') }} {{ usagePeriodLabel(applied.end) }}</span>
      <span class="text-xs text-[var(--atelier-ink-muted)]">{{ timezone }}</span>
    </div>
    <form v-if="preset === 'custom'" class="desk-toolbar range" @submit.prevent="applyRange">
      <label>
        {{ tx('开始', 'Start') }}
        <input v-model="start" data-testid="analytics-start" type="date" required class="atelier-input" />
      </label>
      <label>
        {{ tx('结束', 'End') }}
        <input v-model="end" data-testid="analytics-end" type="date" required class="atelier-input" />
      </label>
      <UiButton variant="secondary" type="submit">{{ tx('应用', 'Apply') }}</UiButton>
    </form>
    <p v-if="rangeError" role="alert"><Icon name="exclamationCircle" size="sm" class="mr-1 inline-block align-text-bottom" aria-hidden="true" />{{ rangeError }}</p>
    <slot name="filters" />
    <p v-if="errors.stats" role="alert"><Icon name="exclamationCircle" size="sm" class="mr-1 inline-block align-text-bottom" aria-hidden="true" />
      {{ tx('汇总与端点统计暂时无法加载，请重试。', 'Summary and endpoint statistics could not be loaded. Please retry.') }}
    </p>

    <dl class="totals" :aria-label="tx('筛选范围内的用量', 'Usage in selected range')">
      <div>
        <dt><Icon name="creditCard" size="sm" aria-hidden="true" />{{ tx('实际消费', 'Actual cost') }}</dt>
        <dd data-testid="analytics-actual-cost">{{ stats ? money(stats.total_actual_cost) : '—' }}</dd>
        <dd v-if="stats" class="note">{{ tx('标准费用', 'Standard cost') }} {{ money(stats.total_cost) }}</dd>
        <dd v-if="stats?.total_downstream_cost !== undefined" class="note">{{ tx('下游账面', 'Downstream billed') }} {{ money(stats.total_downstream_cost) }}</dd>
      </div>
      <div>
        <dt><Icon name="document" size="sm" aria-hidden="true" />{{ tx('总请求数', 'Total requests') }}</dt>
        <dd data-testid="analytics-requests">{{ stats ? number(stats.total_requests) : '—' }}</dd>
        <dd v-if="stats" class="note">{{ tx('平均耗时', 'Avg duration') }} {{ duration(stats.average_duration_ms) }}</dd>
      </div>
      <div>
        <dt><Icon name="cpu" size="sm" aria-hidden="true" />{{ tx('总 Token', 'Total tokens') }}</dt>
        <dd>{{ stats ? number(stats.total_tokens) : '—' }}</dd>
        <dd v-if="stats" class="note">{{ tx('输入', 'In') }} {{ number(stats.total_input_tokens) }}</dd>
        <dd v-if="stats" class="note">{{ tx('输出', 'Out') }} {{ number(stats.total_output_tokens) }}</dd>
      </div>
      <div>
        <dt><Icon name="database" size="sm" aria-hidden="true" />{{ t('usage.cacheHitRate') }}</dt>
        <dd data-testid="analytics-cache-hit-rate">{{ hitRate === null ? '—' : hitRate + '%' }}</dd>
        <dd v-if="stats" class="note">{{ tx('缓存写', 'Cache W') }} {{ number(stats.total_cache_creation_tokens) }}</dd>
        <dd v-if="stats" class="note">{{ tx('缓存读', 'Cache R') }} {{ number(stats.total_cache_read_tokens) }}</dd>
      </div>
    </dl>

    <div class="analysis-grid">
      <article class="atelier-surface p-3 sm:p-4">
        <div class="desk-toolbar">
          <h2>{{ tx('Token 使用趋势', 'Token trend') }}</h2>
          <div class="w-28" data-testid="analytics-granularity">
            <UiSelect :model-value="granularity" :options="granularityOptions" :aria-label="tx('粒度', 'Granularity')"
              @update:model-value="v => granularity = v === 'hour' ? 'hour' : 'day'" />
          </div>
          <form v-if="availableDays.length" class="desk-toolbar" @submit.prevent="openDate(selectedDay)">
            <div class="w-36">
              <UiSelect :model-value="selectedDay" :options="daySelectOptions" :aria-label="tx('选择明细日期', 'Choose a date for details')"
                @update:model-value="v => selectedDay = String(v ?? '')" />
            </div>
            <UiButton variant="secondary" type="submit">{{ tx('查看明细', 'View details') }}</UiButton>
          </form>
        </div>
        <p v-if="snapshotLoading" role="status">{{ tx('正在加载统计…', 'Loading statistics…') }}</p>
        <p v-else-if="errors.snapshot" role="alert"><Icon name="exclamationCircle" size="sm" class="mr-1 inline-block align-text-bottom" aria-hidden="true" />{{ tx('趋势加载失败，点击刷新重试。', 'Could not load trend. Refresh to retry.') }}</p>
        <p v-else-if="!trend.length" class="note">{{ tx('所选时间段暂无记录', 'No requests in this period') }}</p>
        <div v-else class="trend">
          <Line :data="trendData" :options="lineOptions" role="img"
            :aria-label="tx('输入、输出、缓存写入、缓存读取和缓存命中率趋势', 'Input, output, cache creation, cache read and cache hit rate trend')" />
        </div>
        <p class="note">{{ t('usage.cacheHitRate') }} = {{ t('usage.cacheReadRateFormula') }}</p>
      </article>

      <article class="atelier-surface p-3 sm:p-4">
        <div class="desk-toolbar">
          <h2>{{ tx('用量分布', 'Breakdown') }}</h2>
          <UiSegmented v-model="activeSection" :options="sectionOptions" :aria-label="tx('用量分布', 'Breakdown')" />
        </div>
        <section v-for="section in sections" v-show="section.id === activeSection" :key="section.id"
          :data-distribution="section.id" :aria-label="section.title">
          <p v-if="section.pending" role="status">{{ tx('正在加载统计…', 'Loading statistics…') }}</p>
          <p v-else-if="section.error" role="alert"><Icon name="exclamationCircle" size="sm" class="mr-1 inline-block align-text-bottom" aria-hidden="true" />{{ tx('分布加载失败，请刷新重试。', 'Could not load distribution. Refresh to retry.') }}</p>
          <p v-else-if="!section.rows.length" class="note">{{ tx('所选时间段暂无记录', 'No requests in this period') }}</p>
          <template v-else>
            <p v-if="section.zero" class="note">{{ tx('当前指标合计为 0', 'Metric total is 0') }}</p>
            <div class="ranking" tabindex="0" role="region" :aria-label="section.title">
              <table class="desk-table" :aria-label="section.title">
                <thead>
                  <tr>
                    <th scope="col">{{ section.column }}</th>
                    <th v-for="col in columns" :key="col.key" scope="col"
                      :aria-sort="section.by === col.key ? section.ascending ? 'ascending' : 'descending' : 'none'">
                      <button type="button" @click="sortBy(section.id, col.key)">
                        {{ col.label }} <Icon :name="section.by === col.key ? section.ascending ? 'arrowUp' : 'arrowDown' : 'sort'" size="xs" aria-hidden="true" />
                      </button>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="row in section.rows" :key="row.id">
                    <td :title="row.name">
                      <button v-if="section.id === 'models'" type="button" class="model"
                        :aria-label="tx(`查看 ${row.name} 的请求明细`, `View requests for ${row.name}`)" @click="openModel(row.name)">
                        <BrandModelIcon :model="row.name" size="sm" class="shrink-0" />
                        <span>{{ row.name }}</span>
                      </button>
                      <span v-else>{{ row.name }}</span>
                    </td>
                    <td :title="String(row.requests)">{{ number(row.requests) }}</td>
                    <td :title="String(row.total_tokens)">{{ number(row.total_tokens) }}</td>
                    <td>{{ money(row.actual_cost) }}</td>
                    <td>{{ money(row.cost) }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </template>
        </section>
      </article>
    </div>
  </section>
</template>

<style scoped>
.analytics {
  container-type: inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
  color: var(--atelier-ink);
  font-size: 14px;
  font-variant-numeric: tabular-nums;
}
.scope { margin-inline-start: auto; font-size: 13px; font-weight: 600; }
.period { font: 13px/1.5 var(--font-mono); color: var(--atelier-ink-secondary); }
.range { align-items: end; }
.range label { display: grid; min-width: 0; gap: 4px; font-size: 12px; }
.range input { height: 36px; width: 100%; }
[role="alert"] { color: var(--atelier-err); }
.note, dt, [role="status"] { color: var(--atelier-ink-secondary); font-size: 12px; }
.totals {
  display: grid;
  grid-template-columns: 1.28fr .95fr 1fr 1.04fr;
  gap: 12px;
}
.totals > div { padding: clamp(12px, 1.6cqi, 20px); min-width: 0; overflow-wrap: anywhere; }
.totals dt { display: flex; align-items: center; gap: 6px; font-size: 13px; font-weight: 500; }
.totals dd:first-of-type {
  margin-block: 4px;
  font: 650 clamp(20px, 2.4cqi, 28px)/1.3 var(--font-sans);
  letter-spacing: -.04em;
}
.analysis-tools { gap: 8px 12px; }
.totals .note { font-size: 13px; line-height: 1.55; }
.analysis-grid { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; }
article { display: grid; grid-template-columns: minmax(0, 1fr); align-content: start; gap: 12px; }
h2 { font-size: 16px; font-weight: 600; margin-right: auto; }
.trend { min-width: 0; height: 220px; }
.ranking { max-height: 248px; overflow: auto; }
.ranking table { width: 100%; table-layout: auto; }
.ranking :is(th, td) { text-align: right; padding: 8px; white-space: nowrap; }
.ranking thead { position: sticky; inset-block-start: 0; z-index: 1; background: var(--atelier-header-band); }
.ranking th { font-size: 12px; font-weight: 500; }
.ranking td { font: 14px/1.5 var(--font-mono); }
.ranking :is(th, td):first-child { text-align: left; white-space: normal; overflow-wrap: anywhere; }
.ranking :is(th, td):last-child { color: var(--atelier-ink-secondary); }
.ranking th button { display: inline-flex; align-items: center; gap: 4px; min-height: 28px; }
.ranking th svg { color: var(--atelier-ink-muted); }
.ranking th[aria-sort="descending"] button, .ranking th[aria-sort="ascending"] button { color: var(--atelier-ink); }
.model { display: flex; align-items: center; gap: 8px; text-align: left; text-decoration: underline; text-underline-offset: 4px; text-decoration-color: var(--atelier-border-strong); }
.model:hover { text-decoration-color: currentColor; }
.analytics :is(button, .ranking):focus-visible { outline: 2px solid var(--atelier-focus); outline-offset: -2px; }
@container (min-width: 62rem) {
  .analysis-grid { grid-template-columns: minmax(0, 4fr) minmax(0, 5fr); }
}
@container (max-width: 48rem) {
  .totals { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .totals { gap: 8px; }
  .totals .note { font-size: 12px; }
  .scope { margin-inline-start: 0; }
  .totals dd:first-of-type { font-size: clamp(16px, 4.8cqi, 24px); }
}
@container (max-width: 42rem) {
  .analysis-tools {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto auto;
    align-items: center;
    gap: 8px;
  }
  .analysis-tools > [data-testid='analytics-preset'] {
    width: auto;
    min-width: 0;
    min-height: 44px;
  }
  .analysis-tools > [data-testid='analytics-preset'] :deep(button),
  .analysis-tools > :is(button, .atelier-btn) {
    min-height: 44px;
  }
  .analysis-tools > :is(.scope, .period, .text-xs) {
    grid-column: 1 / -1;
    min-width: 0;
    margin-inline-start: 0;
  }
  .analysis-tools > .period {
    overflow-wrap: anywhere;
  }

  .trend { height: 184px; }
  .range label { flex: 1 1 42%; }
  .ranking table, .ranking thead, .ranking tbody { display: block; }
  .ranking .desk-table { --desk-table-edge: 2px; }
  .ranking tr { display: grid; grid-template-columns: 1fr minmax(58px, 1.1fr) 1.6fr 1.7fr; align-items: start; border-bottom: 1px solid var(--atelier-border); padding: 8px 10px; }
  .ranking :is(th, td) { border: 0; padding: 0 2px; white-space: normal; overflow-wrap: anywhere; text-align: left; }
  .ranking th:first-child { display: none; }
  .ranking td:first-child { grid-column: 1 / -1; margin-bottom: 8px; }
  .ranking td { font-size: 12px; }
  .ranking th button { white-space: nowrap; }
}
</style>
