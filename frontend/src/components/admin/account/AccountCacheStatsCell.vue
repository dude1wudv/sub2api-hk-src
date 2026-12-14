<template>
  <div class="min-w-36 space-y-1 text-xs tabular-nums">
    <div class="flex items-center gap-1">
      <span>{{ t('admin.accounts.cacheStats.request') }} {{ percent(stats.request_hit_rate) }}</span>
      <span>Token {{ percent(stats.cache_rate) }}</span>
      <HelpTooltip trigger="both" :label="t('admin.accounts.cacheStats.title')">
        <p>{{ t('admin.accounts.cacheStats.requestCount', { hits: stats.cache_hit_requests, total: stats.requests }) }}</p>
        <p>{{ t('admin.accounts.cacheStats.tokenCount', {
          hits: stats.cache_read_tokens.toLocaleString(),
          total: (stats.input_tokens + stats.cache_creation_tokens + stats.cache_read_tokens).toLocaleString()
        }) }}</p>
        <p>{{ t('admin.accounts.cacheStats.formula') }}</p>
        <p v-for="(count, reason) in stats.zero_output_by_reason" :key="reason">
          {{ t(`admin.accounts.cacheStats.reasons.${reason}`) }} {{ count }}
        </p>
      </HelpTooltip>
    </div>
    <div v-if="stats.requests" class="flex flex-wrap gap-x-2">
      <span>{{ t('admin.accounts.cacheStats.zero') }} {{ stats.zero_output_total }}/{{ stats.requests }}</span>
      <span v-if="stats.estimated_requests">{{ t('admin.accounts.cacheStats.estimated', { count: stats.estimated_requests }) }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import HelpTooltip from '@/components/common/HelpTooltip.vue'
import type { AccountCacheStats } from '@/api/admin/accounts'

defineProps<{ stats: AccountCacheStats }>()
const { t } = useI18n()
const percent = (rate: number | null) => rate == null ? '—' : `${(rate * 100).toFixed(1)}%`
</script>
