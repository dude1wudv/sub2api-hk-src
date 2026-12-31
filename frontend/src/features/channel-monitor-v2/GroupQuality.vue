<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDocumentVisibility, useElementVisibility, usePreferredReducedMotion, useResizeObserver } from '@vueuse/core'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import { getExternalQuality, type ExternalQualityReport } from '@/api/externalQuality'
import { EXTERNAL_QUALITY_MODELS as models } from '@/constants/channelMonitor'
import QualityStrip from './QualityStrip.vue'

const props = defineProps<{ groupId: number; initialModel?: string; refresh?: number }>()
const emit = defineEmits<{ open: [model: string, eventId?: number | string, candy?: boolean] }>()
const { locale } = useI18n()
const text = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const model = ref(props.initialModel || models[0])
const options = models.map(value => ({ label: value, value }))
const root = ref<HTMLElement>()
const visible = useElementVisibility(root)
const visibility = useDocumentVisibility()
const reduced = usePreferredReducedMotion()
const paused = ref(false)
const hovering = ref(false)
const report = shallowRef<ExternalQualityReport>()
const error = ref('')
const loading = ref(false)
const signals = computed(() => report.value?.signals?.[model.value])
const pics = computed(() => {
  const events = report.value?.events.filter(event => event.model_id === model.value) || []
  return (signals.value?.pics || []).filter(pic => pic.src.startsWith('data:image/svg+xml;base64,') && pic.t * 1000 >= Date.now() - 7200000)
    .slice(0, 10).reverse().map(pic => ({ ...pic, event: events.find(event => Math.round(Date.parse(event.created_at) / 1000) === pic.t) }))
    .filter(pic => pic.event)
})
const stale = computed(() => [signals.value?.candy?.[0], signals.value?.fingerprints?.[0]].some(sample => sample && sample.t * 1000 < Date.now() - 7200000))
const clock = (t: number) => new Date(t * 1000).toLocaleTimeString(locale.value, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
let request: AbortController | undefined
let loadedAt = 0
async function load() {
  if (!visible.value || visibility.value === 'hidden' || loading.value) return
  const controller = new AbortController()
  request = controller
  loading.value = true
  error.value = ''
  try {
    const data = await getExternalQuality(props.groupId, controller.signal, model.value)
    if (controller.signal.aborted) return
    if (data.group_id !== props.groupId) throw new Error('Unexpected quality group')
    report.value = data
    loadedAt = Date.now()
  } catch (e) {
    if (controller.signal.aborted) return
    if ((e as { status?: number })?.status === 403) {
      report.value = undefined
      error.value = text('无权查看此分组', 'Access denied')
    } else error.value = text('检测结果更新失败，点击重试', 'Refresh failed. Retry')
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}
watch(model, () => {
  request?.abort()
  report.value = undefined
  loading.value = false
  loadedAt = 0
  void load()
})
watch([visible, visibility, () => props.refresh], () => {
  if (!report.value || Date.now() - loadedAt >= 60000) void load()
}, { immediate: true })
onBeforeUnmount(() => request?.abort())

const rail = ref<HTMLElement>()
const start = ref(0)
const max = computed(() => Math.max(0, pics.value.length - 3))
function move(index: number, smooth = true) {
  const el = rail.value
  if (!el) return
  const next = Math.max(0, Math.min(max.value, index))
  el.scrollTo({ left: next * (el.clientWidth + 6) / 3, behavior: smooth && reduced.value !== 'reduce' ? 'smooth' : 'instant' })
  start.value = next
}
watch(pics, () => move(max.value, false), { flush: 'post' })
useResizeObserver(rail, () => move(start.value, false))
function syncScroll() {
  const el = rail.value
  if (el) start.value = Math.round(3 * el.scrollLeft / (el.clientWidth + 6))
}
const autoplay = computed(() => visible.value && visibility.value === 'visible' && !paused.value && !hovering.value && reduced.value !== 'reduce' && max.value > 0)
watch(autoplay, (enabled, _, cleanup) => {
  if (!enabled) return
  const timer = setInterval(() => move(start.value === 0 ? max.value : start.value - 1), 5000)
  cleanup(() => clearInterval(timer))
})
let dragX = 0
let initialOffset = 0
let dragged = false
function begin(e: PointerEvent) {
  dragged = false
  if (!rail.value || e.pointerType !== 'mouse' || e.button !== 0) return
  dragX = e.clientX
  initialOffset = rail.value.scrollLeft
}
function drag(e: PointerEvent) {
  const el = rail.value
  if (!el || e.pointerType !== 'mouse' || e.buttons !== 1 || Math.abs(e.clientX - dragX) < 5) return
  dragged = true
  if (!el.hasPointerCapture(e.pointerId)) el.setPointerCapture(e.pointerId)
  el.scrollLeft = initialOffset + dragX - e.clientX
}
</script>
<template>
  <section ref="root" class="tests" :aria-label="text('降智检测', 'Quality check')">
    <div class="line">
      <strong>{{ text('检测模型', 'Test model') }}</strong>
      <Select v-model="model" class="model" :options="options" :searchable="false" :aria-label="text('检测模型', 'Test model')">
        <template #selected><span class="choice"><Icon name="cube" size="sm" />{{ model }}</span></template>
      </Select>
    </div>
    <button v-if="error" type="button" class="notice" @click="load">{{ error }}</button>
    <p v-else-if="stale" class="notice">{{ text('部分检测超过 2 小时未更新', 'Some results are over two hours old') }}</p>
    <template v-if="signals">
      <QualityStrip candy :points="signals.candy || []" @details="emit('open', model, undefined, true)" />
      <QualityStrip :points="signals.fingerprints || []" />
    </template>
    <p v-else-if="!error" class="empty" role="status">{{ loading || !report ? text('正在加载检测记录…', 'Loading tests…') : text('暂无糖果和指纹记录', 'No candy or fingerprint data') }}</p>
    <div class="line gallery-title">
      <strong>{{ text('鹈鹕测试', 'Pelican test') }}</strong>
      <button type="button" aria-haspopup="dialog" :aria-label="text('降智检测详情', 'Quality details')" @click="emit('open', model)">{{ text('详情 ↗', 'Details ↗') }}</button>
    </div>
    <template v-if="pics.length">
      <div ref="rail" class="rail" @mouseenter="hovering = true" @mouseleave="hovering = false" @focusin="hovering = true" @focusout="hovering = false"
        @pointerdown="begin" @pointermove="drag" @scroll.passive="syncScroll" @keydown.left.prevent="move(start - 1)" @keydown.right.prevent="move(start + 1)">
        <button v-for="pic in pics" :key="pic.t" type="button" :aria-label="text('查看鹈鹕作品 ', 'View pelican ') + clock(pic.t)"
          @click="($event.detail === 0 || !dragged) && emit('open', model, pic.event?.id)">
          <img :src="pic.src" alt="" draggable="false" loading="lazy" />
          <time>{{ clock(pic.t) }}</time>
        </button>
      </div>
      <div class="footer">
        <span>{{ text('近 2 小时 · ', 'Last 2h · ') }}{{ pics.length }}{{ text(' 张', ' images') }}</span>
        <button v-if="max && reduced !== 'reduce'" type="button" @click="paused = !paused">{{ paused ? text('继续播放', 'Resume') : text('暂停动画', 'Pause') }}</button>
        <span class="drag">{{ text('左右拖动', 'Drag') }}</span>
        <button type="button" class="arrow" :disabled="start === 0" :aria-label="text('上一张', 'Previous')" @click="move(start - 1)"><Icon name="chevronLeft" size="xs" /></button>
        <button type="button" class="arrow" :disabled="start >= max" :aria-label="text('下一张', 'Next')" @click="move(start + 1)"><Icon name="chevronRight" size="xs" /></button>
      </div>
    </template>
    <p v-else-if="!loading && report" class="empty">{{ text('近 2 小时暂无预览，可查看历史详情', 'No preview in the last 2h. Open details for history.') }}</p>
  </section>
</template>
<style scoped>
.tests { border-top: 1px solid var(--atelier-border); padding-top: 13px; margin-top: 15px; container-type: inline-size; }
.line, .footer, .choice { display: flex; align-items: center; gap: 8px; }
.line { justify-content: space-between; font-size: 14px; }
.line strong { font-weight: 650; }
.model { width: min(212px, 65%); }
.model :deep(.select-trigger) { min-height: 38px; border-radius: 12px; border-color: var(--atelier-border); }
.choice { font-size: 14px; color: var(--atelier-ink); }
.choice :deep(svg), .line button, .footer button { color: var(--atelier-plat-openai); }
.gallery-title { margin: 15px 0 9px; padding-top: 12px; border-top: 1px solid var(--atelier-border); }
.gallery-title button, .notice { font-size: 12px; padding-block: 4px; }
.notice { color: var(--atelier-warn); }
.empty { padding: 18px 0; color: var(--atelier-ink-muted); font-size: 12px; text-align: center; }
.rail { display: flex; gap: 6px; overflow-x: auto; scrollbar-width: none; overscroll-behavior-inline: contain; scroll-snap-type: x proximity; user-select: none; }
.rail button { position: relative; flex: 0 0 calc((100% - 12px) / 3); aspect-ratio: 1.48; min-width: 0; background: var(--atelier-subtle); border-radius: 12px; overflow: hidden; cursor: grab; scroll-snap-align: start; }
.rail button:focus-visible { outline-offset: -3px; }
.rail button:active { cursor: grabbing; }
.rail img { width: 100%; height: 100%; position: absolute; inset: 0; object-fit: cover; pointer-events: none; }
.rail time { position: absolute; right: 4px; bottom: 4px; font-size: 11px; font-variant-numeric: tabular-nums; color: white; background: #172331bf; padding: 1px 5px; border-radius: 6px; }
.footer { margin-top: 5px; font-size: 11px; color: var(--atelier-ink-muted); gap: 6px; }
.drag { margin-left: auto; }
.arrow { display: grid; place-items: center; background: var(--atelier-subtle); width: 26px; height: 24px; border-radius: 7px; }
.arrow:disabled { opacity: .45; }
@container (max-width: 345px) { .drag { font-size: 0; } .choice { font-size: 12px; } .rail button { border-radius: 8px; } }
@media (prefers-reduced-motion: reduce) { .model :deep(*) { transition: none; } }
</style>
