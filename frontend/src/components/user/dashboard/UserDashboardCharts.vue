<script setup lang="ts">
import { formatUsageMoney } from '@/utils/portalUsage'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useChartPalette, useChartTheme } from '@/composables/useChartPalette'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import Select from '@/components/common/Select.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Icon from '@/components/icons/Icon.vue'
import { Line } from 'vue-chartjs'
import { Chart as ChartJS, CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Legend, Filler, type ChartOptions } from 'chart.js'
import type { TrendDataPoint, ModelStat } from '@/types'
import type { UsageDrilldown } from '@/views/portal/usageRoute'
import { validUsageDate } from '@/views/portal/usageRoute'
import { rankChartRows } from '@/utils/chartDistribution'
ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Legend, Filler)
const props = defineProps<{ loading: boolean; startDate: string; endDate: string; granularity: string; trend: TrendDataPoint[]; models: ModelStat[] }>()
const emit = defineEmits<{
  'update:startDate': [date: string]; 'update:endDate': [date: string]; 'update:granularity': [value: string];
  dateRangeChange: [value: unknown]; granularityChange: []; refresh: []; drilldown: [value: UsageDrilldown]
}>()
const { t, locale } = useI18n()
const tx = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const palette = useChartPalette()
const theme = useChartTheme()
const granularityOptions = computed(() => [
  { value: 'day', label: t('dashboard.day') },
  { value: 'hour', label: t('dashboard.hour') },
])
function onGranularityChange(value: string | number | boolean | null) {
  emit('update:granularity', String(value ?? 'day'))
  emit('granularityChange')
}
const number = (value: number) => value.toLocaleString(undefined, { notation: value >= 1e6 ? 'compact' : 'standard', maximumFractionDigits: 1 })
const modelTotal = computed(() => props.models.reduce((sum, item) => sum + item.requests, 0))
const displayModels = computed(() => rankChartRows(props.models, model => model.requests, palette.value))
const trendData = computed(() => ({ labels: props.trend.map(item => item.date), datasets: [
  { label: tx('输入 Token', 'Input tokens'), data: props.trend.map(item => item.input_tokens), borderColor: palette.value[0], backgroundColor: `${palette.value[0]}16`, fill: true },
  { label: tx('输出 Token', 'Output tokens'), data: props.trend.map(item => item.output_tokens), borderColor: palette.value[1], backgroundColor: `${palette.value[1]}10`, fill: true },
  { label: tx('缓存 Token', 'Cache tokens'), data: props.trend.map(item => item.cache_read_tokens + item.cache_creation_tokens), borderColor: palette.value[2], backgroundColor: 'transparent', fill: false },
] }))
function openDate(date: string) {
  const day = date.slice(0, 10)
  if (validUsageDate(day)) emit('drilldown', { start: day, end: day })
}
function openModel(model: string) { emit('drilldown', { start: props.startDate, end: props.endDate, model }) }
const lineOptions = computed<ChartOptions<'line'>>(() => ({
  responsive: true, maintainAspectRatio: false, animation: false,
  interaction: { intersect: false, mode: 'index' },
  onClick: (_event, items) => { const point = props.trend[items[0]?.index ?? -1]; if (point) openDate(point.date) },
  elements: {
    point: {
      radius: props.trend.length > 48 ? 0 : 2.5,
      hoverRadius: 5,
      hitRadius: 12,
      borderWidth: 2,
      backgroundColor: theme.value.pointBorder,
    },
    line: { borderWidth: 2, tension: 0.24 },
  },
  plugins: {
    legend: {
      position: 'bottom',
      labels: { color: theme.value.text, usePointStyle: true, pointStyle: 'circle', boxWidth: 8, padding: 16, font: { size: 12.5 } },
    },
    tooltip: { ...theme.value.tooltip, padding: 10, boxPadding: 4, usePointStyle: true },
  },
  scales: {
    x: { border: { display: false }, grid: { display: false }, ticks: { color: theme.value.text, maxTicksLimit: 7, maxRotation: 0, font: { size: 12 } } },
    y: { beginAtZero: true, border: { display: false }, grid: { color: theme.value.grid }, ticks: { color: theme.value.text, padding: 8, font: { size: 12 }, callback: value => number(Number(value)) } },
  },
}))
</script>

