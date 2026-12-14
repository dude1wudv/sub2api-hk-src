<template>
  <details v-if="route.smart" class="min-w-0 text-xs text-[var(--atelier-ink-secondary)] sm:max-w-60">
    <summary class="portal-api-routing w-fit cursor-pointer rounded py-2 leading-5 focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--atelier-focus)]">
      {{ zh ? '智能路由' : 'Smart routing' }} · {{ route.count }}
    </summary>
    <ol start="2" class="max-h-56 list-decimal space-y-1.5 overflow-y-auto py-1 pl-6">
      <li v-for="{ id, group } in remaining" :key="id" class="whitespace-normal [overflow-wrap:anywhere]">
        {{ group?.name || `#${id}` }}
        <span v-if="group" class="route-rate ml-1 inline-block font-mono tabular-nums">{{ rates[id] ?? group.rate_multiplier ?? 1 }}×</span>
      </li>
    </ol>
    <p v-if="route.count > route.ids.length || !remaining.length" class="whitespace-normal">
      {{ zh ? '部分分组详情暂不可用' : 'Some group details are unavailable' }}
    </p>
  </details>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ApiKey, Group } from '@/types'
import { keyRoute } from '@/utils/smartRouting'

const props = defineProps<{ apiKey: ApiKey; groups: Map<number, Group>; rates: Record<number, number> }>()
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const route = computed(() => keyRoute(props.apiKey))
const remaining = computed(() => route.value.ids.slice(1).map(id => ({ id, group: props.groups.get(id) })))
</script>
