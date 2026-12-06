<template>
  <div ref="workbench" class="plaza-workbench">
    <header v-if="!hideHeading" class="plaza-heading">
      <div>
        <h1>{{ t('modelPlaza.title') }}</h1>
        <p>{{ text('按模型查找分组和实付价格。', 'Find models and compare sale prices across groups.') }}</p>
      </div>
      <RouterLink v-if="channelsEnabled" to="/available-channels" class="atelier-btn atelier-btn-secondary">
        {{ t('nav.availableChannels') }} <Icon name="externalLink" size="xs" aria-hidden="true" />
      </RouterLink>
    </header>

    <details v-if="descriptionHtml" class="catalogue-note">
      <summary>{{ text('计费说明', 'Pricing notes') }}</summary>
      <div class="plaza-description" v-html="descriptionHtml"></div>
    </details>
    <p v-if="!auth.isAuthenticated" class="anonymous-note">
      <Icon name="infoCircle" size="sm" aria-hidden="true" />
      {{ t('modelPlaza.anonymousHint') }}
    </p>

    <div v-if="loading" class="catalogue-state catalogue-panel" role="status">
      {{ t('modelPlaza.loading') }}
    </div>
    <div v-else-if="error" class="catalogue-state catalogue-panel" role="alert">
      <p>{{ t('modelPlaza.loadFailed') }}</p>
      <button type="button" class="atelier-btn atelier-btn-secondary" @click="emit('retry')">
        <Icon name="refresh" size="xs" aria-hidden="true" /> {{ text('重试', 'Retry') }}
      </button>
    </div>

    <div v-else class="catalogue-layout" :class="{ 'has-inspector': wide && selectedEntry }">
      <section class="catalogue-panel" :aria-label="text('模型目录', 'Model catalogue')">
        <div class="catalogue-toolbar">
          <label class="search-control">
            <Icon name="search" size="sm" aria-hidden="true" />
            <input
              v-model="search"
              type="search"
              :placeholder="text('搜索模型 ID', 'Search model IDs')"
              :aria-label="text('搜索模型 ID', 'Search model IDs')"
            />
          </label>
          <div class="filter-control">
            <UiSelect :model-value="platform" :options="platformOptions" :aria-label="t('modelPlaza.filters.platformLabel')" @update:model-value="platform = String($event ?? '')" />
          </div>
          <div class="filter-control">
            <UiSelect :model-value="groupId" :options="groupSelectOptions" :aria-label="t('modelPlaza.filters.groupLabel')" @update:model-value="groupId = typeof $event === 'number' ? $event : null" />
          </div>
          <div class="filter-control">
            <UiSelect :model-value="groupRate" :options="rateOptions" :aria-label="t('modelPlaza.filters.rateLabel')" @update:model-value="groupRate = typeof $event === 'number' ? $event : null" />
          </div>
          <div class="filter-control mobile-sort">
            <UiSelect :model-value="sort" :options="sortOptions" :aria-label="text('排序', 'Sort by')" @update:model-value="sort = String($event ?? 'name:asc')" />
          </div>
        </div>

        <div class="catalogue-meta">
          <span role="status">{{ text(`${rows.length} 个模型`, `${rows.length} ${rows.length === 1 ? 'model' : 'models'}`) }}</span>
          <span>{{ text('标准时段 · 基础档实付价', 'Standard period · Base-tier sale prices') }}</span>
        </div>

        <table v-if="rows.length" class="catalogue-table">
          <thead>
            <tr>
              <th
                v-for="column in sorts"
                :key="column.key"
                :class="`column-${column.key}`"
                scope="col"
                :aria-sort="sortKey === column.key ? (descending ? 'descending' : 'ascending') : undefined"
              >
                <button type="button" @click="toggleSort(column.key)">
                  {{ column.label }}
                  <span v-if="sortKey === column.key" class="sort-indicator" aria-hidden="true">{{ descending ? '↓' : '↑' }}</span>
                </button>
                <span v-if="column.key === 'input' || column.key === 'output'" class="column-unit">$/1M tokens</span>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in pageRows" :key="row.id" :class="{ 'selected-row': selectedEntry?.id === row.id && (wide || mobileOpen) }">
              <td class="column-name">
                <button
                  type="button"
                  class="model-button"
                  :aria-pressed="wide ? selectedEntry?.id === row.id : undefined"
                  :aria-haspopup="wide ? undefined : 'dialog'"
                  @click="selectModel(row.id, $event)"
                >
                  <Icon name="cube" size="sm" class="model-icon" aria-hidden="true" />
                  <span class="model-name">
                    <code>{{ row.id }}</code>
                    <span>{{ row.providers }}</span>
                  </span>
                  <Icon name="chevronRight" size="xs" class="row-arrow" aria-hidden="true" />
                </button>
              </td>
              <td class="column-groups">
                <span class="mobile-label">{{ text('分组', 'Groups:') }} </span>
                <span :title="row.groups.join(', ')">{{ row.groups[0] }}</span>
                <span v-if="row.groups.length > 1" class="more-groups">+{{ row.groups.length - 1 }}</span>
              </td>
              <template v-if="row.price.kind === 'token'">
                <td class="column-input numeric"><span class="mobile-label">{{ t('modelPlaza.table.input') }} </span>{{ displayBand(row.price.input, PER_MILLION) }}</td>
                <td class="column-output numeric"><span class="mobile-label">{{ t('modelPlaza.table.output') }} </span>{{ displayBand(row.price.output, PER_MILLION) }}</td>
              </template>
              <td v-else class="column-metered" colspan="2">
                <template v-if="row.price.kind === 'metered'">
                  <span class="numeric">{{ displayBand(row.price.band, 1) }}</span>
                  <span class="metered-unit"> / {{ unitLabel(row.price.unit, chinese) }}</span>
                </template>
                <span v-else class="metered-unit">{{ text('按分组定价，单位不同', 'Billing units vary by group') }}</span>
              </td>
            </tr>
          </tbody>
        </table>
        <div v-else class="catalogue-state">
          <p>{{ hasFilters ? t('modelPlaza.noSearchResult') : text('暂无可展示的模型', 'No models to display') }}</p>
          <button v-if="hasFilters" type="button" class="atelier-btn atelier-btn-secondary" @click="resetFilters">
            {{ text('清除筛选', 'Clear filters') }}
          </button>
        </div>

        <footer v-if="rows.length" class="catalogue-footer">
          <p>
            {{ text('价格区间涵盖所列分组和按量计费的档位。点击模型查看明细。', 'Ranges cover listed groups and metered tiers. Select a model for details.') }}
            <template v-if="hasIncompletePrices">{{ text(' * 部分分组未提供报价。', ' * Some groups have no listed price.') }}</template>
          </p>
          <div v-if="pageCount > 1" class="pagination">
            <button type="button" class="atelier-btn atelier-btn-secondary" :disabled="page === 1" :aria-label="text('上一页', 'Previous page')" @click="page--">
              <Icon name="chevronLeft" size="xs" aria-hidden="true" />
            </button>
            <span>{{ page }} / {{ pageCount }}</span>
            <button type="button" class="atelier-btn atelier-btn-secondary" :disabled="page === pageCount" :aria-label="text('下一页', 'Next page')" @click="page++">
              <Icon name="chevronRight" size="xs" aria-hidden="true" />
            </button>
          </div>
        </footer>
      </section>

      <Teleport to="body" :disabled="wide">
        <component
          :is="wide ? 'aside' : 'dialog'"
          v-if="selectedEntry && (wide || mobileOpen)"
          ref="inspector"
          class="catalogue-panel detail-container"
          :class="wide ? 'desktop-detail' : 'mobile-detail'"
          :aria-labelledby="headingId"
          @cancel.prevent="closeDetails()"
        >
          <PlazaModelDetail
            :key="selectedEntry.id"
            :offers="selectedEntry.offers"
            :heading-id="headingId"
            :authenticated="auth.isAuthenticated"
            :closable="!wide"
            :compared-keys="comparedKeys"
            @close="closeDetails"
            @toggle-compare="compareOffer"
          />
        </component>
      </Teleport>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import type { ModelPlazaResponse } from '@/api/modelPlaza'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import UiSelect from '@/ui/UiSelect.vue'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import { platformLabel } from '@/utils/platformLabel'
