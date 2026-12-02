<template>
  <button
    type="button"
    class="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-md border transition-colors focus:outline-none focus:ring-2 focus:ring-[var(--atelier-ink)]/20 disabled:cursor-not-allowed disabled:opacity-50"
    :class="
      subscribed
        ? 'border-[var(--atelier-ink)]/25 bg-[var(--atelier-ink)]/10 text-[var(--atelier-ink)]'
        : 'border-transparent text-[var(--atelier-ink-muted)] hover:border-[var(--atelier-border)] hover:bg-[var(--atelier-hover)] hover:text-[var(--atelier-ink)]'
    "
    :disabled="busy"
    :aria-pressed="subscribed"
    :aria-label="label"
    :title="label"
    data-testid="group-watch-bell"
    @click.stop="emit('toggle')"
  >
    <Icon name="bell" size="xs" :class="subscribed ? 'fill-current' : ''" aria-hidden="true" />
  </button>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{
  subscribed: boolean
  busy?: boolean
  groupName?: string
}>()

const emit = defineEmits<{
  (e: 'toggle'): void
}>()

const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))

const label = computed(() => {
  const name = props.groupName ? ` ${props.groupName}` : ''
  if (props.subscribed) {
    return zh.value ? `取消关注分组${name}（调价/状态异常通知）` : `Unwatch group${name} alerts`
  }
  return zh.value ? `关注分组${name}（调价/状态异常通知）` : `Watch group${name} for price & status alerts`
})
</script>
