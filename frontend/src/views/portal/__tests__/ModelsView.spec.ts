import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import ModelsView from '../ModelsView.vue'
import UiSelect from '@/ui/UiSelect.vue'
import ModelCostCalculator from '@/components/portal/ModelCostCalculator.vue'

const { api, appStore, auth, route } = await vi.hoisted(async () => ({
  auth: (await import('vue')).reactive({
    isAuthenticated: false, user: null as { id: number } | null, token: null as string | null
  }),
  api: { get: vi.fn() },
  appStore: {
    publicSettingsLoaded: true,
    cachedPublicSettings: { model_plaza_enabled: true },
    fetchPublicSettings: vi.fn(),
  },
  route: { query: {} as { model?: string } },
}))

vi.mock('@/api/modelPlaza', () => ({ getModelPlaza: api.get }))
vi.mock('@/stores', () => ({
  useAppStore: () => appStore,
  useAuthStore: () => auth,
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => appStore }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('vue-router', async () => ({
  ...await vi.importActual<typeof import('vue-router')>('vue-router'),
  useRoute: () => route,
  useRouter: () => ({}),
}))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ locale: { value: 'en-US' }, t: (key: string) => key }),
}))

enableAutoUnmount(afterEach)

function signIn(id: number | null) {
  auth.user = id == null ? null : { id }
  auth.isAuthenticated = id != null
  auth.token = id == null ? null : `session-${id}`
  if (auth.token) {
    localStorage.setItem('auth_token', auth.token)
    localStorage.setItem('auth_user', JSON.stringify(auth.user))
  } else {
    localStorage.removeItem('auth_token')
    localStorage.removeItem('auth_user')
  }
}

function renderPage() {
  return mount(ModelsView, { global: { stubs: { RouterLink: RouterLinkStub, Icon: true, PortalDialog: true } } })
}

