<template>
  <div
    class="table-pagination flex flex-wrap items-center justify-between gap-3 border-t border-[var(--atelier-border)] bg-[var(--atelier-surface)] px-4 py-3 text-[var(--atelier-ink-secondary)] sm:px-6"
    :class="{ 'mobile-pagination': mobile }"
  >

      <div class="pagination-tools flex min-w-0 flex-wrap items-center gap-3">
        <p class="pagination-summary text-sm text-[var(--atelier-ink-secondary)]">
          {{ t('pagination.showing') }}
          <span class="font-medium tabular-nums text-[var(--atelier-ink)]">{{ fromItem }}</span>
          {{ t('pagination.to') }}
          <span class="font-medium tabular-nums text-[var(--atelier-ink)]">{{ toItem }}</span>
          {{ totalIsLowerBound ? t('pagination.ofAtLeast') : t('pagination.of') }}
          <span class="font-medium tabular-nums text-[var(--atelier-ink)]">{{ total }}</span>
          {{ t('pagination.results') }}
        </p>

        <!-- Page size selector -->
        <div v-if="showPageSizeSelector" class="flex items-center space-x-2">
          <span class="text-sm text-[var(--atelier-ink-secondary)]"
            >{{ t('pagination.perPage') }}:</span
          >
          <div class="page-size-select w-20">
            <Select
              :model-value="pageSize"
              :options="pageSizeSelectOptions"
              @update:model-value="handlePageSizeChange"
            />
          </div>
        </div>

        <div v-if="showJump" class="flex items-center space-x-2">
          <span class="text-sm text-[var(--atelier-ink-secondary)]">{{ t('pagination.jumpTo') }}</span>
          <input
            v-model="jumpPage"
            type="number"
            min="1"
            :max="totalPages"
            class="input w-20 text-sm"
            :placeholder="t('pagination.jumpPlaceholder')"
            @keyup.enter="submitJump"
          />
          <button type="button" class="btn btn-ghost btn-sm" @click="submitJump">
            {{ t('pagination.jumpAction') }}
          </button>
        </div>
      </div>
    <div v-if="mobile" class="pagination-navigation">
      <!-- Mobile pagination -->
      <button
        @click="goToPage(page - 1)"
        :disabled="page === 1"
        class="atelier-pagination-button relative inline-flex items-center rounded-lg border px-4 py-2 text-sm font-medium disabled:cursor-not-allowed disabled:opacity-50"
      >
        {{ t('pagination.previous') }}
      </button>
      <span class="text-sm tabular-nums text-[var(--atelier-ink-secondary)]">
        {{ pageStatus }}
      </span>
      <button
        @click="goToPage(page + 1)"
        :disabled="page === totalPages"
        class="atelier-pagination-button relative inline-flex items-center rounded-lg border px-4 py-2 text-sm font-medium disabled:cursor-not-allowed disabled:opacity-50"
      >
        {{ t('pagination.next') }}
      </button>
    </div>

      <!-- Desktop pagination buttons -->
      <nav
        v-if="!mobile"
        class="relative z-0 inline-flex -space-x-px rounded-md shadow-sm"
        :aria-label="t('pagination.label')"
      >
        <span class="sr-only">{{ pageStatus }}</span>
        <!-- Previous button -->
        <button
          @click="goToPage(page - 1)"
          :disabled="page === 1"
          class="atelier-pagination-button relative inline-flex items-center rounded-l-lg border px-2 py-2 text-sm font-medium disabled:cursor-not-allowed disabled:opacity-50"
          :aria-label="t('pagination.previous')"
        >
          <Icon name="chevronLeft" size="md" />
        </button>

        <!-- Page numbers -->
        <button
          v-for="(pageNum, index) in visiblePages"
          :key="`${pageNum}-${index}`"
          @click="typeof pageNum === 'number' && goToPage(pageNum)"
          :disabled="typeof pageNum !== 'number'"
          :class="[
            'atelier-pagination-button relative inline-flex items-center border px-4 py-2 text-sm font-medium',
            pageNum === page
              ? 'is-current z-10'
              : '',
            typeof pageNum !== 'number' && 'cursor-default'
          ]"
          :aria-label="
            typeof pageNum === 'number' ? t('pagination.goToPage', { page: pageNum }) : undefined
          "
          :aria-current="pageNum === page ? 'page' : undefined"
        >
          {{ pageNum }}
        </button>

        <!-- Next button -->
        <button
          @click="goToPage(page + 1)"
          :disabled="page === totalPages"
          class="atelier-pagination-button relative inline-flex items-center rounded-r-lg border px-2 py-2 text-sm font-medium disabled:cursor-not-allowed disabled:opacity-50"
          :aria-label="t('pagination.next')"
        >
          <Icon name="chevronRight" size="md" />
        </button>
      </nav>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import Select from './Select.vue'
