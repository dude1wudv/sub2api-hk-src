<script setup lang="ts">
import PortalRedeemHistory from './PortalRedeemHistory.vue'
</script>

<template>
  <PortalRedeemHistory class="billing-history min-w-0 [overflow-wrap:anywhere]" />
</template>

<style scoped>
.billing-history :deep(header),
.billing-history :deep(header + div) { padding: 12px 16px; }
.billing-history :deep(dl),
.billing-history :deep(table) {
  font-size: 13px;
  font-variant-numeric: tabular-nums;
}
.billing-history :deep(dl) {
  border: 0;
  border-radius: 0;
  padding: 0;
}
.billing-history :deep(dl + dl) {
  padding-top: 12px;
  border-top: 1px solid var(--atelier-border);
}
.billing-history :deep(dd) { text-align: right; }
.billing-history :deep(dt) { flex-shrink: 0; }
.billing-history :deep(dd.tabular-nums),
.billing-history :deep(td.tabular-nums) { font-size: 14px; }
</style>
