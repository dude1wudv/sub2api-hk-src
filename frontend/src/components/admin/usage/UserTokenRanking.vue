<template>
  <!-- 用量页“用户排行”tab 内容：移动端使用分层卡片，桌面端保留紧凑表格；筛选/时间范围复用页面级筛选栏 -->
  <div>
    <!-- Toolbar -->
    <div class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 px-4 py-3 dark:border-dark-700/50 sm:px-6">
      <p class="text-xs text-gray-400 dark:text-gray-500">{{ t('admin.usage.tokenRanking.subtitle') }}</p>
      <div class="flex items-center gap-3">
        <span v-if="!loading && items.length > 0" class="text-xs text-gray-400 dark:text-gray-500">
          {{ t('admin.usage.tokenRanking.userCount', { count: items.length }) }}
        </span>
        <div class="w-28">
          <Select v-model="limit" :options="limitOptions" @change="load" />
        </div>
      </div>
    </div>

    <!-- Table -->
    <div class="overflow-x-auto">
      <div
        v-if="!mobile && !loading && items.length"
        class="ranking-podium"
        :aria-label="t('admin.usage.tokenRanking.title')"
      >
        <button
          v-for="(item, index) in items.slice(0, 3)"
          :key="`podium-${item.user_id}`"
          type="button"
          class="ranking-podium-card"
          :class="`ranking-podium-card--${index + 1}`"
          :aria-label="t('admin.usage.tokenRanking.rankLabel', { rank: index + 1 })"
          @click="$emit('select-user', item.user_id, item.email)"
        >
          <span class="ranking-podium-medal" aria-hidden="true">
            <Icon name="trophy" size="sm" />
            <strong>{{ index + 1 }}</strong>
          </span>
          <span class="ranking-podium-copy">
            <span class="ranking-podium-place">{{ t('admin.usage.tokenRanking.rankLabel', { rank: index + 1 }) }}</span>
            <span class="ranking-podium-user" :title="item.email">{{ item.email || `User #${item.user_id}` }}</span>
            <span class="ranking-podium-total">{{ fmtTokens(item.total_tokens) }} <em>{{ t('admin.usage.tokenRanking.columns.totalTokens') }}</em></span>
          </span>
          <span class="ranking-podium-cost">${{ fmtCost(item.actual_cost) }}</span>
        </button>
      </div>
      <div v-if="mobile" class="mobile-records token-ranking-records p-4" :aria-label="t('admin.usage.tokenRanking.title')">
        <label class="flex flex-wrap items-center gap-2">
          <span class="text-sm">{{ t('common.sortBy') }}</span>
          <Select :model-value="sortBy" :options="sortableColumns.map(col => ({ value: col.key, label: `${t(col.label)} ↓` }))" class="min-w-0 flex-1" @update:model-value="setSort($event as SortKey)" />
        </label>
        <div v-if="loading" class="mobile-record-state"><LoadingSpinner /></div>
        <div v-else-if="items.length === 0" class="mobile-record-state">{{ t('admin.dashboard.noDataAvailable') }}</div>
        <template v-else>
          <dl v-for="(item, index) in items" :key="item.user_id" class="mobile-record token-ranking-record" :data-rank-tier="index < 3 ? index + 1 : 'default'">
            <div class="token-ranking-record-head">
              <span
                class="token-ranking-rank"
                :class="index < 3 ? RANK_BADGE_CLASSES[index] : 'token-ranking-rank-default'"
                :aria-label="t('admin.usage.tokenRanking.rankLabel', { rank: index + 1 })"
              >{{ index + 1 }}</span>
              <div class="min-w-0">
                <span class="token-ranking-field-label">{{ t('admin.usage.tokenRanking.columns.user') }}</span>
                <button
                  type="button"
                  class="token-ranking-user"
                  :title="t('admin.usage.tokenRanking.rowHint')"
                  @click="$emit('select-user', item.user_id, item.email)"
                >
                  <span class="max-w-[min(58vw,20rem)] break-words [overflow-wrap:anywhere]">{{ item.email || `User #${item.user_id}` }}</span>
                  <span class="token-ranking-user-id">#{{ item.user_id }}</span>
                </button>
              </div>
              <div class="token-ranking-spend">
                <span>{{ t('admin.usage.tokenRanking.columns.cost') }}</span>
                <strong>${{ fmtCost(item.actual_cost) }}</strong>
              </div>
            </div>
            <div class="token-ranking-metrics">
              <div v-for="col in rankingMetricColumns" :key="col.key" class="token-ranking-metric">
                <span>{{ t(col.label) }}</span>
                <strong>{{ formatRankingValue(item, col.key) }}</strong>
              </div>
            </div>
          </dl>
        </template>
      </div>
      <table v-else class="token-ranking-table w-full min-w-max">
        <thead class="token-ranking-table-head">
          <tr>
            <th class="token-ranking-table-heading w-16 px-4 py-3 text-left sm:px-6">#</th>
            <th class="token-ranking-table-heading px-4 py-3 text-left">
              {{ t('admin.usage.tokenRanking.columns.user') }}
            </th>
            <th
              v-for="col in sortableColumns"
              :key="col.key"
              class="token-ranking-table-heading cursor-pointer select-none whitespace-nowrap px-4 py-3 text-right"
              :class="{ 'is-sorted': sortBy === col.key }"
              :aria-sort="sortBy === col.key ? 'descending' : 'none'"
            >
              <button
                type="button"
                class="token-ranking-sort-button"
                :aria-label="t('admin.usage.tokenRanking.sortBy', { label: t(col.label) })"
                @click="setSort(col.key)"
              >
                {{ t(col.label) }}
                <span v-if="sortBy === col.key" aria-hidden="true">↓</span>
              </button>
            </th>
          </tr>
        </thead>
        <tbody class="token-ranking-table-body">
          <tr v-if="loading">
            <td :colspan="sortableColumns.length + 2" class="py-12 text-center">
              <LoadingSpinner />
            </td>
          </tr>
          <tr v-else-if="items.length === 0">
            <td :colspan="sortableColumns.length + 2" class="py-12 text-center text-sm text-gray-400">
              {{ t('admin.dashboard.noDataAvailable') }}
            </td>
          </tr>
          <tr
            v-for="(item, index) in items"
            v-else
            :key="item.user_id"
            class="token-ranking-table-row cursor-pointer transition-colors"
            tabindex="0"
            role="button"
            :title="t('admin.usage.tokenRanking.rowHint')"
            @click="$emit('select-user', item.user_id, item.email)"
            @keydown.enter="$emit('select-user', item.user_id, item.email)"
            @keydown.space.prevent="$emit('select-user', item.user_id, item.email)"
          >
            <td class="token-ranking-table-cell px-4 py-3 sm:px-6">
              <span
                v-if="index < 3"
                class="inline-flex h-6 w-6 items-center justify-center rounded-full text-xs font-semibold"
                :class="RANK_BADGE_CLASSES[index]"
              >{{ index + 1 }}</span>
              <span v-else class="token-ranking-rank-default inline-grid h-6 w-6 place-items-center text-sm tabular-nums">{{ index + 1 }}</span>
            </td>
            <td class="token-ranking-table-cell max-w-[280px] px-4 py-3 text-sm font-medium" :title="item.email || `User #${item.user_id}`">
              <span class="block min-w-0 truncate">
                {{ item.email || `User #${item.user_id}` }}
                <span class="ml-1 font-normal token-ranking-table-muted">#{{ item.user_id }}</span>
              </span>
            </td>
            <td class="token-ranking-table-cell token-ranking-table-value whitespace-nowrap px-4 py-3 text-right text-sm">{{ item.requests.toLocaleString() }}</td>
            <td class="token-ranking-table-cell token-ranking-table-value whitespace-nowrap px-4 py-3 text-right text-sm">{{ fmtTokens(item.input_tokens) }}</td>
            <td class="token-ranking-table-cell token-ranking-table-value whitespace-nowrap px-4 py-3 text-right text-sm">{{ fmtTokens(item.output_tokens) }}</td>
            <td class="token-ranking-table-cell token-ranking-table-value whitespace-nowrap px-4 py-3 text-right text-sm">{{ fmtTokens(item.cache_tokens) }}</td>
            <td class="token-ranking-table-cell token-ranking-table-value is-total whitespace-nowrap px-4 py-3 text-right text-sm">{{ fmtTokens(item.total_tokens) }}</td>
            <td class="token-ranking-table-cell token-ranking-table-value is-cost whitespace-nowrap px-4 py-3 text-right text-sm">${{ fmtCost(item.actual_cost) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useMediaQuery } from '@vueuse/core'
import { MOBILE_CONTENT_QUERY } from '@/utils/responsive'
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getUserBreakdown, type UserBreakdownParams } from '@/api/admin/dashboard'
import { formatCompactNumber, formatCostFixed } from '@/utils/format'
import type { UserBreakdownItem } from '@/types'
import Select from '@/components/common/Select.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{
  startDate: string
  endDate: string
  filters: Record<string, unknown>
  model?: string
}>()

