<template>
  <section
    v-if="sections.length"
    class="space-y-5"
    :aria-label="text('渠道卡片', 'Channel cards')"
  >
    <section v-for="section in sections" :key="section.platform">
      <header class="provider">
        <span class="icon"><BrandPlatformIcon :platform="section.platform" size="1.3rem" /></span>
        <h2>{{ providerLabel(section.platform) }}</h2><span class="count">{{ section.entries.length }}</span>
      </header>
      <div class="cards">
        <article v-for="entry in section.entries" :key="JSON.stringify([entry.row.group_id, entry.row.model])" class="monitor-card">
          <header class="identity">
            <span class="icon"><BrandPlatformIcon :platform="section.platform" size="1.35rem" /></span>
            <div class="min-w-0 flex-1">
              <h3><button type="button" :title="text('查看明细', 'View details')" @click="emit('drill', entry.row)">{{ entry.row.group_name || providerLabel(entry.row.platform) }}</button></h3>
              <div class="badges">
                <span>{{ providerLabel(section.platform) }}</span>
                <span v-if="entry.row.group_id && rates[entry.row.group_id] != null">{{ text('用户倍率', 'Rate') }} {{ rates[entry.row.group_id] }}×</span>
                <code v-if="entry.row.model">{{ entry.row.model }}</code>
              </div>
            </div>
            <GroupWatchBellButton
              v-if="canWatch && entry.row.group_id"
              :subscribed="watchedSet.has(entry.row.group_id)"
              :busy="busySet.has(entry.row.group_id)"
              :group-name="entry.row.group_name || providerLabel(entry.row.platform)"
              @toggle="emit('toggle-watch', entry.row.group_id)"
            />
            <span class="condition" :data-health="entry.row.health.overall">
              <Icon :name="healthIcons[entry.row.health.overall]" size="xs" aria-hidden="true" />
              {{ healthLabel(entry.row.health.overall) }}
            </span>
          </header>
          <dl class="metrics">
            <div v-for="metric in entry.metrics" :key="metric.label">
              <dt>{{ metric.label }}</dt>
              <dd :data-health="metric.health">{{ metric.value }}</dd>
            </div>
          </dl>
          <div class="record-label">
            <button type="button" @click="emit('drill', entry.row)">{{ text('近 ', 'Last ') }}{{ entry.pulse.length }}{{ text(' 次记录', ' intervals') }} · <span>{{ text('查看明细', 'View details') }} ↗</span></button>
            <span v-if="seconds">{{ seconds }}s {{ text('后刷新', 'to refresh') }}</span>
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
              class="flex h-7 min-w-0 flex-1 items-center px-0.5 focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--atelier-focus)]"
              :tabindex="index === entry.pulse.length - 1 ? 0 : -1"
              :aria-label="`${formatTime(cell.start)} ${healthLabel(cell.health)}`"
              :aria-describedby="active?.cell === cell ? tooltipId : undefined"
              @mouseenter="show(cell, $event)"
              @mouseleave="dismissHover"
              @focus="show(cell, $event)"
              @blur="dismiss"
              @click="toggle(cell, $event)"
            >
              <span class="w-full rounded-sm" :class="[colors[cell.health], active?.cell === cell ? 'h-6' : 'h-5']" />
            </button>
          </div>
          <div class="ends" aria-hidden="true"><span>PAST</span><span>NOW</span></div>
          <GroupQuality v-if="entry.quality && entry.row.group_id" :group-id="entry.row.group_id" :initial-model="entry.row.model"
            :refresh="nextRefresh" @open="(model, id, candy) => open(entry.row, model, id, candy)" />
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
import { useEventListener, useNow } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import type { HealthState, MonitorCoverage, MonitorMatrixBucket, MonitorMatrixRow } from '@/api/channelMonitorV2'
import GroupWatchBellButton from '@/components/monitor/GroupWatchBellButton.vue'
import { useChannelMonitorFormat } from '@/composables/useChannelMonitorFormat'
import { EXTERNAL_QUALITY_MODELS } from '@/constants/channelMonitor'
import GroupQuality from './GroupQuality.vue'
import { userGroupsAPI } from '@/api/groups'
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
  nextRefresh?: number
}>()
const emit = defineEmits<{
  drill: [row: MonitorMatrixRow]
  quality: [row: MonitorMatrixRow, eventId?: string | number, candy?: boolean]
  'toggle-watch': [groupId: number]
}>()
function open(row: MonitorMatrixRow, model: string, id?: number | string, candy?: boolean) {
  const target = { ...row, model }
  if (id != null || candy) emit('quality', target, id, candy)
  else emit('quality', target)
}
const now = useNow({ interval: 1000 })
const seconds = computed(() => Math.max(0, Math.ceil(((props.nextRefresh || 0) - now.value.getTime()) / 1000)))
const rates = shallowRef<Record<number, number>>({})
watch(() => !!props.qualityGroupIds?.length, async (enabled, _, cleanup) => {
  rates.value = {}
  if (!enabled) return
  let cancelled = false
  cleanup(() => { cancelled = true })
  try {
    const [groups, custom] = await Promise.all([userGroupsAPI.getAvailable(), userGroupsAPI.getUserGroupRates()])
    if (!cancelled) rates.value = Object.fromEntries(groups.map(g => [g.id, custom[g.id] ?? g.rate_multiplier]))
  } catch { /* Omit unverified prices when the catalog is unavailable. */ }
}, { immediate: true })
const { locale, t } = useI18n()
const { providerLabel } = useChannelMonitorFormat()
const watchedSet = computed(() => new Set(props.watchedGroupIds))
const busySet = computed(() => new Set(props.watchBusyGroupIds))
const qualitySet = computed(() => new Set(props.qualityGroupIds))
const timeFormat = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'short', timeStyle: 'short' }))
const colors: Record<HealthState, string> = {
  healthy: 'bg-[var(--signal-green)]',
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

function text(zh: string, en: string) {
  return locale.value.startsWith('zh') ? zh : en
}

function healthLabel(health: HealthState) {
  return {
    healthy: text('健康', 'Healthy'),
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
  const count = Math.min(18, Math.ceil(end / step) - Math.floor(start / step))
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
      { label: t('channelMonitorV2.metrics.cacheRate'), value: samples ? formatMonitorPercent(metrics.cache_rate) : '—', health: undefined },
      { label: text('可用率', 'Availability'), value: samples ? formatMonitorPercent(1 - metrics.error_rate) : '—', health: row.health.error_rate },
      { label: text('首 TOKEN · P50', 'TTFT · P50'), value: formatMonitorMs(metrics.ttft.p50_ms), health: row.health.ttft },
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
    .map(([platform, entries]) => ({ platform, entries: entries.sort((a, b) => Number(b.quality) - Number(a.quality)) }))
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
<style scoped>
.provider, .identity, .condition, .badges, .record-label, .ends { display: flex; align-items: center; gap: 10px; }
.provider { margin-bottom: 12px; font-size: 20px; color: var(--atelier-ink); font-weight: 700; }
.icon { display: grid; place-items: center; background: var(--atelier-plat-openai-bg); width: 39px; height: 39px; border-radius: 13px; flex: none; }
.count { border-radius: 20px; background: var(--atelier-surface); font-size: 12px; color: var(--atelier-ink-secondary); padding: 3px 10px; }
.cards { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 20px; align-items: start; }
.monitor-card {
  --signal-green: color-mix(in srgb, var(--atelier-ok) 22%, #0bc997);
  padding: clamp(16px, 1.25vw, 24px); border-radius: 26px; min-width: 0; background: var(--atelier-surface);
  color: var(--atelier-ink); box-shadow: 0 9px 32px -14px var(--atelier-border-strong);
}
.identity { align-items: flex-start; gap: 8px; }
.identity .icon { margin-right: 3px; }
h3 { font-size: clamp(15px, .95vw, 18px); font-weight: 680; line-height: 1.4; overflow-wrap: anywhere; }
h3 button { text-align: left; }
h3 button:hover, .record-label button:hover { text-decoration: underline; }
.badges { flex-wrap: wrap; gap: 5px; font-size: 11px; margin-top: 5px; color: var(--atelier-plat-openai); }
.badges span { padding: 2px 6px; border-radius: 5px; background: var(--atelier-plat-openai-bg); }
.badges span + span { font-variant-numeric: tabular-nums; background: color-mix(in srgb, var(--atelier-plat-openai-bg) 60%, transparent); }
.badges code { word-break: break-all; }
.condition { flex: none; gap: 4px; border-radius: 20px; padding: 5px 9px; font-size: 11px; font-weight: 600; background: var(--atelier-subtle); }
[data-health=healthy] { color: var(--atelier-ok); }
[data-health=warning] { color: var(--atelier-warn); }
[data-health=critical] { color: var(--atelier-err); }
.condition[data-health=healthy] { background: var(--atelier-ok-bg); }
.condition[data-health=warning] { background: var(--atelier-warn-bg); }
.condition[data-health=critical] { background: var(--atelier-err-bg); }
.metrics { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; margin: 21px 0 14px; }
.metrics div { padding: 12px; background: color-mix(in srgb, var(--atelier-subtle) 25%, transparent); border-radius: 16px; border: 1px solid var(--atelier-border); }
dt, .record-label, .ends { font-size: 11px; font-weight: 550; color: var(--atelier-ink-muted); }
dd { margin-top: 10px; font: 650 18px/1.35 ui-monospace, monospace; }
.record-label, .ends { justify-content: space-between; font-variant-numeric: tabular-nums; }
.record-label { margin: 0 1px 3px; }
.ends { font-size: 9px; letter-spacing: .08em; margin-inline: 2px; }
section.space-y-5 { container-type: inline-size; position: relative; isolation: isolate; }
section.space-y-5::before { content: ''; position: absolute; z-index: -1; inset: -14px -10px 0; background: radial-gradient(ellipse 85% 560px at 34% 0%, color-mix(in srgb, var(--atelier-plat-openai-bg) 80%, transparent), transparent); pointer-events: none; }
.record-label span { color: var(--atelier-ink-muted); }
@container (max-width: 1260px) { .cards { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; } }
@container (max-width: 804px) { .cards { grid-template-columns: minmax(0, 1fr); } }
@container (max-width: 395px) { .identity { gap: 4px; } .identity .icon { width: 32px; height: 32px; } .metrics { gap: 5px; } .metrics div { padding: 10px 6px; border-radius: 12px; } dt { font-size: 10px; } dd { font-size: 16px; } .monitor-card { border-radius: 20px; padding: 14px; } }
</style>
