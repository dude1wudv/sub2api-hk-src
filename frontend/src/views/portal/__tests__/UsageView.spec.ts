import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import UsageView from '../UsageView.vue'
import PortalUsageAnalytics from '@/components/portal/PortalUsageAnalytics.vue'
import { UiSelect } from '@/ui'
import { usageMonthWindow } from '@/utils/portalUsage'

const { query, listMyErrorRequests, getStats, getDashboardTrend, getDashboardModels, getDashboardSnapshotV2, listKeys, getAvailable } = vi.hoisted(() => ({
  query: vi.fn(),
  listMyErrorRequests: vi.fn(),
  getStats: vi.fn(),
  getDashboardTrend: vi.fn(),
  getDashboardModels: vi.fn(),
  getDashboardSnapshotV2: vi.fn(),
  listKeys: vi.fn(),
  getAvailable: vi.fn(),
}))
const storeSettings = vi.hoisted(() => ({ allow_user_view_error_requests: false, subscription_enabled: true }))

vi.mock('@/api', () => ({
  usageAPI: { query, listMyErrorRequests, getStats, getDashboardTrend, getDashboardModels, getDashboardSnapshotV2, getById: vi.fn(), getMyErrorDetail: vi.fn() },
  keysAPI: { list: listKeys },
  userGroupsAPI: { getAvailable },
}))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: { balance: 10, is_simple_mode: false }, isSimpleMode: false }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ cachedPublicSettings: storeSettings }) }))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  const { ref } = await import('vue')
  return { ...actual, useI18n: () => ({ locale: ref('en-US'), t: (key: string) => key }) }
})

vi.mock('vue-chartjs', () => ({
  Line: { template: '<div />' },
}))

function mountUsage(analytics = true) {
  const router = createRouter({ history: createMemoryHistory('/usage'), routes: [{ path: '/', redirect: '/usage' }, { path: '/usage', component: UsageView }] })
  return mount(UsageView, {
    global: {
      plugins: [router],
      stubs: {
        RouterLink: true,
        TrafficPanel: true,
        PortalUsageChart: true,
        PortalUsageAnalytics: !analytics,
        InflightRequests: true,
        PortalUsageDetail: true,
        PortalDialog: true,
        PortalUsageTable: { props: ['rows'], template: '<div data-testid="usage-table">{{ rows.map(row => row.id).join(",") }}</div>' },
        PortalUsageErrorTable: { props: ['rows'], template: '<div data-testid="error-table">{{ rows.map(row => row.id).join(",") }}</div>' },
      },
    },
  })
}