import { matchesCatalogModel } from '@/utils/modelCatalog'
import PlazaModelDetail from './PlazaModelDetail.vue'
import { catalogue, displayBand, effectiveGroupRate, PER_MILLION, standardPrice, unitLabel, type CatalogueSort } from './catalogue'

const props = defineProps<{
  response: ModelPlazaResponse | null
  loading: boolean
  error?: boolean
  modelQuery?: string
  hideHeading?: boolean
  embedded?: boolean
  comparedKeys?: string[]
}>()
const emit = defineEmits<{ retry: []; 'toggle-compare': [key: string] }>()
const { t, locale } = useI18n()
const auth = useAuthStore()
const app = useAppStore()
const chinese = computed(() => locale.value.startsWith('zh'))
const text = (zh: string, en: string) => chinese.value ? zh : en
const channelsEnabled = computed(() => auth.isAuthenticated && resolveFeatureFlag(app.cachedPublicSettings, FeatureFlags.availableChannels))

const search = ref(props.modelQuery ?? '')
const platform = ref('')
const groupId = ref<number | null>(null)
const groupRate = ref<number | null>(null)
const sort = ref('name:asc')
const sortKey = computed(() => sort.value.split(':')[0] as CatalogueSort)
const descending = computed(() => sort.value.endsWith(':desc'))
const sorts = computed<{ key: CatalogueSort; label: string }[]>(() => [
  { key: 'name', label: text('模型 ID', 'Model ID') },
  { key: 'groups', label: text('分组', 'Groups') },
  { key: 'input', label: t('modelPlaza.table.input') },
  { key: 'output', label: t('modelPlaza.table.output') }
])
const sortOptions = computed(() => sorts.value.flatMap(({ key, label }) => [
  { value: `${key}:asc`, label: `${label} ↑` },
  { value: `${key}:desc`, label: `${label} ↓` }
]))
const page = ref(1)
const pageSize = 24
const selectedId = ref('')
const wide = ref(false)
const mobileOpen = ref(false)
const workbench = ref<HTMLElement | null>(null)
const inspector = ref<HTMLElement | null>(null)
const headingId = useId()
let opener: HTMLButtonElement | null = null
let resizeObserver: ResizeObserver | undefined

