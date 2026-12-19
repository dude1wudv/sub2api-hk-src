import { afterAll, afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount, shallowMount } from '@vue/test-utils'
import { ref } from 'vue'
import ChannelStatusV1View from '../ChannelStatusV1View.vue'
import ChannelStatusV2View from '../ChannelStatusV2View.vue'
import ProxySelector from '@/components/common/ProxySelector.vue'
import type { Proxy } from '@/types'
import ProxiesView from '@/views/admin/ProxiesView.vue'

const mocks = vi.hoisted(() => {
  vi.stubEnv('VITE_BRANCH_SITE', 'true')
  return { get: vi.fn(), list: vi.fn(), testProxy: vi.fn(), checkProxyQuality: vi.fn(), showError: vi.fn() }
})
vi.mock('@/api/client', () => ({ apiClient: { get: mocks.get } }))
vi.mock('@/api/admin', () => ({ adminAPI: { proxies: {
  list: mocks.list, getAllWithCount: async () => [], testProxy: mocks.testProxy, checkProxyQuality: mocks.checkProxyQuality,
} } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ cachedPublicSettings: {}, showError: mocks.showError }) }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isAdmin: false }) }))
vi.mock('vue-router', async () => ({
  ...await vi.importActual<typeof import('vue-router')>('vue-router'),
  useRouter: () => ({ replace: vi.fn() }), useRoute: () => ({ query: {} }),
}))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ locale: ref('zh'), t: (key: string) => key, te: () => true }),
}))

enableAutoUnmount(afterEach)
afterAll(() => vi.unstubAllEnvs())
beforeEach(() => { vi.resetAllMocks() })

describe('branch monitoring with quality-enabled fixtures', () => {
  it('keeps V1 availability without quality actions or previews', async () => {
    mocks.get.mockResolvedValue({ data: { items: [{
      id: 1, name: 'Example', group_id: 3, provider: 'openai', external_quality: true,
      primary_model: 'Example', primary_status: 'operational', availability_7d: 97, timeline: [],
    }] } })
    const wrapper = shallowMount(ChannelStatusV1View, {
      global: { stubs: { MonitorCardGrid: false, MonitorCard: false } },
    })
    await flushPromises()
    expect(wrapper.text()).toContain('97.00%')
    expect(wrapper.find('.channel-quality-button').exists()).toBe(false)
    expect(wrapper.find('model-quality-results-stub').exists()).toBe(false)
    expect(mocks.get.mock.calls.map(([url]) => url)).toEqual(['/channel-monitors'])
  })

  it('keeps V2 metrics and group cards without vendor requests or quality groups', async () => {
    mocks.get.mockImplementation(async (url: string) => {
      if (url.endsWith('/dimensions')) return { data: { groups: [{ id: 3, external_quality: true }] } }
      if (url.endsWith('/snapshot')) return { data: null }
      return { data: { items: [], coverage: {} } }
    })
    const wrapper = shallowMount(ChannelStatusV2View)
    await flushPromises()
    expect(mocks.showError).not.toHaveBeenCalled()
    expect(wrapper.getComponent({ name: 'ProviderMonitorCards' }).props('qualityGroupIds')).toEqual([])
    expect(wrapper.find('vendor-status-banner-stub, vendor-status-drawer-stub, model-quality-results-stub').exists()).toBe(false)
    expect(mocks.get.mock.calls.map(([url]) => url).sort()).toEqual(
      ['dimensions', 'matrix', 'models', 'snapshot'].map(path => '/channel-monitor-v2/' + path)
    )
  })

  it('keeps saved latency without connection tests, quality actions or scores', async () => {
    mocks.list.mockResolvedValue({ items: [{ id: 1, latency_ms: 80, quality_checked: 1 }], total: 1, pages: 1 })
    const wrapper = shallowMount(ProxiesView, {
      global: { stubs: {
        TablePageLayout: { template: '<div><slot name="filters" /><slot name="table" /></div>' },
        DataTable: {
          props: ['data'],
          template: '<div v-if="data.length"><slot name="cell-latency" :row="data[0]" /><slot name="cell-actions" :row="data[0]" /></div>',
        },
      } },
    })
    await flushPromises()
    expect(wrapper.text()).toContain('80ms')
    expect(wrapper.html()).not.toContain('admin.proxies.testConnection')
    expect(wrapper.html()).not.toMatch(/qualityCheck|qualityInline|qualityReport/i)
    expect(mocks.checkProxyQuality).not.toHaveBeenCalled()
    expect(mocks.testProxy).not.toHaveBeenCalled()
  })

  it('keeps proxy selection without individual, batch or automatic connection tests', async () => {
    const wrapper = mount(ProxySelector, {
      global: { stubs: { Icon: true } },
      props: { modelValue: null, proxies: [{ id: 1, name: 'Example', protocol: 'http', host: 'localhost', port: 8080 } as Proxy] },
    })
    await wrapper.get('.select-trigger').trigger('click')
    expect(wrapper.find('.test-btn, .batch-test-btn').exists()).toBe(false)
    await wrapper.findAll('.select-option')[1].trigger('click')
    expect(wrapper.emitted('update:modelValue')).toEqual([[1]])
    expect(mocks.testProxy).not.toHaveBeenCalled()
  })
})
