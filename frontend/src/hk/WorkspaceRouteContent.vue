<script setup lang="ts">
import Skeleton from '@/components/common/Skeleton.vue'
import { useNavigationLoadingState } from '@/composables/useNavigationLoading'

defineProps<{ routeKey: string }>()
const { showContentSkeleton } = useNavigationLoadingState()
</script>

<template>
  <div :aria-busy="showContentSkeleton" class="relative min-w-0">
    <div :key="routeKey" class="workspace-route-content" :inert="showContentSkeleton || undefined">
      <slot />
    </div>
    <div
      v-if="showContentSkeleton"
      aria-hidden="true"
      class="absolute inset-0 z-10 space-y-5 overflow-hidden bg-[var(--atelier-surface)] p-4 sm:p-6"
    >
      <Skeleton width="12rem" height="1.75rem" class="motion-reduce:animate-none" />
      <Skeleton width="min(100%, 32rem)" height="2.25rem" class="motion-reduce:animate-none" />
      <Skeleton v-for="row in 5" :key="row" height="2.5rem" class="motion-reduce:animate-none" />
    </div>
  </div>
</template>

<style scoped>
@media (prefers-reduced-motion: no-preference) {
  .workspace-route-content {
    animation: workspace-route-in 120ms ease-out;
  }
}

@keyframes workspace-route-in {
  from { opacity: 0.85; }
  to { opacity: 1; }
}
</style>
