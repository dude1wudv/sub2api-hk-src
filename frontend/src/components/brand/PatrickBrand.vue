<template>
  <span
    class="inline-flex shrink-0 items-center gap-2.5 leading-none text-[var(--atelier-ink)]"
    :aria-label="brandLabel"
  >
    <BrandMark :size="28" class="text-[var(--atelier-accent)]" />
    <span
      v-if="!compact"
      class="font-sans text-[17px] font-bold tracking-[-0.045em] text-[var(--atelier-ink)]"
    >
      {{ primaryWord }}<span v-if="secondaryWord" class="ml-1 font-medium">{{ secondaryWord }}</span>
    </span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { getActivePinia } from 'pinia'
import { useAppStore } from '@/stores/app'
import BrandMark from '@/ui/icons/BrandMark.vue'

defineProps<{ compact?: boolean }>()

const appStore = getActivePinia() ? useAppStore() : null
const brandLabel = computed(() => appStore?.siteName || 'patrickapi')
const primaryWord = computed(() => {
  const raw = (appStore?.siteName || '').trim()
  if (!raw || raw.toLowerCase().replace(/\s/g, '') === 'patrickapi') return 'Patrick'
  return raw
})
const secondaryWord = computed(() => {
  const raw = (appStore?.siteName || '').trim()
  if (!raw || raw.toLowerCase().replace(/\s/g, '') === 'patrickapi') return 'API'
  return ''
})
</script>
