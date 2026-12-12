<template>
  <div ref="workbench" class="plaza-workbench">
    <header v-if="!hideHeading" class="plaza-heading">
      <div>
        <h1 class="desk-heading">{{ t('modelPlaza.title') }}</h1>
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

    <div v-if="loading" class="catalogue-state" role="status">
      {{ t('modelPlaza.loading') }}
    </div>
    <div v-else-if="error" class="catalogue-state" role="alert">
      <p>{{ t('modelPlaza.loadFailed') }}</p>
      <button type="button" class="atelier-btn atelier-btn-secondary" @click="emit('retry')">
        <Icon name="refresh" size="xs" aria-hidden="true" /> {{ text('重试', 'Retry') }}
      </button>
    </div>

    <template v-else>
      <div class="desk-toolbar catalogue-toolbar">
        <label class="search-control">
          <Icon name="search" size="sm" aria-hidden="true" />
          <input
            v-model="search"
            type="search"
            :placeholder="text('搜索模型 ID、系列或品牌', 'Search model ID, family or brand')"
            :aria-label="text('搜索模型 ID、系列或品牌', 'Search model ID, family or brand')"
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

      <div class="catalogue-layout" :class="{ 'has-inspector': wide && selectedEntry }">
        <section class="min-w-0" :aria-label="text('模型目录', 'Model catalogue')">
          <div class="catalogue-meta">
            <span role="status">{{ text(`${rows.length} 个模型`, `${rows.length} ${rows.length === 1 ? 'model' : 'models'}`) }}</span>
            <span>{{ text('标准时段基础档实付价', 'Standard base price') }} <span v-if="hasTokenPrices">{{ t('modelPlaza.table.unitPerMillion') }}</span></span>
          </div>

          <table v-if="rows.length" class="desk-table catalogue-table">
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
                    <BrandPlatformIcon v-if="row.platforms.length === 1" :platform="row.platforms[0]" size="md" />
                    <BrandModelIcon v-else :model="row.id" size="md" />
                    <span class="model-name">
                      <code>{{ row.id }}</code>
                      <span>{{ row.providers }}</span>
                    </span>
                  </button>
                </td>
                <td class="column-groups">
                  <button
                    type="button"
                    :title="row.groups.join(', ')"
                    :aria-label="row.id + ' ' + row.groups.join(', ')"
                    :aria-haspopup="wide ? undefined : 'dialog'"
                    @click="selectModel(row.id, $event)"
                  >
                    <span class="truncate">{{ row.groups.length === 1 ? row.groupLabel : text(`${row.groups.length} 个分组`, `${row.groups.length} groups`) }}</span>
                    <Icon v-if="row.groups.length > 1" name="chevronRight" size="xs" aria-hidden="true" />
                  </button>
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
            class="detail-container"
            :class="wide ? 'desktop-detail' : 'mobile-detail'"
            :aria-labelledby="headingId"
            @cancel.prevent="closeDetails()"
          >
            <PlazaModelDetail
              :key="selectedEntry.id"
              :offers="selectedEntry.offers"
              v-model:selected-offer="selectedOffer"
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
    </template>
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
import { BrandModelIcon, BrandPlatformIcon, UiSelect } from '@/ui'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import { platformLabel } from '@/utils/platformLabel'
import { modelVendor } from '@/utils/modelCatalog'
import PlazaModelDetail from './PlazaModelDetail.vue'
import { catalogue, displayBand, effectiveGroupRate, PER_MILLION, standardPrice, unitLabel, type CatalogueFilters, type CatalogueSort } from './catalogue'

const props = defineProps<{
  response: ModelPlazaResponse | null
  loading: boolean
  error?: boolean
  initialFilters?: CatalogueFilters
  modelQuery?: string
  hideHeading?: boolean
  embedded?: boolean
  comparedKeys?: string[]
}>()
const emit = defineEmits<{ retry: []; filters: [filters: CatalogueFilters]; 'toggle-compare': [key: string] }>()
const { t, locale } = useI18n()
const auth = useAuthStore()
const app = useAppStore()
const chinese = computed(() => locale.value.startsWith('zh'))
const text = (zh: string, en: string) => chinese.value ? zh : en
const channelsEnabled = computed(() => auth.isAuthenticated && resolveFeatureFlag(app.cachedPublicSettings, FeatureFlags.availableChannels))

