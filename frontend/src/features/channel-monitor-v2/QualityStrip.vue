<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useEventListener } from '@vueuse/core'
import type { QualityPoint } from '@/api/externalQuality'

const props = defineProps<{ points: QualityPoint[]; candy?: boolean }>()
const emit = defineEmits<{ details: [] }>()
const { locale } = useI18n()
const text = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const time = (t: number) => new Date(t * 1000).toLocaleTimeString(locale.value, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
const title = computed(() => props.candy ? text('糖果测试', 'Candy test') : text('指纹测试', 'Fingerprint test'))
const labels = computed(() => props.candy
  ? [text('正确', 'Correct'), text('答错或格式不符', 'Wrong or invalid format'), text('请求失败或未完成', 'Failed or incomplete')]
  : [text('评分 ≥ 50%', 'Score ≥ 50%'), text('评分 < 50%', 'Score < 50%'), text('未测、采样中或暂无评分', 'Pending or unscored')])
const rows = computed(() => props.points.slice(0, 100).map(point => {
  const state = props.candy ? (point.state === 'correct' ? 0 : point.state === 'incorrect' ? 1 : 2)
    : point.score == null ? 2 : point.score >= 50 ? 0 : 1
  let label = labels.value[state]
  if (!props.candy && point.score != null && (point.state === 'match' || point.state === 'different')) {
    const match = point.state === 'match' ? text('匹配', 'Match') : text('不同', 'Different')
    label = [match, point.prediction].filter(Boolean).join(' ') + ' · ' + point.score + '%'
  }
  return { state, label: time(point.t) + ' · ' + label }
}))
const summary = computed(() => {
  const count = rows.value.length
  if (!count) return text('暂无记录', 'No records')
  if (!props.candy) return rows.value[0].label
  const correct = rows.value.filter(row => row.state === 0).length
  return correct + ' / ' + count + text(' 正确 · ', ' correct · ') + Math.round(1000 * correct / count) / 10 + '%'
})
const id = useId()
const active = ref<{ index: number; x: number; y: number }>()
const strip = ref<HTMLElement>()
function hide() { active.value = undefined }
function show(index: number) {
  const box = strip.value?.getBoundingClientRect()
  if (!box || !rows.value.length) return
  const i = Math.max(0, Math.min(rows.value.length - 1, index))
  const x = box.right - (i + .5) * box.width / 100
  active.value = { index: i, x: Math.max(128, Math.min(window.innerWidth - 128, x)), y: box.top < 48 ? box.bottom + 42 : box.top - 5 }
}
function point(e: PointerEvent) {
  const box = strip.value?.getBoundingClientRect()
  if (!box) return
  const index = Math.floor((box.right - e.clientX) * 100 / box.width)
  if (index >= rows.value.length) hide()
  else show(index)
}
watch(rows, hide)
useEventListener(window, 'scroll', hide, true)
useEventListener(window, 'resize', hide)
</script>
<template>
  <section class="signal">
    <div class="heading">
      <button v-if="candy" type="button" @click="emit('details')">{{ title }}</button>
      <strong v-else>{{ title }}</strong>
      <span>{{ text('近 ', 'Last ') }}{{ rows.length }}{{ text(' 次', '') }}</span>
      <span class="summary">{{ summary }}</span>
    </div>
    <div ref="strip" class="strip" role="slider" :tabindex="rows.length ? 0 : -1" :aria-label="title"
      :aria-valuemin="0" :aria-valuemax="Math.max(0, rows.length - 1)" :aria-valuenow="Math.max(0, rows.length - 1 - (active?.index || 0))"
      :aria-valuetext="rows[active?.index || 0]?.label || summary" :aria-describedby="active ? id : undefined"
      @pointermove="point" @pointerdown="point" @pointerleave="hide" @focus="show(0)" @blur="hide" @keydown.esc="hide"
      @keydown.left.prevent="show((active?.index || 0) + 1)" @keydown.right.prevent="show((active?.index || 0) - 1)"
      @keydown.home.prevent="show(rows.length - 1)" @keydown.end.prevent="show(0)">
      <i v-for="n in 100" :key="n" :data-state="rows[n - 1]?.state ?? 2" :class="{ marked: active?.index === n - 1 }" />
    </div>
    <div class="legend"><span v-for="(label, i) in labels" :key="i"><i :data-state="i" />{{ label }}</span></div>
    <Teleport to="body">
      <div v-if="active && rows[active.index]" :id="id" role="tooltip" class="signal-tip" :style="{left: active.x + 'px', top: active.y + 'px'}">{{ rows[active.index].label }}</div>
    </Teleport>
  </section>
</template>
<style scoped>
.signal { margin-top: 13px; font-size: 12px; font-variant-numeric: tabular-nums; }
.heading, .legend { display: flex; align-items: center; flex-wrap: wrap; gap: 3px 8px; color: var(--atelier-ink-muted); }
.heading strong, .heading button { font-weight: 650; color: var(--atelier-ink); }
.heading button:hover { text-decoration: underline; }
.summary { margin-left: auto; color: var(--atelier-ink-secondary); }
.strip { display: flex; flex-direction: row-reverse; height: 22px; align-items: end; gap: clamp(.8px, .23cqw, 2px); margin: 6px 0 5px; touch-action: pan-y; cursor: crosshair; }
i { display: inline-block; border-radius: 3px; background: var(--signal-green); }
.strip i { height: 100%; flex: 1; }
i[data-state="1"] { background: #e99511; }
i[data-state="2"] { background: #94a3b8; }
.strip i[data-state="1"], .strip i[data-state="2"] { height: 38%; }
.strip i[data-state="2"] { opacity: .55; }
.strip i.marked { outline: 2px solid var(--atelier-ink); opacity: 1; }
.legend { font-size: 11px; gap: 2px 12px; }
.legend i { width: 6px; height: 6px; margin: 0 4px 1px 0; }
.signal-tip { position: fixed; z-index: 100; transform: translate(-50%, -100%); color: white; background: #202837; border-radius: 8px; padding: 6px 10px; font-size: 12px; font-weight: 600; max-width: 248px; pointer-events: none; box-shadow: var(--atelier-shadow-md); }
.signal-tip::after { content: ''; position: absolute; top: 100%; left: 50%; margin-left: -5px; border: 5px solid transparent; border-top-color: #202837; }
@container (max-width: 370px) { .legend { gap: 2px 7px; font-size: 10px; } .heading { font-size: 11px; } }
</style>
