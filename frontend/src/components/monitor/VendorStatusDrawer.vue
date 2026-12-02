<template>
  <Teleport to="body">
    <div
      v-if="open"
      class="fixed inset-0 z-[100] flex justify-end bg-[var(--atelier-scrim)] backdrop-blur-[1px]"
      role="dialog"
      aria-modal="true"
      :aria-label="copy('官方模型厂商状态面板', 'Official model vendor status panel')"
      @click="emit('close')"
    >
      <div
        class="flex h-full w-full max-w-[540px] flex-col border-l border-[var(--atelier-border-strong)] bg-[var(--atelier-surface)] shadow-[var(--atelier-shadow-md)]"
        @click.stop
      >
        <header class="flex items-center justify-between gap-3 border-b border-[var(--atelier-border)] bg-[var(--atelier-canvas)] px-5 py-4">
          <div>
            <h2 class="text-base font-semibold text-[var(--atelier-ink)]">
              {{ copy('官方上游状态面板', 'Official Upstream Status') }}
            </h2>
            <p class="mt-0.5 text-xs text-[var(--atelier-ink-muted)]">
              {{
                snapshot?.updated_at
                  ? copy(`快照更新时间：${formatTime(snapshot.updated_at)}`, `Updated at: ${formatTime(snapshot.updated_at)}`)
                  : copy('覆盖主流海外与国内官方模型厂商状态页', 'Covers major overseas and domestic model providers')
              }}
            </p>
          </div>
          <div class="flex items-center gap-2">
            <UiButton
              variant="secondary"
              size="sm"
              type="button"
              :disabled="refreshing || cooldownSeconds > 0"
              @click="emit('refresh')"
            >
              <Icon name="refresh" size="xs" :class="refreshing ? 'animate-spin' : ''" />
              <span>{{ cooldownSeconds > 0 ? `${cooldownSeconds}s` : copy('刷新', 'Refresh') }}</span>
            </UiButton>
            <button
              type="button"
              class="inline-flex h-8 w-8 items-center justify-center rounded-lg text-[var(--atelier-ink-secondary)] hover:bg-[var(--atelier-hover)] hover:text-[var(--atelier-ink)]"
              :aria-label="copy('关闭', 'Close')"
              @click="emit('close')"
            >
              <Icon name="x" size="sm" />
            </button>
          </div>
        </header>

        <div class="flex-1 space-y-5 overflow-y-auto px-5 py-4">
          <section v-for="group in groupedVendors" :key="group.key" class="space-y-2.5">
            <h3 class="text-[11px] font-semibold uppercase tracking-[0.06em] text-[var(--atelier-ink-muted)]">
              {{ group.label }}
            </h3>
            <div class="divide-y divide-[var(--atelier-border)] rounded-xl border border-[var(--atelier-border)] bg-[var(--atelier-canvas)]">
              <div
                v-for="item in group.items"
                :key="item.id"
                class="flex items-start justify-between gap-3 px-4 py-3"
              >
                <div class="min-w-0 flex-1">
                  <div class="flex flex-wrap items-center gap-2">
                    <UiStatusDot :tone="statusTone(item.status)" />
                    <strong class="text-xs font-semibold text-[var(--atelier-ink)]">
                      {{ zh ? item.name_zh : item.name_en }}
                    </strong>
                    <span
                      class="rounded-full px-2 py-0.5 text-[10px] font-medium"
                      :class="statusBadgeClass(item.status)"
                    >
                      {{ statusLabel(item.status) }}
                    </span>
                    <span
                      v-if="item.probe_mode === 'link_only'"
                      class="rounded-full bg-[var(--atelier-subtle)] px-2 py-0.5 text-[10px] text-[var(--atelier-ink-muted)]"
                    >
                      {{ copy('官方链接', 'Status link') }}
                    </span>
                  </div>
                  <p class="mt-1 text-xs text-[var(--atelier-ink-secondary)]">
                    {{ zh ? item.description_zh : item.description_en }}
                  </p>
                  <p
                    v-if="item.incident_title"
                    class="mt-1 text-xs font-medium text-[var(--atelier-warn)]"
                  >
                    {{ item.incident_title }}
                  </p>
                </div>
                <a
                  :href="item.incident_url || item.url"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="inline-flex h-7 shrink-0 items-center gap-1 rounded-lg border border-[var(--atelier-border)] bg-[var(--atelier-surface)] px-2.5 text-[11px] font-medium text-[var(--atelier-ink-secondary)] transition-colors hover:border-[var(--atelier-border-strong)] hover:text-[var(--atelier-ink)]"
                >
                  <span>{{ copy('状态页', 'Open') }}</span>
                  <Icon name="externalLink" size="xs" />
                </a>
              </div>
            </div>
          </section>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { VendorHealthStatus, VendorStatusCategory, VendorStatusItem, VendorStatusSnapshot } from '@/api/vendorStatus'
import Icon from '@/components/icons/Icon.vue'
import { UiButton, UiStatusDot } from '@/ui'

const props = defineProps<{
  open: boolean
  snapshot: VendorStatusSnapshot | null
  vendors: VendorStatusItem[]
  refreshing: boolean
  cooldownSeconds: number
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'refresh'): void
}>()

const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const copy = (z: string, e: string) => (zh.value ? z : e)

const groupedVendors = computed(() => {
  const order: { key: VendorStatusCategory; label: string }[] = [
    { key: 'overseas', label: copy('海外主流模型厂商', 'Overseas Providers') },
    { key: 'domestic', label: copy('国内主流模型厂商', 'Domestic Providers') },
    { key: 'gateway', label: copy('聚合与路由服务商', 'Gateways & Routers') },
  ]
  return order
    .map(cat => ({
      ...cat,
      items: props.vendors.filter(v => v.category === cat.key),
    }))
    .filter(group => group.items.length > 0)
})

function statusTone(status: VendorHealthStatus): 'ok' | 'warn' | 'err' | 'neutral' {
  switch (status) {
    case 'operational':
      return 'ok'
    case 'degraded':
    case 'maintenance':
      return 'warn'
    case 'outage':
      return 'err'
    default:
      return 'neutral'
  }
}

function statusBadgeClass(status: VendorHealthStatus): string {
  switch (status) {
    case 'operational':
      return 'bg-[var(--atelier-ok-bg)] text-[var(--atelier-ok)]'
    case 'degraded':
    case 'maintenance':
      return 'bg-[var(--atelier-warn-bg)] text-[var(--atelier-warn)]'
    case 'outage':
      return 'bg-[var(--atelier-err-bg)] text-[var(--atelier-err)]'
    default:
      return 'bg-[var(--atelier-subtle)] text-[var(--atelier-ink-muted)]'
  }
}

function statusLabel(status: VendorHealthStatus): string {
  switch (status) {
    case 'operational':
      return copy('正常', 'Operational')
    case 'degraded':
      return copy('降级', 'Degraded')
    case 'outage':
      return copy('故障', 'Outage')
    case 'maintenance':
      return copy('维护中', 'Maintenance')
    default:
      return copy('查看官方页', 'Check status')
  }
}

function formatTime(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleTimeString(zh.value ? 'zh-CN' : 'en-US', { hour12: false })
}
</script>
