<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { getExternalQuality, getExternalQualityArtwork, type ExternalQualityEvent, type ExternalQualityReport } from '@/api/externalQuality'
import { EXTERNAL_QUALITY_MODELS as models } from '@/constants/channelMonitor'
import { qualityArtifactPlayableDocument } from '@/utils/qualityArtifact'
const props = defineProps<{ groupId: number; groupName: string; initialModel?: string; initialId?: number | string; initialCandy?: boolean }>()
const emit = defineEmits<{ (event: 'close'): void }>()
const { locale } = useI18n()
const text = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const report = ref<ExternalQualityReport | null>(null)
const loading = ref(false), failed = ref(false), forbidden = ref(false), artworkLoading = ref(false), artworkFailed = ref(false)
const preferredModel = ref(props.initialModel && models.includes(props.initialModel) ? props.initialModel : null)
const selectedId = ref<string | number | null>(props.initialId ?? null), rawArtwork = ref('')
const candyTab = ref(!!props.initialCandy)
const preview = ref(!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches), showSource = ref(false), fit = ref(true)
const playback = ref(0)
let reportController: AbortController | undefined, artworkController: AbortController | undefined
let timer: ReturnType<typeof setInterval> | undefined
let alive = true
const selectedModel = computed(() => preferredModel.value ?? report.value?.events.find(event => models.includes(event.model_id))?.model_id ?? models[0])
const candy = computed(() => report.value?.signals?.[selectedModel.value]?.candy ?? [])
const correct = computed(() => candy.value.filter(point => point.state === 'correct').length)
const candyResult = (state: string) => state === 'correct' ? text('正确', 'Correct') : state === 'incorrect' ? text('答错或格式不符', 'Wrong or invalid format') : text('请求失败或未完成', 'Failed or incomplete')
const events = computed(() => (report.value?.events ?? []).filter(event => event.model_id === selectedModel.value).slice(0, 10))
const selected = computed(() => events.value.find(event => event.id === selectedId.value) ?? events.value[0] ?? null)
const modelStale = computed(() => {
  const latest = Math.max(...events.value.map(event => Date.parse(event.finished_at ?? event.created_at)))
  return events.value.length > 0 && Date.now() - latest > 2 * 60 * 60 * 1000
})
const safeDocument = computed(() => preview.value && !showSource.value ? qualityArtifactPlayableDocument(rawArtwork.value) : null)
const date = (value?: string | null) => value ? new Date(value).toLocaleString(locale.value) : '—'
const duration = (event: ExternalQualityEvent) => event.duration_ms == null ? '—' : `${(event.duration_ms / 1000).toFixed(1)}s`
const verdict = (event: ExternalQualityEvent) => event.status === 'completed' ? text('生成完成 · 待对比', 'Generated · awaiting review') : event.status === 'success' ? text('正常', 'Passed') : text('降智', 'Degraded')
function selectModel(model: string) {
  preferredModel.value = model
  selectedId.value = null
}
function selectEvent(event: ExternalQualityEvent) {
  preferredModel.value = event.model_id
  selectedId.value = event.id === events.value[0]?.id ? null : event.id
}
function restartPreview() {
  showSource.value = false
  preview.value = true
  playback.value++
}
function clearArtwork() { artworkController?.abort(); rawArtwork.value = ''; artworkLoading.value = false; artworkFailed.value = false }
async function loadArtwork() {
  clearArtwork()
  const event = selected.value
  if (!alive || candyTab.value || !event || (!preview.value && !showSource.value)) return
  if (event.response_text) { rawArtwork.value = event.response_text; return }
  if (!event.has_artwork) return
  const controller = new AbortController(); artworkController = controller; artworkLoading.value = true
  try {
    const result = await getExternalQualityArtwork(props.groupId, event.id, controller.signal)
    if (alive && !controller.signal.aborted && selected.value?.id === event.id) rawArtwork.value = result.response_text
  } catch { if (alive && !controller.signal.aborted) artworkFailed.value = true }
  finally { if (alive && !controller.signal.aborted) artworkLoading.value = false }
}
async function refresh() {
  if (!alive || document.hidden || loading.value) return
  reportController?.abort()
  const controller = new AbortController(); reportController = controller; loading.value = true; failed.value = false
  try {
    const result = await getExternalQuality(props.groupId, controller.signal)
    if (!alive || controller.signal.aborted) return
    forbidden.value = false
    report.value = result
    if (!events.value.some(event => event.id === selectedId.value)) selectedId.value = null
  } catch (error) {
    if (!alive || controller.signal.aborted) return
    forbidden.value = (error as { status?: number } | null)?.status === 403
    if (forbidden.value) report.value = null
    else failed.value = true
  }
  finally { if (alive && !controller.signal.aborted) loading.value = false }
}
function close() { alive = false; clearInterval(timer); reportController?.abort(); clearArtwork(); emit('close') }
watch([() => selected.value?.id, candyTab], () => { void loadArtwork() })
watch([preview, showSource], () => {
  if ((preview.value || showSource.value) && !rawArtwork.value && !artworkLoading.value) void loadArtwork()
})
onMounted(() => { void refresh(); timer = setInterval(() => { void refresh() }, 60000) })
onBeforeUnmount(() => { alive = false; clearInterval(timer); reportController?.abort(); clearArtwork() })
</script>
<template>
  <BaseDialog :show="true" :title="`${text('降智检测', 'Quality check')} · ${groupName}`" width="full" @close="close">
    <div class="quality-workspace">
      <div class="quality-intro">
        <div v-if="!forbidden" class="quality-switch">
          <button type="button" class="quality-control" :aria-pressed="!candyTab" @click="candyTab = false">{{ text('鹈鹕测试', 'Pelican test') }}</button>
          <button v-if="report?.signals || candyTab" type="button" class="quality-control" :aria-pressed="candyTab" @click="candyTab = true">{{ text('糖果测试', 'Candy test') }}</button>
        </div>
        <button type="button" class="quality-control" :disabled="loading" @click="refresh">{{ loading ? text('刷新中…', 'Refreshing…') : text('刷新结果', 'Refresh results') }}</button>
      </div>
      <p v-if="forbidden" class="quality-notice" role="status">{{ text('你没有查看此分组检测结果的权限。', 'You do not have access to results for this group.') }}</p>
      <p v-else-if="failed" class="quality-notice" role="status">{{ report ? text('暂时无法更新，保留上次结果。', 'Refresh failed. Previous results are retained.') : text('暂时无法加载检测结果，请重试。', 'Could not load results. Please retry.') }}</p>
      <div v-if="!forbidden" class="quality-model-tabs" role="group" :aria-label="text('切换模型', 'Choose model')">
        <button v-for="model in models" :key="model" type="button" :aria-pressed="selectedModel === model" @click="selectModel(model)">{{ model }}</button>
      </div>
      <section v-if="!forbidden && candyTab" class="candy-list">
        <template v-if="candy.length">
          <strong>{{ correct }} / {{ candy.length }} {{ text('正确', 'correct') }} · {{ Math.round(correct * 1000 / candy.length) / 10 }}%</strong>
          <ol>
            <li v-for="(point, index) in candy" :key="index">
              <time>{{ date(new Date(point.t * 1000).toISOString()) }}</time>
              <span :data-result="point.state">{{ candyResult(point.state) }}</span>
            </li>
          </ol>
        </template>
        <p v-else-if="!failed" class="quality-empty" role="status">{{ loading ? text('正在加载…', 'Loading…') : text('暂无测试结果', 'No test results yet') }}</p>
      </section>
      <div v-else-if="!forbidden" class="quality-layout">
        <aside class="quality-history" :aria-label="text('检测历史', 'Test history')">
          <button v-for="event in events" :key="event.id" type="button" class="quality-history-item" :aria-pressed="selected?.id === event.id" @click="selectEvent(event)"><strong>{{ date(event.created_at) }}</strong><span>{{ verdict(event) }}</span><small>{{ event.model_id }} · {{ duration(event) }}</small></button>
          <p v-if="!events.length && (!failed || report)" class="quality-empty" role="status">{{ loading ? text('正在加载…', 'Loading…') : text('暂无测试结果', 'No test results yet') }}</p>
        </aside>
        <main class="quality-stage">
          <p v-if="modelStale" class="quality-notice" role="status">{{ text('此模型超过 2 小时未收到新结果。', 'No new result for this model in the past 2 hours.') }}</p>
          <p v-if="selected" class="quality-dates">{{ text('开始：', 'Started: ') }}{{ date(selected.created_at) }} · {{ text('结束：', 'Finished: ') }}{{ date(selected.finished_at) }}</p>
          <div v-if="selected" class="quality-toolbar">
            <button type="button" class="quality-control" :aria-pressed="fit" :disabled="!safeDocument" @click="fit = !fit">{{ text('适应宽度', 'Fit to width') }}{{ fit ? ' ✓' : '' }}</button>
            <button v-if="safeDocument" type="button" class="quality-control" @click="preview = false">{{ text('停止预览', 'Stop preview') }}</button>
            <button v-if="safeDocument || (!preview && !showSource && (rawArtwork || selected.has_artwork || selected.response_text))" type="button" class="quality-control" @click="restartPreview">{{ preview ? text('重新播放', 'Replay') : text('播放产物', 'Play output') }}</button>
            <button v-if="rawArtwork" type="button" class="quality-control" :aria-pressed="showSource" @click="showSource = !showSource; preview = true">{{ showSource ? text('返回预览', 'Back to preview') : text('查看源码', 'View source') }}</button>
            <span class="quality-duration">{{ duration(selected) }}</span>
          </div>
          <div v-if="selected" class="quality-preview" :class="{ 'quality-preview-natural': !fit }">
            <p v-if="artworkLoading" class="quality-empty" role="status">{{ text('正在加载测试产物…', 'Loading test output…') }}</p>
            <button v-else-if="artworkFailed" type="button" class="quality-control quality-retry" @click="loadArtwork">{{ text('加载失败，点击重试', 'Failed to load. Retry') }}</button>
            <pre v-else-if="showSource && rawArtwork" class="quality-source">{{ rawArtwork }}</pre>
            <iframe v-else-if="safeDocument" :key="`${selected.id}-${playback}`" class="quality-artifact" sandbox="allow-scripts" referrerpolicy="no-referrer" :title="text('测试产物', 'Test output')" :srcdoc="safeDocument" />
            <pre v-else-if="preview && rawArtwork" class="quality-source">{{ rawArtwork }}</pre>
            <p v-else class="quality-empty">{{ !preview && !showSource ? text('预览已停止', 'Preview stopped') : text('本条记录没有测试产物。', 'No test output is available for this record.') }}</p>
          </div>
        </main>
      </div>
    </div>
  </BaseDialog>