const initial = props.initialFilters
const search = ref(initial?.search ?? props.modelQuery ?? '')
const platform = ref(initial?.platform ?? '')
const groupId = ref(initial?.groupId ?? null)
const groupRate = ref(initial?.groupRate ?? null)
const sort = ref(initial?.sort ?? 'name:asc')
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
const page = ref(initial?.page ?? 1)
const pageSize = 24
const selectedId = ref(initial?.selectedId ?? '')
const selectedOffer = ref(initial?.selectedOffer ?? '')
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
  return entries.value.flatMap(entry => {
    const offers = entry.offers.filter(({ group, model }) =>
      (!platform.value || model.platform === platform.value) &&
      (groupId.value == null || group.id === groupId.value) &&
      (groupRate.value == null || effectiveGroupRate(group) === groupRate.value)
    )
    if (!offers.length) return []
    const names = [...new Map(offers.map(({ group }) => [group.id, group.name])).values()].sort(collator.value.compare)
    const rowPlatforms = [...new Set(offers.map(({ model }) => model.platform))]
    return [{
      ...entry,
      offers,
      groups: names,
      groupLabel: names[0].replace(/^(.{20}).{3,}$/u, '$1…'),
      platforms: rowPlatforms,
      providers: rowPlatforms.map(platformLabel).join(', '),
      searchText: offers.map(({ model }) =>
        [model.name, model.family, modelVendor(model).label].filter(Boolean).join(' ').toLowerCase()
      ),
      price: standardPrice(offers)
    }]
  })
})
const sortedRows = computed(() => [...filteredRows.value].sort((left, right) => {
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
// Keystrokes only scan the prepared strings. Rates, tier resolution and sorting stay cached.
const rows = computed(() => {
  const query = search.value.trim().toLowerCase()
  return query ? sortedRows.value.filter(row => row.searchText.some(value => value.includes(query))) : sortedRows.value
})
const pageCount = computed(() => Math.ceil(rows.value.length / pageSize))
const pageRows = computed(() => rows.value.slice((page.value - 1) * pageSize, page.value * pageSize))
const hasTokenPrices = computed(() => pageRows.value.some(row => row.price.kind === 'token'))
const selectedEntry = computed(() => pageRows.value.find(row => row.id === selectedId.value) ?? pageRows.value[0])
const hasFilters = computed(() => Boolean(search.value.trim() || platform.value || groupId.value != null || groupRate.value != null))
const hasIncompletePrices = computed(() => rows.value.some(({ price }) => price.kind === 'token'
  ? price.input.incomplete || price.output.incomplete
  : price.kind === 'metered' && price.band.incomplete))

watch(() => props.modelQuery, value => {
  resetFilters()
  search.value = value ?? ''
  selectedId.value = ''
  selectedOffer.value = ''
  page.value = 1
})
watch([search, platform, groupId, groupRate, sort, page, selectedId, selectedOffer], () => {
  emit('filters', {
    search: search.value, platform: platform.value, groupId: groupId.value, groupRate: groupRate.value,
    sort: sort.value, page: page.value, selectedId: selectedId.value, selectedOffer: selectedOffer.value
  })
})
watch(allGroups, () => {
  if (!props.response) return
  if (!platforms.value.includes(platform.value)) platform.value = ''
  page.value = Math.min(page.value, Math.max(1, pageCount.value))
})
watch(groupOptions, groups => {
  if (!props.response) return
  if (!groups.some(group => group.id === groupId.value)) groupId.value = null
})
watch(rates, options => {
  if (!props.response) return
  if (groupRate.value != null && !options.includes(groupRate.value)) groupRate.value = null
})
watch([search, platform, groupId, groupRate, sort], () => { page.value = 1 })
watch(pageCount, count => {
  if (props.response) page.value = Math.min(page.value, Math.max(1, count))
})
watch(() => selectedEntry.value?.id, () => {
  if (inspector.value) inspector.value.scrollTop = 0
})
watch(wide, () => {
  if (inspector.value instanceof HTMLDialogElement && inspector.value.open) inspector.value.close()
  mobileOpen.value = false
})
watch(inspector, element => {
  if (element instanceof HTMLDialogElement && !element.open) {
    element.showModal()
    element.querySelector<HTMLElement>('button[aria-label*=Close], .close-button')?.focus({ preventScroll: true })
  }
}, { flush: 'post' })

function toggleSort(key: CatalogueSort) {
  sort.value = `${key}:${sortKey.value === key && !descending.value ? 'desc' : 'asc'}`
}

function selectModel(id: string, event: MouseEvent) {
  if (selectedId.value !== id && selectedEntry.value?.id !== id) selectedOffer.value = ''
  selectedId.value = id
  if (wide.value) return
  opener = event.currentTarget as HTMLButtonElement
  mobileOpen.value = true
}

function closeDetails() {
  if (inspector.value instanceof HTMLDialogElement && inspector.value.open) inspector.value.close()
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
.plaza-workbench { min-width: 0; color: var(--atelier-ink); font-size: 14px; font-variant-numeric: tabular-nums; }
.plaza-workbench :is(button, summary, a):focus-visible { outline: 2px solid var(--atelier-focus); outline-offset: 2px; }
.plaza-heading, .catalogue-meta, .catalogue-footer, .pagination, .anonymous-note { display: flex; align-items: center; gap: 8px; }
.plaza-heading, .catalogue-meta, .catalogue-footer { flex-wrap: wrap; justify-content: space-between; }
.plaza-heading { margin-bottom: 16px; }
.plaza-heading h1 { min-width: 0; overflow-wrap: anywhere; text-wrap: balance; }
.catalogue-note, .anonymous-note { margin-bottom: 12px; font-size: 13px; color: var(--atelier-ink-secondary); }
.anonymous-note svg { flex-shrink: 0; }
.catalogue-note summary { width: fit-content; cursor: pointer; font-weight: 500; }
.plaza-description { margin-top: 8px; line-height: 1.65; overflow-wrap: anywhere; }
.plaza-description :deep(a) { color: var(--atelier-accent); text-decoration: underline; }
.plaza-description :deep(p + p), .plaza-description :deep(ul), .plaza-description :deep(ol) { margin-top: 8px; }
.plaza-description :deep(ul), .plaza-description :deep(ol) { list-style: revert; padding-inline-start: 24px; }
.plaza-description :deep(pre), .plaza-description :deep(table) { display: block; max-width: 100%; overflow-x: auto; }

.catalogue-toolbar { padding-bottom: 16px; border-bottom: 1px solid var(--atelier-border); }
.search-control { display: flex; flex: 1 1 210px; min-width: 0; align-items: center; gap: 8px; padding-inline: 12px; color: var(--atelier-ink-secondary); height: 36px; border: 1px solid var(--atelier-field-border); border-radius: 8px; background: var(--atelier-surface); }
.search-control:hover { border-color: var(--atelier-field-hover); }
.search-control svg { flex-shrink: 0; }
.search-control:focus-within { outline: 2px solid var(--atelier-focus); outline-offset: 2px; }
.search-control input { width: 100%; min-width: 0; height: 100%; padding: 0; background: transparent; color: var(--atelier-ink); outline: none; }
.search-control input::placeholder { color: var(--atelier-ink-muted); }
.filter-control { min-width: 0; flex: 0 1 160px; }
.filter-control :deep([role='combobox']) { height: 36px; }
.catalogue-layout { display: grid; grid-template-columns: minmax(0, 1fr); align-items: start; gap: 24px; }
.catalogue-layout.has-inspector { grid-template-columns: minmax(0, 1fr) minmax(344px, 36%); }
.catalogue-meta, .catalogue-footer { padding-block: 12px; font-size: 12px; color: var(--atelier-ink-secondary); }
.catalogue-meta > :first-child { font-weight: 500; color: var(--atelier-ink); }
.catalogue-footer p { flex: 1 1 240px; }
.pagination { margin-inline-start: auto; }
.pagination button { width: 36px; height: 36px; padding: 0; }

.catalogue-table { width: 100%; table-layout: fixed; border-collapse: collapse; font-size: 14px; }
.catalogue-table :is(th, td) { padding: 8px; border-bottom: 1px solid var(--atelier-border); text-align: start; overflow-wrap: anywhere; white-space: normal; }
.catalogue-table th { background: var(--atelier-header-band); font-size: 12px; font-weight: 500; color: var(--atelier-ink-secondary); }
.catalogue-table th button { min-height: 32px; text-align: inherit; }
.catalogue-table th button:hover { color: var(--atelier-ink); }
.sort-indicator { color: var(--atelier-accent); }
.catalogue-table .column-name { width: 37%; padding: 0; }
.catalogue-table th.column-name { padding-inline-start: 12px; }
.catalogue-table .column-groups { width: 23%; }
.catalogue-table .column-input, .catalogue-table .column-output, .catalogue-table .column-metered { text-align: end; }
.column-groups button { display: inline-flex; align-items: center; gap: 4px; min-height: 36px; max-width: 100%; text-align: start; font-size: 13px; color: var(--atelier-ink-secondary); }
.column-groups button:hover { text-decoration: underline; text-underline-offset: 4px; }
.column-groups svg { flex-shrink: 0; }
.catalogue-table tbody td { padding-block: 8px; }
.catalogue-table tbody tr:hover { background: var(--atelier-hover); }
.model-button { display: flex; align-items: center; gap: 12px; width: 100%; min-height: 52px; padding: 4px 8px 4px 12px; text-align: start; }
.catalogue-table .model-button:focus-visible { outline-offset: -2px; }
.catalogue-table tbody tr.selected-row { background: var(--atelier-accent-soft); }
.selected-row .model-button { box-shadow: inset 3px 0 var(--atelier-accent); }
.model-name { display: grid; min-width: 0; gap: 2px; }
.model-name code { font: 500 14px/1.4 var(--font-mono); overflow-wrap: anywhere; }
.model-name > span, .metered-unit { color: var(--atelier-ink-secondary); font-size: 12px; }
.numeric { font: 500 14px/1.5 var(--font-mono); font-variant-numeric: tabular-nums; }
.catalogue-state { display: grid; min-height: 160px; place-content: center; justify-items: center; gap: 12px; padding: 16px; text-align: center; color: var(--atelier-ink-secondary); }
.desktop-detail { position: sticky; top: calc(var(--shell-topbar-height, 52px) + 16px); max-height: calc(100dvh - var(--shell-topbar-height, 52px) - 32px); padding: 16px 0 16px 24px; border-inline-start: 1px solid var(--atelier-border); overflow-y: auto; }
.mobile-detail { position: fixed; inset: auto 0 0; width: min(100%, 544px); max-width: 100%; max-height: 90dvh; margin: 0 auto; padding: 16px 16px calc(16px + env(safe-area-inset-bottom)); overflow-y: auto; overscroll-behavior: contain; color: var(--atelier-ink); background: var(--atelier-surface); border: 0; border-radius: 8px 8px 0 0; }
.mobile-detail::backdrop { background: color-mix(in srgb, var(--atelier-ink) 40%, transparent); }
.mobile-label, .catalogue-toolbar .mobile-sort { display: none; }

@media (max-width: 767px) {
  .search-control { flex-basis: 100%; }
  .search-control input { font-size: 16px; }
  .filter-control { flex: 1 1 40%; }
  .catalogue-toolbar .mobile-sort { display: block; }
  .mobile-label { display: inline; margin-inline-end: 8px; color: var(--atelier-ink-secondary); font: 400 12px var(--font-sans); }
  .catalogue-table, .catalogue-table tbody { display: block; }
  .catalogue-table thead { display: none; }
  .catalogue-table tbody tr { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); align-items: center; padding-bottom: 12px; border-top: 1px solid var(--atelier-border); }
  .catalogue-table tbody td { border: 0; padding: 0; text-align: start; }
  .catalogue-table tbody .column-name { grid-column: 1 / -1; width: auto; }
  .catalogue-table tbody .column-groups { width: auto; grid-column: 1 / -1; }
  .catalogue-table tbody .column-metered { grid-column: 1 / -1; text-align: start; }
  .model-button { padding-left: 0; min-height: 48px; }
  .column-groups button { min-height: 32px; }
}
</style>
