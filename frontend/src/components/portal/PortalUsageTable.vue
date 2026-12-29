<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '@vueuse/core'
import { MOBILE_CONTENT_QUERY } from '@/utils/responsive'
import type { UsageLog } from '@/types'
import Icon from '@/components/icons/Icon.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import UsageTimingTooltip from '@/components/usage/UsageTimingTooltip.vue'
import PortalUsageEffort from './PortalUsageEffort.vue'
import PortalUsageTokens from '@/components/portal/PortalUsageTokens.vue'
import { firstTokenSeverity, durationSeverity, type LatencySeverity } from '@/utils/latencyHealth'
import {
  portalUsageColumns, type PortalUsageColumnKey, usageBillingLabel, usageColumnLabel,
  formatUsageMoney, formatUsageDuration, formatUsageRate, usageRowRequestLabel,
} from '@/utils/portalUsage'
const props = defineProps<{ rows: UsageLog[]; columns: PortalUsageColumnKey[]; sortBy: string; sortOrder: 'asc' | 'desc' }>()
const { locale, t } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const copy = (cn: string, en: string) => zh.value ? cn : en
const emit = defineEmits<{ sort: [key: string]; detail: [row: UsageLog] }>()
const mobile = useMediaQuery(MOBILE_CONTENT_QUERY)
const visible = computed(() => portalUsageColumns.filter(column => props.columns.includes(column.key)))
const primaryKeys = new Set(['created_at', 'type', 'model', 'tokens', 'cost', 'latency'])
const extras = computed(() => visible.value.filter(column => !primaryKeys.has(column.key)))
const sortableVisible = computed(() => visible.value.filter(column => 'sortable' in column && column.sortable))
function shown(key: string) { return props.columns.includes(key as PortalUsageColumnKey) }
function date(value: string) { const parsed = new Date(value); return Number.isNaN(parsed.getTime()) ? '—' : parsed.toLocaleDateString(locale.value) }
function time(value: string) { const parsed = new Date(value); return Number.isNaN(parsed.getTime()) ? '' : parsed.toLocaleTimeString(locale.value, { hour12: false }) }
const latencyColors: Record<LatencySeverity, string> = { good: 'rgb(var(--text-ok))', warn: 'rgb(var(--text-warn))', slow: 'rgb(var(--text-warn))', critical: 'rgb(var(--text-err))' }
function latencyColor(ms: number | null | undefined, first = false) {
  return ms == null || !Number.isFinite(ms) || ms < 0 ? 'rgb(var(--ink-3))' : latencyColors[first ? firstTokenSeverity(ms) : durationSeverity(ms)]
}
</script>

