<template>
  <section
    v-if="sections.length"
    class="space-y-5"
    :aria-label="text('渠道卡片', 'Channel cards')"
  >
    <section v-for="section in sections" :key="section.platform">
      <h2 class="mb-2 flex items-center gap-2 text-sm font-semibold text-[var(--atelier-ink)]">
        <BrandPlatformIcon :platform="section.platform" size="1rem" />
        {{ providerLabel(section.platform) }}
      </h2>
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 2xl:grid-cols-3">
        <article
          v-for="entry in section.entries"
          :key="JSON.stringify([entry.row.group_id, entry.row.model])"
          class="atelier-surface min-w-0 space-y-3 p-3.5"
        >
          <header class="flex items-start justify-between gap-2">
            <div class="min-w-0">
              <h3 class="break-words text-sm font-semibold text-[var(--atelier-ink)]">
                {{ entry.row.group_name || providerLabel(entry.row.platform) }}
              </h3>
              <p v-if="entry.row.model" class="break-all text-xs text-[var(--atelier-ink-secondary)]">
                {{ entry.row.model }}
              </p>
            </div>
            <div class="flex shrink-0 items-center gap-1">
              <GroupWatchBellButton
                v-if="canWatch && entry.row.group_id"
                :subscribed="watchedSet.has(entry.row.group_id)"
                :busy="busySet.has(entry.row.group_id)"
                :group-name="entry.row.group_name || providerLabel(entry.row.platform)"
                @toggle="emit('toggle-watch', entry.row.group_id)"
              />
              <UiButton type="button" size="sm" variant="ghost" @click="emit('drill', entry.row)">
                {{ text('查看明细', 'View details') }}
              </UiButton>
            </div>
          </header>
          <dl class="grid grid-cols-3 gap-2 text-xs">
            <div v-for="metric in entry.metrics" :key="metric.label" class="min-w-0 rounded-lg bg-[var(--atelier-subtle)] p-2">
              <dt class="text-[var(--atelier-ink-secondary)]">{{ metric.label }}</dt>
              <dd class="mt-1 font-mono text-sm font-semibold tabular-nums text-[var(--atelier-ink)]">{{ metric.value }}</dd>
            </div>
          </dl>
          <div class="flex flex-wrap items-center justify-between gap-x-2 gap-y-1 text-xs text-[var(--atelier-ink-secondary)]">
            <span class="inline-flex items-center gap-1.5" :data-health="entry.row.health.overall">
              <Icon :name="healthIcons[entry.row.health.overall]" size="sm" :class="healthIconColors[entry.row.health.overall]" aria-hidden="true" />
              {{ healthLabel(entry.row.health.overall) }}
            </span>
            <UiButton
              v-if="entry.quality"
              type="button"
              size="sm"
              variant="secondary"
              aria-haspopup="dialog"
              @click="emit('quality', entry.row)"
            >
              {{ text('降智检测', 'Quality check') }}
            </UiButton>
            <span v-else>{{ text('所选时段', 'Selected range') }}</span>
          </div>
          <div
            v-if="entry.pulse.length"
            class="flex"
            role="group"
            :aria-label="text('历史指标，左右键切换时段', 'History, use left and right arrows to change interval')"
            @keydown.left.prevent="step(-1)"
            @keydown.right.prevent="step(1)"
          >
            <button
              v-for="(cell, index) in entry.pulse"
              :key="cell.start"
              type="button"
              class="flex h-9 min-w-0 flex-1 items-center px-px focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--atelier-focus)]"
              :tabindex="index === entry.pulse.length - 1 ? 0 : -1"
              :aria-label="`${formatTime(cell.start)} ${healthLabel(cell.health)}`"
              :aria-describedby="active?.cell === cell ? tooltipId : undefined"
              @mouseenter="show(cell, $event)"
              @mouseleave="dismissHover"
              @focus="show(cell, $event)"
              @blur="dismiss"
              @click="toggle(cell, $event)"
            >
              <span class="w-full rounded-sm" :class="[colors[cell.health], active?.cell === cell ? 'h-6' : 'h-3']" />
            </button>
          </div>
        </article>
      </div>
    </section>
  </section>
  <p v-else class="atelier-surface p-5 text-sm text-[var(--atelier-ink-secondary)]">
    {{ t('channelMonitorV2.matrix.emptyTitle') }}
  </p>
  <Teleport to="body">
    <div
      v-if="active"
      :id="tooltipId"
      role="tooltip"
      class="atelier-surface pointer-events-none fixed z-50 space-y-2 p-3 text-xs text-[var(--atelier-ink)]"
      :style="active.style"
    >
      <p class="flex flex-wrap justify-between gap-1">
        <span>{{ formatTime(active.cell.start) }}</span>
        <span>{{ healthLabel(active.cell.health) }}</span>
      </p>
      <dl v-if="active.cell.bucket" class="space-y-1">
        <div v-for="metric in historyMetrics" :key="metric.label" class="flex justify-between gap-2">
          <dt class="text-[var(--atelier-ink-secondary)]">{{ metric.label }}</dt>
          <dd class="font-mono tabular-nums">{{ metric.value }}</dd>
        </div>
      </dl>
      <p v-else>{{ text('此时段暂无数据', 'No data for this interval') }}</p>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, shallowRef, useId, watch, type CSSProperties } from 'vue'
