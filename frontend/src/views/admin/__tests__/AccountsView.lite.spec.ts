import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import { defineComponent, reactive } from 'vue'

import AccountsView from '../AccountsView.vue'
import AccountActionMenu from '@/components/admin/account/AccountActionMenu.vue'
import * as accountApi from '@/api/admin/accounts'

const accountRoute = reactive<{ query: Record<string, string> }>({ query: {} })
vi.mock('vue-router', () => ({ useRoute: () => accountRoute }))

const {
  listAccounts,
  listWithEtag,
  getById,
  getBatchTodayStats,
  getBatchCacheStats,
  getBatchUsage,
  getUpstreamBillingProbeSettings,
  getSummary,
  getAllProxies,
  getAllGroups,
  refreshCredentials,
  previewUpstreamGroup,
  updateAccount,
  exportData,
  setSchedulable,
  showError,
  showWarning
} = vi.hoisted(() => ({
  listAccounts: vi.fn(),
  listWithEtag: vi.fn(),
  getById: vi.fn(),
  getBatchTodayStats: vi.fn(),
  getBatchCacheStats: vi.fn(),
  getBatchUsage: vi.fn(),
  getUpstreamBillingProbeSettings: vi.fn(),
  getSummary: vi.fn(),
  getAllProxies: vi.fn(),
  getAllGroups: vi.fn(),
  refreshCredentials: vi.fn(),
  previewUpstreamGroup: vi.fn(),
  updateAccount: vi.fn(),
  exportData: vi.fn(),
  setSchedulable: vi.fn(),
  showError: vi.fn(),
  showWarning: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      list: listAccounts,
      getById,
      listWithEtag,
      getBatchTodayStats,
      getBatchCacheStats,
      getBatchUsage,
      getUpstreamBillingProbeSettings,
      getSummary,
      getOAuthUsageSummary: vi.fn().mockResolvedValue({ oauth_account_count: 0, total_standard_cost: 0 }),
      delete: vi.fn(),
      batchClearError: vi.fn(),
      batchRefresh: vi.fn(),
      toggleSchedulable: vi.fn(),
      refreshCredentials,
      previewUpstreamGroup,
      update: updateAccount,
      exportData,
      setSchedulable
    },
    proxies: { getAllWithCount: getAllProxies },
    groups: { getAll: getAllGroups }
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError, showWarning, showSuccess: vi.fn(), showInfo: vi.fn() })
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ token: 'test-token', isSimpleMode: false })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({
    t: (key: string, params?: { count?: number }) => params?.count == null ? key : `${key} (${params.count})`
  }) }
})

const DataTableStub = defineComponent({
  props: { data: { type: Array, default: () => [] }, loading: Boolean },
  template: `
    <div>
      <template v-if="!loading"><div v-for="row in data" :key="row.id" :data-account-name="row.name">
        <slot name="cell-name" :row="row" :value="row.name" />
        <slot name="cell-status" :row="row" />
        <slot name="cell-schedulable" :row="row" />
        <slot name="cell-groups" :row="row" />
        <slot name="cell-cache_stats" :row="row" />
        <slot name="cell-schedulable" :row="row" />
        <slot name="cell-usage" :row="row" />
        <slot name="cell-actions" :row="row" />
      </div></template>
    </div>
  `
})

const AccountGroupsCellStub = defineComponent({
  props: { groups: { type: Array, default: () => [] } },
  template: '<span data-test="account-groups">{{ groups.map(group => group.name).join(",") }}</span>'
})

const EditAccountModalStub = defineComponent({
  props: { show: Boolean, account: { type: Object, default: null }, proxies: Array },
  template: '<div data-test="edit-account">{{ show ? account?.name : "" }}</div>'
})

const AccountTestModalStub = defineComponent({
  props: { show: Boolean, account: { type: Object, default: null } },
  template: '<div data-test="test-account">{{ show ? account?.name : "" }}</div>'
})

const AccountStatsModalStub = defineComponent({
  props: { show: Boolean, account: { type: Object, default: null } },
  template: '<div data-test="stats-account">{{ show ? account?.name : "" }}</div>'
})

function mountView(stubActionMenu = true, realUsageCell = false) {
  return mount(AccountsView, {
    attachTo: document.body,
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        TablePageLayout: { template: '<div><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>' },
        DataTable: DataTableStub,
        AccountTableActions: { template: `<div><slot name="before" /><button data-test="manual-refresh" @click="$emit('refresh')">refresh</button><button data-test="open-create" @click="$emit('create')">create</button><slot name="after" /></div>` },
        AccountTableFilters: true,
        AccountBulkActionsBar: true,
        Pagination: true,
        ConfirmDialog: true,
        AccountActionMenu: stubActionMenu,
        ImportDataModal: true,
        ReAuthAccountModal: true,
        AccountTestModal: AccountTestModalStub,
        AccountStatsModal: AccountStatsModalStub,
        ScheduledTestsPanel: true,
        SyncFromCrsModal: true,
        TempUnschedStatusModal: true,
        ErrorPassthroughRulesModal: true,
        TLSFingerprintProfilesModal: true,
        CreateAccountModal: true,
        EditAccountModal: EditAccountModalStub,
        BulkEditAccountModal: true,
        PlatformTypeBadge: true,
        AccountCapacityCell: true,
        AccountStatusIndicator: !realUsageCell,
        AccountTodayStatsCell: true,
        AccountGroupsCell: AccountGroupsCellStub,
        AccountUsageCell: !realUsageCell,
        UpstreamBillingRateCell: true,
        HelpTooltip: true,
        Icon: true,
        Teleport: stubActionMenu
      }
    }
  })
}

