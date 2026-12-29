<script setup lang="ts">
import { isBranchSite, redemptionPath } from '@/hk/branchSite'
import TeamWorkspaceLink from '@/components/portal/teams/TeamWorkspaceLink.vue'
import { timezoneLabel } from '@/utils/timezoneLabel'
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter, type LocationQuery } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { keysAPI, usageAPI, userGroupsAPI } from '@/api'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import { extractApiErrorMessage } from '@/utils/apiError'
import { isUsageRequestType, requestTypeToLegacyStream } from '@/utils/usageRequestType'
import { COMMON_ERROR_STATUS_CODES } from '@/utils/errorBadges'
import {
  usageMonthWindow, usageLast24Hours, aggregateUsageMonths, formatUsageMoney, formatUsageNumber, isUsageAbort,
  portalUsageColumns, portalErrorColumns, usageLogsCsv, usageErrorsCsv, usageErrorRequestLabel, usageColumnLabel,
  type PortalUsageColumnKey, type PortalErrorColumnKey, type PortalUsageMonth,
} from '@/utils/portalUsage'
import type { ApiKey, Group, UsageLog, UsageQueryParams, UserErrorRequest, UserErrorRequestDetail, UserErrorListParams } from '@/types'
import PortalUsageChart from '@/components/portal/PortalUsageChart.vue'
import PortalUsageAnalytics from '@/components/portal/PortalUsageAnalytics.vue'
import PortalUsageTable from '@/components/portal/PortalUsageTable.vue'
import PortalUsageErrorTable from '@/components/portal/PortalUsageErrorTable.vue'
import PortalUsageDetail from '@/components/portal/PortalUsageDetail.vue'
import PortalDialog from '@/components/portal/PortalDialog.vue'
import Skeleton from '@/components/common/Skeleton.vue'
import Icon from '@/components/icons/Icon.vue'
import InflightRequests from '@/components/usage/InflightRequests.vue'
import TrafficPanel from '@/components/usage/TrafficPanel.vue'
import { useUsageRecords, useUsageRecordsResume } from '@/composables/useUsageRecords'
import { parseUsageRoute, usageFiltersQuery, usageDrilldownQuery, validUsageRange, type UsageDrilldown } from './usageRoute'
import { UiButton, UiCheckbox, UiSegmented, UiSelect, UiTabs, type UiSelectOption } from '@/ui'

const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const copy = (cn: string, en: string) => zh.value ? cn : en
const auth = useAuthStore()
const app = useAppStore()
const route = useRoute()
const router = useRouter()
const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
const dates = usageMonthWindow()
let rollingRange = usageLast24Hours()
const sectionTab = ref<string>(route.query.tab === 'traffic' ? 'traffic' : 'usage')
const sectionTabs = computed(() => [
  { value: 'usage', label: copy('Token 用量与明细', 'Token usage & logs') },
  { value: 'traffic', label: copy('网络流量监控', 'Network traffic') },
])
const recordTypeOptions = computed(() => [
  { value: 'usage' as const, label: copy('用量记录', 'Usage logs') },
  { value: 'errors' as const, label: copy('错误请求', 'Error requests') },
])
const months = ref<PortalUsageMonth[]>([])
const overviewLoading = ref(false)
const currentMonth = computed(() => months.value[months.value.length - 1])
const trendError = ref('')
const activeTab = ref<'usage' | 'errors'>('usage')
const errorsEnabled = computed(() => app.cachedPublicSettings?.allow_user_view_error_requests === true)
const subscriptionEnabled = computed(() => resolveFeatureFlag(app.cachedPublicSettings, FeatureFlags.subscription))
const usageRecords = useUsageRecords<UsageLog>()
const errorRecords = useUsageRecords<UserErrorRequest>()
const activeRecords = computed(() => activeTab.value === 'usage' ? usageRecords : errorRecords)
const usageRows = computed(() => usageRecords.result.value?.items ?? [])
const errorRows = computed(() => errorRecords.result.value?.items ?? [])
const rowsLoading = computed(() => activeRecords.value.loading.value)
const rowsRefreshing = computed(() => activeRecords.value.refreshing.value)
const rowsAvailable = computed(() => activeRecords.value.result.value !== null)
const rowsTotal = computed(() => activeRecords.value.result.value?.total ?? 0)
const rowsError = computed(() => {
  const failed = activeRecords.value.error.value
  if (!failed) return ''
  return extractApiErrorMessage(failed.cause, activeTab.value === 'usage'
    ? copy('用量明细加载失败，请重试。', 'Unable to load usage records. Please retry.')
    : copy('错误记录加载失败，请重试。', 'Unable to load error records. Please retry.'))
})
const showFilters = ref(false)
const optionsLoading = ref(false)
let optionsLoaded = false
const showColumns = ref(false)
const filterError = ref('')
const optionsError = ref('')
const keys = ref<ApiKey[]>([])
const groups = ref<Array<Pick<Group, 'id' | 'name'>>>([])
const modelNames = ref<string[]>([])
const pagination = reactive({ usage: { page: 1, size: 10 }, errors: { page: 1, size: 10 } })
const sorting = reactive({ usage: { by: 'created_at', order: 'desc' as 'asc' | 'desc' }, errors: { by: 'created_at', order: 'desc' as 'asc' | 'desc' } })
const pageState = computed(() => pagination[activeTab.value])
const sortState = computed(() => sorting[activeTab.value])
const totalPages = computed(() => Math.max(1, Math.ceil(rowsTotal.value / pageState.value.size)))
const categoryOptions = computed<Record<string, string>>(() => zh.value ? { auth: '认证', rate_limit: '速率限制', quota: '额度', invalid_request: '请求参数', service_unavailable: '服务不可用', upstream: '上游', internal: '内部错误', cyber: '安全策略', client_disconnected: '用户侧断开' } : { auth: 'Authentication', rate_limit: 'Rate limit', quota: 'Quota', invalid_request: 'Invalid request', service_unavailable: 'Service unavailable', upstream: 'Upstream', internal: 'Internal', cyber: 'Security policy', client_disconnected: 'Client disconnected' })

