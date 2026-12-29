<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { UsageLog } from '@/types'
import { formatCacheHitRateValue } from '@/utils/formatters'
import Icon from '@/components/icons/Icon.vue'
import {
  isTokenUsage, usageBillingLabel, usageBillingMode,
  formatUsageNumber, formatUsageRate,
  usageDisplayStageRate, usageEstimates,
} from '@/utils/portalUsage'

const props = defineProps<{ row: UsageLog; showRate?: boolean }>()
const stageRate = computed(() => props.showRate === false ? null : usageDisplayStageRate(props.row))
const hitRate = computed(() => {
  const { row } = props
  return row.input_tokens_estimated || row.cache_read_tokens_estimated ? null : formatCacheHitRateValue(row)
})
const emit = defineEmits<{ detail: [row: UsageLog] }>()
const { t, locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const copy = (cn: string, en: string) => zh.value ? cn : en
function compact(value: number) {
  return value >= 1000000 ? `${(value / 1000000).toFixed(1)}M` : value >= 1000 ? `${(value / 1000).toFixed(1)}K` : formatUsageNumber(value)
}
</script>

<template>
  <div v-if="isTokenUsage(row)" class="usage-token-cell">
    <div class="usage-token-counts">
      <span class="usage-input" :title="`${copy('输入', 'Input')} ${formatUsageNumber(row.input_tokens)} Token`"><Icon name="arrowDown" size="sm" class="usage-input-icon" aria-hidden="true" /> {{ formatUsageNumber(row.input_tokens) }}</span>
      <span class="usage-output" :title="`${copy('输出', 'Output')} ${formatUsageNumber(row.output_tokens)} Token`"><Icon name="arrowUp" size="sm" class="usage-output-icon" aria-hidden="true" /> {{ formatUsageNumber(row.output_tokens) }}</span>
    </div>
    <div v-if="row.cache_read_tokens > 0 || row.cache_creation_tokens > 0" class="usage-cache">
      <span v-if="row.cache_read_tokens > 0" :title="`${copy('缓存读取', 'Cache read')} ${formatUsageNumber(row.cache_read_tokens)} Token`" class="usage-cache-read"><Icon name="inbox" size="sm" aria-hidden="true" />{{ compact(row.cache_read_tokens) }}</span>
      <span v-if="row.cache_creation_tokens > 0" :title="`${copy('缓存写入', 'Cache write')} ${formatUsageNumber(row.cache_creation_tokens)} Token`" class="usage-cache-write"><Icon name="database" size="sm" aria-hidden="true" />{{ compact(row.cache_creation_tokens) }}<i v-if="row.cache_creation_1h_tokens > 0">1h</i><i v-if="row.cache_ttl_overridden" :title="copy('缓存 TTL 已被覆盖', 'Cache TTL overridden')">R</i></span>
    </div>
    <small v-if="row.image_input_tokens > 0">{{ copy('图像输入', 'Image input') }} {{ formatUsageNumber(row.image_input_tokens) }} Token</small>
    <small v-if="row.image_output_tokens > 0">{{ copy('图像输出', 'Image output') }} {{ formatUsageNumber(row.image_output_tokens) }} Token</small>
    <div class="usage-token-rates">
      <span v-for="estimate in usageEstimates(row)" :key="estimate.id" class="usage-estimate" :data-testid="estimate.id" :title="t(estimate.hint)"><Icon name="exclamationTriangle" size="xs" aria-hidden="true" />{{ t(estimate.label) }}</span>
      <span v-if="hitRate !== null" class="usage-cache-rate" data-testid="usage-cache-hit-rate-badge" :title="t('usage.cacheReadRateFormula')">
        {{ t('usage.cacheHitRate') }} {{ hitRate }}%
      </span>
      <span v-if="stageRate != null" class="usage-output-rate" :title="t('usage.outputTpsFormula')">
        <Icon name="bolt" size="xs" aria-hidden="true" />{{ t('usage.outputTpsShort') }} {{ formatUsageRate(stageRate) }}
      </span>
    </div>
    <small v-for="estimate in usageEstimates(row)" :key="estimate.id" class="usage-estimate-note">{{ t(estimate.hint) }}</small>
    <small v-if="usageBillingMode(row) === 'per_request'">{{ copy('按次计费', 'Billed per request') }}</small>
  </div>
  <div v-else-if="usageBillingMode(row) === 'per_request' && !row.image_count" class="usage-media">
    <strong>{{ copy('1 次请求', '1 request') }}</strong>
    <small>{{ copy('按次计费', 'Billed per request') }}</small>
    <button type="button" class="usage-detail-link" @click="emit('detail', row)">{{ copy('查看计费详情', 'Billing details') }}</button>
  </div>
  <div v-else class="usage-media">
    <strong>{{ usageBillingMode(row) === 'video' ? copy('视频计费', 'Video billing') : row.image_count > 0 || usageBillingMode(row) === 'image' ? `${formatUsageNumber(row.image_count)} ${copy('张图片', 'images')}` : usageBillingLabel(row, !zh) }}</strong>
    <small v-if="row.image_size && usageBillingMode(row) !== 'video'">{{ row.image_size }}</small>
    <button type="button" class="usage-detail-link" @click="emit('detail', row)">{{ copy('查看计费详情', 'Billing details') }}</button>
  </div>
</template>

<style scoped>
small { display:block; margin-top:4px; color:var(--atelier-ink-secondary); font-size:13px; line-height:1.45; }
.usage-estimate-note { max-width:32em; white-space: normal; }
.usage-token-rates > span.usage-estimate { color:var(--atelier-warn); background:var(--atelier-warn-bg); }
.usage-detail-link { display:inline-block; margin-top:8px; color:var(--atelier-ink-secondary); font-size:13px; text-decoration:underline; }
.usage-token-counts { @apply font-mono font-medium; display:flex; gap:12px; font-size:14px; font-variant-numeric:tabular-nums; }
.usage-token-counts > span, .usage-cache > span { display:inline-flex; align-items:center; gap:4px; }
.usage-token-counts, .usage-cache { flex-wrap: wrap; font-variant-numeric: tabular-nums; }
.usage-cache { display: flex; gap: 4px 12px; margin-top: 4px; font: 14px/1.5 var(--font-mono); color: var(--atelier-ink-secondary); }
.usage-cache i { margin-left:4px; padding:0 4px; border:1px solid var(--atelier-border); border-radius:3px; font-size:13px; font-style:normal; }
.usage-token-rates { display: flex; flex-wrap: wrap; gap: 4px 6px; margin-top: 6px; font-size: 12px; font-variant-numeric: tabular-nums; color: var(--atelier-ink-secondary); }
.usage-token-rates:empty { display: none; }
.usage-input, .usage-cache-read { color: var(--atelier-info); }
.usage-output { color: var(--atelier-ok); }
.usage-cache-write { color: var(--atelier-warn); }
.usage-token-rates > span {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  border-radius: 5px;
  padding: 2px 6px;
  line-height: 1.45;
  font-weight: 500;
  background: var(--atelier-subtle);
}
.usage-token-rates .usage-cache-rate { color: var(--atelier-info); background: var(--atelier-info-bg); }
.usage-token-rates .usage-output-rate { color: var(--atelier-warn); background: var(--atelier-warn-bg); }
.usage-detail-link:focus-visible { outline: 2px solid var(--atelier-focus); }
.usage-media strong { font-size:13px; font-weight:500; }
</style>
