<script setup lang="ts">
import Icon from '@/components/icons/Icon.vue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '@vueuse/core'
import { MOBILE_CONTENT_QUERY } from '@/utils/responsive'
import type { UserErrorRequest } from '@/types'
import { portalErrorColumns, type PortalErrorColumnKey, usageErrorRequestLabel, usageColumnLabel } from '@/utils/portalUsage'
import { formatErrorCategoryLabel, formatErrorMessageForStatus, formatErrorStatusLabel, isClientDisconnectedStatus } from '@/utils/errorBadges'
const props = defineProps<{ rows: UserErrorRequest[]; columns: PortalErrorColumnKey[]; sortBy: string; sortOrder: 'asc' | 'desc' }>()
const { locale, t } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const copy = (cn: string, en: string) => zh.value ? cn : en
const emit = defineEmits<{ sort: [key: string]; detail: [row: UserErrorRequest] }>()
const mobile = useMediaQuery(MOBILE_CONTENT_QUERY)
const visible = computed(() => portalErrorColumns.filter(column => props.columns.includes(column.key)))
const primaryKeys = new Set(['created_at', 'type', 'model', 'status_code', 'category', 'message'])
const extras = computed(() => visible.value.filter(column => !primaryKeys.has(column.key)))
const sortableVisible = computed(() => visible.value.filter(column => 'sortable' in column && column.sortable))
function shown(key: string) { return props.columns.includes(key as PortalErrorColumnKey) }
function date(value: string) { const parsed = new Date(value); return Number.isNaN(parsed.getTime()) ? '—' : parsed.toLocaleString(locale.value, { hour12: false }) }
const categories = computed<Record<string, string>>(() => zh.value ? { auth: '认证', rate_limit: '速率限制', quota: '额度', invalid_request: '请求参数', service_unavailable: '服务不可用', upstream: '上游', internal: '内部错误', cyber: '安全策略', client_disconnected: '用户侧断开' } : { auth: 'Authentication', rate_limit: 'Rate limit', quota: 'Quota', invalid_request: 'Invalid request', service_unavailable: 'Service unavailable', upstream: 'Upstream', internal: 'Internal', cyber: 'Security policy', client_disconnected: 'Client disconnected' })
function categoryName(row: UserErrorRequest) {
  if (isClientDisconnectedStatus(row.status_code)) return formatErrorCategoryLabel(row.status_code, row.category, t)
  return categories.value[row.category] || row.category || '—'
}
function statusLabel(row: UserErrorRequest) { return formatErrorStatusLabel(row.status_code, t) }
function messageText(row: UserErrorRequest) { return formatErrorMessageForStatus(row.status_code, row.message, t) }
</script>

<template>
  <div v-if="mobile" class="error-cards">
    <div v-if="sortableVisible.length" class="error-card-sort">
      <button v-for="column in sortableVisible" :key="column.key" type="button" class="error-sort" :class="{ 'is-active': sortBy === column.key }" :aria-pressed="sortBy === column.key" :aria-label="`${usageColumnLabel(column.key, !zh)} ${copy('排序', 'Sort')}`" @click="emit('sort', column.key)">
        {{ usageColumnLabel(column.key, !zh) }} <Icon :name="sortBy === column.key ? sortOrder === 'asc' ? 'arrowUp' : 'arrowDown' : 'sort'" size="xs" aria-hidden="true" />
      </button>
    </div>
    <p v-if="!rows.length" class="error-empty">{{ copy('暂无错误请求', 'No error requests') }}</p>
    <article v-for="row in rows" :key="row.id" class="error-card">
      <header class="error-card-head">
        <span v-if="shown('status_code')" class="error-status"><Icon name="exclamationTriangle" size="sm" class="shrink-0" aria-hidden="true" />{{ statusLabel(row) }}</span>
        <span v-if="shown('category')">{{ categoryName(row) }}</span>
        <button v-if="shown('created_at')" type="button" class="error-detail" @click="emit('detail', row)">{{ copy('详情', 'Details') }}</button>
      </header>
      <time v-if="shown('created_at')" class="error-card-time">{{ date(row.created_at) }}</time>
      <p v-if="shown('model')" class="error-card-model">{{ row.model || '—' }}</p>
      <p v-if="shown('type')" class="error-card-type">{{ usageErrorRequestLabel(row, !zh) }}</p>
      <p v-if="shown('message')" class="error-message">{{ messageText(row) }}</p>
      <dl v-if="extras.length" class="error-card-extra">
        <div v-for="column in extras" :key="column.key">
          <dt>{{ usageColumnLabel(column.key, !zh) }}</dt>
          <dd>
            <template v-if="column.key === 'key_name'">{{ row.key_name || '—' }}<small v-if="row.key_deleted">{{ copy('已删除', 'Deleted') }}</small></template>
            <template v-else-if="column.key === 'endpoint'">{{ row.inbound_endpoint || '—' }}</template>
            <template v-else-if="column.key === 'client_ip'">{{ row.client_ip || '—' }}</template>
            <template v-else-if="column.key === 'group_name'">{{ row.group_name || '—' }}</template>
            <template v-else-if="column.key === 'platform'">{{ row.platform || '—' }}</template>
            <template v-else-if="column.key === 'user_agent'">{{ row.user_agent || '—' }}</template>
          </dd>
        </div>
      </dl>
    </article>
  </div>
  <div v-else class="min-w-0 overflow-x-auto error-table-wrap"><table class="desk-table error-table"><thead><tr><th v-for="column in visible" :key="column.key" :aria-sort="'sortable' in column && column.sortable ? (sortBy === column.key ? sortOrder === 'asc' ? 'ascending' : 'descending' : 'none') : undefined"><button v-if="'sortable' in column && column.sortable" type="button" class="error-sort" :class="{ 'is-active': sortBy === column.key }" :aria-pressed="sortBy === column.key" :aria-label="`${usageColumnLabel(column.key, !zh)} ${copy('排序', 'Sort')}`" @click="emit('sort', column.key)">{{ usageColumnLabel(column.key, !zh) }} <Icon :name="sortBy === column.key ? sortOrder === 'asc' ? 'arrowUp' : 'arrowDown' : 'sort'" size="xs" aria-hidden="true" /></button><template v-else>{{ usageColumnLabel(column.key, !zh) }}</template></th></tr></thead><tbody><tr v-if="!rows.length"><td :colspan="visible.length" class="error-empty">{{ copy('暂无错误请求', 'No error requests') }}</td></tr><tr v-for="row in rows" :key="row.id"><td v-for="column in visible" :key="column.key">
    <template v-if="column.key === 'created_at'"><time>{{ date(row.created_at) }}</time><button type="button" class="error-detail" @click="emit('detail', row)">{{ copy('详情', 'Details') }}</button></template>
    <template v-else-if="column.key === 'type'">{{ usageErrorRequestLabel(row, !zh) }}</template>
    <template v-else-if="column.key === 'model'"><span class="error-wrap">{{ row.model || '—' }}</span></template>
    <template v-else-if="column.key === 'status_code'"><span class="error-status"><Icon name="exclamationTriangle" size="sm" class="shrink-0" aria-hidden="true" />{{ statusLabel(row) }}</span></template>
    <template v-else-if="column.key === 'category'">{{ categoryName(row) }}</template>
    <template v-else-if="column.key === 'message'"><span class="error-message" :title="messageText(row)">{{ messageText(row) }}</span></template>
    <template v-else-if="column.key === 'key_name'">{{ row.key_name || '—' }}<small v-if="row.key_deleted">{{ copy('已删除', 'Deleted') }}</small></template>
    <template v-else-if="column.key === 'endpoint'"><span class="error-wrap">{{ row.inbound_endpoint || '—' }}</span></template>
    <template v-else-if="column.key === 'client_ip'">{{ row.client_ip || '—' }}</template>
    <template v-else-if="column.key === 'group_name'">{{ row.group_name || '—' }}</template>
    <template v-else-if="column.key === 'platform'">{{ row.platform || '—' }}</template>
    <template v-else-if="column.key === 'user_agent'"><span class="error-message" :title="row.user_agent">{{ row.user_agent || '—' }}</span></template>
  </td></tr></tbody></table></div>
