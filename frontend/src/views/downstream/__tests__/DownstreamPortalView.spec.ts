import { describe, expect, it, beforeEach, afterEach, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { reactive, ref } from 'vue'
import { DownstreamApiError } from '@/api/downstream'
import DownstreamPortalView from '../DownstreamPortalView.vue'

enableAutoUnmount(afterEach)

const route = reactive({ params: { slug: 'partner-slug-001' } })
const locale = ref('zh')

const {
  getMeta,
  login,
  getSummary,
  getAnalytics,
  listLogs,
  listErrors,
} = vi.hoisted(() => ({
  getMeta: vi.fn(),
  login: vi.fn(),
  getSummary: vi.fn(),
  getAnalytics: vi.fn(),
  listLogs: vi.fn(),
  listErrors: vi.fn(),
}))

vi.mock('vue-router', () => ({
  useRoute: () => route,
}))

vi.mock('vue-i18n', async importOriginal => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ locale, t: (key: string) => key }),
}))

vi.mock('@/i18n', async importOriginal => ({
  ...await importOriginal<typeof import('@/i18n')>(),
  setLocale: async (value: string) => { locale.value = value },
}))

vi.mock('vue-chartjs', () => ({
  Line: {
    name: 'LineChartStub',
    template: '<div data-testid="trend-chart-stub" />',
  },
}))

vi.mock('@/api/downstream', async () => {
  const actual = await vi.importActual<typeof import('@/api/downstream')>('@/api/downstream')
  return {
    ...actual,
    downstreamAPI: {
      ...actual.downstreamAPI,
      getMeta,
      login,
      getSummary,
      getAnalytics,
      listLogs,
      listErrors,
    },
  }
})

function deferred<T>() {
  let resolve!: (result: T) => void
  let reject!: (error: unknown) => void
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no })
  return { promise, resolve, reject }
}

