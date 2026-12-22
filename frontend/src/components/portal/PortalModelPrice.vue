<script setup lang="ts">
defineProps<{
  base: string
  adjusted?: string
  adjustedLabel?: string
  caption?: string
  unit?: string
}>()
</script>

<template>
  <span class="portal-model-price" :class="{ 'has-adjusted': adjusted !== undefined }">
    <span v-if="adjusted !== undefined" class="portal-model-price-adjusted">
      <span v-if="caption" class="portal-model-price-caption-tag">{{ caption }}</span>
      <span v-if="adjustedLabel" class="sr-only">{{ adjustedLabel + ' ' }}</span>
      <strong class="portal-model-price-adjusted-value">{{ adjusted }}</strong><span v-if="unit" class="portal-model-price-unit">{{ ' ' + unit }}</span>
    </span>
    <span class="portal-model-price-base" :class="{ 'is-muted': adjusted !== undefined }">
      <span v-if="caption" class="portal-model-price-caption">{{ caption + ' ' }}</span>{{ base }}<span v-if="unit">{{ ' ' + unit }}</span>
    </span>
  </span>
</template>

<style scoped>
.portal-model-price {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
  font-variant-numeric: tabular-nums;
}

.portal-model-price + .portal-model-price {
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px dashed var(--atelier-border);
}

.portal-model-price-adjusted {
  display: inline-flex;
  align-items: baseline;
  justify-content: flex-end;
  gap: 4px;
  flex-wrap: nowrap;
}

.portal-model-price-caption-tag {
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--atelier-subtle);
  border: 1px solid var(--atelier-border);
  color: var(--atelier-ink-secondary);
  font-size: 12px;
  font-weight: 600;
  line-height: 1.3;
}

.portal-model-price-adjusted-value {
  color: var(--atelier-ink);
  font-family: var(--font-mono);
  font-size: 15px;
  font-weight: 600;
  line-height: 1.35;
  white-space: nowrap;
}

.portal-model-price-unit {
  font-size: 12px;
  color: var(--atelier-ink-muted);
  white-space: nowrap;
}

.portal-model-price-base {
  color: var(--atelier-ink);
  font-family: var(--font-mono);
  white-space: nowrap;
  font-size: 14px;
  font-weight: 550;
  line-height: 1.4;
}

.portal-model-price-base.is-muted {
  color: var(--atelier-ink-muted);
  font-size: 12px;
  font-weight: 450;
  text-decoration: line-through;
  text-decoration-color: var(--atelier-border-strong);
}

.portal-model-price-caption {
  color: var(--atelier-ink-muted);
  font-family: var(--font-sans);
  font-size: 12px;
  text-decoration: none;
}

@media (max-width: 767px), (max-width: 1023px) and (max-height: 500px) and (pointer: coarse) {
  .portal-model-price {
    align-items: flex-start;
    min-width: 0;
    max-width: 100%;
    overflow-wrap: anywhere;
  }

  .portal-model-price-adjusted {
    justify-content: flex-start;
    flex-wrap: wrap;
  }

  .portal-model-price-base,
  .portal-model-price-adjusted-value {
    white-space: normal;
  }
}
</style>