</template>

<style scoped>
button:focus-visible { outline: 2px solid var(--atelier-focus); outline-offset: 2px; }
.error-table, .error-cards { font-variant-numeric: tabular-nums; }
.error-table { width:max-content; min-width:100%; white-space: nowrap; font-size: 14px; }
.error-table th { font-size: 12px; font-weight: 500; }
.error-table td { padding: 12px; }
.error-sort { display: inline-flex; align-items: center; gap: 8px; min-height: 32px; padding: 4px 8px; border: 1px solid transparent; border-radius: 8px; background: transparent; font: inherit; }
.error-sort.is-active { border-color: var(--atelier-border); background: var(--atelier-accent-soft); color: var(--atelier-accent-text); font-weight: 600; }
.error-sort > svg { color: var(--atelier-ink-secondary); }
.error-detail, .error-table small { display: block; font-size: 13px; color: var(--atelier-ink-secondary); margin-top: 8px; }
.error-detail { text-decoration: underline; }
.error-status { display: inline-flex; align-items: center; gap: 5px; padding: 3px 7px; border: 1px solid color-mix(in srgb, var(--atelier-err) 24%, transparent); border-radius: 5px; color: var(--atelier-err); background: var(--atelier-err-bg); font: 600 14px/1.5 var(--font-mono); }
.error-message { display: -webkit-box; max-width: 260px; min-width: 180px; white-space: normal; overflow: hidden; -webkit-box-orient: vertical; -webkit-line-clamp: 2; overflow-wrap: break-word; }
.error-wrap { display: block; max-width: 220px; min-width: 140px; white-space: normal; overflow-wrap: break-word; }
.error-empty { height: 170px; text-align: center; color: var(--atelier-ink-secondary); }
.error-cards { display:grid; gap:12px; padding:12px; }
.error-card-sort { display:flex; flex-wrap:wrap; gap:8px 16px; }
.error-card {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
  padding: 14px;
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-card);
  background: var(--atelier-surface);
  box-shadow: inset 0 1px 0 var(--atelier-surface-highlight), var(--atelier-shadow-xs);
}
.error-card-head { display:flex; flex-wrap:wrap; overflow-wrap:anywhere; align-items:center; gap:8px; }
.error-card-head .error-detail { margin-top:0; margin-left:auto; }
.error-card-time { color:var(--atelier-ink-secondary); font-size:13px; }
.error-card-model { margin:0; font-weight:600; overflow-wrap:anywhere; }
.error-card-type { margin:0; color:var(--atelier-ink-secondary); font-size:13px; }
.error-card .error-message { font-size:14px; overflow-wrap:anywhere; max-width:none; min-width:0; margin:0; }
.error-card-extra { display:grid; gap:8px; margin:0; }
.error-card-extra div { display:grid; grid-template-columns:72px minmax(0,1fr); gap:8px; }
.error-card-extra dt { color:var(--atelier-ink-secondary); font-size:13px; }
.error-card-extra dd { margin:0; overflow-wrap:anywhere; font-size:13px; }
.error-cards .error-empty { display:grid; place-items:center; margin:0;  }
</style>