<template>
  <div v-if="mobile" class="usage-cards">
    <div v-if="sortableVisible.length" class="usage-card-sort">
      <button v-for="column in sortableVisible" :key="column.key" type="button" class="usage-sort" :class="{ 'is-active': sortBy === column.key }" :aria-pressed="sortBy === column.key" @click="emit('sort', column.key)">
        {{ usageColumnLabel(column.key, !zh) }} <Icon :name="sortBy === column.key ? sortOrder === 'asc' ? 'arrowUp' : 'arrowDown' : 'sort'" size="xs" aria-hidden="true" />
      </button>
    </div>
    <p v-if="!rows.length" class="usage-empty">{{ copy('暂无用量记录', 'No usage records') }}</p>
    <article v-for="row in rows" :key="row.id" class="usage-card">
      <header v-if="shown('model') || shown('type')" class="usage-card-head">
        <span v-if="shown('model')" class="usage-model-name">
          <ModelIcon :model="row.model" size="20px" aria-hidden="true" />
          <code class="usage-model-text">{{ row.model }}</code>
        </span>
        <span v-if="shown('type')" class="usage-badge" :class="`usage-request-${row.request_type || (row.stream ? 'stream' : 'sync')}`">
          <Icon :name="row.stream ? 'bolt' : 'arrowsUpDown'" size="xs" aria-hidden="true" />{{ usageRowRequestLabel(row, !zh) }}
        </span>
      </header>
      <small v-if="shown('model') && row.service_tier">{{ row.service_tier }}</small>
      <small v-if="shown('type') && row.native_compaction_v2">{{ copy('原生压缩', 'Native compaction') }}</small>
      <div v-if="shown('created_at')" class="usage-card-time">
        <time :datetime="row.created_at">{{ date(row.created_at) }} {{ time(row.created_at) }}</time>
        <button type="button" class="usage-detail-link" @click="emit('detail', row)">{{ copy('详情', 'Details') }}<Icon name="chevronRight" size="xs" aria-hidden="true" /></button>
      </div>
      <PortalUsageTokens v-if="shown('tokens')" :row="row" :show-rate="!shown('latency')" @detail="emit('detail', $event)" />
      <div v-if="shown('cost')" class="usage-card-cost">
        <span>{{ copy('扣费', 'Billed') }}</span>
        <strong class="usage-actual-cost">{{ formatUsageMoney(row.actual_cost) }}</strong>
        <small class="usage-standard-cost">{{ copy('标准', 'Standard') }} {{ formatUsageMoney(row.total_cost) }}</small>
        <small v-if="row.billing_type === 1">{{ copy('订阅额度', 'Subscription quota') }}</small>
        <small v-if="row.long_context_billing_applied">{{ copy('长上下文计费', 'Long-context pricing') }}</small>
      </div>
      <UsageTimingTooltip v-if="shown('latency')" v-slot="{ firstLabel, firstMs, averageRate, stageRate }" :row="row">
        <span class="usage-card-latency" :style="{ '--latency-color': latencyColor(firstMs ?? row.duration_ms, firstMs != null) }">
          <span v-if="firstMs != null"><span class="underline decoration-dotted underline-offset-4">{{ firstLabel }}</span> <b :style="{ color: latencyColor(firstMs, true) }">{{ formatUsageDuration(firstMs) }}</b></span>
          <span><span :class="{ 'underline decoration-dotted underline-offset-4': firstMs == null }">{{ copy('总耗时', 'Duration') }}</span> <b :style="{ color: latencyColor(row.duration_ms) }">{{ formatUsageDuration(row.duration_ms) }}</b></span>
          <span v-if="averageRate != null" :title="t('usage.outputTpsHint')">{{ t('usage.outputTps') }} <b>{{ formatUsageRate(averageRate) }}</b></span>
          <span v-if="stageRate != null" :title="t('usage.outputTpsFormula')">{{ t('usage.outputTpsShort') }} <b class="usage-output-rate">{{ formatUsageRate(stageRate) }}</b></span>
        </span>
      </UsageTimingTooltip>
      <details v-if="extras.length" class="usage-card-more" :open="extras.length <= 2">
        <summary>
          <span>{{ copy('更多字段', 'More fields') }}</span>
          <span class="usage-card-more-count">{{ extras.length }}</span>
          <Icon name="chevronDown" size="xs" aria-hidden="true" />
        </summary>
        <dl class="usage-card-extra">
          <div v-for="column in extras" :key="column.key">
            <dt>{{ usageColumnLabel(column.key, !zh) }}</dt>
            <dd :class="{ 'usage-key-name': column.key === 'api_key' }">
              <template v-if="column.key === 'api_key'">{{ row.api_key?.name || `#${row.api_key_id}` }}</template>
              <template v-else-if="column.key === 'group'">{{ row.group?.name || (row.group_id ? `#${row.group_id}` : '—') }}</template>
              <template v-else-if="column.key === 'endpoint'">{{ row.inbound_endpoint || '—' }}</template>
              <template v-else-if="column.key === 'ip_address'">{{ row.ip_address || '—' }}</template>
              <PortalUsageEffort v-else-if="column.key === 'reasoning_effort'" :effort="row.reasoning_effort" />
              <template v-else-if="column.key === 'billing_mode'">{{ usageBillingLabel(row, !zh) }} · {{ row.billing_type === 1 ? copy('订阅', 'Subscription') : copy('余额', 'Balance') }}</template>
              <template v-else-if="column.key === 'user_agent'">{{ row.user_agent || '—' }}</template>
            </dd>
          </div>
        </dl>
      </details>
    </article>
  </div>
  <div v-else class="usage-table-wrap min-w-0 max-w-full overflow-x-auto">
    <table class="desk-table usage-table">
      <thead>
        <tr>
          <th v-for="column in visible" :key="column.key" scope="col"
            :class="`usage-${column.key}`"
            :aria-sort="'sortable' in column && column.sortable ? (sortBy === column.key ? sortOrder === 'asc' ? 'ascending' : 'descending' : 'none') : undefined">
            <button v-if="'sortable' in column && column.sortable" type="button" class="usage-sort" :class="{ 'is-active': sortBy === column.key }" :aria-pressed="sortBy === column.key" @click="emit('sort', column.key)">
              {{ usageColumnLabel(column.key, !zh) }} <Icon :name="sortBy === column.key ? sortOrder === 'asc' ? 'arrowUp' : 'arrowDown' : 'sort'" size="xs" aria-hidden="true" />
            </button>
            <template v-else>{{ usageColumnLabel(column.key, !zh) }}</template>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-if="!rows.length">
          <td :colspan="visible.length" class="usage-empty">{{ copy('暂无用量记录', 'No usage records') }}</td>
        </tr>
        <tr v-for="row in rows" :key="row.id" class="usage-record-row">
          <td v-for="column in visible" :key="column.key" :class="`usage-${column.key}`">
            <template v-if="column.key === 'created_at'">
              <time :datetime="row.created_at">{{ date(row.created_at) }}<small>{{ time(row.created_at) }}</small></time>
              <button type="button" class="usage-detail-link" @click="emit('detail', row)">{{ copy('详情', 'Details') }}<Icon name="chevronRight" size="xs" aria-hidden="true" /></button>
            </template>
            <template v-else-if="column.key === 'type'">
              <span class="usage-badge" :class="`usage-request-${row.request_type || (row.stream ? 'stream' : 'sync')}`">
                <Icon :name="row.stream ? 'bolt' : 'arrowsUpDown'" size="xs" aria-hidden="true" />{{ usageRowRequestLabel(row, !zh) }}
              </span>
              <small v-if="row.native_compaction_v2">{{ copy('原生压缩', 'Native compaction') }}</small>
            </template>
            <template v-else-if="column.key === 'model'">
              <span class="usage-model-name">
                <ModelIcon :model="row.model" size="20px" aria-hidden="true" />
                <code class="usage-model-text">{{ row.model }}</code>
              </span>
              <small v-if="row.service_tier">{{ row.service_tier }}</small>
            </template>
            <PortalUsageTokens v-else-if="column.key === 'tokens'" :row="row" :show-rate="!shown('latency')" @detail="emit('detail', $event)" />
            <template v-else-if="column.key === 'cost'">
              <strong class="usage-actual-cost">{{ formatUsageMoney(row.actual_cost) }}</strong>
              <small class="usage-standard-cost">{{ copy('标准', 'Standard') }} {{ formatUsageMoney(row.total_cost) }}</small>
              <small v-if="row.billing_type === 1">{{ copy('订阅额度', 'Subscription quota') }}</small>
              <small v-if="row.long_context_billing_applied">{{ copy('长上下文计费', 'Long-context pricing') }}</small>
            </template>
            <UsageTimingTooltip v-else-if="column.key === 'latency'" v-slot="{ firstLabel, firstMs, averageRate, stageRate }" :row="row">
              <span class="usage-latency-values" :style="{ '--latency-color': latencyColor(firstMs ?? row.duration_ms, firstMs != null) }">
                <template v-if="firstMs != null">
                  <span class="underline decoration-dotted underline-offset-4">{{ firstLabel }}</span>
                  <b :style="{ color: latencyColor(firstMs, true) }">{{ formatUsageDuration(firstMs) }}</b>
                </template>
                <span :class="{ 'underline decoration-dotted underline-offset-4': firstMs == null }">{{ copy('总耗时', 'Duration') }}</span>
                <b :style="{ color: latencyColor(row.duration_ms) }">{{ formatUsageDuration(row.duration_ms) }}</b>
                <template v-if="averageRate != null">
                  <span :title="t('usage.outputTpsHint')">{{ t('usage.outputTps') }}</span>
                  <b>{{ formatUsageRate(averageRate) }}</b>
                </template>
                <template v-if="stageRate != null">
                  <span :title="t('usage.outputTpsFormula')">{{ t('usage.outputTpsShort') }}</span>
                  <b class="usage-output-rate">{{ formatUsageRate(stageRate) }}</b>
                </template>
              </span>
            </UsageTimingTooltip>
            <span v-else-if="column.key === 'api_key'" class="usage-key-name">{{ row.api_key?.name || `#${row.api_key_id}` }}</span>
            <span v-else-if="column.key === 'group'" class="usage-group-tag">{{ row.group?.name || (row.group_id ? `#${row.group_id}` : '—') }}</span>
            <code v-else-if="column.key === 'endpoint'" class="usage-long-text" :title="row.inbound_endpoint || ''">{{ row.inbound_endpoint || '—' }}</code>
            <template v-else-if="column.key === 'ip_address'">{{ row.ip_address || '—' }}</template>
            <PortalUsageEffort v-else-if="column.key === 'reasoning_effort'" :effort="row.reasoning_effort" />
            <template v-else-if="column.key === 'billing_mode'">
              <span class="usage-badge">{{ usageBillingLabel(row, !zh) }}</span>
              <small>{{ row.billing_type === 1 ? copy('订阅', 'Subscription') : copy('余额', 'Balance') }}</small>
            </template>
            <span v-else-if="column.key === 'user_agent'" class="usage-long-text" :title="row.user_agent || ''">{{ row.user_agent || '—' }}</span>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<style scoped>
