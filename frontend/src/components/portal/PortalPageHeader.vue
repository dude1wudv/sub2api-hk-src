<script setup lang="ts">
defineProps<{ title: string; description?: string }>()
</script>

<template>
  <header class="portal-page-header flex flex-wrap items-start justify-between gap-3">
    <div class="portal-page-header-copy min-w-0 [overflow-wrap:anywhere]">
      <h1 class="text-2xl font-bold tracking-tight text-[var(--atelier-ink)] sm:text-[28px]">{{ title }}</h1>
      <p v-if="description" class="portal-page-description mt-1 text-sm text-[var(--atelier-ink-secondary)]">{{ description }}</p>
    </div>
    <div v-if="$slots.default" class="portal-page-header-actions"><slot /></div>
  </header>
</template>
