<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import HelpTooltip from '@/components/common/HelpTooltip.vue'
import { hasUpstreamTiming, usageFirstTokenMs, usageOutputRate, usageDisplayStageRate, type UsageTiming } from '@/utils/portalUsage'
import UsageTimingDetails from './UsageTimingDetails.vue'

const props = defineProps<{ row: UsageTiming }>()
const { t } = useI18n()
const upstream = computed(() => hasUpstreamTiming(props.row))
const firstMs = computed(() => {
  if (!upstream.value) return usageFirstTokenMs(props.row)
  const ms = props.row.upstream_first_byte_ms
  return ms != null && Number.isFinite(ms) && ms >= 0 ? ms : null
})
</script>

<template>
  <HelpTooltip trigger="both" width-class="w-80" :label="t('usage.timingDetails')" class="!ml-0 max-w-full">
    <template #trigger="{ triggerAttrs }">
      <button
        v-bind="triggerAttrs"
        type="button"
        data-testid="usage-timing"
        class="min-h-6 max-w-full cursor-help rounded text-left focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--atelier-focus)] max-md:min-h-11"
      >
        <slot
          :first-ms="firstMs"
          :first-label="t(upstream ? 'usage.upstreamFirstByte' : 'usage.latencyFirstToken')"
          :average-rate="usageOutputRate(row)"
          :stage-rate="usageDisplayStageRate(row)"
        />
      </button>
    </template>
    <template #default="{ open }">
      <template v-if="open">
        <strong class="mb-2 block">{{ t('usage.timingDetails') }}</strong>
        <UsageTimingDetails :row="row" />
      </template>
    </template>
  </HelpTooltip>
</template>