defineEmits<{ (e: 'select-user', userId: number, email: string): void }>()

const { t } = useI18n()
const mobile = useMediaQuery(MOBILE_CONTENT_QUERY)

type SortKey = NonNullable<UserBreakdownParams['sort_by']>
const sortableColumns: { key: SortKey; label: string }[] = [
  { key: 'requests', label: 'admin.usage.tokenRanking.columns.requests' },
  { key: 'input_tokens', label: 'admin.usage.tokenRanking.columns.inputTokens' },
  { key: 'output_tokens', label: 'admin.usage.tokenRanking.columns.outputTokens' },
  { key: 'cache_tokens', label: 'admin.usage.tokenRanking.columns.cacheTokens' },
  { key: 'total_tokens', label: 'admin.usage.tokenRanking.columns.totalTokens' },
  { key: 'actual_cost', label: 'admin.usage.tokenRanking.columns.cost' },
]
const rankingMetricColumns = sortableColumns.filter(col => col.key !== 'actual_cost')

const limitOptions = [
  { value: 20, label: 'Top 20' },
  { value: 50, label: 'Top 50' },
  { value: 100, label: 'Top 100' },
  { value: 200, label: 'Top 200' },
]

// 前三名金/银/铜徽章
const RANK_BADGE_CLASSES = [
  'bg-amber-100 text-amber-700 dark:bg-amber-500/20 dark:text-amber-400',
  'bg-gray-200 text-gray-600 dark:bg-gray-500/20 dark:text-gray-300',
  'bg-orange-100 text-orange-700 dark:bg-orange-500/20 dark:text-orange-400',
]