describe('portal UsageView access and request races', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    storeSettings.allow_user_view_error_requests = false
    storeSettings.subscription_enabled = true
    query.mockResolvedValue({ items: [{ id: 1 }], total: 1, pages: 1, page_size: 10 })
    listMyErrorRequests.mockResolvedValue({ items: [{ id: 77 }], total: 1, pages: 1, page_size: 10 })
    getStats.mockResolvedValue({ total_actual_cost: 0, total_requests: 0 })
    getDashboardTrend.mockResolvedValue({ trend: [] })
    getDashboardModels.mockResolvedValue({ models: [] })
    getDashboardSnapshotV2.mockResolvedValue({ models: [], groups: [] })
    listKeys.mockResolvedValue({ items: [], pages: 0 })
    getAvailable.mockResolvedValue([])
  })

  it('does not expose or request error records when that feature is disabled', async () => {
    const wrapper = mountUsage()
    await flushPromises()
    const { start_date, end_date } = query.mock.calls[0][0]
    expect(Date.parse(end_date) - Date.parse(start_date) + 1_000).toBe(86_400_000)
    expect(getStats).toHaveBeenCalledWith(expect.objectContaining({
      start_date,
      end_date,
      timezone: expect.any(String),
    }))
    expect(wrapper.find('[aria-label="Record type"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('Error requests')
    expect(listMyErrorRequests).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="usage-table"]').text()).toBe('1')
    wrapper.unmount()
  })

  it('slides the hourly window on refresh while retaining calendar ranges and model drilldowns', async () => {
    const clock = vi.spyOn(Date, 'now').mockReturnValue(new Date(2026, 8, 23, 12, 34, 56).getTime())
    const wrapper = mountUsage()
    try {
      await flushPromises()
      const range = { start_date: '2026-09-22T12:34:57', end_date: '2026-09-23T12:34:56' }
      expect(getDashboardSnapshotV2).toHaveBeenLastCalledWith(expect.objectContaining({ ...range, granularity: 'hour' }))
      const analytics = wrapper.getComponent(PortalUsageAnalytics)
      analytics.vm.$emit('drilldown', { start: range.start_date, end: range.end_date, model: 'gpt-5' })
      await flushPromises()
      expect(query).toHaveBeenLastCalledWith(expect.objectContaining({ ...range, model: 'gpt-5' }), expect.anything())
      const calls = getStats.mock.calls.length
      await wrapper.get('[aria-label="Refresh usage analytics"]').trigger('click')
      await flushPromises()
      expect(getStats).toHaveBeenCalledTimes(calls + 1)
      analytics.get('[data-testid="analytics-granularity"]').getComponent(UiSelect).vm.$emit('update:modelValue', 'day')
      await flushPromises()
      clock.mockReturnValue(new Date(2026, 8, 23, 14, 0, 0).getTime())
      await wrapper.get('[aria-label="Refresh usage analytics"]').trigger('click')
      await flushPromises()
      const moved = { start_date: '2026-09-22T14:00:01', end_date: '2026-09-23T14:00:00', model: 'gpt-5' }
      for (const api of [getDashboardSnapshotV2, getStats, getDashboardModels]) {
        expect(api).toHaveBeenLastCalledWith(expect.objectContaining(moved))
      }
      expect(query).toHaveBeenLastCalledWith(expect.objectContaining(moved), expect.anything())
      expect(wrapper.vm.$router.currentRoute.value.query).toMatchObject(moved)
      expect(getDashboardSnapshotV2).toHaveBeenLastCalledWith(expect.objectContaining({ ...moved, granularity: 'day' }))
      const presets = analytics.get('[data-testid="analytics-preset"]').getComponent(UiSelect)
      presets.vm.$emit('update:modelValue', '7')
      await flushPromises()
      const calendar = query.mock.calls.at(-1)?.[0]
      await wrapper.get('[aria-label="Refresh details"]').trigger('click')
      await flushPromises()
      expect(query).toHaveBeenLastCalledWith(calendar, expect.anything())
      expect(calendar.start_date).toMatch(/^\d{4}-\d{2}-\d{2}$/)
      presets.vm.$emit('update:modelValue', '24h')
      await flushPromises()
      expect(query).toHaveBeenLastCalledWith(expect.objectContaining(moved), expect.anything())
    } finally {
      wrapper.unmount()
      clock.mockRestore()
    }
  })

  it('defers annual data and filter options until opened and reuses them on reopen', async () => {
    const wrapper = mountUsage()
    await flushPromises()
    expect(wrapper.find('#usage-filters').exists()).toBe(false)
    expect(getStats).toHaveBeenCalledOnce()
    expect(getDashboardModels).toHaveBeenCalledOnce()
    expect(getDashboardSnapshotV2).toHaveBeenCalledOnce()
    expect(query).toHaveBeenCalledOnce()
    expect(getDashboardTrend).not.toHaveBeenCalled()
    expect(listKeys).not.toHaveBeenCalled()
    expect(getAvailable).not.toHaveBeenCalled()
    const filters = wrapper.get('[aria-controls="usage-filters"]')
    await filters.trigger('click')
    await flushPromises()
    await filters.trigger('click')
    await filters.trigger('click')
    await flushPromises()
    expect(listKeys).toHaveBeenCalledOnce()
    expect(getAvailable).toHaveBeenCalledOnce()
    expect(getDashboardSnapshotV2).toHaveBeenCalledTimes(2)
    expect(getDashboardSnapshotV2).toHaveBeenLastCalledWith(expect.objectContaining({
      start_date: usageMonthWindow().start, include_trend: false, include_model_stats: true, include_group_stats: true,
    }))
    const annual = wrapper.get('details')
    annual.element.setAttribute('open', '')
    await annual.trigger('toggle')
    await flushPromises()
    await annual.trigger('toggle')
    expect(getDashboardTrend).toHaveBeenCalledOnce()
    expect(getStats).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('keeps the page and selected distribution across traffic tab visits without reloading', async () => {
    query.mockResolvedValue({ items: [{ id: 1 }], total: 30, pages: 3, page_size: 10 })
    const wrapper = mountUsage()
    await flushPromises()
    await wrapper.get('[aria-label="Next page"]').trigger('click')
    await wrapper.get('[aria-label="Breakdown"]').findAll('[role="radio"]')[2].trigger('click')
    const router = wrapper.vm.$router
    await router.replace('/usage?tab=traffic')
    await flushPromises()
    expect(wrapper.find('#usage-records').exists()).toBe(false)
    await router.replace('/usage')
    await flushPromises()
    expect(wrapper.get('[aria-label="Previous page"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('[aria-label="Breakdown"]').findAll('[role="radio"]')[2].attributes('aria-checked')).toBe('true')
    expect(query).toHaveBeenCalledTimes(2)
    expect(getStats).toHaveBeenCalledOnce()
    expect(getDashboardSnapshotV2).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('shows a first-load skeleton and keeps the table and pagination through a failed refresh', async () => {
    let finishFirst!: (value: { items: Array<{ id: number }>; total: number }) => void
    query.mockReturnValueOnce(new Promise(resolve => { finishFirst = resolve }))
    const wrapper = mountUsage()
    await flushPromises()
    expect(wrapper.find('[aria-label="Loading details…"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="usage-table"]').exists()).toBe(false)

    finishFirst({ items: [{ id: 1 }], total: 20 })
    await flushPromises()
    const table = wrapper.get('[data-testid="usage-table"]').element
    const clock = vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 120_000)
    let failRefresh!: (error: Error) => void
    query.mockReturnValueOnce(new Promise((_resolve, reject) => { failRefresh = reject }))
    await wrapper.get('[aria-label="Refresh details"]').trigger('click')
    clock.mockRestore()
    expect(query.mock.calls[1][0].end_date).not.toBe(query.mock.calls[0][0].end_date)
    expect(wrapper.get('[aria-label="Refresh details"]').attributes('aria-busy')).toBe('true')
    expect(wrapper.get('[data-testid="usage-table"]').element).toBe(table)
    expect(wrapper.get('[aria-label="Next page"]').attributes('disabled')).toBeUndefined()

    failRefresh(new Error('Refresh failed'))
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('Refresh failed')
    expect(wrapper.get('[data-testid="usage-table"]').element).toBe(table)
    expect(wrapper.get('[data-testid="usage-table"]').text()).toBe('1')
    wrapper.unmount()
  })

  it('refreshes only stale visible records on resume and removes its listeners on unmount', async () => {
    const now = vi.spyOn(Date, 'now').mockReturnValue(Date.now())
    const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    const wrapper = mountUsage()
    let totalRequests = 0
    try {
      await flushPromises()
      window.dispatchEvent(new Event('focus'))
      expect(query).toHaveBeenCalledOnce()

      now.mockReturnValue(Date.now() + 60_000)
      visibility.mockReturnValue('hidden')
      document.dispatchEvent(new Event('visibilitychange'))
      expect(query).toHaveBeenCalledOnce()

      visibility.mockReturnValue('visible')
      query.mockResolvedValueOnce({ items: [{ id: 2 }], total: 1 })
      document.dispatchEvent(new Event('visibilitychange'))
      window.dispatchEvent(new Event('pageshow'))
      expect(query).toHaveBeenCalledTimes(2)
      expect(Date.parse(query.mock.calls[1][0].end_date) - Date.parse(query.mock.calls[0][0].end_date)).toBe(60_000)
      await flushPromises()
      expect(wrapper.get('[data-testid="usage-table"]').text()).toBe('2')
    } finally {
      wrapper.unmount()
      now.mockReturnValue(Date.now() + 60_000)
      window.dispatchEvent(new Event('focus'))
      totalRequests = query.mock.calls.length
      now.mockRestore()
      visibility.mockRestore()
    }
    expect(totalRequests).toBe(2)
  })

  it('keeps the filter panel open after applying valid filters', async () => {
    const wrapper = mountUsage()
    await flushPromises()
    const dates = usageMonthWindow()
    await wrapper.get('[aria-controls="usage-filters"]').trigger('click')
    const filters = wrapper.get('#usage-filters')
    await filters.find('input[type="date"]').setValue(dates.currentStart)
    await filters.findAll('input[type="date"]')[1].setValue(dates.end)
    await filters.trigger('submit')
    await flushPromises()

    expect(wrapper.get('#usage-filters').exists()).toBe(true)
    expect(wrapper.get('[aria-controls="usage-filters"]').attributes('aria-expanded')).toBe('true')
    expect(query).toHaveBeenLastCalledWith(expect.objectContaining({ start_date: dates.currentStart, end_date: dates.end }), expect.anything())
    wrapper.unmount()
  })

  it('applies all record filters to every analytics API only after submission and clears them on reset', async () => {
    listKeys.mockResolvedValue({ items: [{ id: 7, name: 'QQ' }], pages: 1 })
    getAvailable.mockResolvedValue([{ id: 3, name: 'Test group' }])
    const wrapper = mountUsage(true)
    await flushPromises()
    await wrapper.get('[aria-controls="usage-filters"]').trigger('click')
    await flushPromises()
    const panel = wrapper.get('#usage-filters')
    const selects = panel.findAllComponents(UiSelect)
    const inputs = panel.findAll('input')
    const callsBefore = getDashboardModels.mock.calls.length
    await inputs[0].setValue('2026-09-01')
    await inputs[1].setValue('2026-09-03')
    selects[0].vm.$emit('update:modelValue', '7')
    await inputs[2].setValue('test-model')
    selects[1].vm.$emit('update:modelValue', '3')
    selects[2].vm.$emit('update:modelValue', 'sync')
    selects[3].vm.$emit('update:modelValue', '0')
    selects[4].vm.$emit('update:modelValue', 'token')
    selects[5].vm.$emit('update:modelValue', 'false')
    await flushPromises()
    expect(getDashboardModels).toHaveBeenCalledTimes(callsBefore)

    await panel.trigger('submit')
    await flushPromises()
    const filters = {
      start_date: '2026-09-01', end_date: '2026-09-03', api_key_id: 7, model: 'test-model',
      group_id: 3, request_type: 'sync', stream: false, billing_type: 0,
      billing_mode: 'token', native_compaction_v2: false, timezone: expect.any(String),
    }
    expect(query).toHaveBeenLastCalledWith(expect.objectContaining(filters), expect.anything())
    expect(getStats).toHaveBeenLastCalledWith(expect.objectContaining(filters))
    expect(getDashboardModels).toHaveBeenLastCalledWith(expect.objectContaining(filters))
    expect(getDashboardSnapshotV2).toHaveBeenLastCalledWith(expect.objectContaining({ ...filters, include_trend: true }))
    expect(wrapper.getComponent(PortalUsageAnalytics).get('[data-testid="analytics-range"]').text()).toBe('2026-09-01 to 2026-09-03')
    expect(getDashboardModels).toHaveBeenCalledTimes(callsBefore + 1)

    await panel.findAll('button').find(button => button.text() === 'Reset')!.trigger('click')
    await flushPromises()
    const cleared = { api_key_id: undefined, model: undefined, group_id: undefined, request_type: undefined, stream: undefined, billing_type: undefined, billing_mode: undefined, native_compaction_v2: undefined }
    expect(getStats).toHaveBeenLastCalledWith(expect.objectContaining(cleared))
    expect(getDashboardModels).toHaveBeenLastCalledWith(expect.objectContaining(cleared))
    expect(getDashboardSnapshotV2).toHaveBeenLastCalledWith(expect.objectContaining(cleared))
    wrapper.unmount()
  })

  it('restores analytics filters from links and browser history and retains them when changing the analysis period', async () => {
    const wrapper = mountUsage(true)
    await flushPromises()
    const router = wrapper.vm.$router
    await router.push('/usage?start_date=2026-09-04&end_date=2026-09-04&api_key_id=7&group_id=3&model=gpt-5')
    await flushPromises()
    expect(getStats).toHaveBeenLastCalledWith(expect.objectContaining({ api_key_id: 7, group_id: 3, model: 'gpt-5', start_date: '2026-09-04' }))
    await router.push('/usage?start_date=2026-09-07&end_date=2026-09-07&api_key_id=8')
    await flushPromises()
    expect(getDashboardModels).toHaveBeenLastCalledWith(expect.objectContaining({ api_key_id: 8, group_id: undefined, model: undefined, start_date: '2026-09-07' }))
    router.back()
    await flushPromises()
    expect(getDashboardModels).toHaveBeenLastCalledWith(expect.objectContaining({ api_key_id: 7, group_id: 3, model: 'gpt-5', start_date: '2026-09-04' }))

    await wrapper.get('[data-testid="analytics-start"]').setValue('2026-09-01')
    await wrapper.getComponent(PortalUsageAnalytics).get('form').trigger('submit')
    await flushPromises()
    expect(query).toHaveBeenLastCalledWith(expect.objectContaining({ api_key_id: 7, group_id: 3, model: 'gpt-5', start_date: '2026-09-01', end_date: '2026-09-04' }), expect.anything())
    expect(getStats).toHaveBeenLastCalledWith(expect.objectContaining({ api_key_id: 7, group_id: 3, model: 'gpt-5', start_date: '2026-09-01', end_date: '2026-09-04' }))
    await wrapper.get('[aria-controls="usage-filters"]').trigger('click')
    expect(wrapper.get('#usage-filters input[type="date"]').element).toHaveProperty('value', '2026-09-01')
    expect(router.currentRoute.value.query.api_key_id).toBe('7')
    wrapper.unmount()
  })

  it('preserves the selected key and other filters when drilling down into filtered charts', async () => {
    const wrapper = mountUsage(true)
    await flushPromises()
    await wrapper.vm.$router.push('/usage?start_date=2026-09-01&end_date=2026-09-04&api_key_id=7&group_id=3&request_type=stream')
    await flushPromises()
    wrapper.getComponent(PortalUsageAnalytics).vm.$emit('drilldown', { start: '2026-09-02', end: '2026-09-02', model: 'gpt-5' })
    await flushPromises()
    const filters = { start_date: '2026-09-02', end_date: '2026-09-02', api_key_id: 7, group_id: 3, request_type: 'stream', model: 'gpt-5' }
    expect(query).toHaveBeenLastCalledWith(expect.objectContaining(filters), expect.anything())
    expect(getDashboardModels).toHaveBeenLastCalledWith(expect.objectContaining(filters))
    wrapper.unmount()
  })
  it('restores same-route drilldown conditions and clears unrelated filters on back navigation', async () => {
    const wrapper = mountUsage()
    await flushPromises()
    const router = wrapper.vm.$router
    await router.push('/usage?start_date=2026-09-04&end_date=2026-09-04&model=gpt-5&api_key_id=7')
    await flushPromises()
    expect(query).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, start_date: '2026-09-04', end_date: '2026-09-04', model: 'gpt-5', api_key_id: 7 }), expect.anything())
    expect(wrapper.text()).toContain('gpt-5')
    await router.push('/usage?start_date=2026-09-07&end_date=2026-09-07&model=claude-sonnet')
    await flushPromises()
    expect(query).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, start_date: '2026-09-07', model: 'claude-sonnet', api_key_id: undefined, group_id: undefined }), expect.anything())
    router.back()
    await flushPromises()
    expect(query).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, start_date: '2026-09-04', model: 'gpt-5', api_key_id: 7 }), expect.anything())
    wrapper.unmount()
  })

  it('resets to the first page when the same chart drilldown is selected again', async () => {
    query.mockResolvedValue({ items: [{ id: 1 }], total: 30, pages: 3, page_size: 10 })
    const wrapper = mountUsage()
    await flushPromises()
    const selection = { start: '2026-10-04', end: '2026-10-04', model: 'gpt-5' }
    wrapper.getComponent(PortalUsageAnalytics).vm.$emit('drilldown', selection)
    await flushPromises()
    await wrapper.get('[aria-label="Next page"]').trigger('click')
    await flushPromises()
    expect(query).toHaveBeenLastCalledWith(expect.objectContaining({ page: 2 }), expect.anything())
    wrapper.getComponent(PortalUsageAnalytics).vm.$emit('drilldown', selection)
    await flushPromises()
    expect(query).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, model: 'gpt-5' }), expect.anything())
    wrapper.unmount()
  })

  it('cancels stale usage rows when switching to enabled errors and ignores the old response', async () => {
    storeSettings.allow_user_view_error_requests = true
    let resolveUsage!: (value: { items: Array<{ id: number }>; total: number; pages: number; page_size: number }) => void
    let usageSignal!: AbortSignal
    query.mockImplementationOnce((_params, options) => {
      return new Promise(resolve => {
        resolveUsage = resolve
        usageSignal = options.signal
        expect(options.signal).toBeInstanceOf(AbortSignal)
      })
    })
    const wrapper = mountUsage()
    await flushPromises()
    const tabs = wrapper.get('[aria-label="Record type"]').findAll('[role="radio"]')
    expect(tabs).toHaveLength(2)
    await tabs[1].trigger('click')
    await flushPromises()
    expect(usageSignal.aborted).toBe(true)
    expect(listMyErrorRequests).toHaveBeenCalledOnce()
    expect(listMyErrorRequests).toHaveBeenCalledWith(expect.anything(), { signal: expect.any(AbortSignal) })
    expect(wrapper.get('[data-testid="error-table"]').text()).toBe('77')

    resolveUsage({ items: [{ id: 55 }], total: 1, pages: 1, page_size: 10 })
    await flushPromises()
    expect(wrapper.get('[data-testid="error-table"]').text()).toBe('77')
    expect(wrapper.find('[data-testid="usage-table"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('exports every page once and neutralizes spreadsheet formulas in the downloaded CSV', async () => {
    const wrapper = mountUsage()
    await flushPromises()
    query.mockClear()
    query.mockImplementation(async params => params.page === 1
      ? { items: [{ id: 1, request_id: '=1+1', model: 'model-a' }], total: 2, pages: 2, page_size: 100 }
      : { items: [
        { id: 1, request_id: '=1+1', model: 'duplicate-row' },
        { id: 2, request_id: 'safe-id', model: 'model-b' },
      ], total: 2, pages: 2, page_size: 100 })

    let csv = ''
    const OriginalBlob = globalThis.Blob
    vi.stubGlobal('Blob', vi.fn((parts: BlobPart[], options?: BlobPropertyBag) => {
      csv = parts.map(part => String(part)).join('')
      return new OriginalBlob(parts, options)
    }))
    const originalCreateObjectURL = window.URL.createObjectURL
    const originalRevokeObjectURL = window.URL.revokeObjectURL
    window.URL.createObjectURL = vi.fn(() => 'blob:portal-usage-export')
    window.URL.revokeObjectURL = vi.fn()
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})

    try {
      await wrapper.findAll('button').find(button => button.text() === 'Export CSV')!.trigger('click')
      await flushPromises()

      expect(query.mock.calls.map(([params]) => [params.page, params.page_size])).toEqual([[1, 100], [2, 100]])
      expect(csv).toContain('"\'=1+1"')
      expect(csv).toContain('"safe-id"')
      expect(csv).not.toContain('duplicate-row')
      expect(wrapper.get('[role="status"]').text()).toContain('Exported 2 records')
      expect(click).toHaveBeenCalledOnce()
    } finally {
      window.URL.createObjectURL = originalCreateObjectURL
      window.URL.revokeObjectURL = originalRevokeObjectURL
      vi.unstubAllGlobals()
      click.mockRestore()
      wrapper.unmount()
    }
  })
})