const keySelectOptions = computed<UiSelectOption[]>(() => [
  { value: '', label: copy('全部 Key', 'All keys') },
  ...keys.value.map(key => ({
    value: String(key.id),
    label: key.downstream_enabled ? `${key.name} [${copy('下游', 'Downstream')}]` : key.name,
  })),
])
const keyScopeSelectOptions = computed<UiSelectOption[]>(() => [
  { value: '', label: copy('全部用途', 'All scopes') },
  { value: 'downstream', label: copy('仅下游对接', 'Downstream only') },
  { value: 'self', label: copy('仅自用', 'Self-use only') },
])
const groupSelectOptions = computed<UiSelectOption[]>(() => [
  { value: '', label: copy('全部分组', 'All groups') },
  ...groups.value.map(group => ({ value: String(group.id), label: group.name })),
])
const requestTypeSelectOptions = computed<UiSelectOption[]>(() => [
  { value: '', label: copy('全部类型', 'All types') },
  { value: 'sync', label: copy('同步', 'Sync') },
  { value: 'stream', label: copy('流式', 'Stream') },
  { value: 'ws_v2', label: 'WS' },
  { value: 'live', label: 'Live' },
  { value: 'cyber', label: 'Cyber' },
  { value: 'claude_refusal', label: copy('Claude 拒答', 'Claude Refusal') },
])
const billingTypeSelectOptions = computed<UiSelectOption[]>(() => [
  { value: '', label: copy('全部方式', 'All sources') },
  { value: '0', label: copy('余额', 'Balance') },
  { value: '1', label: copy('订阅', 'Subscription') },
])
const billingModeSelectOptions = computed<UiSelectOption[]>(() => [
  { value: '', label: copy('全部模式', 'All modes') },
  { value: 'token', label: 'Token' },
  { value: 'per_request', label: copy('按次', 'Per request') },
  { value: 'image', label: copy('图片', 'Image') },
  { value: 'video', label: copy('视频', 'Video') },
])
const compactionSelectOptions = computed<UiSelectOption[]>(() => [
  { value: '', label: copy('全部请求', 'All requests') },
  { value: 'true', label: copy('仅原生压缩', 'Compaction only') },
  { value: 'false', label: copy('非原生压缩', 'No compaction') },
])
const categorySelectOptions = computed<UiSelectOption[]>(() => [
  { value: '', label: copy('全部分类', 'All categories') },
  ...Object.entries(categoryOptions.value).map(([key, label]) => ({ value: key, label })),
])
const statusSelectOptions = computed<UiSelectOption[]>(() => [
  { value: '', label: copy('全部状态', 'All status codes') },
  ...COMMON_ERROR_STATUS_CODES.map(code => ({ value: String(code), label: String(code) })),
])
const pageSizeOptions: UiSelectOption[] = [
  { value: 10, label: '10' },
  { value: 20, label: '20' },
  { value: 50, label: '50' },
]

function defaultFilters() {
  return { ...rollingRange, key: '', keyScope: '', group: '', model: '', requestType: '', billingType: '', billingMode: '', compaction: '', status: '', category: '' }
}
function restoreFilters(query: LocationQuery) {
  const filters = parseUsageRoute(query, defaultFilters())
  // The shared route parser predates the Claude refusal filter.
  if (query.request_type === 'claude_refusal') filters.requestType = query.request_type
  return filters
}
const draft = reactive(restoreFilters(route.query))
const applied = ref({ ...draft })
const filtersActive = computed(() => Object.entries(applied.value).some(([key, value]) => value !== defaultFilters()[key as keyof typeof draft]))
const filterCount = computed(() => Object.entries(applied.value).filter(([key, value]) =>
  value && key !== 'start' && key !== 'end' && !(key === 'keyScope' && value === 'all')
).length)
const usageColumns = ref<PortalUsageColumnKey[]>(portalUsageColumns.filter(column => 'default' in column && column.default).map(column => column.key))
const errorColumns = ref<PortalErrorColumnKey[]>(portalErrorColumns.filter(column => 'default' in column && column.default).map(column => column.key))
const columnsAvailable = computed(() => activeTab.value === 'usage' ? portalUsageColumns : portalErrorColumns)
const columnKeys = computed<string[]>(() => activeTab.value === 'usage' ? usageColumns.value : errorColumns.value)
const exporting = ref(false)
const exportProgress = ref('')
const exportError = ref('')
const detailOpen = ref(false)
const detailRow = ref<UsageLog | null>(null)
const detailLoading = ref(false)
const detailError = ref('')
const errorDetailOpen = ref(false)
const errorDetail = ref<UserErrorRequestDetail | null>(null)
const errorDetailLoading = ref(false)
const errorDetailError = ref('')
let disposed = false
let detailSequence = 0
let errorDetailSequence = 0
let exportSequence = 0
let exportController: AbortController | null = null
const optionsController = new AbortController()

