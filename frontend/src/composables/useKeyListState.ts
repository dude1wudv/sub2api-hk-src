import { onBeforeUnmount, reactive, toRefs, watch } from 'vue'

function defaults() {
  return {
    appliedKeySearch: '',
    keyStatusFilter: '',
    keyGroupFilter: '',
    keyScopeFilter: '',
    keyPage: 1,
    keyPageSize: 20,
    keySortBy: 'created_at',
    keySortOrder: 'desc' as 'asc' | 'desc',
    moreFiltersOpen: false
  }
}

// Tab memory only. Never retain rows, grants, draft input or request objects.
const byUser = new Map<number, ReturnType<typeof defaults>>()

export function useKeyListState(userId: () => number | undefined) {
  const state = reactive(defaults())

  function remember(id: number | undefined) {
    if (id == null) return
    // ValidateCustomKey accepts any 16+ ASCII letters, digits, underscores or
    // hyphens. Reject embedded tokens and shortened sk- searches as well.
    const sensitive = /sk[-_]|[a-z0-9_-]{16}/i.test(state.appliedKeySearch)
    byUser.set(id, {
      ...state,
      appliedKeySearch: sensitive ? '' : state.appliedKeySearch,
      keyPage: sensitive ? 1 : state.keyPage
    })
  }

  watch(userId, (id, previous) => {
    remember(previous)
    Object.assign(state, id == null ? defaults() : byUser.get(id) ?? defaults())
  }, { immediate: true, flush: 'sync' })
  onBeforeUnmount(() => remember(userId()))

  return toRefs(state)
}