const descriptionHtml = computed(() => {
  const description = props.response?.description?.trim()
  return description ? DOMPurify.sanitize(marked.parse(description, { async: false })) : ''
})
const allGroups = computed(() => props.response?.groups ?? [])
const platforms = computed(() => [...new Set(allGroups.value.flatMap(group => group.models.map(model => model.platform)))].sort())
const groupOptions = computed(() => allGroups.value.filter(group =>
  !platform.value || group.models.some(model => model.platform === platform.value)
))
const rates = computed(() => [...new Set(groupOptions.value
  .filter(group => groupId.value == null || group.id === groupId.value)
  .map(effectiveGroupRate))].sort((left, right) => left - right))
const platformOptions = computed(() => [
  { value: '', label: text('全部平台', 'All platforms') },
  ...platforms.value.map(value => ({ value, label: platformLabel(value) }))
])
const groupSelectOptions = computed(() => [
  { value: null, label: text('全部分组', 'All groups') },
  ...groupOptions.value.map(group => ({ value: group.id, label: group.name }))
])
const rateOptions = computed(() => [
  { value: null, label: text('全部分组倍率', 'All group rates') },
  ...rates.value.map(value => ({ value, label: `${value}×` }))
])

const entries = computed(() => catalogue(allGroups.value))
const collator = computed(() => new Intl.Collator(locale.value, { numeric: true, sensitivity: 'base' }))
const filteredRows = computed(() => {
  const query = search.value.trim().toLowerCase()
  return entries.value.flatMap(entry => {
    const offers = entry.offers.filter(({ group, model }) =>
      (!platform.value || model.platform === platform.value) &&
      (groupId.value == null || group.id === groupId.value) &&
      (groupRate.value == null || effectiveGroupRate(group) === groupRate.value) &&
      (!query || matchesCatalogModel(model, query))
    )
    if (!offers.length) return []
    const names = [...new Map(offers.map(({ group }) => [group.id, group.name])).values()].sort(collator.value.compare)
    return [{
      ...entry,
      offers,
      groups: names,
      providers: [...new Set(offers.map(offer => platformLabel(offer.model.platform)))].join(' · '),
      price: standardPrice(offers)
    }]
  })
})
const rows = computed(() => [...filteredRows.value].sort((left, right) => {
  const key = sortKey.value
  const direction = descending.value ? -1 : 1
  const names = collator.value.compare(left.id, right.id)
  if (key === 'name') return direction * names
  if (key === 'groups') return direction * collator.value.compare(left.groups[0], right.groups[0]) || names
  const leftPrice = left.price.kind === 'token' ? left.price[key].low : null
  const rightPrice = right.price.kind === 'token' ? right.price[key].low : null
  if (leftPrice == null) return rightPrice == null ? names : 1
  if (rightPrice == null) return -1
  return direction * (leftPrice - rightPrice) || names
}))
const pageCount = computed(() => Math.ceil(rows.value.length / pageSize))
const pageRows = computed(() => rows.value.slice((page.value - 1) * pageSize, page.value * pageSize))
const selectedEntry = computed(() => pageRows.value.find(row => row.id === selectedId.value) ?? pageRows.value[0])
const hasFilters = computed(() => Boolean(search.value.trim() || platform.value || groupId.value != null || groupRate.value != null))
const hasIncompletePrices = computed(() => rows.value.some(({ price }) => price.kind === 'token'
  ? price.input.incomplete || price.output.incomplete
  : price.kind === 'metered' && price.band.incomplete))

