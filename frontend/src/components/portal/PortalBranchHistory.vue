<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getBranchHistory, type BranchHistoryItem, type BranchHistoryKind } from '@/api/branchHistory'
import type { BasePaginationResponse } from '@/types'
import { UiButton, UiSegmented, type SegmentedOption } from '@/ui'
import PortalDataState from './PortalDataState.vue'

const { locale } = useI18n()
const copy = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const categories = computed<SegmentedOption<BranchHistoryKind>[]>(() => [
  { value: 'billing', label: copy('账单', 'Billing') },
  { value: 'usage', label: copy('用量', 'Usage') },
  { value: 'redemption', label: copy('兑换', 'Redemptions') },
  { value: 'order', label: copy('订单', 'Orders') },
])
const kind = ref<BranchHistoryKind>('billing')
const page = ref(1)
const result = ref<BasePaginationResponse<BranchHistoryItem>>()
const failed = ref(false)
const retry = ref(0)

function selectCategory(value: BranchHistoryKind) {
  if (value === kind.value) return
  kind.value = value
  page.value = 1
}

watch([kind, page, retry], async ([category, currentPage], _, onCleanup) => {
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  failed.value = false
  result.value = undefined
  try {
    const data = await getBranchHistory(category, currentPage, controller.signal)
    if (!controller.signal.aborted) result.value = data
  } catch {
    if (!controller.signal.aborted) failed.value = true
  }
}, { immediate: true })
</script>

<template>
  <section class="atelier-surface min-w-0" aria-labelledby="original-history-title">
    <header class="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--atelier-border)] px-4 py-3 sm:px-5">
      <h2 id="original-history-title" class="text-sm font-semibold text-[var(--atelier-ink)]">
        {{ copy('记录类型', 'Record type') }}
      </h2>
      <UiSegmented
        :model-value="kind"
        :options="categories"
        :aria-label="copy('原站记录类型', 'Original site record type')"
        class="max-w-full flex-wrap"
        @update:model-value="selectCategory"
      />
    </header>

    <div class="px-4 py-3 sm:px-5">
      <PortalDataState
        v-if="failed"
        class="flex flex-wrap items-center justify-between gap-3 text-sm text-[var(--atelier-err)]"
        :error="copy('原站记录加载失败，请重试。', 'Could not load original site history.')"
      >
        <UiButton variant="secondary" size="sm" @click="retry++">{{ copy('重试', 'Retry') }}</UiButton>
      </PortalDataState>
      <PortalDataState v-else-if="!result" loading :message="copy('正在加载记录…', 'Loading records…')" />
      <PortalDataState v-else-if="!result.items.length" :message="copy('原站暂无此类记录。', 'No records in this category.')" />
      <template v-else>
        <ul class="divide-y divide-[var(--atelier-border)] text-sm [overflow-wrap:anywhere]">
          <li
            v-for="item in result.items"
            :key="item.source_id"
            class="grid min-w-0 gap-2 py-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)] sm:items-center"
          >
            <div>
              <p class="font-medium text-[var(--atelier-ink)]">{{ item.label || '—' }}</p>
              <span class="text-xs text-[var(--atelier-ink-muted)]">{{ copy('原站编号', 'Source ID') }} {{ item.source_id }}</span>
            </div>
            <div class="flex flex-wrap justify-between gap-1 text-xs text-[var(--atelier-ink-secondary)] sm:flex-col">
              <time :datetime="item.occurred_at" class="tabular-nums">{{ new Date(item.occurred_at).toLocaleString(locale, { hour12: false }) }}</time>
              <span>{{ copy('状态', 'Status') }} {{ item.status || '—' }}</span>
            </div>
            <div class="flex flex-wrap items-baseline justify-between gap-1 font-mono tabular-nums sm:flex-col sm:items-end">
              <span class="font-medium text-[var(--atelier-ink)]">{{ item.amount }} {{ item.currency }}</span>
              <span v-if="item.tokens != null" class="text-xs text-[var(--atelier-ink-secondary)]">{{ item.tokens.toLocaleString(locale) }} tokens</span>
            </div>
          </li>
        </ul>
        <footer class="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--atelier-border)] pt-3">
          <span class="text-xs tabular-nums text-[var(--atelier-ink-secondary)]" role="status">
            {{ copy('共 ' + result.total + ' 条', result.total + ' records') }}
            <span class="ml-2">{{ copy('第 ' + result.page + ' / ' + result.pages + ' 页', 'Page ' + result.page + ' of ' + result.pages) }}</span>
          </span>
          <div class="flex gap-2">
            <UiButton variant="secondary" size="sm" :disabled="result.page <= 1" @click="page = result.page - 1">
              {{ copy('上一页', 'Previous') }}
            </UiButton>
            <UiButton variant="secondary" size="sm" :disabled="result.page >= result.pages" @click="page = result.page + 1">
              {{ copy('下一页', 'Next') }}
            </UiButton>
          </div>
        </footer>
      </template>
    </div>
  </section>
</template>
