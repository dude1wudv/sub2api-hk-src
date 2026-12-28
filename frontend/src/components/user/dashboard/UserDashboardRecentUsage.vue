<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Icon from '@/components/icons/Icon.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import { formatUsageMoney, usageEstimates } from '@/utils/portalUsage'
import { formatDateTime, formatDateLocalInput } from '@/utils/format'
import { usageDrilldownQuery } from '@/views/portal/usageRoute'
import type { UsageLog } from '@/types'
defineProps<{ data: UsageLog[]; loading: boolean }>()
const { t, locale } = useI18n()
const tx = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const formatCost = (value: number) => formatUsageMoney(value, 4)
function usageLocation(log: UsageLog) {
  const day = formatDateLocalInput(new Date(log.created_at))
  return { path: '/usage', query: usageDrilldownQuery({ start: day, end: day, model: log.model, key: log.api_key_id }) }
}
</script>

<template>
  <section class="workspace-recent">
    <header class="workspace-section-title"><div><h2>{{ t('dashboard.recentUsage') }}</h2></div><span class="portal-tag">{{ t('dashboard.last7Days') }}</span></header>
    <div v-if="loading" class="workspace-recent-loading" role="status"><LoadingSpinner /></div>
    <EmptyState v-else-if="!data.length" :title="t('dashboard.noUsageRecords')" :description="t('dashboard.startUsingApi')" />
    <ol v-else class="workspace-request-list">
      <li v-for="log in data" :key="log.id"><RouterLink :to="usageLocation(log)" class="workspace-request">
        <span class="workspace-request-model-icon"><ModelIcon :model="log.model" size="22px" /></span>
        <span class="workspace-request-identity"><strong :title="log.model">{{ log.model }}</strong><small>{{ formatDateTime(log.created_at) }}</small></span>
        <span class="workspace-request-cost"><strong :title="t('dashboard.actual')">{{ formatCost(log.actual_cost) }}</strong><small>{{ (log.input_tokens + log.output_tokens + (log.cache_creation_tokens || 0) + (log.cache_read_tokens || 0)).toLocaleString() }} tokens</small><small v-for="estimate in usageEstimates(log)" :key="estimate.id" :title="t(estimate.hint)">{{ t(estimate.label) }}</small></span>
        <Icon name="arrowRight" size="sm" class="workspace-request-arrow" />
      </RouterLink></li>
    </ol>
    <RouterLink to="/usage" class="workspace-view-all">{{ tx('查看全部请求', 'View all requests') }}<Icon name="arrowRight" size="sm" /></RouterLink>
  </section>
</template>

<style scoped>
.workspace-recent {
  min-width: 0;
  padding: 16px;
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-card);
  background: var(--atelier-surface);
  box-shadow: var(--atelier-shadow-xs);
}

.workspace-section-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 10px;
}

.workspace-section-title h2 {
  margin: 0;
  color: var(--atelier-ink);
  font-size: 15px;
  font-weight: 650;
}

.workspace-request-list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.workspace-request-list li + li { border-top: 1px solid var(--atelier-border-subtle); }

.workspace-request {
  display: grid;
  min-width: 0;
  grid-template-columns: 34px minmax(0, 1fr) auto 18px;
  align-items: center;
  gap: 10px;
  min-height: 66px;
  padding: 10px 4px;
  color: inherit;
  text-decoration: none;
  transition: background-color var(--motion-fast), padding-inline var(--motion-fast);
}

.workspace-request:hover {
  padding-inline: 8px;
  border-radius: var(--radius-control);
  background: var(--atelier-hover);
}

.workspace-request:focus-visible {
  outline: 2px solid var(--atelier-focus);
  outline-offset: -2px;
  border-radius: var(--radius-control);
  background: var(--atelier-accent-soft);
}

.workspace-request-model-icon {
  display: grid;
  width: 34px;
  height: 34px;
  place-items: center;
  border: 1px solid var(--atelier-border-subtle);
  border-radius: 10px;
  background: var(--atelier-subtle);
}

.workspace-request-identity,
.workspace-request-cost {
  display: grid;
  min-width: 0;
  gap: 3px;
}

.workspace-request-identity strong {
  min-width: 0;
  overflow: hidden;
  color: var(--atelier-ink);
  font-size: 13px;
  font-weight: 620;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.workspace-request-identity small,
.workspace-request-cost small {
  color: var(--atelier-ink-muted);
  font-size: 10px;
  line-height: 1.3;
}

.workspace-request-cost {
  justify-items: end;
  text-align: right;
}

.workspace-request-cost strong {
  color: var(--atelier-accent-text);
  font-family: var(--font-mono);
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  font-weight: 650;
  white-space: nowrap;
}

.workspace-request-cost small[title] { color: var(--atelier-warn-text); }
.workspace-request-cost small[title] {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.workspace-request-arrow { color: var(--atelier-ink-muted); }
.workspace-request:hover .workspace-request-arrow { color: var(--atelier-accent-text); }

.workspace-view-all {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 36px;
  margin-top: 8px;
  color: var(--atelier-accent-text);
  font-size: 12px;
  font-weight: 620;
  text-decoration: none;
}

.workspace-view-all:hover { text-decoration: underline; }
.workspace-recent-loading { display: grid; min-height: 190px; place-items: center; color: var(--atelier-ink-muted); }

@media (max-width: 560px) {
  .workspace-recent { padding: 14px; }
  .workspace-request { grid-template-columns: 32px minmax(0, 1fr) auto; gap: 8px; min-height: 62px; }
  .workspace-request-model-icon { width: 32px; height: 32px; }
  .workspace-request-arrow { display: none; }
}

@media (prefers-reduced-motion: reduce) {
  .workspace-request { transition: none; }
}
</style>