const listRow = {
  id: 42,
  name: 'compact row',
  platform: 'openai',
  type: 'oauth',
  status: 'active',
  schedulable: true,
  concurrency: 2,
  priority: 1,
  group_ids: [7],
  extra: {},
  credentials: {}
}

const fullAccount = {
  ...listRow,
  groups: [{ id: 7, name: 'codex', platform: 'openai' }],
  account_groups: [{ account_id: 42, group_id: 7 }],
  credentials: { api_key: 'redacted' },
  extra: { detail_only: true }
}

describe('admin AccountsView lite account list', () => {
  beforeEach(() => {
    accountRoute.query = {}
    localStorage.clear()
    listAccounts.mockReset().mockResolvedValue({ items: [listRow], total: 1, page: 1, page_size: 20, pages: 1 })
    listWithEtag.mockReset().mockResolvedValue({ notModified: true, etag: 'compact-etag', data: null })
    getById.mockReset().mockResolvedValue(fullAccount)
    getBatchTodayStats.mockReset().mockResolvedValue({ stats: {} })
    getBatchCacheStats.mockReset().mockResolvedValue({})
    getBatchUsage.mockReset().mockResolvedValue({ usage: { '42': { five_hour: { utilization: 21 }, seven_day: { utilization: 31 } } }, errors: {} })
    getUpstreamBillingProbeSettings.mockReset().mockResolvedValue({ enabled: true })
    getSummary.mockReset().mockResolvedValue({ total: 0, available: 0, proxy_distribution: [] })
    getAllProxies.mockReset().mockResolvedValue([])
    getAllGroups.mockReset().mockResolvedValue([{ id: 7, name: 'codex', platform: 'openai' }])
    refreshCredentials.mockReset()
    exportData.mockReset()
    setSchedulable.mockReset()
    showError.mockReset()
    showWarning.mockReset()
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it.each([
    {},
    { rate_limit_reset_at: '2099-01-01T00:00:00Z' },
    { overload_until: '2099-01-01T00:00:00Z' },
    { temp_unschedulable_until: '2099-01-01T00:00:00Z' }
  ])('shows the error and disables scheduling immediately on count query revocation %j', async (previousState) => {
    vi.useFakeTimers()
    listAccounts.mockResolvedValue({ items: [{ ...listRow, ...previousState }], total: 1, page: 1, page_size: 20, pages: 1 })
    const message = 'Token revoked (401)'
    const refresh = vi.spyOn(accountApi, 'refreshOpenAIQuota').mockRejectedValue({
      status: 401, reason: 'OPENAI_QUOTA_UPSTREAM_ERROR', message, metadata: { account_error_id: '42' }
    })
    const wrapper = mountView(true, true)
    await flushPromises()
    await vi.advanceTimersByTimeAsync(1)
    await flushPromises()
    expect(wrapper.find('button[title="admin.accounts.schedulableEnabled"]').exists()).toBe(true)
    await wrapper.get('button[title="admin.accounts.openaiQuotaReset.countTooltipLoad"]').trigger('click')
    await flushPromises()

    expect(refresh).toHaveBeenCalledTimes(1)
    expect(refresh).toHaveBeenCalledWith(42)
    expect(wrapper.findComponent({ name: 'AccountUsageCell' }).props('account')).toMatchObject({
      id: 42, status: 'error', schedulable: false, error_message: message
    })
    expect(wrapper.text()).toContain('admin.accounts.needsReauth')
    expect(wrapper.get('.badge-danger').text()).toBe('admin.accounts.status.error')
    expect(wrapper.find('button[title="admin.accounts.schedulableDisabled"]').exists()).toBe(true)
    expect(listAccounts).toHaveBeenCalledTimes(1)
    expect(getById).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('loads proxies with account counts and passes them to create and edit modals', async () => {
    const proxies = [
      { id: 1, name: 'Unused proxy', account_count: 0 },
      { id: 2, name: 'Shared proxy', account_count: 7 }
    ]
    getAllProxies.mockResolvedValue(proxies)
    const wrapper = mountView()
    await flushPromises()

    expect(getAllProxies).toHaveBeenCalledTimes(1)
    expect(wrapper.findComponent({ name: 'CreateAccountModal' }).props('proxies')).toEqual(proxies)
    expect(wrapper.findComponent(EditAccountModalStub).props('proxies')).toEqual(proxies)
    wrapper.unmount()
  })

  it('reloads proxy account counts each time the create dialog opens and keeps them on failure', async () => {
    const initial = [{ id: 2, name: 'Shared proxy', account_count: 7 }]
    const refreshed = [{ id: 2, name: 'Shared proxy', account_count: 8 }]
    getAllProxies.mockResolvedValueOnce(initial).mockResolvedValueOnce(refreshed).mockRejectedValueOnce(new Error('offline'))
    vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = mountView()
    await flushPromises()
    const createModal = () => wrapper.findComponent({ name: 'CreateAccountModal' })
    expect(createModal().props('proxies')).toEqual(initial)

    await wrapper.get('[data-test="open-create"]').trigger('click')
    await flushPromises()
    expect(getAllProxies).toHaveBeenCalledTimes(2)
    expect(createModal().props('proxies')).toEqual(refreshed)

    createModal().vm.$emit('close')
    await flushPromises()
    expect(getAllProxies).toHaveBeenCalledTimes(2)

    await wrapper.get('[data-test="open-create"]').trigger('click')
    await flushPromises()
    expect(getAllProxies).toHaveBeenCalledTimes(3)
    expect(createModal().props('proxies')).toEqual(refreshed)
    wrapper.unmount()
  })

  it('applies an older proxy response when a newer refresh fails, but never lets it overwrite a newer one', async () => {
    type ProxyList = Array<{ id: number; name: string; account_count: number }>
    const deferred = () => {
      let resolve!: (value: ProxyList) => void
      let reject!: (reason: Error) => void
      const promise = new Promise<ProxyList>((res, rej) => { resolve = res; reject = rej })
      return { promise, resolve, reject }
    }
    vi.spyOn(console, 'error').mockImplementation(() => {})
    const createModal = (wrapper: ReturnType<typeof mountView>) => wrapper.findComponent({ name: 'CreateAccountModal' })

    // Mount request is slow; the dialog-open request fails first.
    const mountLoad = deferred()
    const openLoad = deferred()
    getAllProxies.mockReturnValueOnce(mountLoad.promise).mockReturnValueOnce(openLoad.promise)
    let wrapper = mountView()
    await flushPromises()
    await wrapper.get('[data-test="open-create"]').trigger('click')
    openLoad.reject(new Error('offline'))
    await flushPromises()
    mountLoad.resolve([{ id: 1, name: 'Shared proxy', account_count: 3 }])
    await flushPromises()
    expect(createModal(wrapper).props('proxies')).toEqual([{ id: 1, name: 'Shared proxy', account_count: 3 }])
    wrapper.unmount()

    // Mount request is slow; the dialog-open request succeeds first with newer counts.
    const slowMount = deferred()
    const fastOpen = deferred()
    getAllProxies.mockReset().mockReturnValueOnce(slowMount.promise).mockReturnValueOnce(fastOpen.promise)
    wrapper = mountView()
    await flushPromises()
    await wrapper.get('[data-test="open-create"]').trigger('click')
    fastOpen.resolve([{ id: 1, name: 'Shared proxy', account_count: 4 }])
    await flushPromises()
    slowMount.resolve([{ id: 1, name: 'Shared proxy', account_count: 3 }])
    await flushPromises()
    expect(createModal(wrapper).props('proxies')).toEqual([{ id: 1, name: 'Shared proxy', account_count: 4 }])
    wrapper.unmount()
  })

  it('refreshes proxy account counts after accounts are created while the dialog stays open', async () => {
    const before = [{ id: 2, name: 'Shared proxy', account_count: 7 }]
    const after = [{ id: 2, name: 'Shared proxy', account_count: 9 }]
    getAllProxies.mockResolvedValueOnce(before).mockResolvedValueOnce(before).mockResolvedValueOnce(after)
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('[data-test="open-create"]').trigger('click')
    await flushPromises()
    const createModal = wrapper.findComponent({ name: 'CreateAccountModal' })
    expect(createModal.props('proxies')).toEqual(before)

    createModal.vm.$emit('created')
    await flushPromises()
    expect(getAllProxies).toHaveBeenCalledTimes(3)
    expect(createModal.props('proxies')).toEqual(after)
    wrapper.unmount()
  })

  it('syncs the selected row without clearing notes missing from the upstream', async () => {
    const account = { ...listRow, type: 'apikey', notes: 'local notes' }
    listAccounts.mockResolvedValue({ items: [account], total: 1, page: 1, page_size: 20, pages: 1 })
    previewUpstreamGroup.mockResolvedValueOnce({}).mockResolvedValueOnce({ name: 'New group' })
    updateAccount.mockReset().mockResolvedValue({ ...account, name: 'New group' })
    const wrapper = mountView()
    await flushPromises()
    const sync = wrapper.get('button[aria-label="admin.accounts.upstreamBilling.saveGroup"]')
    await sync.trigger('click')
    await flushPromises()
    expect(updateAccount).not.toHaveBeenCalled()
    await sync.trigger('click')
    await flushPromises()
    expect(previewUpstreamGroup).toHaveBeenLastCalledWith({ account_id: account.id })
    expect(updateAccount).toHaveBeenCalledWith(account.id, { name: 'New group' })
    expect(wrapper.find('[data-account-name="New group"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it.each([
    ['anthropic', 'oauth'], ['anthropic', 'setup-token'], ['gemini', 'oauth']
  ])('updates %s %s usage on auto-refresh without force or unrelated probes', async (platform, type) => {
    vi.useFakeTimers()
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    vi.spyOn(window, 'matchMedia').mockImplementation(() => ({
      matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn()
    }) as unknown as MediaQueryList)
    localStorage.setItem('account-auto-refresh', JSON.stringify({ enabled: true, interval_seconds: 5 }))
    const account = { ...listRow, platform, type }
    listAccounts.mockResolvedValue({ items: [account], total: 1, page: 1, page_size: 20, pages: 1 })
    const wrapper = mountView(true, true)
    await flushPromises()
    await vi.advanceTimersByTimeAsync(1)
    await flushPromises()
    expect(getBatchUsage).toHaveBeenCalledTimes(1)
    expect(getBatchUsage).toHaveBeenCalledWith([42], false)

    const next = { ...account, extra: { session_window_utilization: 0.44, passive_usage_7d_utilization: 0.54 }, last_used_at: platform === 'gemini' ? '2026-11-16T10:00:00Z' : null }
    getBatchUsage.mockResolvedValue({ usage: { '42': { five_hour: { utilization: 44 }, seven_day: { utilization: 54 } } }, errors: {} })
    listWithEtag.mockResolvedValue({ notModified: false, etag: 'new', data: { items: [next], total: 1, pages: 1 } })
    await vi.advanceTimersByTimeAsync(6000)
    await flushPromises()
    expect(getBatchUsage).toHaveBeenCalledTimes(2)
    expect(getBatchUsage).toHaveBeenLastCalledWith([42], false)
    const cell = wrapper.findComponent({ name: 'AccountUsageCell' })
    expect(cell.props('account').last_used_at).toBe(next.last_used_at)
    expect(cell.props('batchedUsage').seven_day.utilization).toBe(54)
    cell.props('requestBatchedUsage')(cell.props('account'))
    await vi.advanceTimersByTimeAsync(1)
    expect(getBatchUsage).toHaveBeenCalledTimes(2)

    listWithEtag.mockResolvedValue({ notModified: false, etag: 'unrelated', data: { items: [{ ...next, updated_at: 'new', current_concurrency: 2, extra: { ...next.extra, unrelated: true } }], total: 1, pages: 1 } })
    await vi.advanceTimersByTimeAsync(6000)
    await flushPromises()
    expect(getBatchUsage).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('batches visible accounts and discards stale cache windows after a group change', async () => {
    let finish!: (result: object) => void
    getBatchCacheStats.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const wrapper = mountView()
    await flushPromises()
    expect(getBatchCacheStats).toHaveBeenCalledTimes(1)
    expect(getBatchCacheStats).toHaveBeenCalledWith([42], 0, 5, expect.any(AbortSignal))
    const stats = { requests: 4, estimated_requests: 1, request_hit_rate: 0.5, cache_rate: 0, zero_output_total: 2 }
    getBatchCacheStats.mockResolvedValue({ 42: stats })
    const filters = wrapper.findComponent({ name: 'AccountTableFilters' })
    filters.vm.$emit('update:filters', { group: '7' })
    filters.vm.$emit('change')
    await flushPromises()
    expect(getBatchCacheStats.mock.calls[0][3].aborted).toBe(true)
    expect(getBatchCacheStats).toHaveBeenCalledTimes(1)
    await vi.waitFor(() => expect(getBatchCacheStats).toHaveBeenCalledTimes(2))
    expect(getBatchCacheStats).toHaveBeenLastCalledWith([42], 7, 5, expect.any(AbortSignal))
    const select = wrapper.findComponent({ name: 'Select' })
    for (const minutes of [15, 60]) {
      select.vm.$emit('update:modelValue', minutes)
      await flushPromises()
      expect(getBatchCacheStats).toHaveBeenLastCalledWith([42], 7, minutes, expect.any(AbortSignal))
    }
    finish({ 42: { ...stats, cache_rate: 1 } })
    await flushPromises()
    expect(wrapper.text()).toContain('Token 0.0%')
    expect(wrapper.text()).toContain('50.0%')
    expect(wrapper.text()).toContain('admin.accounts.cacheStats.estimated (1)')
    expect(wrapper.text()).toContain('2/4')
    wrapper.unmount()
  })

  it('refreshes OpenAI OAuth usage on auto-refresh without force and isolates forced batch calls', async () => {
    vi.useFakeTimers()
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    vi.spyOn(window, 'matchMedia').mockImplementation(() => ({
      matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn()
    }) as unknown as MediaQueryList)
    localStorage.setItem('account-auto-refresh', JSON.stringify({ enabled: true, interval_seconds: 5 }))

    const acc1 = {
      ...listRow,
      id: 42,
      platform: 'openai',
      type: 'oauth',
      extra: { codex_usage_updated_at: '2026-12-24T00:00:00Z', codex_5h_used_percent: 10 }
    }
    const acc2 = {
      ...listRow,
      id: 43,
      name: 'second row',
      platform: 'openai',
      type: 'oauth',
      extra: { codex_usage_updated_at: '2026-12-24T00:00:00Z', codex_5h_used_percent: 20 }
    }
    listAccounts.mockResolvedValue({ items: [acc1, acc2], total: 2, page: 1, page_size: 20, pages: 1 })
    getBatchUsage.mockResolvedValue({
      usage: {
        '42': { five_hour: { utilization: 10 }, seven_day: { utilization: 15 } },
        '43': { five_hour: { utilization: 20 }, seven_day: { utilization: 25 } }
      },
      errors: {}
    })

    const wrapper = mountView(true, true)
    await flushPromises()
    await vi.advanceTimersByTimeAsync(1)
    await flushPromises()
    expect(getBatchUsage).toHaveBeenCalledTimes(1)
    expect(getBatchUsage).toHaveBeenCalledWith([42, 43], false)

    // Auto-refresh sees codex_usage_updated_at change on acc1 -> must refetch with force=false, not force=true
    const nextAcc1 = {
      ...acc1,
      updated_at: '2026-12-24T00:05:00Z',
      extra: { codex_usage_updated_at: '2026-12-24T00:05:00Z', codex_5h_used_percent: 35 }
    }
    getBatchUsage.mockResolvedValue({
      usage: { '42': { five_hour: { utilization: 35 }, seven_day: { utilization: 40 } } },
      errors: {}
    })
    listWithEtag.mockResolvedValue({ notModified: false, etag: 'v2', data: { items: [nextAcc1, acc2], total: 2, pages: 1 } })
    await vi.advanceTimersByTimeAsync(6000)
    await flushPromises()
    expect(getBatchUsage).toHaveBeenCalledTimes(2)
    expect(getBatchUsage).toHaveBeenLastCalledWith([42], false)

    // Mixing a normal and a forced request in the same tick must NOT promote the normal account to force=true
    getBatchUsage.mockClear()
    const cells = wrapper.findAllComponents({ name: 'AccountUsageCell' })
    const queueFn = cells[0].props('requestBatchedUsage') as (account: any, options?: { force?: boolean }) => void
    const changedAcc1 = { ...nextAcc1, last_used_at: '2026-12-24T00:06:00Z' }
    queueFn(changedAcc1)
    queueFn(acc2, { force: true })
    // Queueing acc2 again without force in the same tick keeps it deduplicated in the forced batch
    queueFn(acc2)
    await vi.advanceTimersByTimeAsync(1)
    await flushPromises()

    expect(getBatchUsage).toHaveBeenCalledTimes(2)
    expect(getBatchUsage).toHaveBeenCalledWith([42], false)
    expect(getBatchUsage).toHaveBeenCalledWith([43], true)
    wrapper.unmount()
  })

  it('keeps lite=1 on the initial list request', async () => {
    const wrapper = mountView()
    await flushPromises()

    expect(listAccounts).toHaveBeenCalledWith(
      1,
      20,
      expect.objectContaining({ lite: '1' }),
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    )
    wrapper.unmount()
  })

  it('applies the routed status on page one and clears unrelated filters on navigation', async () => {
    accountRoute.query = { status: 'error' }
    const wrapper = mountView()
    await flushPromises()
    expect(listAccounts).toHaveBeenLastCalledWith(1, 20, expect.objectContaining({ status: 'error', platform: '', group: '', search: '' }), expect.anything())
    const filters = wrapper.findComponent({ name: 'AccountTableFilters' })
    await filters.vm.$emit('update:filters', { platform: 'openai', group: '7', type: 'apikey', status: 'error', search: 'narrow', privacy_mode: 'training_off' })
    accountRoute.query = { status: 'inactive' }
    await flushPromises()
    expect(listAccounts).toHaveBeenLastCalledWith(1, 20, expect.objectContaining({ status: 'inactive', platform: '', group: '', type: '', privacy_mode: '', search: '' }), expect.anything())
    accountRoute.query = {}
    await flushPromises()
    expect(listAccounts.mock.calls.at(-1)?.[2].status).toBe('')
    accountRoute.query = { status: 'error' }
    await flushPromises()
    expect(listAccounts.mock.calls.at(-1)?.[2].status).toBe('error')
    wrapper.unmount()
  })

  it('restores platform sorting and requests a fresh first page when mobile sorting changes', async () => {
    localStorage.setItem('account-table-sort', JSON.stringify({ key: 'platform_type', order: 'desc' }))
    const wrapper = mountView()
    await flushPromises()
    expect(listAccounts).toHaveBeenLastCalledWith(
      1, 20,
      expect.objectContaining({ lite: '1', sort_by: 'platform_type', sort_order: 'desc' }),
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    )

    wrapper.getComponent(DataTableStub).vm.$emit('sort', 'id', 'asc')
    await flushPromises()
    expect(listAccounts).toHaveBeenLastCalledWith(
      1, 20,
      expect.objectContaining({ lite: '1', sort_by: 'id', sort_order: 'asc' }),
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    )
    wrapper.unmount()
  })

  it('keeps existing rows mounted and busy while a manual list refresh is pending', async () => {
    const wrapper = mountView()
    await flushPromises()
    const row = wrapper.get('[data-account-name="compact row"]').element
    let finish: (value: unknown) => void = () => {}
    listAccounts.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    await wrapper.get('[data-test="manual-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.getComponent(DataTableStub).props('loading')).toBe(false)
    expect(wrapper.get('[data-account-name="compact row"]').element).toBe(row)
    expect(wrapper.find('[aria-busy="true"]').attributes()).toHaveProperty('inert')
    finish({ items: [{ ...listRow, name: 'updated row' }], total: 1, page: 1, page_size: 20, pages: 1 })
    await flushPromises()
    expect(wrapper.get('[data-account-name="updated row"]').element).toBe(row)
    expect(wrapper.find('[aria-busy="true"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('still shows initial loading when no rows are available', async () => {
    let finish: (value: unknown) => void = () => {}
    listAccounts.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.getComponent(DataTableStub).props('loading')).toBe(true)
    finish({ items: [listRow], total: 1, page: 1, page_size: 20, pages: 1 })
    await flushPromises()
    wrapper.unmount()
  })

  it('maps group_ids through the group catalog for the table cell', async () => {
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.get('[data-test="account-groups"]').text()).toBe('codex')
    wrapper.unmount()
  })

  it('shows every proxy node by its cached region and address without inferring location from names', async () => {
    getSummary.mockResolvedValue({
      openai: 6,
      proxy_distribution: [
        { proxy_id: 1, name: 'old Tokyo node', total: 1, available: 1 },
        { proxy_id: 2, name: 'backup', total: 1, available: 1 },
        { proxy_id: 3, name: 'Japan label without geo data', total: 1, available: 1 },
        { proxy_id: 4, name: 'missing metadata', total: 1, available: 0 },
        { proxy_id: 5, name: 'account-attached proxy', total: 1, available: 1 },
        { proxy_id: null, name: 'Direct', total: 1, available: 1 }
      ]
    })
    getAllProxies.mockResolvedValue([
      { id: 1, name: 'old Tokyo node', host: '192.0.2.10', ip_address: '203.0.113.10', country: 'Singapore', city: 'Singapore' },
      { id: 2, name: 'backup', host: '192.0.2.20', ip_address: '198.51.100.20', country_code: 'us', region: 'California', city: 'Los Angeles' },
      { id: 3, name: 'Japan label without geo data', host: '192.0.2.30' }
    ])
    listAccounts.mockResolvedValue({
      items: [{ ...listRow, proxy: { id: 5, name: 'account-attached proxy', host: '192.0.2.50', country: 'Germany' } }],
      total: 1, page: 1, page_size: 20, pages: 1
    })
    const wrapper = mountView()
    await flushPromises()

    expect(getAllProxies).toHaveBeenCalledOnce()
    expect(wrapper.get('[data-test="proxy-node-count"]').text()).toBe('admin.accounts.summary.proxyNodeCount (5)')
    const nodes = wrapper.findAll('.proxy-health-row')
    expect(nodes).toHaveLength(6)
    expect(nodes[0].get('[data-test="proxy-node-location"]').text()).toBe('Singapore')
    expect(nodes[0].get('[data-test="proxy-node-address"]').text()).toBe('admin.accounts.summary.exitIp: 203.0.113.10')
    expect(nodes[0].text()).not.toContain('Tokyo')
    expect(nodes[1].get('[data-test="proxy-node-location"]').text()).toBe('US · California · Los Angeles')
    expect(nodes[2].get('[data-test="proxy-node-location"]').text()).toBe('admin.accounts.summary.unknownProxyRegion')
    expect(nodes[2].get('[data-test="proxy-node-address"]').text()).toBe('admin.accounts.summary.proxyAddress: 192.0.2.30')
    expect(nodes[2].text()).not.toContain('admin.accounts.summary.exitIp')
    expect(nodes[3].get('[data-test="proxy-node-location"]').text()).toBe('admin.accounts.summary.unknownProxyRegion')
    expect(nodes[3].find('[data-test="proxy-node-address"]').exists()).toBe(false)
    expect(nodes[4].get('[data-test="proxy-node-location"]').text()).toBe('Germany')
    expect(nodes[4].get('[data-test="proxy-node-address"]').text()).toBe('admin.accounts.summary.proxyAddress: 192.0.2.50')
    expect(nodes[5].get('[data-test="proxy-node-location"]').text()).toBe('admin.accounts.noProxy')
    expect(nodes[5].find('[data-test="proxy-node-address"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('exposes a labelled scheduling switch and disables it while the existing update is pending', async () => {
    let finishUpdate!: (result: { schedulable: boolean }) => void
    setSchedulable.mockImplementationOnce(() => new Promise(resolve => { finishUpdate = resolve }))
    const wrapper = mountView()
    await flushPromises()

    const control = wrapper.get('[role="switch"]')
    expect(control.attributes('type')).toBe('button')
    expect(control.attributes('aria-label')).toBe('admin.accounts.columns.schedulable · compact row')
    expect(control.attributes('aria-checked')).toBe('true')
    expect(control.attributes('aria-busy')).toBe('false')
    expect(control.get('.account-schedule-track').element.tagName).toBe('SPAN')
    expect(control.get('.account-schedule-thumb').element.tagName).toBe('SPAN')

    await control.trigger('click')
    expect(setSchedulable).toHaveBeenCalledWith(42, false)
    expect(control.attributes('disabled')).toBeDefined()
    expect(control.attributes('aria-busy')).toBe('true')
    expect(control.attributes('aria-checked')).toBe('true')

    finishUpdate({ schedulable: false })
    await flushPromises()
    expect(control.attributes('disabled')).toBeUndefined()
    expect(control.attributes('aria-busy')).toBe('false')
    expect(control.attributes('aria-checked')).toBe('false')
    wrapper.unmount()
  })

  it('keeps the scheduling state and restores the control when an update fails', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    setSchedulable.mockRejectedValueOnce(new Error('update failed'))
    const wrapper = mountView()
    await flushPromises()

    const control = wrapper.get('[role="switch"]')
    await control.trigger('click')
    await flushPromises()
    expect(setSchedulable).toHaveBeenCalledWith(42, false)
    expect(control.attributes('aria-checked')).toBe('true')
    expect(control.attributes('aria-busy')).toBe('false')
    expect(control.attributes('disabled')).toBeUndefined()
    expect(showError).toHaveBeenCalledWith('admin.accounts.failedToToggleSchedulable')
    wrapper.unmount()
  })

  it('keeps account tools and column settings collapsed until the tools menu is opened', async () => {
    const wrapper = mountView()
    await flushPromises()

    const trigger = wrapper.get('[title="admin.accounts.moreActions"]')
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('.account-tools-menu-item').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('admin.accounts.viewColumns')
    await trigger.trigger('click')
    expect(trigger.attributes('aria-expanded')).toBe('true')
    expect(wrapper.findAll('.account-tools-menu-item').map(button => button.text())).toEqual([
      'admin.accounts.syncFromCrs',
      'admin.accounts.dataImport',
      'admin.accounts.dataExport',
      'admin.errorPassthrough.title',
      'admin.tlsFingerprintProfiles.title'
    ])
    expect(wrapper.text()).toContain('admin.accounts.viewColumns')
    await trigger.trigger('click')

    for (const [label, modalName] of [
      ['admin.accounts.syncFromCrs', 'SyncFromCrsModal'],
      ['admin.accounts.dataImport', 'ImportDataModal'],
      ['admin.errorPassthrough.title', 'ErrorPassthroughRulesModal'],
      ['admin.tlsFingerprintProfiles.title', 'TLSFingerprintProfilesModal']
    ]) {
      const modal = wrapper.findComponent({ name: modalName })
      expect(modal.props('show')).toBe(false)
      await trigger.trigger('click')
      await wrapper.findAll('.account-tools-menu-item').find(button => button.text() === label)!.trigger('click')
      expect(modal.props('show')).toBe(true)
      expect(trigger.attributes('aria-expanded')).toBe('false')
      modal.vm.$emit('close')
      await flushPromises()
      expect(modal.props('show')).toBe(false)
    }

    await trigger.trigger('click')
    await wrapper.findAll('.account-tools-menu-item').find(button => button.text() === 'admin.accounts.dataExport')!.trigger('click')
    const exportDialog = wrapper.findAllComponents({ name: 'ConfirmDialog' })
      .find(dialog => dialog.props('title') === 'admin.accounts.dataExport')!
    expect(exportDialog.props('show')).toBe(true)
    expect(exportData).not.toHaveBeenCalled()
    exportDialog.vm.$emit('cancel')
    await flushPromises()
    expect(exportDialog.props('show')).toBe(false)
    wrapper.unmount()
  })

  it('preserves column visibility changes through the collapsed tools menu', async () => {
    const wrapper = mountView()
    await flushPromises()

    await wrapper.get('[title="admin.accounts.moreActions"]').trigger('click')
    const scoreToggle = wrapper.findAll('button')
      .find(button => button.text() === 'admin.accounts.columns.schedulerScore')!
    expect(listAccounts.mock.calls[0]?.[2]).toEqual(expect.objectContaining({ include_scheduler_score: '0' }))

    await scoreToggle.trigger('click')
    await flushPromises()
    expect(JSON.parse(localStorage.getItem('account-hidden-columns') || '[]')).not.toContain('scheduler_score')
    expect(listAccounts.mock.lastCall?.[2]).toEqual(expect.objectContaining({ include_scheduler_score: '1' }))

    await scoreToggle.trigger('click')
    await flushPromises()
    expect(JSON.parse(localStorage.getItem('account-hidden-columns') || '[]')).toContain('scheduler_score')
    expect(listAccounts.mock.lastCall?.[2]).toEqual(expect.objectContaining({ include_scheduler_score: '0' }))
    wrapper.unmount()
  })

  it('keeps the action menu open during internal scrolling but closes it on table scrolling', async () => {
    const wrapper = mountView(false)
    await flushPromises()

    const trigger = wrapper.get('button[aria-label="common.more"]')
    await trigger.trigger('click')
    const menu = new DOMWrapper(document.body.querySelector('.action-menu-content')!)
    menu.element.dispatchEvent(new Event('scroll'))
    await flushPromises()
    expect(wrapper.findComponent(AccountActionMenu).props('show')).toBe(true)

    menu.get('button').element.dispatchEvent(new Event('scroll'))
    await flushPromises()
    expect(wrapper.findComponent(AccountActionMenu).props('show')).toBe(true)

    wrapper.getComponent(DataTableStub).element.dispatchEvent(new Event('scroll'))
    await flushPromises()
    expect(wrapper.findComponent(AccountActionMenu).props('show')).toBe(false)
    wrapper.unmount()
  })

  it('keeps lite=1 on automatic ETag refreshes', async () => {
    vi.useFakeTimers()
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    localStorage.setItem('account-auto-refresh', JSON.stringify({ enabled: true, interval_seconds: 5 }))
    const wrapper = mountView()
    await flushPromises()

    await vi.advanceTimersByTimeAsync(6000)
    await flushPromises()

    expect(listWithEtag).toHaveBeenCalledWith(
      1,
      20,
      expect.objectContaining({ lite: '1' }),
      expect.objectContaining({ etag: null })
    )
    wrapper.unmount()
  })

  it('loads the full account by id before opening edit, test, and stats actions', async () => {
    const wrapper = mountView()
    await flushPromises()

    const editButton = wrapper.findAll('button').find(button => button.text().includes('common.edit'))
    expect(editButton).toBeTruthy()
    await editButton!.trigger('click')
    await flushPromises()
    expect(getById).toHaveBeenCalledWith(42)
    expect(wrapper.get('[data-test="edit-account"]').text()).toBe('compact row')

    const menu = wrapper.findComponent(AccountActionMenu)
    menu.vm.$emit('test', listRow)
    await flushPromises()
    expect(getById).toHaveBeenCalledTimes(2)
    expect(wrapper.get('[data-test="test-account"]').text()).toBe('compact row')

    menu.vm.$emit('stats', listRow)
    await flushPromises()
    expect(getById).toHaveBeenCalledTimes(3)
    expect(wrapper.get('[data-test="stats-account"]').text()).toBe('compact row')
    wrapper.unmount()
  })

  it('shows the warning and patches the account after a partial Antigravity refresh', async () => {
    refreshCredentials.mockResolvedValue({
      account: { ...fullAccount, name: 'refreshed account' },
      message: 'Token refreshed, but project_id is temporarily unavailable',
      warning: 'missing_project_id_temporary'
    })
    const wrapper = mountView(false)
    await flushPromises()

    wrapper.findComponent(AccountActionMenu).vm.$emit('refresh-token', listRow)
    await flushPromises()

    expect(refreshCredentials).toHaveBeenCalledWith(42)
    expect(wrapper.get('[data-account-name]').attributes('data-account-name')).toBe('refreshed account')
    expect(showWarning).toHaveBeenCalledWith('Token refreshed, but project_id is temporarily unavailable')
    wrapper.unmount()
  })

  it('shows an error and keeps the modal closed when detail loading fails', async () => {
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => {})
    getById.mockRejectedValueOnce(new Error('detail failed'))
    const wrapper = mountView()
    await flushPromises()

    const editButton = wrapper.findAll('button').find(button => button.text().includes('common.edit'))
    await editButton!.trigger('click')
    await flushPromises()

    expect(showError).toHaveBeenCalledWith('detail failed')
    expect(wrapper.get('[data-test="edit-account"]').text()).toBe('')
    consoleError.mockRestore()
    wrapper.unmount()
  })
})