.usage-table-wrap { overscroll-behavior-inline: contain; }
.usage-table { width: max-content; min-width: 100%; white-space: nowrap; }
.usage-table th { font-size: 12px; font-weight: 500; text-align: left; }
.usage-table td { padding: 12px; vertical-align: middle; font-size: 14px; }
.usage-table, .usage-cards { font-variant-numeric: tabular-nums; }
button:focus-visible { outline: 2px solid var(--atelier-focus); outline-offset: 2px; }
.usage-record-row + .usage-record-row { border-top: 1px solid var(--atelier-border); }
.usage-record-row:hover, .usage-record-row:focus-within { background: var(--atelier-hover); }
.usage-key-name, .usage-group-tag { display: block; max-width: 12rem; white-space: normal; overflow-wrap: anywhere; font-size: 14px; }
.usage-sort { display: inline-flex; align-items: center; gap: 4px; min-height: 32px; padding: 4px 8px; border: 1px solid transparent; border-radius: 8px; background: none; font: inherit; color: inherit; cursor: pointer; }
.usage-sort:hover { color: var(--atelier-ink); }
.usage-sort.is-active { border-color: var(--atelier-border); background: var(--atelier-accent-soft); color: var(--atelier-accent-text); font-weight: 600; }
.usage-sort:focus-visible, .usage-detail-link:focus-visible { outline: 2px solid var(--atelier-focus); outline-offset: 2px; }
.usage-sort > svg { color: var(--atelier-ink-secondary); }
.usage-table small, .usage-card small { display: block; font-size: 12px; color: var(--atelier-ink-secondary); margin-top: 4px; line-height: 1.45; }
.usage-detail-link { display: inline-flex; align-items: center; gap: 2px; margin-top: 4px; color: var(--atelier-info); font-size: 12px; font-weight: 500; cursor: pointer; }
.usage-detail-link:hover { text-decoration: underline; text-underline-offset: 3px; }
.usage-badge { display: inline-flex; align-items: center; gap: 4px; font-size: 12px; color: var(--atelier-ink-secondary); }
.usage-model-text { display: block; max-width: 16rem; white-space: normal; overflow-wrap: anywhere; font-family: var(--font-mono); font-size: 14px; font-weight: 500; }
.usage-model-name { display: flex; align-items: flex-start; gap: 8px; }
.usage-model-name :deep(svg), .usage-model-name :deep(.model-icon-fallback) { flex-shrink: 0; }
.usage-actual-cost { font: 600 14px/1.5 var(--font-mono); color: var(--atelier-ok); }
.usage-table .usage-cost, .usage-table .usage-created_at, .usage-card-time { font-variant-numeric: tabular-nums; }
.usage-table .usage-cost { text-align: right; }
.usage-table .usage-standard-cost, .usage-card .usage-standard-cost { color: var(--atelier-ink-secondary); font-variant-numeric: tabular-nums; }
.usage-latency-values { display: grid; grid-template-columns: max-content max-content; gap: 4px 8px; font-size: 12px; }
.usage-latency-values span { color: var(--atelier-ink-secondary); }
.usage-latency-values b { text-align: right; font-weight: 600; font-variant-numeric: tabular-nums; }
.usage-long-text { display: block; max-width: 220px; overflow: hidden; text-overflow: ellipsis; font-family: var(--font-mono); font-size: 12px; }
.usage-empty { height: 170px; text-align: center; color: var(--atelier-ink-secondary); }
.usage-cards { display:grid; gap:12px; padding:12px; }
.usage-card-sort { display:flex; flex-wrap:wrap; gap:8px 16px; }
.usage-card {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
  padding: 14px;
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-card);
  background: var(--atelier-surface);
  box-shadow: inset 0 1px 0 var(--atelier-surface-highlight), var(--atelier-shadow-xs);
}
.usage-card-head { display:flex; flex-wrap:wrap; align-items:flex-start; justify-content:space-between; gap:8px 12px; }
.usage-card-head { padding-bottom: 10px; border-bottom: 1px solid var(--atelier-border-subtle); }
.usage-card .usage-model-name { min-width:0; flex:1 1 auto; }
.usage-card .usage-model-text { min-width:0; max-width:none; }
.usage-card-time { display:flex; align-items:center; justify-content:space-between; gap:12px; color:var(--atelier-ink-secondary); font-size:12px; font-variant-numeric:tabular-nums; }
.usage-card-time .usage-detail-link { margin-top:0; }
.usage-card-cost { display:flex; flex-wrap:wrap; align-items:baseline; gap:4px 8px; font-size:13px; }
.usage-card-cost .usage-actual-cost { font-size:16px; }
.usage-card-latency { display:flex; flex-wrap:wrap; gap:8px 14px; font-size:12px; }
.usage-card-latency > span { display:grid; gap:2px; }
.usage-card-latency > span > b { display:block; }
.usage-card-latency span { color:var(--atelier-ink-secondary); }
.usage-card-latency b { color:var(--atelier-ink); font-weight:600; font-variant-numeric:tabular-nums; }
.usage-card-more { border-top:1px solid var(--atelier-border); }
.usage-card-more summary { display:flex; min-height:36px; align-items:center; gap:6px; cursor:pointer; color:var(--atelier-ink-secondary); font-size:12px; font-weight:550; list-style:none; }
.usage-card-more summary::-webkit-details-marker { display:none; }
.usage-card-more summary:focus-visible { outline:2px solid var(--atelier-focus); outline-offset:2px; }
.usage-card-more summary svg { margin-inline-start:auto; transition:transform var(--motion-fast); }
.usage-card-more[open] summary svg { transform:rotate(180deg); }
.usage-card-more-count { min-width:18px; padding:1px 5px; border-radius:999px; background:var(--atelier-subtle); color:var(--atelier-ink-muted); font-size:11px; line-height:1.35; text-align:center; }
.usage-card-extra { display:grid; gap:8px; margin:0; padding-top:12px; border-top:1px solid var(--atelier-border); }
.usage-card-more .usage-card-extra { padding-top:0; padding-bottom:12px; border-top:0; }
.usage-card-extra div { display:grid; grid-template-columns:72px minmax(0,1fr); gap:8px; }
.usage-card-extra dt { color:var(--atelier-ink-secondary); font-size:12px; }
.usage-card-extra dd { margin:0; overflow-wrap:anywhere; font-size:13px; }
.usage-card-extra .usage-key-name { max-width: none; font-size: 0.875rem; }
.usage-cards .usage-empty { display:grid; place-items:center; margin:0;  }
.usage-latency-values, .usage-card-latency {
  border-inline-start: 3px solid var(--latency-color);
  padding-inline-start: 10px;
}
.usage-key-name { font-weight: 500; }
.usage-group-tag { color: var(--atelier-info); font-size: 13px; }
.usage-badge { padding: 3px 7px; border-radius: 5px; background: var(--atelier-subtle); }
.usage-request-stream, .usage-request-ws_v2 { color: var(--atelier-info); background: var(--atelier-info-bg); }
.usage-card .usage-detail-link { min-height: 32px; margin: -6px 0; }
@media (prefers-reduced-motion: reduce) { .usage-card-more summary svg { transition: none; } }
</style>
