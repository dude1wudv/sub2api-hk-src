<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import HelpTooltip from '@/components/common/HelpTooltip.vue'
import { hasUpstreamTiming, type UsageTiming } from '@/utils/portalUsage'
import UsageTimingDetails from './UsageTimingDetails.vue'

defineProps<{ row: UsageTiming; showRate?: boolean }>()
const { t } = useI18n()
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
        <slot :first-label="t(hasUpstreamTiming(row) ? 'usage.upstreamFirstToken' : 'usage.latencyFirstToken')" />
      </button>
    </template>
    <template #default="{ open }">
      <template v-if="open">
        <strong class="mb-2 block">{{ t('usage.timingDetails') }}</strong>
        <UsageTimingDetails :row="row" />
        <p v-if="showRate" class="mt-2">{{ t('usage.outputTpsHint') }}</p>
      </template>
    </template>
  </HelpTooltip>
</template>