<template>
  <div class="workspace-chart-controls">
    <DateRangePicker :start-date="startDate" :end-date="endDate" @update:startDate="emit('update:startDate', $event)" @update:endDate="emit('update:endDate', $event)" @change="emit('dateRangeChange', $event)" />
    <div class="workspace-granularity">
      <span>{{ t('dashboard.granularity') }}</span>
      <div class="workspace-granularity-select">
        <Select
          :model-value="granularity"
          :options="granularityOptions"
          :searchable="false"
          :aria-label="t('dashboard.granularity')"
          @update:model-value="onGranularityChange"
        />
      </div>
    </div>
  </div>
  <div class="workspace-charts" :aria-busy="loading">
    <article class="workspace-trend"><header><h3>{{ tx('用量趋势', 'Usage trend') }}</h3><span>{{ startDate }} — {{ endDate }}</span></header><div v-if="loading && !trend.length" class="workspace-chart-empty" role="status"><LoadingSpinner /></div><div v-else-if="!trend.length" class="workspace-chart-empty">{{ t('dashboard.noDataAvailable') }}</div><div v-else class="workspace-trend-chart"><Line :data="trendData" :options="lineOptions" role="img" :aria-label="tx('所选时间内的 Token 用量趋势，选择数据点可打开明细', 'Token usage in the selected period. Select a point to view details.')" /></div><div v-if="trend.length" class="workspace-date-links"><span>{{ tx('按日期查看', 'Explore a date') }}</span><button v-for="day in [...new Set(trend.map(item => item.date.slice(0, 10)))].slice(-7)" :key="day" type="button" @click="openDate(day)">{{ day.slice(5) }}</button></div></article>
    <article class="workspace-models"><header><div><h3>{{ t('dashboard.modelDistribution') }}</h3><span>{{ tx('按请求次数 · 点击查看明细', 'By request count · Open for details') }}</span></div><Icon name="cube" size="sm" /></header><div v-if="!models.length" class="workspace-chart-empty">{{ t('dashboard.noDataAvailable') }}</div><ol v-else><li v-for="model in displayModels" :key="model.model"><button type="button" @click="openModel(model.model)"><span class="workspace-model-name"><ModelIcon :model="model.model" size="18px" /><strong>{{ model.model }}</strong><Icon name="arrowRight" size="sm" /></span><span class="workspace-model-values"><span>{{ number(model.requests) }} {{ t('dashboard.requests') }}</span><strong>{{ formatUsageMoney(model.actual_cost, 4) }}</strong></span><span class="workspace-model-track" aria-hidden="true"><span :style="{ width: `${modelTotal > 0 ? model.requests / modelTotal * 100 : 0}%`, background: model.chartColor }"></span></span></button></li></ol></article>
  </div>
</template>

<style scoped>
.workspace-granularity {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  font-weight: 500;
  color: rgb(var(--ink-2));
}
.workspace-granularity-select {
  min-width: 112px;
}

.workspace-chart-controls {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px 16px;
  margin-bottom: 12px;
  padding: 10px 12px;
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-card);
  background: var(--atelier-surface);
  box-shadow: var(--atelier-shadow-xs);
}

.workspace-charts {
  display: grid;
  grid-template-columns: minmax(0, 1.35fr) minmax(280px, 1fr);
  gap: 12px;
}

.workspace-trend,
.workspace-models {
  min-width: 0;
  padding: 16px;
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-card);
  background: var(--atelier-surface);
  box-shadow: var(--atelier-shadow-xs);
}

.workspace-trend > header,
.workspace-models > header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 10px;
}

.workspace-trend h3,
.workspace-models h3 {
  margin: 0;
  color: var(--atelier-ink);
  font-size: 15px;
  font-weight: 650;
}

.workspace-trend > header span,
.workspace-models > header span {
  display: block;
  margin-top: 4px;
  color: var(--atelier-ink-muted);
  font-size: 11px;
  line-height: 1.35;
}

.workspace-models > header > svg { color: var(--atelier-accent-text); }
.workspace-trend-chart { min-height: 240px; }
.workspace-chart-empty { display: grid; min-height: 240px; place-items: center; color: var(--atelier-ink-muted); font-size: 12px; }

.workspace-date-links {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px solid var(--atelier-border-subtle);
}

.workspace-date-links > span {
  margin-right: 2px;
  color: var(--atelier-ink-muted);
  font-size: 11px;
}

.workspace-date-links button {
  min-height: 28px;
  padding: 3px 8px;
  border: 1px solid var(--atelier-border);
  border-radius: 7px;
  background: var(--atelier-subtle);
  color: var(--atelier-ink-secondary);
  font-family: var(--font-mono);
  font-size: 10px;
}

.workspace-date-links button:hover {
  border-color: var(--atelier-accent);
  color: var(--atelier-accent-text);
}

.workspace-models > ol {
  margin: 0;
  padding: 0;
  list-style: none;
}

.workspace-models > ol > li + li { border-top: 1px solid var(--atelier-border-subtle); }

.workspace-models > ol button {
  display: grid;
  width: 100%;
  min-width: 0;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 8px 12px;
  padding: 11px 4px;
  border-radius: var(--radius-control);
  color: inherit;
  text-align: left;
}

.workspace-models > ol button:hover { background: var(--atelier-hover); }

.workspace-model-name,
.workspace-model-values {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 7px;
}

.workspace-model-name strong {
  min-width: 0;
  overflow: hidden;
  color: var(--atelier-ink);
  font-size: 12px;
  font-weight: 620;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.workspace-model-name > svg { flex: none; color: var(--atelier-ink-muted); }
.workspace-model-name > svg:last-child { margin-left: auto; color: var(--atelier-ink-muted); }
.workspace-model-values { justify-content: flex-end; }
.workspace-model-values span { color: var(--atelier-ink-muted); font-size: 10px; white-space: nowrap; }
.workspace-model-values strong { color: var(--atelier-accent-text); font-family: var(--font-mono); font-size: 11px; white-space: nowrap; }
.workspace-model-track { grid-column: 1 / -1; display: block; height: 5px; overflow: hidden; border-radius: 99px; background: var(--atelier-subtle); }
.workspace-model-track > span { display: block; height: 100%; min-width: 4px; border-radius: inherit; }

@media (max-width: 820px) {
  .workspace-charts { grid-template-columns: 1fr; }
}

@media (max-width: 560px) {
  .workspace-chart-controls { align-items: stretch; }
  .workspace-granularity { justify-content: space-between; }
  .workspace-trend,
  .workspace-models { padding: 14px; }
  .workspace-trend-chart,
  .workspace-chart-empty { min-height: 210px; }
}
</style>
