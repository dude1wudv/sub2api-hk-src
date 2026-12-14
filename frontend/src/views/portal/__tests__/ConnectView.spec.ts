import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import ConnectView from '../ConnectView.vue'

const mocks = vi.hoisted(() => ({
  route: { params: { client: 'magpie' }, query: {} as Record<string, string> },
  list: vi.fn(),
  getById: vi.fn(),
  copy: vi.fn(),
  openMagpie: vi.fn(),
}))

vi.mock('vue-router', async importOriginal => ({
  ...await importOriginal<typeof import('vue-router')>(),
  useRoute: () => mocks.route,
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale: { value: 'en' } }) }))
vi.mock('@/api', () => ({ keysAPI: { list: mocks.list, getById: mocks.getById } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ siteName: 'HK' }) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: mocks.copy }) }))
vi.mock('@/utils/magpieImport', async importOriginal => ({
  ...await importOriginal<typeof import('@/utils/magpieImport')>(),
  openMagpie: mocks.openMagpie,
}))

function render() {
  return mount(ConnectView, { global: { stubs: { RouterLink: RouterLinkStub, Select: true, Icon: true } } })
}

describe('client connection workspace', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mocks.route.params.client = 'magpie'
    mocks.route.query = {}
    mocks.list.mockResolvedValue({ items: [] })
  })

  it('offers another attempt after a foreground timeout and cancels it on blur', async () => {
    mocks.list.mockResolvedValue({ items: [{ id: 3, key: 'fixture-only', status: 'active', name: 'demo', group: { platform: 'openai' } }] })
    vi.useFakeTimers()
    const wrapper = render()
    try {
      await flushPromises()
      const launch = wrapper.findAll('button').find(button => button.text() === 'Add to Magpie')!
      await launch.trigger('click')
      expect(mocks.openMagpie).toHaveBeenCalledOnce()
      expect(wrapper.text()).not.toContain('to retry')
      await vi.advanceTimersByTimeAsync(3000)
      expect(wrapper.text()).toContain('to retry')
      const manual = wrapper.findAll('a').find(link => link.text() === 'Configure manually')!
      expect(manual.attributes('href')).not.toContain('fixture-only')
      await launch.trigger('click')
      expect(mocks.openMagpie).toHaveBeenCalledTimes(2)
      window.dispatchEvent(new Event('blur'))
      await vi.advanceTimersByTimeAsync(3000)
      expect(wrapper.text()).not.toContain('to retry')
    } finally {
      wrapper.unmount()
      vi.useRealTimers()
    }
  })

  it('keeps sealed key import and quota plugin actions in separate sections', async () => {
    mocks.route.query = { keyId: '42' }
    mocks.getById.mockResolvedValue({ id: 42, name: 'personal', status: 'active', has_sealed_secret: true, group: { platform: 'openai' } })
    const wrapper = render()
    try {
      await flushPromises()
      expect(mocks.list).toHaveBeenCalledWith(1, 100, { status: 'active', key_scope: 'self' })
      expect(mocks.getById).toHaveBeenCalledWith(42)
      const importSection = wrapper.get('[aria-labelledby="magpie-connect-title"]')
      const unlock = importSection.findAllComponents(RouterLinkStub).find(link => link.text() === 'Unlock key to import')
      expect(unlock?.props('to')).toEqual({ path: '/keys', query: { revealKey: 42 } })
      expect(importSection.find('[download]').exists()).toBe(false)

      const quota = wrapper.get('[aria-labelledby="magpie-quota-title"]')
      expect(quota.get('a[download]').attributes('href')).toBe('/assets/magpie-sub2api-hk.mjs')
      await quota.get('button').trigger('click')
      expect(mocks.copy).toHaveBeenCalledWith(expect.stringContaining('magpie quota sub2api-hk'), 'Copied')
    } finally {
      wrapper.unmount()
    }
  })

  it('copies the Codex example and links directly to its quickstart configuration', async () => {
    mocks.route.params.client = 'codex'
    const wrapper = render()
    try {
      expect(wrapper.get('nav [aria-current="page"]').text()).toBe('Codex')
      const setup = wrapper.findAllComponents(RouterLinkStub).find(link => link.text() === 'Open API key setup')
      expect(setup?.props('to')).toEqual({ path: '/keys', query: { quickstart: '1', client: 'codex' } })
      await wrapper.get('section button').trigger('click')
      expect(mocks.copy).toHaveBeenCalledWith(expect.stringContaining('wire_api = "responses"'), 'Copied')
      expect(mocks.list).not.toHaveBeenCalled()
    } finally {
      wrapper.unmount()
    }
  })
})
