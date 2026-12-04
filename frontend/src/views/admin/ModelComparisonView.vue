<template>
  <div class="space-y-5" data-admin-page="model-comparison">
    <!-- Summary KPI strip -->
    <div class="grid grid-cols-2 gap-3 sm:grid-cols-4">
      <div class="card p-4">
        <div class="text-xs text-gray-500 dark:text-dark-400">
          {{ t('admin.modelComparison.totalModels', '模型总数') }}
        </div>
        <div class="mt-1 text-2xl font-semibold tabular-nums text-gray-900 dark:text-white">
          {{ allComparisons.length }}
        </div>
      </div>
      <div class="card p-4">
        <div class="text-xs text-gray-500 dark:text-dark-400">
          {{ t('admin.modelComparison.comparableModels', '可跨分组比价') }}
        </div>
        <div class="mt-1 text-2xl font-semibold tabular-nums text-emerald-600 dark:text-emerald-400">
          {{ comparableCount }}
        </div>
      </div>
      <div class="card p-4">
        <div class="text-xs text-gray-500 dark:text-dark-400">
          {{ t('admin.modelComparison.activeGroups', '参与分组') }}
        </div>
        <div class="mt-1 text-2xl font-semibold tabular-nums text-gray-900 dark:text-white">
          {{ groups.length }}
        </div>
      </div>
      <div class="card p-4">
        <div class="text-xs text-gray-500 dark:text-dark-400">
          {{ t('admin.modelComparison.maxSpread', '最大价差') }}
        </div>
        <div class="mt-1 text-2xl font-semibold tabular-nums text-amber-600 dark:text-amber-400">
          {{ maxSpreadText }}
        </div>
      </div>
    </div>

    <!-- Filter & action bar -->
    <div class="card p-4">
      <div class="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
        <div class="flex flex-1 flex-wrap items-center gap-3">
          <div class="relative w-full sm:w-64">
            <Icon
              name="search"
              size="md"
              class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400 dark:text-dark-400"
            />
            <input
              v-model="search"
              type="text"
              class="input pl-10"
              :placeholder="t('admin.modelComparison.searchPlaceholder', '搜索模型或平台...')"
            />
          </div>

          <select v-model="platform" class="input w-40">
            <option value="">{{ t('admin.modelComparison.allPlatforms', '全部平台') }}</option>
            <option v-for="p in platformOptions" :key="p" :value="p">{{ p }}</option>
          </select>

          <select v-model="groupIdStr" class="input w-48">
            <option value="">{{ t('admin.modelComparison.allGroups', '全部分组') }}</option>
            <option v-for="g in groups" :key="g.id" :value="String(g.id)">
              {{ g.name }} ({{ g.rate_multiplier }}x)
            </option>
          </select>

          <select v-model="sort" class="input w-44">
            <option value="spread">{{ t('admin.modelComparison.sortSpread', '按价差降序') }}</option>
            <option value="input">{{ t('admin.modelComparison.sortInput', '按最低输入价升序') }}</option>
            <option value="output">{{ t('admin.modelComparison.sortOutput', '按最低输出价升序') }}</option>
            <option value="name">{{ t('admin.modelComparison.sortName', '按模型名排序') }}</option>
          </select>

          <label class="inline-flex cursor-pointer items-center gap-2 text-sm text-gray-700 dark:text-dark-200">
            <input
              v-model="onlyComparable"
              type="checkbox"
              class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
            />
            <span>{{ t('admin.modelComparison.onlyComparable', '仅看多分组模型') }}</span>
          </label>
        </div>

        <div class="flex flex-shrink-0 items-center gap-2">
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="loading"
            @click="load"
          >
            <Icon name="refresh" size="sm" class="mr-1.5" :class="loading ? 'animate-spin' : ''" />
            {{ t('common.refresh', '刷新') }}
          </button>
          <button
            type="button"
            class="btn btn-primary"
            :disabled="filtered.length === 0"
            @click="exportCsv"
          >
            <Icon name="download" size="sm" class="mr-1.5" />
            {{ t('admin.modelComparison.exportCsv', '导出 CSV') }}
          </button>
        </div>
      </div>
    </div>

    <!-- Error / Loading / Empty -->
    <div v-if="error" class="card border-red-200 bg-red-50/60 p-4 text-sm text-red-700 dark:border-red-900/60 dark:bg-red-950/30 dark:text-red-300">
      {{ error }}
    </div>

    <div v-else-if="loading && allComparisons.length === 0" class="card p-10 text-center text-sm text-gray-500 dark:text-dark-400">
      {{ t('common.loading', '加载中...') }}
    </div>

    <div v-else-if="filtered.length === 0" class="card p-10 text-center text-sm text-gray-500 dark:text-dark-400">
      {{ t('admin.modelComparison.empty', '没有匹配的模型定价记录') }}
    </div>

    <!-- Comparison table -->
    <div v-else class="card overflow-hidden">
      <div class="overflow-x-auto">
        <table class="min-w-full divide-y divide-gray-200 text-sm dark:divide-dark-700">
          <thead class="bg-gray-50/80 text-xs uppercase tracking-wide text-gray-500 dark:bg-dark-800/70 dark:text-dark-400">
            <tr>
              <th class="px-4 py-3 text-left font-medium">{{ t('admin.modelComparison.colModel', '模型') }}</th>
              <th class="px-4 py-3 text-left font-medium">{{ t('admin.modelComparison.colPlatform', '平台') }}</th>
              <th class="px-4 py-3 text-right font-medium">{{ t('admin.modelComparison.colOffers', '分组数') }}</th>
              <th class="px-4 py-3 text-left font-medium">{{ t('admin.modelComparison.colCheapest', '最低实付分组') }}</th>
              <th class="px-4 py-3 text-right font-medium">{{ t('admin.modelComparison.colMinInput', '最低输入 ($/M)') }}</th>
              <th class="px-4 py-3 text-right font-medium">{{ t('admin.modelComparison.colMinOutput', '最低输出 ($/M)') }}</th>
              <th class="px-4 py-3 text-right font-medium">{{ t('admin.modelComparison.colSpread', '价差') }}</th>
              <th class="px-4 py-3 text-right font-medium">{{ t('common.actions', '操作') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-gray-100 dark:divide-dark-800">
            <template v-for="item in filtered" :key="item.key">
              <tr
                class="cursor-pointer transition-colors hover:bg-gray-50/70 dark:hover:bg-dark-800/50"
                @click="toggleExpand(item.key)"
              >
                <td class="px-4 py-3 font-mono text-xs font-medium text-gray-900 dark:text-white">
                  <span>{{ item.name }}</span>
                  <span
                    v-if="item.multiTier"
                    class="ml-2 rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-sans text-amber-800 dark:bg-amber-900/40 dark:text-amber-300"
                  >
                    {{ t('admin.modelComparison.multiTier', '阶梯') }}
                  </span>
                </td>
                <td class="px-4 py-3 text-xs text-gray-600 dark:text-dark-300">
                  {{ item.platform }}
                </td>
                <td class="px-4 py-3 text-right tabular-nums text-gray-700 dark:text-dark-200">
                  {{ item.offers.length }}
                </td>
                <td class="px-4 py-3 text-xs text-gray-700 dark:text-dark-200">
                  <template v-if="bestOffer(item)">
                    <span class="font-medium text-emerald-700 dark:text-emerald-400">
                      {{ bestOffer(item)!.groupName }}
                    </span>
                    <span class="ml-1 text-gray-400">({{ bestOffer(item)!.groupRate }}x)</span>
                  </template>
                  <span v-else class="text-gray-400">-</span>
                </td>
                <td class="px-4 py-3 text-right font-mono text-xs tabular-nums text-gray-800 dark:text-dark-100">
                  {{ formatUsd(item.minInput) }}
                </td>
                <td class="px-4 py-3 text-right font-mono text-xs tabular-nums text-gray-800 dark:text-dark-100">
                  {{ formatUsd(item.cheapestOutput?.outputPerMillion ?? null) }}
                </td>
                <td class="px-4 py-3 text-right font-mono text-xs tabular-nums">
                  <span
                    v-if="(item.spread ?? item.requestSpread) != null"
                    :class="spreadBadgeClass(item.spread ?? item.requestSpread ?? 0)"
                    class="rounded px-1.5 py-0.5"
                  >
                    +{{ (((item.spread ?? item.requestSpread) ?? 0) * 100).toFixed(0) }}%
                  </span>
                  <span v-else class="text-gray-400">-</span>
                </td>
                <td class="px-4 py-3 text-right text-xs text-primary-600 dark:text-primary-400">
                  {{ expanded.has(item.key) ? t('common.collapse', '收起') : t('common.expand', '展开') }}
                </td>
              </tr>

              <tr v-if="expanded.has(item.key)" class="bg-gray-50/50 dark:bg-dark-900/40">
                <td colspan="8" class="px-6 py-3">
                  <div class="overflow-x-auto rounded-lg border border-gray-200/80 dark:border-dark-700">
                    <table class="min-w-full divide-y divide-gray-200/70 text-xs dark:divide-dark-700">
                      <thead class="bg-gray-100/70 text-gray-500 dark:bg-dark-800 dark:text-dark-400">
                        <tr>
                          <th class="px-3 py-2 text-left">{{ t('admin.modelComparison.colGroup', '分组') }}</th>
                          <th class="px-3 py-2 text-right">{{ t('admin.modelComparison.colRate', '生效倍率') }}</th>
                          <th class="px-3 py-2 text-left">{{ t('admin.modelComparison.colMode', '计费模式') }}</th>
                          <th class="px-3 py-2 text-right">{{ t('admin.modelComparison.colInput', '输入 $/M') }}</th>
                          <th class="px-3 py-2 text-right">{{ t('admin.modelComparison.colOutput', '输出 $/M') }}</th>
                          <th class="px-3 py-2 text-right">{{ t('admin.modelComparison.colCacheWrite', '缓存写 $/M') }}</th>
                          <th class="px-3 py-2 text-right">{{ t('admin.modelComparison.colCacheRead', '缓存读 $/M') }}</th>
                          <th class="px-3 py-2 text-right">{{ t('admin.modelComparison.colPerReq', '按次/媒体 $') }}</th>
                        </tr>
                      </thead>
                      <tbody class="divide-y divide-gray-100 dark:divide-dark-800">
                        <tr
                          v-for="offer in sortedOffers(item.offers)"
                          :key="offer.key"
                          class="bg-white dark:bg-dark-900/60"
                        >
                          <td class="px-3 py-2 font-medium text-gray-800 dark:text-dark-100">
                            {{ offer.groupName }}
                            <span
                              v-if="offer.isExclusive"
                              class="ml-1 rounded bg-purple-100 px-1 py-0.5 text-[10px] text-purple-700 dark:bg-purple-900/40 dark:text-purple-300"
                            >
                              {{ t('admin.modelComparison.exclusive', '专属') }}
                            </span>
                          </td>
                          <td class="px-3 py-2 text-right font-mono tabular-nums">{{ offer.groupRate }}x</td>
                          <td class="px-3 py-2 text-gray-500 dark:text-dark-400">{{ offer.billingMode }}</td>
                          <td class="px-3 py-2 text-right font-mono tabular-nums">{{ formatUsd(offer.inputPerMillion) }}</td>
                          <td class="px-3 py-2 text-right font-mono tabular-nums">{{ formatUsd(offer.outputPerMillion) }}</td>
                          <td class="px-3 py-2 text-right font-mono tabular-nums">{{ formatUsd(offer.cacheWritePerMillion) }}</td>
                          <td class="px-3 py-2 text-right font-mono tabular-nums">{{ formatUsd(offer.cacheReadPerMillion) }}</td>
                          <td class="px-3 py-2 text-right font-mono tabular-nums">{{ formatUsd(offer.requestPrice, 4) }}</td>
                        </tr>
                      </tbody>
                    </table>
                  </div>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { getAdminModelPlaza, type ModelPlazaGroup } from '@/api/modelPlaza'
import {
  buildModelOffers,
  compareModels,
  filterComparisons,
  sortComparisons,
  type ComparisonSort,
  type ModelComparison,
  type ModelOffer
} from '@/utils/modelComparison'

const { t } = useI18n()

const loading = ref(false)
const error = ref('')
const groups = ref<ModelPlazaGroup[]>([])

const search = ref('')
const platform = ref('')
const groupIdStr = ref('')
const sort = ref<ComparisonSort>('spread')
const onlyComparable = ref(false)
const expanded = reactive(new Set<string>())

const allComparisons = computed(() => compareModels(buildModelOffers(groups.value)))

const platformOptions = computed(() => {
  const set = new Set<string>()
  for (const c of allComparisons.value) {
    if (c.platform) set.add(c.platform)
  }
  return Array.from(set).sort()
})

const comparableCount = computed(() => allComparisons.value.filter(c => c.offers.length >= 2).length)

const maxSpreadText = computed(() => {
  let max = -1
  for (const c of allComparisons.value) {
    const s = c.spread ?? c.requestSpread
    if (s != null && s > max) max = s
  }
  return max > 0 ? `+${(max * 100).toFixed(0)}%` : '-'
})

const filtered = computed(() => {
  const groupId = groupIdStr.value ? Number(groupIdStr.value) : null
  const list = filterComparisons(allComparisons.value, {
    search: search.value,
    platform: platform.value || undefined,
    groupId,
    onlyComparable: onlyComparable.value
  })
  return sortComparisons(list, sort.value)
})

function bestOffer(item: ModelComparison): ModelOffer | null {
  return item.cheapestBlended ?? item.cheapestInput ?? item.cheapestRequest
}

function sortedOffers(offers: ModelOffer[]): ModelOffer[] {
  return [...offers].sort((a, b) => {
    const av = a.blendedPerMillion ?? a.inputPerMillion ?? a.requestPrice ?? Number.POSITIVE_INFINITY
    const bv = b.blendedPerMillion ?? b.inputPerMillion ?? b.requestPrice ?? Number.POSITIVE_INFINITY
    return av - bv || a.groupName.localeCompare(b.groupName)
  })
}

function toggleExpand(key: string) {
  if (expanded.has(key)) expanded.delete(key)
  else expanded.add(key)
}

function formatUsd(value: number | null, digits = 3): string {
  if (value == null || !Number.isFinite(value)) return '-'
  return `$${value.toFixed(digits)}`
}

function spreadBadgeClass(spread: number): string {
  if (spread >= 0.5) return 'bg-red-100 text-red-700 dark:bg-red-900/40 dark:text-red-300'
  if (spread >= 0.15) return 'bg-amber-100 text-amber-800 dark:bg-amber-900/40 dark:text-amber-300'
  return 'bg-gray-100 text-gray-700 dark:bg-dark-700 dark:text-dark-200'
}

function csvCell(value: string | number | null | undefined): string {
  const raw = value == null ? '' : String(value)
  if (/[",\r\n]/.test(raw)) return `"${raw.replace(/"/g, '""')}"`
  return raw
}

function exportCsv() {
  const headers = [
    'model',
    'platform',
    'group_id',
    'group_name',
    'effective_rate',
    'billing_mode',
    'input_per_million_usd',
    'output_per_million_usd',
    'cache_write_per_million_usd',
    'cache_read_per_million_usd',
    'request_price_usd'
  ]
  const lines = [headers.join(',')]
  for (const item of filtered.value) {
    for (const offer of sortedOffers(item.offers)) {
      lines.push(
        [
          offer.model,
          offer.platform,
          offer.groupId,
          offer.groupName,
          offer.groupRate,
          offer.billingMode,
          offer.inputPerMillion ?? '',
          offer.outputPerMillion ?? '',
          offer.cacheWritePerMillion ?? '',
          offer.cacheReadPerMillion ?? '',
          offer.requestPrice ?? ''
        ]
          .map(csvCell)
          .join(',')
      )
    }
  }
  const blob = new Blob(['\uFEFF' + lines.join('\n')], { type: 'text/csv;charset=utf-8;' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `model-comparison-${new Date().toISOString().slice(0, 10)}.csv`
  link.click()
  URL.revokeObjectURL(url)
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const resp = await getAdminModelPlaza()
    groups.value = Array.isArray(resp.groups) ? resp.groups : []
  } catch (err: unknown) {
    error.value = err instanceof Error ? err.message : t('admin.modelComparison.loadFailed')
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void load()
})
</script>