import { useEventListener } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import type { HealthState, MonitorCoverage, MonitorMatrixBucket, MonitorMatrixRow } from '@/api/channelMonitorV2'
import GroupWatchBellButton from '@/components/monitor/GroupWatchBellButton.vue'
import { useChannelMonitorFormat } from '@/composables/useChannelMonitorFormat'
import { EXTERNAL_QUALITY_MODELS } from '@/constants/channelMonitor'
import { UiButton } from '@/ui'
import BrandPlatformIcon from '@/ui/icons/BrandPlatformIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatMonitorMs, formatMonitorPercent } from './monitorFormat'

const props = defineProps<{
  rows: MonitorMatrixRow[]
  coverage: MonitorCoverage
  canWatch: boolean
  watchedGroupIds: number[]
  watchBusyGroupIds: number[]
  qualityGroupIds?: number[]
}>()
const emit = defineEmits<{
  drill: [row: MonitorMatrixRow]
  quality: [row: MonitorMatrixRow]
  'toggle-watch': [groupId: number]
}>()
const { locale, t } = useI18n()
const { providerLabel } = useChannelMonitorFormat()
const watchedSet = computed(() => new Set(props.watchedGroupIds))
const busySet = computed(() => new Set(props.watchBusyGroupIds))
const qualitySet = computed(() => new Set(props.qualityGroupIds))
const timeFormat = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'short', timeStyle: 'short' }))
const colors: Record<HealthState, string> = {
  healthy: 'bg-emerald-500',
  warning: 'bg-amber-500',
  critical: 'bg-red-500',
  unknown: 'bg-[var(--atelier-border-strong)]',
}
const healthIcons: Record<HealthState, 'checkCircle' | 'exclamationTriangle' | 'xCircle' | 'infoCircle'> = {
  healthy: 'checkCircle',
  warning: 'exclamationTriangle',
  critical: 'xCircle',
  unknown: 'infoCircle',
}
const healthIconColors: Record<HealthState, string> = {
  healthy: 'text-[var(--atelier-ok)]',
  warning: 'text-[var(--atelier-warn)]',
  critical: 'text-[var(--atelier-err)]',
  unknown: 'text-[var(--atelier-ink-muted)]',
}

function text(zh: string, en: string) {
  return locale.value.startsWith('zh') ? zh : en
}

function healthLabel(health: HealthState) {
  return {
    healthy: text('正常', 'Healthy'),
    warning: text('有波动', 'Degraded'),
    critical: text('严重异常', 'Critical'),
    unknown: text('样本不足', 'Insufficient samples'),
  }[health]
}

function formatTime(timestamp: number) {
  return timeFormat.value.format(timestamp)
}

const slotStarts = computed(() => {
  const step = props.coverage.bucket_seconds * 1000
  const start = Date.parse(props.coverage.requested_start)
  const end = Date.parse(props.coverage.requested_end || props.coverage.data_through)
  const count = Math.min(30, Math.ceil(end / step) - Math.floor(start / step))
  if (!(count > 0) || !(step > 0)) return []
  const last = Math.ceil(end / step) - 1
  return Array.from({ length: count }, (_, index) => (last - count + 1 + index) * step)
})