</template>
<style scoped>
.quality-switch { display: flex; gap: 8px; }
.quality-switch button { font-weight: 600; font-size: 14px; }
.quality-switch button[aria-pressed=true] { color: #fff; border-color: transparent; background: #087e72; }
.candy-list { padding-top: 16px; font-size: 13px; font-variant-numeric: tabular-nums; }
.candy-list ol { margin-top: 12px; max-height: 55vh; overflow: auto; }
.candy-list li { display: flex; flex-wrap: wrap; gap: 8px; justify-content: space-between; border-top: 1px solid var(--atelier-border); padding: 10px 6px; color: var(--atelier-ink-muted); }
.candy-list [data-result=correct] { color: var(--atelier-plat-openai); }
.candy-list [data-result=incorrect] { color: var(--atelier-warn); }
@media (max-width: 480px) { .quality-switch button { font-size: 12px; padding-inline: 8px; } .quality-model-tabs button { padding: 7px; } }

.quality-workspace{margin:-4px;color:rgb(var(--ink))}.quality-intro{display:flex;justify-content:space-between;align-items:flex-start;gap:16px;padding:0 2px 16px}.quality-intro strong{font-size:14px}.quality-intro p,.quality-dates{margin:6px 0 0;color:rgb(var(--ink-3));font-size:12px}.quality-control{flex-shrink:0;padding:8px 12px;border:1px solid rgb(var(--line));border-radius:10px;background:rgb(var(--surface));color:rgb(var(--ink-2));font-size:12px;transition:border-color .15s,background .15s}.quality-control:hover{background:rgb(var(--surface-2));border-color:rgb(var(--line-strong))}.quality-control:disabled{opacity:.5}.quality-notice{margin:0 0 12px;font-size:12px;color:rgb(var(--text-warn))}.quality-layout{display:grid;grid-template-columns:270px minmax(0,1fr);min-height:65vh;border-top:1px solid rgb(var(--line))}.quality-history{display:flex;flex-direction:column;gap:10px;padding:16px 16px 16px 0;max-height:72vh;overflow:auto;border-right:1px solid rgb(var(--line))}.quality-history-item{display:flex;flex-direction:column;gap:7px;padding:16px;text-align:left;border:1px solid rgb(var(--line));border-radius:16px;background:rgb(var(--surface));transition:background .15s,border-color .15s}.quality-history-item strong{font-size:13px}.quality-history-item span{color:var(--atelier-plat-openai);font-size:12px}.quality-history-item small{color:rgb(var(--ink-3));font-size:11px}.quality-history-item[aria-pressed=true]{border-color:#33b9a6;background:rgba(20,184,166,.06)}.quality-stage{min-width:0;padding:16px 0 0 18px}.quality-dates{margin:0 0 12px}.quality-model-tabs{display:flex;flex-wrap:wrap;gap:8px;padding-bottom:14px;border-bottom:1px solid rgb(var(--line))}.quality-model-tabs button{padding:10px 14px;border:1px solid rgb(var(--line));border-radius:12px;color:rgb(var(--ink-2));font-size:13px}.quality-model-tabs button[aria-pressed=true]{color:var(--atelier-plat-openai);border-color:#33b9a6;background:rgba(20,184,166,.06)}.quality-toolbar{display:flex;align-items:center;flex-wrap:wrap;gap:8px;padding:12px 0}.quality-duration{margin-left:auto;font-size:12px;color:rgb(var(--ink-3))}.quality-preview{overflow:auto;min-height:480px;height:55vh;border:1px solid rgb(var(--line));border-radius:16px;background:rgb(var(--surface-2))}.quality-artifact{display:block;width:100%;height:100%;border:0;background:white}.quality-preview-natural .quality-artifact{width:1200px;min-width:100%}.quality-source{margin:0;padding:18px;font:12px/1.6 monospace;white-space:pre-wrap;overflow-wrap:anywhere}.quality-empty{margin:48px 16px;text-align:center;font-size:13px;color:rgb(var(--ink-3))}.quality-retry{display:block;margin:48px auto}@media(max-width:760px){.quality-layout{grid-template-columns:1fr}.quality-history{flex-direction:row;overflow-x:auto;max-height:145px;border-right:0;padding:12px 0}.quality-history-item{flex:0 0 215px;padding:12px}.quality-stage{padding:16px 0 0}.quality-preview{min-height:400px;height:55vh}.quality-intro{flex-wrap:wrap}}@media(prefers-reduced-motion:reduce){.quality-control,.quality-history-item{transition:none}}
</style>