import { getConfiguredTablePageSizeOptions, normalizeTablePageSize } from '@/utils/tablePreferences'
import { setPersistedPageSize } from '@/composables/usePersistedPageSize'
import { useMediaQuery } from '@vueuse/core'
import { MOBILE_CONTENT_QUERY } from '@/utils/responsive'
const mobile = useMediaQuery(MOBILE_CONTENT_QUERY)

const { t } = useI18n()

interface Props {
  total: number
  totalIsLowerBound?: boolean
  page: number
  pageSize: number
  pageSizeOptions?: number[]
  showPageSizeSelector?: boolean
  showJump?: boolean
}

interface Emits {
  (e: 'update:page', page: number): void
  (e: 'update:pageSize', pageSize: number): void
}

const props = withDefaults(defineProps<Props>(), {
  totalIsLowerBound: false,
  pageSizeOptions: () => getConfiguredTablePageSizeOptions(),
  showPageSizeSelector: true,
  showJump: false
})

const emit = defineEmits<Emits>()

const totalPages = computed(() => Math.max(1, Math.ceil(props.total / props.pageSize)))

const pageStatus = computed(() =>
  t(props.totalIsLowerBound ? 'pagination.pageOfAtLeast' : 'pagination.pageOf', {
    page: props.page,
    total: totalPages.value
  })
)
const fromItem = computed(() => {
  if (props.total === 0) return 0
  return (props.page - 1) * props.pageSize + 1
})

const toItem = computed(() => {
  const to = props.page * props.pageSize
  return to > props.total ? props.total : to
})

const pageSizeSelectOptions = computed(() => {
  const options = Array.from(
    new Set([
      ...getConfiguredTablePageSizeOptions(),
      normalizeTablePageSize(props.pageSize)
    ])
  ).sort((a, b) => a - b)

  return options.map((size) => ({
    value: size,
    label: String(size)
  }))
})

const jumpPage = ref('')

const visiblePages = computed(() => {
  const pages: (number | string)[] = []
  const maxVisible = 7
  const total = totalPages.value

  if (total <= maxVisible) {
    // Show all pages if total is small
    for (let i = 1; i <= total; i++) {
      pages.push(i)
    }
  } else {
    // Always show first page
    pages.push(1)

    const start = Math.max(2, props.page - 2)
    const end = Math.min(total - 1, props.page + 2)

    // Add ellipsis before if needed
    if (start > 2) {
      pages.push('...')
    }

    // Add middle pages
    for (let i = start; i <= end; i++) {
      pages.push(i)
    }

    // Add ellipsis after if needed
    if (end < total - 1) {
      pages.push('...')
    }

    // Always show last page
    pages.push(total)
  }

  return pages
})

const goToPage = (newPage: number) => {
  if (newPage >= 1 && newPage <= totalPages.value && newPage !== props.page) {
    emit('update:page', newPage)
  }
}

const handlePageSizeChange = (value: string | number | boolean | null) => {
  if (value === null || typeof value === 'boolean') return
  const newPageSize = normalizeTablePageSize(typeof value === 'string' ? parseInt(value, 10) : value)
  setPersistedPageSize(newPageSize)
  emit('update:pageSize', newPageSize)
}

const submitJump = () => {
  const value = String(jumpPage.value).trim()
  if (!value) return
  const nextPage = Number(value)
  if (!Number.isInteger(nextPage) || nextPage < 1 || nextPage > totalPages.value) return
  jumpPage.value = ''
  goToPage(nextPage)
}
</script>

<style scoped>
.mobile-pagination { align-items: stretch; flex-direction: column; }
.mobile-pagination .pagination-summary { flex-basis: 100%; }
.mobile-pagination button, .mobile-pagination input, .mobile-pagination :deep(.select-trigger) { min-height: 44px; }
.mobile-pagination .pagination-navigation { display: flex; width: 100%; align-items: center; justify-content: space-between; gap: 8px; }
.mobile-pagination .pagination-navigation button { max-width: 40%; white-space: normal; }
.pagination-tools { max-width: 100%; }
.atelier-pagination-button {
  border-color: var(--atelier-border-strong);
  background: var(--atelier-surface);
  color: var(--atelier-ink-secondary);
  transition: background-color var(--motion-fast) ease, border-color var(--motion-fast) ease, color var(--motion-fast) ease;
}
.atelier-pagination-button:hover:not(:disabled) { border-color: var(--atelier-accent); background: var(--atelier-accent-soft); color: var(--atelier-accent-text); }
.atelier-pagination-button:focus-visible { outline: 2px solid var(--atelier-focus); outline-offset: 2px; }
.atelier-pagination-button.is-current { border-color: var(--atelier-accent); background: var(--atelier-accent); color: var(--atelier-accent-ink); }
.atelier-pagination-button:disabled { background: var(--atelier-subtle); color: var(--atelier-ink-muted); }
@media (prefers-reduced-motion: reduce) { .atelier-pagination-button { transition: none; } }
.page-size-select :deep(.select-trigger) {
  @apply px-3 py-1.5 text-sm;
}
</style>
