<template>
  <section class="metric-ribbon">
    <dl class="metric-grid" :style="{ '--metrics': entries.length }" :data-count="entries.length">
      <div
        v-for="(item, index) in entries"
        :key="item.label"
        class="metric"
        :data-tone="item.dot"
      >
        <dt>
          <component v-if="item.icon" :is="item.icon" :size="16" aria-hidden="true" />
          <UiStatusDot v-else-if="item.dot" :tone="item.dot" />
          {{ item.label }}
        </dt>
        <dd>
          <div class="metric-figure">
            <span
              class="metric-value"
              :class="{ 'metric-long': item.value.length > 9, 'metric-extended': item.value.length > 13 }"
              :title="item.title || item.value"
            >{{ item.value }}</span>
            <span v-if="item.delta" class="metric-delta" :data-tone="item.deltaTone">{{ item.delta }}</span>
          </div>
          <div v-if="item.sub" class="metric-meta">{{ item.sub }}</div>
          <div v-if="index === 0 && $slots.primaryAction" class="metric-action">
            <slot name="primaryAction" />
          </div>
        </dd>
      </div>
    </dl>
    <slot />
  </section>
</template>

<script setup lang="ts">
import { computed, type Component } from 'vue'
import UiStatusDot from './UiStatusDot.vue'

export interface RibbonMetric {
  label: string
  value: string
  sub?: string
  title?: string
  delta?: string
  deltaTone?: 'ok' | 'err' | 'neutral'
  dot?: 'ok' | 'warn' | 'err' | 'info' | 'neutral'
  icon?: Component
}

const props = withDefaults(defineProps<{
  primaryLabel: string
  primaryValue: string
  primaryMeta?: string
  primaryIcon?: Component
  primaryTone?: RibbonMetric['dot']
  metrics?: RibbonMetric[]
}>(), {
  metrics: () => []
})

const entries = computed<RibbonMetric[]>(() => [{
  label: props.primaryLabel,
  value: props.primaryValue,
  sub: props.primaryMeta,
  icon: props.primaryIcon,
  dot: props.primaryTone
}, ...props.metrics])
</script>

<style scoped>
.metric-ribbon {
  container-type: inline-size;
  min-width: 0;
  border-radius: var(--radius-overlay);
  background: var(--atelier-surface);
  border: 1px solid var(--atelier-border);
}

.metric-grid {
  display: grid;
  grid-template-columns: repeat(var(--metrics), minmax(0, 1fr));
  row-gap: 20px;
  padding-block: 20px;
}

.metric {
  container-type: inline-size;
  min-width: 0;
  padding-inline: clamp(16px, 2cqi, 28px);
  border-inline-start: 1px solid var(--atelier-border);
  font-variant-numeric: tabular-nums;
}

.metric:first-child { border: 0; }

.metric dt {
  display: flex;
  gap: 8px;
  align-items: center;
  min-height: 20px;
  font-size: 13px;
  font-weight: 520;
  color: var(--atelier-ink-secondary);
}

.metric dt :deep(svg) { flex: none; color: var(--atelier-ink-muted); }
.metric:first-child dt :deep(svg) { color: var(--atelier-accent); }

.metric-figure {
  display: flex;
  gap: 4px 8px;
  flex-wrap: wrap;
  align-items: baseline;
  margin-block: 6px 4px;
}

.metric-value {
  color: var(--atelier-ink);
  font-size: clamp(20px, 14cqi, 30px);
  font-weight: 640;
  line-height: 1.2;
  letter-spacing: -0.035em;
  white-space: nowrap;
  max-width: 100%;
  overflow-x: auto;
}

.metric-long { font-size: clamp(17px, 12cqi, 28px); }
.metric-extended { font-size: clamp(14px, 9.5cqi, 24px); }

.metric-meta, .metric-delta {
  color: var(--atelier-ink-muted);
  font-size: 12px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.metric[data-tone="warn"] { --signal: var(--atelier-warn); }
.metric[data-tone="err"], .metric-delta[data-tone="err"] { --signal: var(--atelier-err); }
.metric[data-tone="ok"], .metric-delta[data-tone="ok"] { --signal: var(--atelier-ok); }
.metric:is([data-tone="warn"], [data-tone="err"], [data-tone="ok"]) :is(dt, .metric-value),
.metric:is([data-tone="warn"], [data-tone="err"], [data-tone="ok"]) dt :deep(svg),
.metric-delta:is([data-tone="ok"], [data-tone="err"]) { color: var(--signal); }

.metric-action { margin-top: 12px; }

@container (max-width: 880px) {
  .metric-grid[data-count="5"] { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .metric-grid[data-count="5"] .metric:first-child { grid-column: 1 / -1; }
  .metric-grid[data-count="5"] .metric:nth-child(even) { border: 0; }
}

@container (max-width: 640px) {
  .metric-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    row-gap: 16px;
    padding-block: 16px;
  }
  .metric-grid:has(.metric:last-child:nth-child(odd)) .metric:first-child { grid-column: 1 / -1; }
  .metric-grid:has(.metric:last-child:nth-child(odd)) .metric:nth-child(even),
  .metric-grid:has(.metric:last-child:nth-child(even)) .metric:nth-child(odd) { border: 0; }
  .metric { padding-inline: 14px; }
  .metric dt { gap: 6px; }
  .metric-figure { margin-block: 4px 2px; }
}

@container (max-width: 300px) {
  .metric { padding-inline: 10px; }
  .metric dt { font-size: 12px; }
}
</style>
