<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ effort?: string | null }>()
const effortLevels: Record<string, number> = { minimal: 1, low: 1, medium: 2, high: 3, xhigh: 4, max: 4, persistent: 4 }
const level = computed(() => effortLevels[props.effort?.toLowerCase() ?? ''] ?? 0)
</script>

<template>
  <span class="usage-effort" :data-level="level">
    <span v-if="level" class="usage-effort-meter" aria-hidden="true">
      <i v-for="step in 4" :key="step" :class="{ active: step <= level }" />
    </span>
    {{ effort?.toLowerCase() === 'persistent' ? 'Persistent' : effort || '—' }}
  </span>
</template>

<style scoped>
.usage-effort { display: inline-flex; gap: 6px; align-items: center; font-size: 13px; font-weight: 500; }
.usage-effort-meter { display: inline-flex; gap: 2px; align-items: flex-end; height: 14px; color: var(--atelier-info); }
.usage-effort:is([data-level="3"], [data-level="4"]) .usage-effort-meter { color: var(--atelier-warn); }
.usage-effort-meter i { width: 3px; height: 5px; background: var(--atelier-border-strong); border-radius: 1px; }
.usage-effort-meter i:nth-child(2) { height: 8px; }
.usage-effort-meter i:nth-child(3) { height: 11px; }
.usage-effort-meter i:nth-child(4) { height: 14px; }
.usage-effort-meter .active { background: currentColor; }
</style>