describe('ModelsView', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    signIn(null)
  })

  beforeEach(() => {
    vi.clearAllMocks()
    signIn(null)
    route.query = { model: 'vision' }
    api.get.mockResolvedValue({
      description: '',
      groups: [
        {
          id: 1,
          name: 'General',
          description: '',
          platform: 'openai',
          subscription_type: 'standard',
          rate_multiplier: 1,
          peak_rate_enabled: false,
          peak_start: '',
          peak_end: '',
          peak_rate_multiplier: 1,
          is_exclusive: false,
          image_rate_independent: false,
          image_rate_multiplier: 1,
          video_rate_independent: false,
          video_rate_multiplier: 1,
          long_context_pricing_enabled: true,
          models: [{ name: 'chat-main', platform: 'openai', pricing: null, official_pricing: null }],
        },
        {
          id: 2,
          name: 'Vision models',
          description: '',
          platform: 'openai',
          subscription_type: 'standard',
          rate_multiplier: 1,
          peak_rate_enabled: false,
          peak_start: '',
          peak_end: '',
          peak_rate_multiplier: 1,
          is_exclusive: false,
          image_rate_independent: false,
          image_rate_multiplier: 1,
          video_rate_independent: false,
          video_rate_multiplier: 1,
          long_context_pricing_enabled: true,
          models: [{ name: 'vision-pro', platform: 'openai', pricing: null, official_pricing: null }],
        },
      ],
    })
  })

  it('filters the catalogue using the model from a bookmarked URL', async () => {
    const wrapper = renderPage()
    await flushPromises()

    const catalogue = wrapper.get('.plaza-workbench')
    expect(catalogue.text()).toContain('vision-pro')
    expect(catalogue.text()).toContain('Vision models')
    expect(catalogue.text()).not.toContain('chat-main')
  })

  it('reuses the current account for one minute and restores filters after expiry', async () => {
    signIn(41)
    route.query = {}
    const now = vi.spyOn(Date, 'now').mockReturnValue(1000)
    const first = renderPage()
    await flushPromises()
    await first.get('input[type=search]').setValue('CHAT')
    first.findAllComponents(UiSelect)[1].vm.$emit('update:modelValue', 1)
    await flushPromises()
    first.unmount()

    const second = renderPage()
    await flushPromises()
    expect(api.get).toHaveBeenCalledTimes(1)
    expect((second.get('input[type=search]').element as HTMLInputElement).value).toBe('CHAT')
    expect(second.findAllComponents(UiSelect)[1].props('modelValue')).toBe(1)
    expect(second.text()).not.toContain('vision-pro')
    second.unmount()

    now.mockReturnValue(61_001)
    const expired = renderPage()
    await flushPromises()
    expect(api.get).toHaveBeenCalledTimes(2)
    expect((expired.get('input[type=search]').element as HTMLInputElement).value).toBe('CHAT')
    expired.unmount()

    route.query = { model: 'vision' }
    const bookmark = renderPage()
    await flushPromises()
    expect(bookmark.text()).toContain('vision-pro')
    expect(bookmark.findAllComponents(UiSelect)[1].props('modelValue')).toBeNull()
  })

  it('ignores a previous account response and clears prices on logout', async () => {
    signIn(42)
    let finish!: (value: unknown) => void
    api.get.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const wrapper = renderPage()
    await flushPromises()
    signIn(43)
    await flushPromises()
    expect(api.get.mock.calls[0][0].signal.aborted).toBe(true)
    finish({ description: 'private pricing', groups: [] })
    await flushPromises()
    expect(wrapper.text()).not.toContain('private pricing')
    expect(wrapper.text()).toContain('vision-pro')
    api.get.mockResolvedValueOnce({ description: '', groups: [] })
    signIn(null)
    await flushPromises()
    expect(api.get).toHaveBeenCalledTimes(3)
    expect(wrapper.text()).not.toContain('vision-pro')
  })

  it('does not reuse saved prices when the browser account changes in another tab', async () => {
    signIn(44)
    const first = renderPage()
    await flushPromises()
    first.unmount()
    localStorage.setItem('auth_user', JSON.stringify({ id: 45 }))
    const second = renderPage()
    await flushPromises()
    expect(second.find('[role="alert"]').exists()).toBe(true)
    expect(second.text()).not.toContain('vision-pro')
  })

  it('shows group-specific prices and compares the selected offer', async () => {
    signIn(46)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 0, 1000, 600))
    const model = {
      name: 'vision-pro', platform: 'openai',
      pricing: { billing_mode: 'token', input_price: 0.000002, output_price: 0.000005, cache_read_price: 0 },
    }
    api.get.mockResolvedValueOnce({ description: '', groups: [
      { id: 1, name: 'General', platform: 'openai', rate_multiplier: 1, models: [model] },
      { id: 2, name: 'Special', platform: 'openai', rate_multiplier: 2, user_rate_multiplier: 0.5, models: [model] },
    ] })
    const wrapper = renderPage()
    await flushPromises()
    expect(wrapper.get('td.column-groups').text()).toContain('2 groups')
    expect(wrapper.get('td.column-input').text()).toContain('$1.00–$2.00')
    const offers = wrapper.findAll('button.offer-row')
    expect(offers).toHaveLength(2)
    await offers[1].trigger('click')
    expect(offers[1].attributes('aria-pressed')).toBe('true')
    expect(wrapper.findAll('.price-section dd').map(item => item.text())).toEqual(['$1.00', '$2.50', '$0.00'])
    await wrapper.get('.detail-actions button[aria-pressed]').trigger('click')
    const calculator = wrapper.getComponent(ModelCostCalculator)
    expect(calculator.props('comparedKeys')).toEqual(['2::openai::vision-pro'])
    expect(calculator.props('open')).toBe(true)
  })

  it('opens the narrow layout as a dialog and returns focus on cancel', async () => {
    signIn(47)
    const show = vi.fn()
    const close = vi.fn()
    // jsdom exposes the dialog element without its native modal methods.
    const prototype = HTMLDialogElement.prototype
    const original = { showModal: prototype.showModal, close: prototype.close }
    Object.assign(prototype, { showModal: show, close })
    const host = document.createElement('div')
    document.body.appendChild(host)
    try {
      const wrapper = mount(ModelsView, { attachTo: host, global: { stubs: {
        RouterLink: RouterLinkStub, Icon: true, PortalDialog: true,
      } } })
      await flushPromises()
      const opener = wrapper.get('button.model-button')
      await opener.trigger('click')
      expect(show).toHaveBeenCalledOnce()
      const dialog = document.querySelector('dialog.mobile-detail')!
      expect(dialog.textContent).toContain('vision-pro')
      dialog.setAttribute('open', '')
      dialog.dispatchEvent(new Event('cancel', { cancelable: true }))
      await flushPromises()
      expect(close).toHaveBeenCalledOnce()
      expect(document.activeElement).toBe(opener.element)
    } finally {
      Object.assign(prototype, original)
      host.remove()
    }
  })
})