watch(() => props.modelQuery, value => { search.value = value ?? '' })
watch(groupOptions, groups => {
  if (!groups.some(group => group.id === groupId.value)) groupId.value = null
})
watch(rates, options => {
  if (groupRate.value != null && !options.includes(groupRate.value)) groupRate.value = null
})
watch([search, platform, groupId, groupRate, sort], () => { page.value = 1 })
watch(pageCount, count => { page.value = Math.min(page.value, Math.max(1, count)) })
watch(wide, () => { mobileOpen.value = false })
watch(inspector, element => {
  if (element instanceof HTMLDialogElement && !element.open) element.showModal()
}, { flush: 'post' })

function toggleSort(key: CatalogueSort) {
  sort.value = `${key}:${sortKey.value === key && !descending.value ? 'desc' : 'asc'}`
}

function selectModel(id: string, event: MouseEvent) {
  selectedId.value = id
  if (wide.value) return
  opener = event.currentTarget as HTMLButtonElement
  mobileOpen.value = true
}

function closeDetails() {
  if (inspector.value instanceof HTMLDialogElement) inspector.value.close()
  mobileOpen.value = false
  opener?.focus({ preventScroll: true })
  opener = null
}

function compareOffer(key: string) {
  closeDetails()
  emit('toggle-compare', key)
}

function resetFilters() {
  search.value = ''
  platform.value = ''
  groupId.value = null
  groupRate.value = null
}

onMounted(() => {
  if (!workbench.value) return
  const update = (width: number) => { wide.value = width >= 900 }
  update(workbench.value.getBoundingClientRect().width)
  if (typeof ResizeObserver === 'undefined') return
  resizeObserver = new ResizeObserver(([entry]) => update(entry.contentRect.width))
  resizeObserver.observe(workbench.value)
})
onBeforeUnmount(() => resizeObserver?.disconnect())
</script>

