<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatUsageRate, hasUpstreamTiming, usageFirstTokenMs, usageOutputRate, usageOutputStageRate, type UsageTiming } from '@/utils/portalUsage'

const props = defineProps<{ row: UsageTiming }>()
const { t } = useI18n()
const upstream = computed(() => hasUpstreamTiming(props.row))
const firstMs = computed(() => usageFirstTokenMs(props.row))
const averageRate = computed(() => usageOutputRate(props.row))
const stageRate = computed(() => usageOutputStageRate(props.row))

function milliseconds(value?: number | null) {
  return value != null && Number.isFinite(value) && value >= 0 ? `${value} ms` : '—'
}
</script>

<template>
  <div class="space-y-2 text-left font-sans">
    <dl class="grid grid-cols-[minmax(0,1fr)_auto] gap-x-3 gap-y-1">
      <template v-if="upstream">
        <dt>{{ t('usage.upstreamFirstByte') }}</dt>
        <dd class="text-right tabular-nums">{{ milliseconds(row.upstream_first_byte_ms) }}</dd>
      </template>
      <template v-if="firstMs != null">
        <dt>{{ t(upstream ? 'usage.upstreamFirstToken' : 'usage.latencyFirstToken') }}</dt>
        <dd class="text-right tabular-nums">{{ milliseconds(firstMs) }}</dd>
      </template>
      <template v-if="upstream">
        <dt>{{ t('usage.downstreamWrite') }}</dt>
        <dd class="text-right tabular-nums">{{ milliseconds(row.downstream_write_ms) }}</dd>
      </template>
      <dt>{{ t('usage.latencyDuration') }}</dt>
      <dd class="text-right font-semibold tabular-nums">{{ milliseconds(row.duration_ms) }}</dd>
      <template v-if="averageRate != null">
        <dt>{{ t('usage.outputTps') }}</dt>
        <dd class="text-right tabular-nums">{{ formatUsageRate(averageRate) }}</dd>
      </template>
      <template v-if="stageRate != null">
        <dt>{{ t('usage.outputPhaseTps') }}</dt>
        <dd class="text-right tabular-nums">{{ formatUsageRate(stageRate) }}</dd>
      </template>
    </dl>
    <p v-if="firstMs != null">{{ t(upstream ? 'usage.timingUpstreamHint' : 'usage.timingLegacyHint') }}</p>
    <p v-else-if="row.upstream_first_byte_ms != null">{{ t('usage.timingFirstByteHint') }}</p>
    <p v-if="upstream">{{ t('usage.timingWriteHint') }}</p>
    <p v-if="averageRate != null">{{ t('usage.outputTpsHint') }}</p>
    <p v-if="stageRate != null">{{ t('usage.outputTpsFormula') }}</p>
  </div>
</template>