function usageParams(): UsageQueryParams {
  const filter = applied.value
  const requestType = isUsageRequestType(filter.requestType) ? filter.requestType : undefined
  const legacyStream = requestTypeToLegacyStream(requestType)
  return {
    start_date: filter.start, end_date: filter.end, timezone,
    api_key_id: filter.key ? Number(filter.key) : undefined,
    key_scope: filter.keyScope ? (filter.keyScope as 'all' | 'downstream' | 'self') : undefined,
    group_id: filter.group ? Number(filter.group) : undefined,
    model: filter.model.trim() || undefined,
    request_type: requestType, stream: legacyStream == null ? undefined : legacyStream,
    native_compaction_v2: filter.compaction === '' ? undefined : filter.compaction === 'true',
    billing_type: subscriptionEnabled.value && filter.billingType !== '' ? Number(filter.billingType) : undefined,
    billing_mode: filter.billingMode || undefined,
  }
}
const analyticsFilters = computed(() => usageParams())
function errorParams(): UserErrorListParams {
  const filter = applied.value
  return { start_date: filter.start, end_date: filter.end, timezone, api_key_id: filter.key ? Number(filter.key) : undefined, model: filter.model.trim() || undefined, category: filter.category || undefined, status_code: filter.status ? Number(filter.status) : undefined }
}
function loadRows(staleOnly = false, keepPrevious = false) {
  if (sectionTab.value !== 'usage') return
  const tab = activeTab.value
  if (tab === 'errors' && !errorsEnabled.value) return
  const page = { page: pageState.value.page, page_size: pageState.value.size, sort_by: sortState.value.by, sort_order: sortState.value.order }
  if (tab === 'usage') {
    void usageRecords.load({ ...usageParams(), ...page }, (params, signal) => usageAPI.query(params, { signal }), staleOnly, keepPrevious)
  } else {
    void errorRecords.load({ ...errorParams(), ...page }, (params, signal) => usageAPI.listMyErrorRequests(params, { signal }), staleOnly, keepPrevious)
  }
}
function resumeRows() {
  if (sectionTab.value !== 'usage' || rowsLoading.value || rowsRefreshing.value) return
  if (pageState.value.page === 1 && applied.value.start.includes('T') && activeRecords.value.isStale()) refreshRows()
  else loadRows(true)
}
useUsageRecordsResume(resumeRows)
async function loadOverview() {
  if (overviewLoading.value) return
  overviewLoading.value = true
  trendError.value = ''
  try {
    const { trend } = await usageAPI.getDashboardTrend({ start_date: dates.start, end_date: dates.end, granularity: 'day', timezone })
    if (!disposed) months.value = aggregateUsageMonths(trend || [])
  } catch (cause) {
    if (!disposed) trendError.value = extractApiErrorMessage(cause, copy('每月用量暂时无法获取。', 'Monthly usage is currently unavailable.'))
  } finally {
    overviewLoading.value = false
  }
}
function toggleOverview(event: Event) {
  if ((event.currentTarget as HTMLDetailsElement).open && !months.value.length) void loadOverview()
}
async function loadAllKeys() {
  const first = await keysAPI.list(1, 100, undefined, { signal: optionsController.signal })
  const all = [...first.items]
  for (let page = 2; page <= first.pages; page++) {
    if (disposed) return []
    const next = await keysAPI.list(page, 100, undefined, { signal: optionsController.signal })
    all.push(...next.items)
  }
  return all
}
watch(showFilters, open => { if (open && !optionsLoaded) void loadOptions() })
async function loadOptions() {
  if (optionsLoading.value) return
  optionsLoading.value = true
  const results = await Promise.allSettled([
    loadAllKeys(), userGroupsAPI.getAvailable(),
    usageAPI.getDashboardSnapshotV2({ start_date: dates.start, end_date: dates.end, granularity: 'day', timezone, include_trend: false, include_model_stats: true, include_group_stats: true }),
  ])
  if (disposed) return
  optionsLoading.value = false
  optionsLoaded = results.every(result => result.status === 'fulfilled')
  if (results[0].status === 'fulfilled') keys.value = results[0].value
  if (results[1].status === 'fulfilled') groups.value = results[1].value
  if (results[2].status === 'fulfilled') {
    modelNames.value = [...new Set((results[2].value.models || []).map(model => model.model))].sort()
    const found = new Map(groups.value.map(group => [group.id, group]))
    for (const group of results[2].value.groups || []) if (group.group_id && !found.has(group.group_id)) found.set(group.group_id, { id: group.group_id, name: group.group_name })
    groups.value = [...found.values()]
  }
  optionsError.value = !optionsLoaded ? copy('部分筛选候选暂未加载完整，可输入模型名，或重试加载候选。', 'Some filter options could not be loaded. Enter a model name or retry.') : ''
}
function editDate(field: 'start' | 'end', event: Event) {
  draft.start = draft.start.slice(0, 10)
  draft.end = draft.end.slice(0, 10)
  draft[field] = (event.target as HTMLInputElement).value
}
function refreshRows(range = usageLast24Hours()) {
  if (!applied.value.start.includes('T')) return loadRows()
  if (draft.start.includes('T')) Object.assign(draft, range)
  rollingRange = range
  Object.assign(applied.value, range)
  const keepPage = pageState.value.page === 1
  pagination.usage.page = pagination.errors.page = 1
  loadRows(false, keepPage)
  if (route.query.start_date) void router.replace({ path: '/usage', query: usageFiltersQuery(applied.value) })
}
function applyFilters() {
  if (!validUsageRange(draft.start, draft.end)) {
    filterError.value = copy('请选择有效的开始日期和结束日期。', 'Choose a valid start and end date.')
    return
  }
  filterError.value = ''
  if (draft.start.includes('T')) {
    rollingRange = usageLast24Hours()
    Object.assign(draft, rollingRange)
  }
  draft.model = draft.model.trim()
  applied.value = { ...draft }
  pagination.usage.page = 1
  pagination.errors.page = 1
  void loadRows()
  void router.push({ path: '/usage', query: usageFiltersQuery(applied.value) })
}
function resetFilters() { Object.assign(draft, defaultFilters()); applyFilters() }
function changeAnalysisRange(value: { start: string; end: string }) {
  if (value.start.includes('T')) rollingRange = value
  Object.assign(draft, value)
  applied.value = { ...applied.value, ...value }
  pagination.usage.page = pagination.errors.page = 1
  filterError.value = ''
  loadRows()
  void router.push({ path: '/usage', query: usageFiltersQuery(applied.value) })
}
async function drilldown(value: UsageDrilldown) {
  const query = { ...usageFiltersQuery(applied.value), ...usageDrilldownQuery(value) }
  const restored = restoreFilters(query as LocationQuery)
  const alreadyUsage = activeTab.value === 'usage'
  Object.assign(draft, restored)
  applied.value = restored
  pagination.usage.page = 1
  pagination.errors.page = 1
  filterError.value = ''
  activeTab.value = 'usage'
  if (alreadyUsage) void loadRows()
  await router.push({ path: '/usage', query, hash: '#usage-records' })
  await nextTick()
  document.getElementById('usage-records')?.scrollIntoView({ block: 'start', behavior: 'auto' })
}
function changePage(page: number) { pageState.value.page = page; void loadRows() }
function changePageSize(value: string | number | boolean | null) {
  pageState.value.size = Number(value) || 10
  pageState.value.page = 1
  void loadRows()
}
function changeSort(key: string) {
  if (!['created_at', 'model', ...(activeTab.value === 'errors' ? ['status_code'] : [])].includes(key)) return
  const state = sortState.value
  state.order = state.by === key && state.order === 'desc' ? 'asc' : 'desc'
  state.by = key
  pageState.value.page = 1
  void loadRows()
}
function toggleColumn(key: string) {
  const definition = columnsAvailable.value.find(column => column.key === key)
  if (!definition || ('fixed' in definition && definition.fixed)) return
  if (activeTab.value === 'usage') {
    const typed = key as PortalUsageColumnKey
    usageColumns.value = usageColumns.value.includes(typed) ? usageColumns.value.filter(column => column !== typed) : [...usageColumns.value, typed]
  } else {
    const typed = key as PortalErrorColumnKey
    errorColumns.value = errorColumns.value.includes(typed) ? errorColumns.value.filter(column => column !== typed) : [...errorColumns.value, typed]
  }
  try { localStorage.setItem(`portal-usage-columns-${activeTab.value}`, JSON.stringify(columnKeys.value)) } catch { /* Column selection still applies during this visit. */ }
}
function restoreColumns() {
  for (const tab of ['usage', 'errors'] as const) {
    try {
      const saved: unknown = JSON.parse(localStorage.getItem(`portal-usage-columns-${tab}`) || 'null')
      if (!Array.isArray(saved)) continue
      const definitions = tab === 'usage' ? portalUsageColumns : portalErrorColumns
      const values = definitions.filter(column => ('fixed' in column && column.fixed) || saved.includes(column.key)).map(column => column.key)
      if (tab === 'usage') usageColumns.value = values as PortalUsageColumnKey[]
      else errorColumns.value = values as PortalErrorColumnKey[]
    } catch { /* Invalid saved preferences fall back to the default columns. */ }
  }
}
async function openDetail(row: UsageLog) {
  const sequence = ++detailSequence
  detailOpen.value = true
  detailRow.value = row
  detailLoading.value = true
  detailError.value = ''
  try { const detail = await usageAPI.getById(row.id); if (!disposed && sequence === detailSequence) detailRow.value = detail }
  catch (cause) { if (!disposed && sequence === detailSequence) detailError.value = extractApiErrorMessage(cause, copy('完整记录加载失败，当前显示列表中的数据。', 'Unable to load the complete record. Showing the list data.')) }
  finally { if (!disposed && sequence === detailSequence) detailLoading.value = false }
}
function closeDetail() { detailOpen.value = false; detailSequence += 1 }
async function openErrorDetail(row: UserErrorRequest) {
  if (!errorsEnabled.value) return
  const sequence = ++errorDetailSequence
  errorDetailOpen.value = true
  errorDetail.value = null
  errorDetailLoading.value = true
  errorDetailError.value = ''
  try { const result = await usageAPI.getMyErrorDetail(row.id); if (!disposed && sequence === errorDetailSequence && errorsEnabled.value) errorDetail.value = result }
  catch (cause) { if (!disposed && sequence === errorDetailSequence) errorDetailError.value = extractApiErrorMessage(cause, copy('错误详情加载失败。', 'Unable to load error details.')) }
  finally { if (!disposed && sequence === errorDetailSequence) errorDetailLoading.value = false }
}
function closeErrorDetail() { errorDetailOpen.value = false; errorDetailSequence += 1 }
function cancelExport() { exportController?.abort(); exportSequence += 1; exporting.value = false; exportProgress.value = copy('已取消导出。', 'Export canceled.') }
async function exportCsv() {
  if (exporting.value) return
  const tab = activeTab.value
  if (tab === 'errors' && !errorsEnabled.value) return
  const sequence = ++exportSequence
  const controller = new AbortController()
  exportController = controller
  const params = tab === 'usage' ? usageParams() : errorParams()
  const sort = { ...sorting[tab] }
  const collectedUsage: UsageLog[] = []
  const collectedErrors: UserErrorRequest[] = []
  const seen = new Set<number>()
  let pages = 1
  let expected = 0
  exporting.value = true
  exportError.value = ''
  exportProgress.value = copy('正在准备导出…', 'Preparing export…')
  try {
    for (let page = 1; page <= pages; page++) {
      if (controller.signal.aborted || sequence !== exportSequence || disposed) return
      const common = { ...params, page, page_size: 100, sort_by: sort.by, sort_order: sort.order }
      const response = tab === 'usage' ? await usageAPI.query(common as UsageQueryParams, { signal: controller.signal }) : await usageAPI.listMyErrorRequests(common as UserErrorListParams)
      if (controller.signal.aborted || sequence !== exportSequence || disposed || (tab === 'errors' && !errorsEnabled.value)) return
      if (page === 1) { expected = response.total; pages = response.pages || Math.ceil(response.total / (response.page_size || 100)) }
      for (const row of response.items) {
        if (seen.has(row.id)) continue
        seen.add(row.id)
        if (tab === 'usage') collectedUsage.push(row as UsageLog)
        else collectedErrors.push(row as UserErrorRequest)
      }
      exportProgress.value = copy(`正在导出 ${seen.size} / ${expected} 条…`, `Exporting ${seen.size} / ${expected} records…`)
    }
    if (!expected) { exportProgress.value = copy('当前筛选范围没有可导出的记录。', 'No records to export for these filters.'); return }
    if (seen.size !== expected) throw new Error(copy('导出期间记录数量发生变化，为避免不完整文件，请重新导出或选择已经结束的日期范围。', 'Records changed during export. Please retry or choose a completed date range to avoid an incomplete file.'))
    const csv = tab === 'usage' ? usageLogsCsv(collectedUsage, !zh.value) : usageErrorsCsv(collectedErrors, !zh.value)
    const url = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8;' }))
    const link = document.createElement('a')
    link.href = url
    link.download = `${tab === 'usage' ? 'usage' : 'errors'}_${params.start_date}_${params.end_date}.csv`.replace(/:/g, '-')
    link.click()
    URL.revokeObjectURL(url)
    exportProgress.value = copy(`已导出 ${seen.size} 条记录。`, `Exported ${seen.size} records.`)
  } catch (cause) {
    if (!disposed && sequence === exportSequence && !isUsageAbort(cause)) { exportError.value = extractApiErrorMessage(cause, copy('导出失败，未生成文件。', 'Export failed. No file was created.')); exportProgress.value = '' }
  } finally { if (!disposed && sequence === exportSequence) exporting.value = false }
}
watch(activeTab, (_tab, previous) => {
  showColumns.value = false
  if (previous === 'usage') usageRecords.cancel()
  else errorRecords.cancel()
  loadRows(true)
})
watch(errorsEnabled, enabled => { if (!enabled) { closeErrorDetail(); errorDetail.value = null; errorRecords.clear(); if (activeTab.value === 'errors') { cancelExport(); activeTab.value = 'usage' } } })
watch(subscriptionEnabled, enabled => { if (!enabled && applied.value.billingType) { draft.billingType = ''; applied.value.billingType = ''; pagination.usage.page = 1; if (activeTab.value === 'usage') void loadRows() } })
watch(() => route.query, query => {
  const wasTraffic = sectionTab.value === 'traffic'
  sectionTab.value = query.tab === 'traffic' ? 'traffic' : 'usage'
  const restored = restoreFilters(query)
  if (JSON.stringify(restored) === JSON.stringify(applied.value)) {
    if (wasTraffic) resumeRows()
    return
  }
  Object.assign(draft, restored)
  applied.value = restored
  pagination.usage.page = pagination.errors.page = 1
  filterError.value = ''
  loadRows()
})
onMounted(() => { restoreColumns(); loadRows() })
onBeforeUnmount(() => {
  disposed = true
  exportController?.abort()
  optionsController.abort()
  detailSequence += 1
  errorDetailSequence += 1
  exportSequence += 1
})