const items = ref<UserBreakdownItem[]>([])
const loading = ref(false)
const sortBy = ref<SortKey>('total_tokens')
const limit = ref(50)
let reqSeq = 0

const fmtTokens = (v: number) => formatCompactNumber(v)
const fmtCost = (v: number) => formatCostFixed(v, 4)
const formatRankingValue = (item: UserBreakdownItem, key: SortKey) => {
  if (key === 'actual_cost') return `$${fmtCost(item.actual_cost)}`
  if (key === 'requests') return item.requests.toLocaleString()
  return fmtTokens(item[key])
}

const setSort = (key: SortKey) => {
  if (sortBy.value === key) return
  sortBy.value = key
  load()
}

const load = async () => {
  const seq = ++reqSeq
  loading.value = true
  try {
    const params: UserBreakdownParams = {
      ...props.filters,
      start_date: props.startDate,
      end_date: props.endDate,
      sort_by: sortBy.value,
      limit: limit.value,
    }
    if (props.model) params.model = props.model
    const res = await getUserBreakdown(params)
    if (seq !== reqSeq) return
    items.value = res.users || []
  } catch {
    if (seq !== reqSeq) return
    items.value = []
  } finally {
    if (seq === reqSeq) loading.value = false
  }
}

// Reload when the shared filters / date range / model change.
watch(
  () => [props.startDate, props.endDate, props.model, JSON.stringify(props.filters)],
  () => load(),
  { immediate: true }
)