function cardEntry(row: MonitorMatrixRow) {
  const metrics = row.metrics
  const samples = row.health.overall !== 'unknown' || row.health.score != null
  const buckets = new Map(row.buckets.map(bucket => [Date.parse(bucket.bucket_start), bucket]))
  return {
    row,
    quality: row.platform === 'openai' && row.group_id != null && qualitySet.value.has(row.group_id) &&
      (!row.model || EXTERNAL_QUALITY_MODELS.includes(row.model)),
    metrics: [
      { label: t('channelMonitorV2.metrics.successRate'), value: samples ? formatMonitorPercent(1 - metrics.error_rate) : '—' },
      { label: t('channelMonitorV2.metrics.ttft'), value: formatMonitorMs(metrics.ttft.p50_ms) },
      { label: t('channelMonitorV2.metrics.cacheRate'), value: samples ? formatMonitorPercent(metrics.cache_rate) : '—' },
    ],
    pulse: slotStarts.value.map((start): HistoryCell => {
      const bucket = buckets.get(start)
      return { start, bucket, health: bucket?.health.overall ?? 'unknown' }
    }),
  }
}

const sections = computed(() => {
  const grouped = new Map<string, Array<ReturnType<typeof cardEntry>>>()
  for (const row of props.rows) {
    const entries = grouped.get(row.platform) ?? []
    entries.push(cardEntry(row))
    grouped.set(row.platform, entries)
  }
  return [...grouped]
    .sort(([first], [second]) => Number(second === 'openai') - Number(first === 'openai'))
    .map(([platform, entries]) => ({ platform, entries }))
})

type HistoryCell = { start: number; bucket?: MonitorMatrixBucket; health: HealthState }
const tooltipId = useId()
const active = shallowRef<{
  cell: HistoryCell
  anchor: HTMLElement
  pinned: boolean
  style: CSSProperties
}>()
const historyMetrics = computed(() => {
  const bucket = active.value?.cell.bucket
  if (!bucket) return []
  const { metrics, health } = bucket
  // Public responses redact request and token counts, but retain rates.
  const samples = health.overall !== 'unknown' || health.score != null ||
    metrics.ttft.p50_ms != null || metrics.error_rate > 0 || metrics.cache_rate > 0
  return [
    { label: text('可用率', 'Availability'), value: samples ? formatMonitorPercent(1 - metrics.error_rate) : '—' },
    { label: t('channelMonitorV2.metrics.cacheRate'), value: samples ? formatMonitorPercent(metrics.cache_rate) : '—' },
    { label: text('首字延迟（中位数）', 'Median TTFT'), value: formatMonitorMs(metrics.ttft.p50_ms) },
  ]
})

function show(cell: HistoryCell, event: Event, pinned = false) {
  const anchor = event.currentTarget as HTMLElement
  if (!pinned && active.value?.pinned && active.value.anchor === anchor) return
  const rect = anchor.getBoundingClientRect()
  const width = Math.min(240, window.innerWidth - 24)
  const left = Math.max(12, Math.min(rect.left + rect.width / 2 - width / 2, window.innerWidth - width - 12))
  const position = rect.top >= 150 ? { bottom: `${window.innerHeight - rect.top + 4}px` } : { top: `${rect.bottom + 4}px` }
  active.value = { anchor, cell, pinned, style: { width: `${width}px`, left: `${left}px`, ...position } }
}

function toggle(cell: HistoryCell, event: Event) {
  if (active.value?.cell === cell && active.value.pinned) dismiss()
  else show(cell, event, true)
}

function step(direction: number) {
  const button = document.activeElement
  const next = direction > 0 ? button?.nextElementSibling : button?.previousElementSibling
  if (next instanceof HTMLButtonElement) next.focus({ preventScroll: true })
}

function dismiss() { active.value = undefined }
function dismissHover() {
  if (!active.value?.pinned && active.value?.anchor !== document.activeElement) dismiss()
}
watch(sections, dismiss)
useEventListener(document, 'keydown', event => {
  if (event.key === 'Escape') dismiss()
})
useEventListener(document, 'pointerdown', event => {
  if (!active.value?.anchor.contains(event.target as Node)) dismiss()
})
useEventListener(window, 'scroll', dismiss, true)
useEventListener(window, 'resize', dismiss)
</script>
