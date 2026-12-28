<template>
  <div
    class="distribution-layout"
    :style="{
      '--distribution-table-min-width': `${columns <= 4 ? 28 : columns === 5 ? 32 : 36}rem`,
      '--distribution-name-width': columns <= 4 ? '38%' : columns === 5 ? '34%' : '32%',
    }"
  >
    <div class="distribution-content">
      <div class="distribution-chart">
        <slot name="chart" />
      </div>
      <div
        class="distribution-table-scroll"
        role="region"
        :aria-label="tableLabel"
        tabindex="0"
      >
        <slot />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
withDefaults(defineProps<{
  tableLabel: string
  columns?: number
}>(), { columns: 6 })
</script>

<style scoped>
/* Size against the card, not the viewport. Keep these rules local so the
   global chart container query cannot disagree with a responsive flex class. */
.distribution-layout {
  container-type: inline-size;
  min-width: 0;
  width: 100%;
  max-width: 100%;
}

.distribution-content {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-items: start;
  gap: 1rem;
  min-width: 0;
}

.distribution-chart {
  justify-self: center;
  width: 11rem;
  max-width: 100%;
  height: 11rem;
  min-width: 0;
}

.distribution-table-scroll {
  min-width: 0;
  width: 100%;
  max-width: 100%;
  max-height: 16rem;
  overflow: auto;
  overscroll-behavior: contain;
  scrollbar-gutter: stable;
}

.distribution-table-scroll:focus-visible {
  outline: 2px solid rgb(var(--focus-ring));
  outline-offset: 2px;
}

.distribution-table-scroll :deep(table) {
  width: 100%;
  min-width: var(--distribution-table-min-width);
  font-variant-numeric: tabular-nums;
  table-layout: fixed;
}

.distribution-table-scroll :deep(.distribution-stat-table) {
  width: 100%;
  min-width: var(--distribution-table-min-width);
}

.distribution-table-scroll :deep(th),
.distribution-table-scroll :deep(td) {
  padding-right: 0.5rem;
  padding-left: 0.5rem;
  white-space: nowrap;
}

.distribution-table-scroll :deep(th:first-child),
.distribution-table-scroll :deep(td:first-child) {
  width: var(--distribution-name-width);
}

.distribution-table-scroll :deep(.distribution-name) {
  min-width: 0;
  max-width: none;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.distribution-table-scroll :deep(.distribution-name > span),
.distribution-table-scroll :deep(.distribution-name > .flex) {
  min-width: 0;
}

.distribution-table-scroll :deep(.distribution-name > .flex > span:last-child) {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.distribution-table-scroll :deep(td[colspan]) {
  padding: 0;
}

@container (max-width: 37.99rem) {
  .distribution-table-scroll :deep(.distribution-stat-table) {
    min-width: 0;
    border-collapse: separate;
    border-spacing: 0 8px;
    table-layout: auto;
  }

  .distribution-table-scroll :deep(.distribution-stat-table thead) {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
    white-space: nowrap;
  }

  .distribution-table-scroll :deep(.distribution-stat-table tbody) {
    display: grid;
    gap: 8px;
  }

  .distribution-table-scroll :deep(.distribution-stat-table .distribution-data-row) {
    display: grid;
    gap: 0;
    padding: 8px 10px;
    border: 1px solid var(--atelier-border) !important;
    border-radius: var(--radius-card);
    background: var(--atelier-surface);
    box-shadow: var(--atelier-shadow-xs);
  }

  .distribution-table-scroll :deep(.distribution-stat-table .distribution-data-row td) {
    display: grid;
    grid-template-columns: minmax(6.25rem, max-content) minmax(0, 1fr);
    gap: 8px;
    align-items: baseline;
    padding: 5px 0;
    border: 0;
    white-space: normal;
    text-align: right;
  }

  .distribution-table-scroll :deep(.distribution-stat-table .distribution-data-row td::before) {
    content: attr(data-label);
    color: var(--atelier-ink-muted);
    font-size: 0.6875rem;
    font-weight: 650;
    letter-spacing: 0.035em;
    text-align: left;
  }

  .distribution-table-scroll :deep(.distribution-stat-table .distribution-data-row td:first-child) {
    padding-top: 2px;
    padding-bottom: 8px;
    border-bottom: 1px solid var(--atelier-border-subtle);
    text-align: left;
  }

  .distribution-table-scroll :deep(.distribution-stat-table .distribution-data-row td:first-child.distribution-name),
  .distribution-table-scroll :deep(.distribution-stat-table .distribution-data-row td:first-child .distribution-name) {
    width: 100%;
    max-width: none;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .distribution-table-scroll :deep(.distribution-stat-table .distribution-data-row td:first-child.distribution-name > .flex),
  .distribution-table-scroll :deep(.distribution-stat-table .distribution-data-row td:first-child .distribution-name) {
    min-width: 0;
  }

  .distribution-table-scroll :deep(.distribution-stat-table .distribution-breakdown-row) {
    display: block;
    border: 0;
  }

  .distribution-table-scroll :deep(.distribution-stat-table .distribution-breakdown-row td) {
    display: block;
    width: 100%;
    padding: 0;
  }
}

@container (min-width: 50rem) {
  .distribution-content {
    grid-template-columns: 12rem minmax(0, 1fr);
    gap: 1.5rem;
  }

  .distribution-chart {
    width: 12rem;
    height: 12rem;
  }
}
</style>