function handleSectionTabChange(val: string) {
  void router.replace({ path: '/usage', query: { ...route.query, tab: val === 'traffic' ? 'traffic' : undefined } })
}
</script>

<template>
  <div class="desk-page usage-page">
    <header class="desk-toolbar justify-between">
      <h1 class="desk-heading">{{ copy('用量与流量', 'Usage & traffic') }}</h1>
      <div class="desk-toolbar">
        <TeamWorkspaceLink />
        <RouterLink v-if="!auth.isSimpleMode" :to="redemptionPath" class="atelier-btn atelier-btn-secondary h-9 px-4">
          {{ isBranchSite ? copy('兑换', 'Redeem') : copy('充值', 'Recharge') }}
        </RouterLink>
      </div>
    </header>
    <UiTabs
      sliding
      :model-value="sectionTab"
      :tabs="sectionTabs"
      :aria-label="copy('用量与流量视图', 'Usage and traffic views')"
      @update:model-value="handleSectionTabChange"
    />
    <TrafficPanel v-if="sectionTab === 'traffic'" :admin="false" />
    <KeepAlive>
      <PortalUsageAnalytics
        v-if="sectionTab === 'usage'"
        :filters="analyticsFilters"
        @range-change="changeAnalysisRange"
        @refresh-rolling="refreshRows"
        @drilldown="drilldown"
      >
        <template #actions>
          <UiButton
            variant="secondary"
            class="usage-filter-trigger"
            :aria-expanded="showFilters"
            aria-controls="usage-filters"
            @click="showFilters = !showFilters"
          >
            <Icon name="filter" size="sm" />
            {{ copy('筛选', 'Filters') }}<span v-if="filterCount" class="tabular-nums">{{ filterCount }}</span>
          </UiButton>
        </template>
        <template #filters>
          <div v-if="filtersActive" class="desk-toolbar text-xs">
            <span
              v-if="applied.model"
              class="min-w-0 font-mono text-xs text-[var(--atelier-ink)] [overflow-wrap:anywhere]"
            >
              {{ applied.model }}
            </span>
            <span
              v-if="applied.key"
              class="min-w-0 text-xs text-[var(--atelier-ink)] [overflow-wrap:anywhere]"
            >
              {{ keys.find(key => String(key.id) === applied.key)?.name || `Key #${applied.key}` }}
            </span>
            <button
              v-if="filtersActive"
              type="button"
              class="text-xs font-medium text-[var(--atelier-ink-secondary)] underline hover:text-[var(--atelier-ink)] focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--atelier-focus)]"
              @click="resetFilters"
            >
              {{ copy('清除条件', 'Clear filters') }}
            </button>
          </div>
          <form
            v-if="showFilters"
            id="usage-filters"
            class="min-w-0 border-t border-[var(--atelier-border)] py-4"
            @submit.prevent="applyFilters"
          >
            <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4 [&>*]:min-w-0 [&_input]:min-w-0">
              <label class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
                <span>{{ copy('开始日期', 'Start date') }}</span>
                <input :value="draft.start.slice(0, 10)" type="date" :max="draft.end.slice(0, 10) || dates.end" @input="editDate('start', $event)" required class="atelier-input" />
              </label>
              <label class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
                <span>{{ copy('结束日期', 'End date') }}</span>
                <input :value="draft.end.slice(0, 10)" type="date" :min="draft.start.slice(0, 10)" :max="rollingRange.end.slice(0, 10)" @input="editDate('end', $event)" required class="atelier-input" />
              </label>
              <div class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
                <span>API Key</span>
                <UiSelect
                  :model-value="draft.key"
                  :options="keySelectOptions"
                  :aria-label="copy('筛选 API Key', 'Filter API Key')"
                  @update:model-value="(v) => { draft.key = String(v ?? '') }"
                />
              </div>
              <label class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
                <span>{{ copy('模型', 'Model') }}</span>
                <input
                  v-model="draft.model"
                  list="portal-usage-models"
                  :placeholder="copy('全部模型', 'All models')"
                  class="atelier-input"
                />
                <datalist id="portal-usage-models">
                  <option v-for="model in modelNames" :key="model" :value="model" />
                </datalist>
              </label>

              <template v-if="activeTab === 'usage'">
                <div class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
                  <span>{{ copy('分组', 'Group') }}</span>
                  <UiSelect
                    :model-value="draft.group"
                    :options="groupSelectOptions"
                    :aria-label="copy('筛选分组', 'Filter group')"
                    @update:model-value="(v) => { draft.group = String(v ?? '') }"
                  />
                </div>
                <div class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
                  <span>{{ copy('请求类型', 'Request type') }}</span>
                  <UiSelect
                    :model-value="draft.requestType"
                    :options="requestTypeSelectOptions"
                    :aria-label="copy('筛选请求类型', 'Filter request type')"
                    @update:model-value="(v) => { draft.requestType = String(v ?? '') }"
                  />
                </div>
                <div v-if="subscriptionEnabled" class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
                  <span>{{ copy('扣费方式', 'Billing source') }}</span>
                  <UiSelect
                    :model-value="draft.billingType"
                    :options="billingTypeSelectOptions"
                    :aria-label="copy('筛选扣费方式', 'Filter billing source')"
                    @update:model-value="(v) => { draft.billingType = String(v ?? '') }"
                  />
                </div>
                <div class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
                  <span>{{ copy('计费模式', 'Billing mode') }}</span>
                  <UiSelect
                    :model-value="draft.billingMode"
                    :options="billingModeSelectOptions"
                    :aria-label="copy('筛选计费模式', 'Filter billing mode')"
                    @update:model-value="(v) => { draft.billingMode = String(v ?? '') }"
                  />
                </div>
                <div class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
                  <span>{{ copy('原生压缩', 'Native compaction') }}</span>
                  <UiSelect
                    :model-value="draft.compaction"
                    :options="compactionSelectOptions"
                    :aria-label="copy('筛选原生压缩', 'Filter native compaction')"
                    @update:model-value="(v) => { draft.compaction = String(v ?? '') }"
                  />
                </div>
                <div class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
                  <span>{{ copy('Key 用途', 'Key scope') }}</span>
                  <UiSelect
                    :model-value="draft.keyScope === 'all' ? '' : draft.keyScope"
                    :options="keyScopeSelectOptions"
                    :aria-label="copy('筛选 Key 用途', 'Filter key scope')"
                    @update:model-value="(v) => { draft.keyScope = String(v ?? '') }"
                  />
                </div>
              </template>

              <template v-else>
                <div class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
                  <span>{{ copy('错误分类', 'Error category') }}</span>
                  <UiSelect
                    :model-value="draft.category"
                    :options="categorySelectOptions"
                    :aria-label="copy('筛选错误分类', 'Filter error category')"
                    @update:model-value="(v) => { draft.category = String(v ?? '') }"
                  />
                </div>
                <div class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
                  <span>{{ copy('状态码', 'Status code') }}</span>
                  <UiSelect
                    :model-value="draft.status"
                    :options="statusSelectOptions"
                    :aria-label="copy('筛选状态码', 'Filter status code')"
                    @update:model-value="(v) => { draft.status = String(v ?? '') }"
                  />
                </div>
              </template>
            </div>

            <p v-if="optionsLoading" role="status" class="mt-3 text-xs text-[var(--atelier-ink-muted)]">{{ copy('正在加载筛选选项…', 'Loading filter options…') }}</p>
            <p v-if="optionsError" role="alert" class="mt-3 text-sm text-[var(--atelier-err)]">
              <Icon name="exclamationCircle" size="sm" class="mr-1 inline-block align-text-bottom" aria-hidden="true" />{{ optionsError }}
              <button type="button" class="ml-1.5 underline hover:text-[var(--atelier-ink)]" @click="loadOptions">
                {{ copy('重试', 'Retry') }}
              </button>
            </p>
            <p v-if="filterError" class="mt-3 text-xs text-[var(--atelier-err)]" role="alert"><Icon name="exclamationCircle" size="sm" class="mr-1 inline-block align-text-bottom" aria-hidden="true" />{{ filterError }}</p>

            <div class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-[var(--atelier-border)] pt-3.5">
              <span class="min-w-0 break-words text-xs text-[var(--atelier-ink-secondary)]">
                {{ activeTab === 'usage' ? copy('筛选同时应用于统计和明细', 'Filters apply to statistics and details') : copy('错误分类和状态码仅应用于错误明细', 'Error category and status apply to error details only') }}
                <span class="block">{{ timezoneLabel(timezone) }}</span>
              </span>
              <div class="flex flex-wrap items-center gap-2">
                <UiButton variant="secondary" type="button" @click="resetFilters">
                  {{ copy('重置', 'Reset') }}
                </UiButton>
                <UiButton variant="primary" type="submit">
                  {{ copy('应用筛选', 'Apply filters') }}
                </UiButton>
              </div>
            </div>
          </form>
        </template>
      </PortalUsageAnalytics>
    </KeepAlive>

    <template v-if="sectionTab === 'usage'">
      <section id="usage-records" class="atelier-surface min-w-0 scroll-mt-6 p-3 sm:p-5" aria-labelledby="usage-records-title">
        <div class="desk-toolbar mb-3">
          <h2 id="usage-records-title" class="text-base font-semibold">
            {{ copy('请求明细', 'Request details') }}
          </h2>
          <UiSegmented
            v-if="errorsEnabled"
            v-model="activeTab"
            :options="recordTypeOptions"
            :aria-label="copy('明细类别', 'Record type')"
          />
          <span v-if="rowsAvailable" class="text-xs tabular-nums text-[var(--atelier-ink-muted)]">
            {{ zh ? `共 ${rowsTotal} 条记录` : `${rowsTotal} records` }}
          </span>
          <div class="desk-toolbar sm:ml-auto usage-record-actions">
            <UiButton variant="secondary" :disabled="rowsLoading || rowsRefreshing" :aria-busy="rowsRefreshing"
              :aria-label="copy('刷新明细', 'Refresh details')" @click="refreshRows()">
              <Icon name="refresh" size="sm" :class="{ 'motion-safe:animate-spin': rowsRefreshing }" />
            </UiButton>
            <UiButton variant="secondary" @click="showColumns = true">
              <Icon name="grid" size="sm" />
              {{ copy('显示列', 'Columns') }}
            </UiButton>
            <UiButton variant="secondary" :loading="exporting" @click="exportCsv">
              <Icon v-if="!exporting" name="download" size="sm" />
              {{ exporting ? copy('导出中…', 'Exporting…') : copy('导出 CSV', 'Export CSV') }}
            </UiButton>
          </div>
        </div>

        <InflightRequests class="mb-4" />

        <p v-if="exportProgress" class="mb-3 text-xs text-[var(--atelier-ink-secondary)]" role="status">
          {{ exportProgress }}
          <button
            v-if="exporting"
            type="button"
            class="ml-2 font-medium text-[var(--atelier-ink)] underline"
            @click="cancelExport"
          >
            {{ copy('取消导出', 'Cancel export') }}
          </button>
        </p>
        <p v-if="exportError" class="mb-3 rounded-lg border border-[var(--atelier-err)]/20 bg-[var(--atelier-err-bg)] px-3.5 py-2.5 text-xs text-[var(--atelier-err)]" role="alert">
          <Icon name="exclamationCircle" size="sm" class="mr-1 inline-block align-text-bottom" aria-hidden="true" />{{ exportError }}
        </p>

        <div
          v-if="rowsLoading"
          class="border-t border-[var(--atelier-border)]"
          role="status"
          :aria-label="copy('正在加载明细…', 'Loading details…')"
        >
          <div v-for="row in 5" :key="row" class="flex items-center gap-4 border-b border-[var(--atelier-border)] px-3 py-4 last:border-0 sm:gap-8 sm:px-4" aria-hidden="true">
            <Skeleton width="22%" :height="16" class="motion-reduce:animate-none" />
            <Skeleton width="35%" :height="16" class="motion-reduce:animate-none" />
            <Skeleton width="18%" :height="16" class="ml-auto motion-reduce:animate-none" />
          </div>
        </div>
        <div
          v-if="rowsError"
          class="mb-3 rounded-xl border border-[var(--atelier-err)]/25 bg-[var(--atelier-err-bg)] px-4 py-3 text-sm text-[var(--atelier-err)]"
          role="alert"
        >
          <Icon name="exclamationCircle" size="sm" class="mr-1 inline-block align-text-bottom" aria-hidden="true" />{{ rowsError }}
          <button type="button" class="ml-2 font-medium underline" @click="loadRows()">
            {{ copy('重试', 'Retry') }}
          </button>
        </div>
        <PortalUsageTable
          v-if="rowsAvailable && activeTab === 'usage'"
          :rows="usageRows"
          :columns="usageColumns"
          :sort-by="sorting.usage.by"
          :sort-order="sorting.usage.order"
          @sort="changeSort"
          @detail="openDetail"
        />
        <PortalUsageErrorTable
          v-else-if="rowsAvailable && errorsEnabled"
          :rows="errorRows"
          :columns="errorColumns"
          :sort-by="sorting.errors.by"
          :sort-order="sorting.errors.order"
          @sort="changeSort"
          @detail="openErrorDetail"
        />

        <!-- Pagination -->
        <div
          v-if="rowsTotal > 0"
          class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-[var(--atelier-border)] pt-4 text-xs text-[var(--atelier-ink-secondary)]"
        >
          <div class="flex items-center gap-2">
            <span>{{ copy('每页', 'Per page') }}</span>
            <div class="w-20">
              <UiSelect
                :model-value="pageState.size"
                :options="pageSizeOptions"
                :disabled="rowsLoading"
                size="sm"
                :aria-label="copy('每页条数', 'Rows per page')"
                @update:model-value="changePageSize"
              />
            </div>
          </div>

          <div class="flex items-center gap-3">
            <span class="font-mono tabular-nums text-[var(--atelier-ink-muted)]">
              {{ zh ? `共 ${rowsTotal} 条` : `${rowsTotal} records` }} / {{ pageState.page }} / {{ totalPages }}
            </span>
            <div class="flex items-center gap-1.5">
              <UiButton
                variant="secondary"
                size="sm"
                :disabled="rowsLoading || pageState.page <= 1"
                :aria-label="copy('上一页', 'Previous page')"
                @click="changePage(pageState.page - 1)"
              >
                <Icon name="chevronLeft" size="sm" aria-hidden="true" />
              </UiButton>
              <UiButton
                variant="secondary"
                size="sm"
                :disabled="rowsLoading || pageState.page >= totalPages"
                :aria-label="copy('下一页', 'Next page')"
                @click="changePage(pageState.page + 1)"
              >
                <Icon name="chevronRight" size="sm" aria-hidden="true" />
              </UiButton>
            </div>
          </div>
        </div>
      </section>

      <!-- Last 12 months spending -->
      <details class="atelier-surface min-w-0 p-4" @toggle="toggleOverview">
        <summary class="cursor-pointer select-none text-sm font-medium text-[var(--atelier-ink-secondary)] hover:text-[var(--atelier-ink)] focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--atelier-focus)]">
          {{ copy('查看过去 12 个月的消费', 'View spending over the last 12 months') }}
        </summary>
        <p v-if="currentMonth && !overviewLoading && !trendError" class="mt-4 grid grid-cols-2 gap-4 text-[13px] text-[var(--atelier-ink-secondary)] tabular-nums sm:max-w-lg">
          <span>{{ copy('本月消费', 'Month-to-date spend') }} <strong class="block font-mono text-xl text-[var(--atelier-ink)]">{{ formatUsageMoney(currentMonth.cost, 2) }}</strong></span>
          <span>{{ copy('本月请求', 'Requests this month') }} <strong class="block font-mono text-xl text-[var(--atelier-ink)]">{{ formatUsageNumber(currentMonth.requests) }}</strong></span>
        </p>
        <section class="mt-4" aria-labelledby="usage-monthly-title">
          <div class="mb-3 flex items-center justify-between">
            <h2 id="usage-monthly-title" class="text-sm font-semibold text-[var(--atelier-ink)]">
              {{ copy('每月用量 · 全部请求', 'Monthly usage · All requests') }}
            </h2>
            <UiButton variant="ghost" size="sm" :disabled="overviewLoading" @click="loadOverview">
              {{ overviewLoading ? copy('加载中…', 'Loading…') : copy('刷新', 'Refresh') }}
            </UiButton>
          </div>
          <div v-if="overviewLoading" class="flex h-[240px] items-center justify-center text-sm text-[var(--atelier-ink-muted)]" role="status">
            {{ copy('正在加载每月用量…', 'Loading monthly usage…') }}
          </div>
          <div v-else-if="trendError" class="rounded-lg bg-[var(--atelier-err-bg)] px-3.5 py-2.5 text-xs text-[var(--atelier-err)]" role="alert">
            <Icon name="exclamationCircle" size="sm" class="mr-1 inline-block align-text-bottom" aria-hidden="true" />{{ trendError }}
            <button type="button" class="ml-2 underline" @click="loadOverview">{{ copy('重新加载', 'Reload') }}</button>
          </div>
          <PortalUsageChart v-else :months="months" />
        </section>
      </details>
    </template>

    <!-- Columns Dialog -->
    <PortalDialog :open="showColumns" :title="copy('显示列', 'Visible columns')" @close="showColumns = false">
      <div class="grid grid-cols-2 gap-3">
        <UiCheckbox
          v-for="column in columnsAvailable"
          :key="column.key"
          :model-value="columnKeys.includes(column.key)"
          :disabled="'fixed' in column && column.fixed"
          :label="usageColumnLabel(column.key, !zh)"
          @update:model-value="toggleColumn(column.key)"
        />
      </div>
    </PortalDialog>

    <PortalUsageDetail :open="detailOpen" :row="detailRow" :loading="detailLoading" :error="detailError" @close="closeDetail" />

    <PortalDialog :open="errorDetailOpen && errorsEnabled" :title="copy('错误请求详情', 'Error request details')" wide @close="closeErrorDetail">
      <p v-if="errorDetailLoading" class="text-sm text-[var(--atelier-ink-muted)]" role="status">
        {{ copy('正在加载详情…', 'Loading details…') }}
      </p>
      <p v-if="errorDetailError" class="text-sm text-[var(--atelier-err)]" role="alert"><Icon name="exclamationCircle" size="sm" class="mr-1 inline-block align-text-bottom" aria-hidden="true" />{{ errorDetailError }}</p>
      <template v-if="errorDetail">
        <dl class="grid grid-cols-[minmax(80px,28%)_minmax(0,1fr)] gap-x-3 gap-y-2 text-[13px] tabular-nums [overflow-wrap:anywhere]">
          <dt class="text-[var(--atelier-ink-muted)]">{{ copy('时间', 'Time') }}</dt>
          <dd class="font-mono text-[var(--atelier-ink)]">{{ new Date(errorDetail.created_at).toLocaleString(locale, { hour12: false }) }}</dd>
          <dt class="text-[var(--atelier-ink-muted)]">{{ copy('模型', 'Model') }}</dt>
          <dd class="break-all font-mono text-[var(--atelier-ink)]">{{ errorDetail.model }}</dd>
          <dt class="text-[var(--atelier-ink-muted)]">{{ copy('类型', 'Type') }}</dt>
          <dd class="text-[var(--atelier-ink)]">{{ usageErrorRequestLabel(errorDetail, !zh) }}</dd>
          <dt class="text-[var(--atelier-ink-muted)]">{{ copy('状态码', 'Status code') }}</dt>
          <dd class="font-mono font-semibold text-[var(--atelier-err)]"><Icon name="exclamationCircle" size="sm" class="mr-1 inline-block align-text-bottom" aria-hidden="true" />{{ errorDetail.status_code }}</dd>
          <template v-if="errorDetail.upstream_status_code">
            <dt class="text-[var(--atelier-ink-muted)]">{{ copy('上游状态码', 'Upstream status code') }}</dt>
            <dd class="font-mono text-[var(--atelier-ink)]">{{ errorDetail.upstream_status_code }}</dd>
          </template>
          <dt class="text-[var(--atelier-ink-muted)]">{{ copy('分类', 'Category') }}</dt>
          <dd class="text-[var(--atelier-ink)]">{{ categoryOptions[errorDetail.category] || errorDetail.category }}</dd>
          <dt class="text-[var(--atelier-ink-muted)]">API Key</dt>
          <dd class="text-[var(--atelier-ink)]">{{ errorDetail.key_name }}<span v-if="errorDetail.key_deleted">{{ copy('（已删除）', ' (deleted)') }}</span></dd>
          <dt class="text-[var(--atelier-ink-muted)]">{{ copy('分组', 'Group') }}</dt>
          <dd class="text-[var(--atelier-ink)]">{{ errorDetail.group_name || '—' }}</dd>
          <dt class="text-[var(--atelier-ink-muted)]">{{ copy('端点', 'Endpoint') }}</dt>
          <dd class="break-all font-mono text-[var(--atelier-ink)]">{{ errorDetail.inbound_endpoint || '—' }}</dd>
          <dt class="text-[var(--atelier-ink-muted)]">IP</dt>
          <dd class="font-mono text-[var(--atelier-ink)]">{{ errorDetail.client_ip || '—' }}</dd>
          <dt class="text-[var(--atelier-ink-muted)]">{{ copy('平台', 'Platform') }}</dt>
          <dd class="text-[var(--atelier-ink)]">{{ errorDetail.platform }}</dd>
          <dt class="text-[var(--atelier-ink-muted)]">{{ copy('消息', 'Message') }}</dt>
          <dd class="break-words text-[var(--atelier-ink)]">{{ errorDetail.message }}</dd>
          <dt class="text-[var(--atelier-ink-muted)]">User-Agent</dt>
          <dd class="break-all text-[var(--atelier-ink)]">{{ errorDetail.user_agent || '—' }}</dd>
        </dl>
        <h3 class="mt-5 mb-2 text-sm font-semibold text-[var(--atelier-ink)]">{{ copy('错误响应', 'Error response') }}</h3>
        <pre class="max-h-80 overflow-auto whitespace-pre-wrap break-words rounded-lg border border-[var(--atelier-border)] bg-[var(--atelier-subtle)] p-3.5 font-mono text-xs text-[var(--atelier-ink)]">{{ errorDetail.error_body || copy('未记录响应内容', 'No response body recorded') }}</pre>
      </template>
    </PortalDialog>
  </div>
</template>

<style scoped>
.usage-page .desk-heading { font-size: 24px; }
.usage-page .desk-toolbar .atelier-btn { min-height: 36px; }
.usage-page { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; }
#usage-filters input { width: 100%; height: 36px; }
.usage-page :is(button, summary, a):focus-visible { outline: 2px solid var(--atelier-focus); outline-offset: 2px; }
@media (max-width: 639px) {
  .usage-record-actions { width: 100%; gap: 8px; }
}
</style>

<style>
@media (max-width: 639px) {
  /* PortalUsageAnalytics owns the toolbar, so this touch-target exception crosses its component boundary. */
  .usage-page .desk-toolbar .atelier-btn.usage-filter-trigger { min-height: 44px !important; }
}
</style>