describe('DownstreamPortalView', () => {
  beforeEach(() => {
    route.params.slug = 'partner-slug-001'
    locale.value = 'zh'
    localStorage.clear()
    document.title = 'patrickapi'
    getMeta.mockReset()
    login.mockReset()
    getSummary.mockReset()
    getAnalytics.mockReset()
    listLogs.mockReset()
    listErrors.mockReset()

    getMeta.mockResolvedValue({ available: true, title: 'Acme AI Usage' })
    login.mockResolvedValue({ token: 'downstream-jwt-xyz', expires_in: 43200, title: 'Acme AI Usage' })
    getSummary.mockResolvedValue({
      title: 'Acme AI Usage',
      key_hint: 'sk-••••8899',
      status: 'quota_exhausted',
      downstream_since: '2026-11-01T00:00:00Z',
      concurrency_limit: 5,
      current_concurrency: 0,
      quota: { unlimited: false, limit: 10, used: 10, remaining: 0, unit: 'USD' },
      rate_limits: [{ window: '5h', limit: 5, used: 2.5, remaining: 2.5 }],
      today: { requests: 2, input_tokens: 100, output_tokens: 50, cache_creation_tokens: 0, cache_read_tokens: 20, total_tokens: 170, cost: 1.5 },
      total: { requests: 12, input_tokens: 1000, output_tokens: 500, cache_creation_tokens: 0, cache_read_tokens: 200, total_tokens: 1700, cost: 10.0 },
      rpm: 0,
      tpm: 0,
      average_duration_ms: 420,
    })
    getAnalytics.mockResolvedValue({
      downstream_since: '2026-11-01T00:00:00Z',
      range_summary: { requests: 12, input_tokens: 1000, output_tokens: 500, cache_creation_tokens: 0, cache_read_tokens: 200, total_tokens: 1700, cost: 10.0, average_duration_ms: 420 },
      trend: [{ date: '2026-11-30', requests: 12, input_tokens: 1000, output_tokens: 500, cache_creation_tokens: 0, cache_read_tokens: 200, total_tokens: 1700, cost: 10.0 }],
      models: [{ model: 'claude-sonnet-4-5', requests: 12, input_tokens: 1000, output_tokens: 500, cache_creation_tokens: 0, cache_read_tokens: 200, total_tokens: 1700, cost: 10.0 }],
      endpoints: [{ endpoint: '/v1/messages', requests: 12, total_tokens: 1700, cost: 10.0 }],
    })
    const usageRow = {
        id: 1,
        request_id: 'req-001',
        created_at: '2026-11-30T10:00:00Z',
        model: 'claude-sonnet-4-5',
        inbound_endpoint: '/v1/messages',
        request_type: 'stream',
        stream: true,
        openai_ws_mode: false,
        native_compaction_v2: false,
        input_tokens: 100,
        output_tokens: 50,
        cache_creation_tokens: 0,
        cache_read_tokens: 20,
        cache_creation_5m_tokens: 0,
        cache_creation_1h_tokens: 0,
        image_input_tokens: 0,
        image_output_tokens: 0,
        input_tokens_estimated: false,
        output_tokens_estimated: false,
        cache_read_tokens_estimated: false,
        cache_ttl_overridden: false,
        image_count: 0,
        video_count: 0,
        long_context_billing_applied: false,
        cost: 0.25,
        input_cost: 0.1,
        output_cost: 0.15,
        cache_creation_cost: 0,
        cache_read_cost: 0,
        image_input_cost: 0,
        image_output_cost: 0,
        duration_ms: 450,
        first_token_ms: 85,
        upstream_first_byte_ms: 22,
        downstream_write_ms: 0,
        ip_address: '203.0.113.10',
        user_agent: 'ClaudeCode/1.0',
    }
    listLogs.mockResolvedValue({
      items: [usageRow, { ...usageRow, id: 2, request_id: 'req-002', first_token_ms: null }],
      total: 2,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    listErrors.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20, pages: 1 })
  })

  it('sets white-label document.title, keeps auth_token isolated, logs in and displays quota_exhausted banner with history', async () => {
    localStorage.setItem('auth_token', 'owner-main-jwt-must-stay-separate')

    const wrapper = mount(DownstreamPortalView, {
      global: {
        stubs: {
          Icon: { template: '<span />' },
        },
      },
    })
    await flushPromises()

    expect(document.title).toBe('Acme AI Usage')
    expect(wrapper.text()).not.toContain('patrickapi')
    expect(wrapper.text()).not.toContain('Sub2API')

    const inputs = wrapper.findAll('input')
    await inputs[0].setValue('acme-user')
    await inputs[1].setValue('secret1234')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()

    expect(login).toHaveBeenCalledWith('partner-slug-001', 'acme-user', 'secret1234', expect.any(AbortSignal))
    expect(localStorage.getItem('downstream_portal_token:partner-slug-001')).toBe('downstream-jwt-xyz')
    expect(localStorage.getItem('auth_token')).toBe('owner-main-jwt-must-stay-separate')

    const banner = wrapper.find('[data-testid="quota-exhausted-banner"]')
    expect(banner.exists()).toBe(true)
    expect(banner.text()).toContain('$10.00 / $10.00')

    const html = wrapper.html()
    expect(html).not.toContain('patrickapi')
    expect(html).not.toContain('Sub2API')
    expect(html).not.toContain('actual_cost')
    expect(html).not.toContain('group_name')
    expect(wrapper.text()).toContain('claude-sonnet-4-5')
    expect(wrapper.text()).toContain('203.0.113.10')
    const [timing, duration] = wrapper.findAll('[data-testid="usage-timing"]')
    expect(timing.text()).toContain('usage.upstreamFirstByte22ms')
    expect(timing.text()).not.toContain('85ms')
    expect(timing.text()).toContain('111.1 tok/s')
    expect(timing.text()).toContain('137.0 tok/s')
    expect(duration.text()).toContain('450ms')
    expect(duration.text()).toContain('111.1 tok/s')
    expect(duration.text()).toContain('usage.upstreamFirstByte22ms')
    expect(duration.text()).not.toMatch(/FirstToken|137\.0|—/)
    await duration.trigger('click')
    await flushPromises()
    const details = document.getElementById(duration.attributes('aria-controls'))!
    expect(details.textContent).toContain('22 ms')
    expect(details.textContent).not.toMatch(/FirstToken|outputPhaseTps/)
    await timing.trigger('click')
    await flushPromises()
    const captured = document.getElementById(timing.attributes('aria-controls'))!
    expect(captured.textContent).toContain('22 ms')
    expect(captured.textContent).toContain('85 ms')
    expect(captured.textContent).toContain('137.0 tok/s')
  })

  it('cancels an in-flight login when the browser navigates to another customer', async () => {
    const previousLogin = deferred<{ token: string; title: string }>()
    login.mockReturnValueOnce(previousLogin.promise)
    getMeta.mockResolvedValueOnce({ available: true, title: 'First customer' })
      .mockResolvedValueOnce({ available: true, title: 'Second customer' })
    const wrapper = mount(DownstreamPortalView)
    await flushPromises()

    await wrapper.get('input[type="text"]').setValue('first-user')
    await wrapper.get('input[type="password"]').setValue('first-password')
    await wrapper.get('form').trigger('submit')
    const previousSignal = login.mock.calls[0][3] as AbortSignal

    route.params.slug = 'another-customer'
    await flushPromises()
    previousLogin.resolve({ token: 'first-customer-token', title: 'First customer' })
    await flushPromises()

    expect(previousSignal.aborted).toBe(true)
    expect(document.title).toBe('Second customer')
    expect((wrapper.get('input[type="text"]').element as HTMLInputElement).value).toBe('')
    expect(localStorage.getItem('downstream_portal_token:partner-slug-001')).toBeNull()
    expect(localStorage.getItem('downstream_portal_token:another-customer')).toBeNull()
    expect(getSummary).not.toHaveBeenCalled()
  })

  it('keeps the active session when a superseded table request returns unauthorized', async () => {
    const previousRows = deferred<never>()
    listLogs.mockReturnValueOnce(previousRows.promise)
    localStorage.setItem('downstream_portal_token:partner-slug-001', 'downstream-jwt-xyz')
    const wrapper = mount(DownstreamPortalView)
    await flushPromises()

    await wrapper.get('[data-testid="tab-errors"]').trigger('click')
    previousRows.reject(new DownstreamApiError('Expired', 401))
    await flushPromises()

    expect(listLogs.mock.calls[0][2].aborted).toBe(true)
    expect(wrapper.text()).toContain('暂无异常记录')
    expect(wrapper.find('input[type="password"]').exists()).toBe(false)
    expect(localStorage.getItem('downstream_portal_token:partner-slug-001')).toBe('downstream-jwt-xyz')
  })
})