<style scoped>
.plaza-workbench { min-width: 0; color: var(--atelier-ink); }
.plaza-heading { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: end; gap: 0.625rem 1rem; margin-bottom: 1rem; }
.plaza-heading h1 { font-size: clamp(1.5rem, 3vw, 2rem); font-weight: 650; letter-spacing: -0.035em; line-height: 1.2; }
.plaza-heading p { margin-top: 0.375rem; font-size: 0.875rem; color: var(--atelier-ink-secondary); }
.catalogue-note, .anonymous-note { margin-bottom: 0.75rem; font-size: 0.8125rem; color: var(--atelier-ink-secondary); }
.anonymous-note { display: flex; align-items: center; gap: 0.375rem; }
.anonymous-note svg { flex-shrink: 0; color: rgb(var(--text-accent)); }
.catalogue-note { border: 1px solid var(--atelier-border); border-radius: var(--radius-control); padding: 0.625rem 0.875rem; background-color: var(--atelier-surface); }
.catalogue-note summary { cursor: pointer; font-weight: 600; }
.plaza-description { margin-top: 0.5rem; line-height: 1.65; overflow-wrap: anywhere; }
.plaza-description :deep(a) { color: rgb(var(--text-accent)); text-decoration: underline; }
.plaza-description :deep(p + p), .plaza-description :deep(ul), .plaza-description :deep(ol) { margin-top: 0.5rem; }
.plaza-description :deep(ul), .plaza-description :deep(ol) { list-style: revert; padding-inline-start: 1.5rem; }
.plaza-description :deep(pre), .plaza-description :deep(table) { display: block; max-width: 100%; overflow-x: auto; }
.catalogue-layout { display: grid; grid-template-columns: minmax(0, 1fr); align-items: start; gap: 0.875rem; }
.catalogue-layout.has-inspector { grid-template-columns: minmax(0, 1fr) minmax(20rem, 34%); }
.catalogue-panel { min-width: 0; border: 1px solid var(--atelier-border); border-radius: var(--radius-card); background-color: var(--atelier-surface); box-shadow: var(--atelier-shadow-xs); }
.catalogue-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; padding: 0.75rem; background-color: var(--atelier-header-band); border-radius: var(--radius-card) var(--radius-card) 0 0; }
.search-control { display: flex; flex: 1 1 12rem; min-width: 0; align-items: center; gap: 0.5rem; padding-inline: 0.625rem; color: var(--atelier-ink-muted); min-height: 2.25rem; border: 1px solid var(--atelier-field-border); border-radius: var(--radius-control); background-color: var(--atelier-surface); box-shadow: var(--atelier-shadow-control); transition: border-color var(--motion-fast) ease; }
.search-control:hover { border-color: var(--atelier-field-hover); }
.search-control svg { flex-shrink: 0; }
.search-control:focus-within { border-color: var(--atelier-focus); box-shadow: 0 0 0 3px var(--atelier-focus-halo); }
.search-control input { width: 100%; min-width: 0; padding-block: 0.35rem; font-size: 0.875rem; background: transparent; color: var(--atelier-ink); outline: none; }
.search-control input::placeholder { color: var(--atelier-ink-muted); }
.filter-control { min-width: 0; max-width: min(100%, 11.5rem); }
.catalogue-meta, .catalogue-footer { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 0.375rem 0.75rem; padding: 0.5rem 0.875rem; font-size: 0.75rem; color: var(--atelier-ink-secondary); }
.catalogue-meta { border-top: 1px solid var(--atelier-border); background-color: var(--atelier-subtle); }
.catalogue-meta > :first-child { font-weight: 600; color: var(--atelier-ink); }
.catalogue-footer { min-height: 3rem; border-top: 1px solid var(--atelier-border); }
.catalogue-footer p { flex: 1 1 15rem; }
.pagination { display: flex; align-items: center; gap: 0.5rem; margin-inline-start: auto; font-variant-numeric: tabular-nums; }
.pagination button { min-width: 2rem; min-height: 2rem; padding: 0; }
.catalogue-table { width: 100%; table-layout: fixed; border-collapse: collapse; font-size: 0.8125rem; }
.catalogue-table th, .catalogue-table td { border-top: 1px solid var(--atelier-border); padding: 0.5rem 0.625rem; text-align: start; overflow-wrap: anywhere; }
.catalogue-table th { font-size: 0.75rem; font-weight: 600; color: var(--atelier-ink-secondary); }
.catalogue-table th button { min-height: 1.5rem; text-align: inherit; }
.catalogue-table th button:hover { color: var(--atelier-ink); }
.column-unit { display: block; color: var(--atelier-ink-muted); font-size: 0.6875rem; font-weight: 400; }
.sort-indicator { color: rgb(var(--text-accent)); }
.catalogue-table .column-name { width: 38%; padding: 0; }
.catalogue-table th.column-name { padding-inline-start: 0.875rem; }
.catalogue-table .column-groups { width: 22%; }
.catalogue-table .column-groups > span:first-of-type { display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
.catalogue-table .column-input, .catalogue-table .column-output { width: 20%; text-align: end; }
.catalogue-table tr > :last-child { padding-inline-end: 0.875rem; }
.catalogue-table tbody tr:hover { background-color: var(--atelier-hover); }
.catalogue-table tbody .selected-row { background-color: var(--atelier-selected-row); }
.model-button { position: relative; display: flex; align-items: center; gap: 0.5rem; width: 100%; min-height: 3.25rem; padding: 0.375rem 0.625rem 0.375rem 0.875rem; text-align: start; }
.model-button:focus:not(:focus-visible) { outline: none; }
.model-button:focus-visible { outline: 2px solid var(--atelier-focus); outline-offset: -2px; }
.selected-row .model-button { box-shadow: inset 3px 0 0 var(--atelier-accent); }
.model-icon { flex-shrink: 0; color: rgb(var(--text-accent)); }
.model-name { display: grid; min-width: 0; gap: 0.125rem; }
.model-name code { font-weight: 600; }
.model-name > span { color: var(--atelier-ink-muted); font-size: 0.6875rem; }
.row-arrow { flex-shrink: 0; margin-inline-start: auto; color: var(--atelier-ink-muted); }
.more-groups { display: inline-block; margin-inline-start: 0.25rem; padding: 0 0.25rem; border-radius: 0.25rem; background-color: var(--atelier-subtle); color: var(--atelier-ink-secondary); font-size: 0.6875rem; }
.numeric { font-family: var(--font-mono); font-variant-numeric: tabular-nums; font-weight: 500; }
.metered-unit { color: var(--atelier-ink-secondary); }
.catalogue-state { display: grid; min-height: 10rem; place-content: center; justify-items: center; gap: 0.75rem; padding: 1rem; text-align: center; font-size: 0.875rem; color: var(--atelier-ink-secondary); }
.desktop-detail { position: sticky; top: calc(var(--shell-topbar-height, 52px) + 1rem); max-height: calc(100dvh - var(--shell-topbar-height, 52px) - 2rem); overflow-y: auto; }
.mobile-detail { position: fixed; inset: auto 0 0; width: min(100%, 34rem); max-width: 100%; max-height: 88dvh; margin: 0 auto; padding: 0 0 env(safe-area-inset-bottom); overflow-y: auto; overscroll-behavior: contain; color: var(--atelier-ink); border-radius: var(--radius-overlay) var(--radius-overlay) 0 0; }
.mobile-detail::backdrop { background-color: color-mix(in srgb, var(--atelier-ink) 40%, transparent); }
.mobile-label, .catalogue-toolbar .mobile-sort { display: none; }

@media (max-width: 639px) {
  .search-control { flex-basis: 100%; min-height: 2.75rem; }
  .search-control input { font-size: 1rem; }
  .filter-control { flex: 1 1 42%; max-width: 100%; }
  .filter-control :deep([role='combobox']) { min-height: 2.75rem; }
  .catalogue-toolbar .mobile-sort { display: block; }
  .mobile-label { display: inline; color: var(--atelier-ink-muted); font: 400 0.75rem var(--font-sans); }
  .catalogue-table, .catalogue-table tbody { display: block; }
  .catalogue-table thead { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  .catalogue-table thead button { visibility: hidden; }
  .catalogue-table tbody tr { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); padding-bottom: 0.5rem; border-top: 1px solid var(--atelier-border); }
  .catalogue-table tbody td { width: auto; border: 0; padding: 0.1875rem 0.875rem; text-align: start; }
  .catalogue-table tbody .column-name { grid-column: 1 / -1; width: auto; padding: 0; }
  .catalogue-table tbody .column-groups, .catalogue-table tbody .column-metered { grid-column: 1 / -1; }
  .catalogue-table tbody .column-groups { width: auto; }
  .catalogue-table tbody .column-input, .catalogue-table tbody .column-output { width: auto; }
  .model-button { min-height: 2.75rem; padding-inline-end: 0.875rem; }
  .catalogue-meta > :last-child::after { content: ' · $/1M tokens'; }
}
</style>
