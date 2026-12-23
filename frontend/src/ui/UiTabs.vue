<template>
  <TabsRoot
    :model-value="modelValue"
    @update:model-value="(val) => $emit('update:modelValue', String(val))"
  >
    <TabsList class="atelier-tabs-list" :class="{ sliding }" :aria-label="ariaLabel">
      <TabsIndicator v-if="sliding" class="tab-indicator" />
      <TabsTrigger
        v-for="tab in tabs"
        :key="tab.value"
        :value="tab.value"
        :disabled="tab.disabled"
        class="atelier-tab-trigger"
      >
        <slot name="tab" :tab="tab">
          {{ tab.label }}
        </slot>
      </TabsTrigger>
    </TabsList>
    <slot />
  </TabsRoot>
</template>

<script setup lang="ts">
import { TabsIndicator, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'

export interface UnderlineTab {
  value: string
  label: string
  disabled?: boolean
}

defineProps<{
  modelValue: string
  tabs: UnderlineTab[]
  ariaLabel?: string
  sliding?: boolean
}>()

defineEmits<{
  'update:modelValue': [value: string]
}>()
</script>

<style scoped>
.sliding { position: relative; }
.sliding .atelier-tab-trigger[data-state='active']::after { display: none; }
.tab-indicator {
  position: absolute;
  bottom: 0;
  left: 0;
  width: var(--reka-tabs-indicator-size);
  transform: translateX(var(--reka-tabs-indicator-position));
  height: 3px;
  border-radius: 3px 3px 0 0;
  background: var(--atelier-accent);
}
@media (prefers-reduced-motion: no-preference) {
  .tab-indicator { transition: transform 180ms ease-out, width 180ms ease-out; }
}
</style>
