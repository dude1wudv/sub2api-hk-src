<template>
  <section
    class="atelier-surface flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-5"
    data-testid="vendor-status-banner"
    :aria-label="copy('官方模型厂商状态', 'Official model vendor status')"
  >
    <div class="flex min-w-0 flex-wrap items-center gap-2.5">
      <UiStatusDot :tone="overallTone" />
      <strong class="text-xs font-semibold text-[var(--atelier-ink)]">
        {{ copy('官方上游状态', 'Upstream Vendor Status') }}
      </strong>
      <span
        v-if="loading && !snapshot"
        class="text-xs text-[var(--atelier-ink-muted)]"
      >
        {{ copy('正在检查各主流模型厂商官方状态…', 'Checking official model vendor status…') }}
      </span>
      <span
        v-else-if="activeIncidentCount > 0"
        class="inline-flex items-center gap-1 rounded-full bg-[var(--atelier-warn-bg)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--atelier-warn)]"
      >
        {{
          copy(
            `${activeIncidentCount} 家厂商报告异常或维护`,
            `${activeIncidentCount} vendor${activeIncidentCount > 1 ? 's' : ''} reporting issues`,
          )
        }}
      </span>
      <span
        v-else-if="snapshot"
        class="inline-flex items-center gap-1 rounded-full bg-[var(--atelier-ok-bg)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--atelier-ok)]"
      >
        {{ copy('主流官方 API 运行正常', 'Major upstream APIs operational') }}
      </span>
      <span v-else-if="error" class="text-xs text-[var(--atelier-ink-muted)]">
        {{ copy('暂时无法读取官方状态快照', 'Unable to fetch vendor status snapshot') }}
      </span>

      <!-- Compact highlight chips for affected or core vendors -->
      <div v-if="highlightVendors.length > 0" class="hidden flex-wrap items-center gap-1.5 md:flex">
        <a
          v-for="item in highlightVendors"
          :key="item.id"
          :href="item.incident_url || item.url"
          target="_blank"
          rel="noopener noreferrer"
          class="inline-flex items-center gap-1.5 rounded-lg border border-[var(--atelier-border)] bg-[var(--atelier-canvas)] px-2 py-0.5 text-[11px] text-[var(--atelier-ink-secondary)] transition-colors hover:border-[var(--atelier-border-strong)] hover:text-[var(--atelier-ink)]"
          :title="item.incident_title || item.status_description || (zh ? item.description_zh : item.description_en)"
        >
          <span class="h-1.5 w-1.5 rounded-full" :class="statusDotClass(item.status)" />
          <span>{{ zh ? item.name_zh : item.name_en }}</span>
        </a>
      </div>
    </div>

    <div class="flex shrink-0 items-center gap-2">
      <UiButton
        variant="ghost"
        size="sm"
        type="button"
        :disabled="refreshing || cooldownSeconds > 0"
        data-testid="vendor-status-refresh-btn"
        @click="emit('refresh')"
      >
        <Icon name="refresh" size="xs" :class="refreshing ? 'animate-spin' : ''" />
        <span>
          {{
            refreshing
              ? copy('刷新中', 'Refreshing')
              : cooldownSeconds > 0
                ? `${cooldownSeconds}s`
                : copy('刷新', 'Refresh')
          }}
        </span>
      </UiButton>
      <UiButton
        variant="secondary"
        size="sm"
        type="button"
        data-testid="vendor-status-open-drawer-btn"
        @click="emit('open-drawer')"
      >
        <Icon name="globe" size="xs" />
        <span>{{ copy(`全部状态 (${vendors.length || 15})`, `All vendors (${vendors.length || 15})`) }}</span>
      </UiButton>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { VendorHealthStatus, VendorStatusItem, VendorStatusSnapshot } from '@/api/vendorStatus'
import Icon from '@/components/icons/Icon.vue'
import { UiButton, UiStatusDot } from '@/ui'

const props = defineProps<{
  snapshot: VendorStatusSnapshot | null
  vendors: VendorStatusItem[]
  affectedVendors: VendorStatusItem[]
  activeIncidentCount: number
  loading: boolean
  refreshing: boolean
  error: string
  cooldownSeconds: number
}>()

const emit = defineEmits<{
  (e: 'refresh'): void
  (e: 'open-drawer'): void
}>()

const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const copy = (z: string, e: string) => (zh.value ? z : e)

const overallTone = computed<'ok' | 'warn' | 'err' | 'neutral'>(() => {
  if (props.loading && !props.snapshot) return 'neutral'
  if (props.affectedVendors.some(v => v.status === 'outage')) return 'err'
  if (props.activeIncidentCount > 0) return 'warn'
  if (props.snapshot) return 'ok'
  return 'neutral'
})

const highlightVendors = computed(() => {
  if (props.affectedVendors.length > 0) {
    return props.affectedVendors.slice(0, 4)
  }
  const coreIds = new Set(['openai', 'anthropic', 'google_vertex_ai', 'deepseek'])
  return props.vendors.filter(v => coreIds.has(v.id)).slice(0, 4)
})

function statusDotClass(status: VendorHealthStatus): string {
  switch (status) {
    case 'operational':
      return 'bg-[var(--atelier-ok)]'
    case 'degraded':
    case 'maintenance':
      return 'bg-[var(--atelier-warn)]'
    case 'outage':
      return 'bg-[var(--atelier-err)]'
    default:
      return 'bg-[var(--atelier-ink-muted)]'
  }
}
</script>