defineExpose({ reload: load })
</script>

<style scoped>
.token-ranking-table {
  border-collapse: separate;
  border-spacing: 0;
}

.ranking-podium {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
  padding: 14px 16px 12px;
  border-bottom: 1px solid var(--atelier-border-subtle);
  background: color-mix(in srgb, var(--atelier-subtle) 38%, transparent);
}

.ranking-podium-card {
  position: relative;
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
  min-width: 0;
  min-height: 76px;
  padding: 12px;
  overflow: hidden;
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-card);
  background: var(--atelier-surface);
  color: var(--atelier-ink);
  text-align: left;
  box-shadow: var(--atelier-shadow-xs);
  transition: border-color var(--motion-fast) ease, background-color var(--motion-fast) ease, transform var(--motion-fast) ease;
}

.ranking-podium-card::after {
  content: '';
  position: absolute;
  inset: 0 0 auto;
  height: 3px;
  background: var(--ranking-medal, var(--atelier-accent));
}

.ranking-podium-card:hover {
  border-color: var(--atelier-accent);
  background: var(--atelier-header-band);
  transform: translateY(-1px);
}

.ranking-podium-card:focus-visible {
  outline: 2px solid var(--atelier-focus);
  outline-offset: 2px;
}

.ranking-podium-card--1 { --ranking-medal: #d97706; }
.ranking-podium-card--2 { --ranking-medal: #64748b; }
.ranking-podium-card--3 { --ranking-medal: #b45309; }

.ranking-podium-medal {
  display: grid;
  width: 34px;
  height: 34px;
  place-items: center;
  border-radius: 10px;
  background: color-mix(in srgb, var(--ranking-medal) 15%, var(--atelier-surface));
  color: var(--ranking-medal);
}

.ranking-podium-medal strong {
  margin-top: -7px;
  font-size: 0.6875rem;
  line-height: 1;
}

.ranking-podium-copy,
.ranking-podium-user {
  min-width: 0;
}

.ranking-podium-copy { display: grid; gap: 2px; }
.ranking-podium-place {
  color: var(--atelier-ink-muted);
  font-size: 0.6875rem;
  font-weight: 650;
}
.ranking-podium-user {
  overflow: hidden;
  color: var(--atelier-ink);
  font-size: 0.8125rem;
  font-weight: 650;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ranking-podium-total {
  color: var(--atelier-accent-text);
  font-family: var(--font-mono);
  font-size: 0.75rem;
  font-weight: 650;
  font-variant-numeric: tabular-nums;
}
.ranking-podium-total em {
  color: var(--atelier-ink-muted);
  font-family: var(--font-sans);
  font-size: 0.6875rem;
  font-style: normal;
  font-weight: 500;
}
.ranking-podium-cost {
  align-self: end;
  color: var(--atelier-ink-secondary);
  font-family: var(--font-mono);
  font-size: 0.75rem;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.token-ranking-table-head {
  background: color-mix(in srgb, var(--atelier-subtle) 72%, transparent);
}

.token-ranking-table-heading {
  border-bottom: 1px solid var(--atelier-border);
  color: var(--atelier-ink-muted);
  font-size: 0.6875rem;
  font-weight: 650;
  letter-spacing: 0.045em;
  line-height: 1.35;
  text-transform: uppercase;
}

.token-ranking-sort-button {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: 0.3rem;
  min-height: 1.75rem;
  width: 100%;
  color: inherit;
  font: inherit;
  text-align: right;
}

.token-ranking-sort-button:focus-visible,
.token-ranking-table-row:focus-visible,
.token-ranking-user:focus-visible {
  outline: 2px solid var(--atelier-focus);
  outline-offset: -2px;
}

.token-ranking-table-heading:hover,
.token-ranking-table-heading.is-sorted {
  color: var(--atelier-accent-text);
}

.token-ranking-table-body {
  background: var(--atelier-surface);
}

.token-ranking-table-row {
  background: var(--atelier-surface);
}

.token-ranking-table-row:hover {
  background: var(--atelier-accent-soft);
}

.token-ranking-table-row:focus-visible {
  position: relative;
  z-index: 1;
  background: var(--atelier-accent-soft);
}

.token-ranking-table-cell {
  border-bottom: 1px solid var(--atelier-border-subtle);
  color: var(--atelier-ink);
}

.token-ranking-table-row:last-child .token-ranking-table-cell { border-bottom: 0; }
.token-ranking-table-value { color: var(--atelier-ink-secondary); }
.token-ranking-table-value.is-total { color: var(--atelier-ink); font-weight: 650; }
.token-ranking-table-value.is-cost { color: var(--atelier-accent-text); font-weight: 650; }
.token-ranking-table-muted { color: var(--atelier-ink-muted); }

.token-ranking-record {
  position: relative;
  overflow: hidden;
  padding: 0;
}

.token-ranking-record[data-rank-tier="1"] { border-color: color-mix(in srgb, #d99a21 46%, var(--atelier-border)); }
.token-ranking-record[data-rank-tier="2"] { border-color: color-mix(in srgb, #9b9b9b 42%, var(--atelier-border)); }
.token-ranking-record[data-rank-tier="3"] { border-color: color-mix(in srgb, #c97832 42%, var(--atelier-border)); }

.token-ranking-record-head {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
  padding: 14px;
  background: linear-gradient(135deg, var(--atelier-accent-soft), transparent 68%);
}

.token-ranking-rank {
  display: inline-grid;
  width: 30px;
  height: 30px;
  flex: none;
  place-items: center;
  border-radius: 999px;
  font-size: 0.8125rem;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.token-ranking-rank-default {
  border: 1px solid var(--atelier-border-strong);
  color: var(--atelier-ink-muted);
}

.token-ranking-field-label,
.token-ranking-spend > span,
.token-ranking-metric > span {
  display: block;
  color: var(--atelier-ink-muted);
  font-size: 0.6875rem;
  font-weight: 600;
  line-height: 1.35;
}

.token-ranking-user {
  display: flex;
  min-width: 0;
  max-width: 100%;
  align-items: baseline;
  gap: 6px;
  margin-top: 3px;
  color: var(--atelier-accent-text);
  font-size: 0.875rem;
  font-weight: 650;
  line-height: 1.4;
  text-align: left;
}

.token-ranking-user:hover { text-decoration: underline; }
.token-ranking-user > .break-words {
  min-width: 0;
  overflow-wrap: anywhere;
  word-break: break-word;
}
.token-ranking-user-id {
  flex: none;
  color: var(--atelier-ink-muted);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: 400;
}

.token-ranking-spend {
  min-width: 4.75rem;
  text-align: right;
}

.token-ranking-spend strong {
  display: block;
  margin-top: 3px;
  color: var(--atelier-accent-text);
  font-family: var(--font-mono);
  font-size: 0.9375rem;
  font-variant-numeric: tabular-nums;
}

.token-ranking-metrics {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px 12px;
  padding: 11px 14px 14px;
  border-top: 1px solid var(--atelier-border-subtle);
}

.token-ranking-metric strong {
  display: block;
  margin-top: 3px;
  color: var(--atelier-ink);
  font-family: var(--font-mono);
  font-size: 0.8125rem;
  font-variant-numeric: tabular-nums;
}

@media (max-width: 360px) {
  .token-ranking-record-head { gap: 9px; }
  .token-ranking-metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@media (max-width: 900px) and (min-width: 641px) {
  .ranking-podium-card { grid-template-columns: auto minmax(0, 1fr); }
  .ranking-podium-cost { grid-column: 2; align-self: auto; }
}
</style>
