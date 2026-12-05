import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import BillingView from '../BillingView.vue'
import PortalRedeemHistory from '@/components/portal/PortalRedeemHistory.vue'

const auth = vi.hoisted(() => ({ user: { balance: 12.5 }, isSimpleMode: false, refreshUser: vi.fn() }))
const app = vi.hoisted(() => ({ cachedPublicSettings: { payment_enabled: true, subscription_enabled: true } }))
const getSubscriptionSummary = vi.hoisted(() => vi.fn())

vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/stores/app', () => ({ useAppStore: () => app }))
vi.mock('@/api/subscriptions', () => ({ default: { getSubscriptionSummary } }))

function render() {
  return mount(BillingView, {
    global: {
      plugins: [createI18n({ legacy: false, locale: 'en' })],
      stubs: { RouterLink: RouterLinkStub, PortalRedeemHistory: true }
    }
  })
}

function destinations(wrapper: ReturnType<typeof render>) {
  return wrapper.findAllComponents(RouterLinkStub).map(link => link.props('to'))
}

describe('billing overview', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    auth.isSimpleMode = false
    app.cachedPublicSettings.payment_enabled = true
    app.cachedPublicSettings.subscription_enabled = true
    auth.refreshUser.mockResolvedValue(auth.user)
    getSubscriptionSummary.mockResolvedValue({
      active_count: 1,
      subscriptions: [{ id: 8, group_name: 'Pro', expires_at: '2027-02-08T12:00:00Z' }]
    })
  })

  it('shows HK balance, active subscriptions, and links to the existing billing flows', async () => {
    const wrapper = render()
    await flushPromises()
    expect(auth.refreshUser).toHaveBeenCalledOnce()
    expect(wrapper.get('[data-test="billing-balance"]').text()).toBe('USD 12.50')
    expect(wrapper.get('[data-test="billing-active-subscriptions"]').text()).toBe('1')
    expect(wrapper.text()).toContain('Pro')
    expect(wrapper.getComponent(PortalRedeemHistory).props('compact')).toBe(true)
    expect(destinations(wrapper)).toEqual(['/purchase', '/redeem', '/orders', '/subscriptions'])
    const balance = wrapper.get('section[aria-labelledby="billing-balance-title"]')
    expect(balance.findAllComponents(RouterLinkStub).map(link => link.text())).toEqual([
      'Buy a code', 'Redeem a code', 'Orders & redemptions'
    ])
    const subscriptions = wrapper.get('section[aria-labelledby="billing-subscriptions-title"]')
    expect(subscriptions.getComponent(RouterLinkStub).text()).toBe('Subscription details')
    expect(subscriptions.get('li time').attributes('datetime')).toBe('2027-02-08T12:00:00Z')
    wrapper.unmount()
  })

  it('keeps subscription details available in simple mode and omits balance actions', async () => {
    auth.isSimpleMode = true
    const wrapper = render()
    await flushPromises()
    expect(destinations(wrapper)).toEqual(['/subscriptions'])
    expect(wrapper.find('nav').exists()).toBe(false)
    expect(wrapper.findComponent(PortalRedeemHistory).exists()).toBe(false)
    wrapper.unmount()
  })

  it('keeps the HK card shop and redemption history available when direct payment is disabled', async () => {
    app.cachedPublicSettings.payment_enabled = false
    app.cachedPublicSettings.subscription_enabled = false
    const wrapper = render()
    await flushPromises()
    expect(destinations(wrapper)).toEqual(['/purchase', '/redeem', '/orders'])
    expect(getSubscriptionSummary).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('keeps the balance and retries a failed subscription read independently', async () => {
    getSubscriptionSummary.mockRejectedValueOnce(new Error('unavailable'))
    const wrapper = render()
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('Could not load subscriptions.')
    expect(wrapper.get('[data-test="billing-balance"]').text()).toBe('USD 12.50')
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="billing-active-subscriptions"]').text()).toBe('1')
    expect(auth.refreshUser).toHaveBeenCalledOnce()
    wrapper.unmount()
  })
})
