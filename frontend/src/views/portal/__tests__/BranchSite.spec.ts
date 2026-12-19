import { afterAll, afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import type { Component } from 'vue'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import { applyHkWorkspaceRoutes } from '@/hk/workspaceRoutes'
import { isBranchShopLink, isBranchSite } from '@/hk/branchSite'
import { adminNavigation, visibleAdminNavigation } from '@/utils/adminNavigation'
import { UiTabs } from '@/ui'
import OrdersView from '../OrdersView.vue'
import PurchaseView from '../PurchaseView.vue'
import BillingView from '../BillingView.vue'
import SubscriptionsView from '../SubscriptionsView.vue'

const mocks = vi.hoisted(() => {
  vi.stubEnv('VITE_BRANCH_SITE', 'true')
  return {
    get: vi.fn(), checkout: vi.fn(), subscriptions: vi.fn(), progress: vi.fn(),
    refreshUser: vi.fn(), redeem: vi.fn(),
  }
})

vi.mock('@/api/client', () => ({ apiClient: { get: mocks.get } }))
vi.mock('@/api/redeem', () => ({ redeemAPI: { redeem: mocks.redeem } }))
vi.mock('@/api/payment', () => ({ paymentAPI: { getCheckoutInfo: mocks.checkout } }))
vi.mock('@/api/subscriptions', () => ({ default: {
  getMySubscriptions: mocks.subscriptions, getSubscriptionsProgress: mocks.progress,
  getSubscriptionSummary: async () => ({ active_count: 0, subscriptions: [] }),
} }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ cachedPublicSettings: { subscription_enabled: true } }) }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: { balance: 10 }, refreshUser: mocks.refreshUser }) }))
vi.mock('@/stores/subscriptions', () => ({ useSubscriptionStore: () => ({ fetchActiveSubscriptions: vi.fn() }) }))
vi.mock('@/composables/useRoutePrefetch', () => ({}))

const record = {
  source_id: 'original-1', occurred_at: '2026-01-01T00:00:00Z', amount: '-0.000000000000001234',
  kind: 'billing', label: 'Example', status: 'settled', currency: 'USD', tokens: 0,
}
const response = (page = 1, items = [record]) => ({
  data: { items, page, page_size: 20, pages: items.length ? 2 : 0, total: items.length ? 21 : 0 },
})
const paths = ['/purchase', '/redeem', '/orders', '/subscriptions', '/payment/stripe', '/auth/wechat/payment/callback']
function makeRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: applyHkWorkspaceRoutes(paths.map(path => ({ path, component: { template: '<div />' } }))),
  })
}

enableAutoUnmount(afterEach)
afterAll(() => vi.unstubAllEnvs())
beforeEach(() => {
  vi.resetAllMocks()
  mocks.get.mockResolvedValue(response())
  mocks.subscriptions.mockResolvedValue([])
  mocks.progress.mockResolvedValue([])
})
async function render(path: string, view: Component = OrdersView) {
  const router = makeRouter()
  await router.push(path)
  const wrapper = mount(view, {
    global: {
      plugins: [createI18n({ legacy: false, locale: 'zh' }), router],
      stubs: { PortalRedeemHistory: true, RouterLink: RouterLinkStub },
    },
  })
  await flushPromises()
  return { wrapper, router }
}

describe('independent branch site', () => {
  it('omits charity from both admin menus and keeps group and redemption management', () => {
    expect(adminNavigation.flatMap(group => group.items.map(item => item.path))).not.toContain('/admin/charity')
    for (const simple of [false, true]) {
      const menu = visibleAdminNavigation(simple, () => true)
      const paths = menu.flatMap(group => group.items.map(item => item.path))
      expect(paths).not.toContain('/admin/charity')
      expect(paths).toContain('/admin/groups')
      expect(paths.includes('/admin/redeem')).toBe(!simple)
    }
  })

  it('takes legacy payment URLs to redemption and strips payment parameters', async () => {
    expect(isBranchSite).toBe(true)
    const router = makeRouter()
    await router.push('/redeem')
    expect(router.currentRoute.value.fullPath).toBe('/redeem')
    expect(router.currentRoute.value.redirectedFrom).toBeUndefined()
    for (const path of ['/purchase', '/payment/stripe', '/auth/wechat/payment/callback']) {
      await router.push('/orders')
      await router.push(path + '?order=example#details')
      expect(router.currentRoute.value.fullPath).toBe('/redeem')
    }
    const item = { id: '1', label: 'Links', url: 'https://catfk.com/order', icon_svg: '', visibility: 'user' as const, sort_order: 1 }
    expect(isBranchShopLink(item)).toBe(true)
    expect(isBranchShopLink({ ...item, url: 'https://docs.example.org' })).toBe(false)
  })

  it('keeps the redemption form, billing and existing subscriptions without checkout', async () => {
    const { wrapper: purchase } = await render('/redeem', PurchaseView)
    expect(purchase.find('#portal-redeem-code').exists()).toBe(true)
    expect(purchase.text()).not.toMatch(/购买|发卡|步骤/)
    expect(purchase.html()).not.toContain('catfk')
    mocks.redeem.mockResolvedValue({ type: 'balance', value: 5 })
    await purchase.get('#portal-redeem-code').setValue('mock-example')
    await purchase.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.redeem).toHaveBeenCalledWith('mock-example')
    expect(mocks.refreshUser).toHaveBeenCalledOnce()
    const { wrapper: billing } = await render('/billing', BillingView)
    expect(billing.text()).not.toContain('购买')
    expect(billing.findAllComponents(RouterLinkStub).map(link => link.props('to'))).toEqual(['/redeem', '/orders', '/subscriptions'])
    const { wrapper: subscriptions } = await render('/subscriptions', SubscriptionsView)
    expect(subscriptions.text()).toContain('历史订阅')
    expect(subscriptions.text()).not.toMatch(/购买|续订/)
    expect(mocks.checkout).not.toHaveBeenCalled()
    expect(mocks.subscriptions).toHaveBeenCalledOnce()
    expect(mocks.progress).toHaveBeenCalledOnce()
  })

  it('loads only the selected source and category with exact amounts and bounded pagination', async () => {
    const { wrapper, router } = await render('/orders')
    expect(wrapper.html()).not.toContain('catfk')
    expect(wrapper.find('portal-redeem-history-stub').exists()).toBe(true)
    expect(mocks.get).not.toHaveBeenCalled()
    wrapper.getComponent(UiTabs).vm.$emit('update:modelValue', 'original')
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/orders?source=original')
    expect(wrapper.find('portal-redeem-history-stub').exists()).toBe(false)
    const expectRequest = (kind: string, page = 1) => expect(mocks.get).toHaveBeenLastCalledWith('/branch-history', {
      params: { kind, page, page_size: 20 }, signal: expect.any(AbortSignal),
    })
    await vi.dynamicImportSettled()
    expectRequest('billing')
    expect(wrapper.text()).toContain(record.amount + ' USD')
    expect(wrapper.text()).toContain('0 tokens')
    expect(wrapper.get('time').attributes('datetime')).toBe(record.occurred_at)
    expect(wrapper.get('footer button').attributes('disabled')).toBeDefined()
    mocks.get.mockResolvedValueOnce(response(2))
    await wrapper.get('footer button:last-child').trigger('click')
    await flushPromises()
    expectRequest('billing', 2)
    expect(wrapper.get('footer button:last-child').attributes('disabled')).toBeDefined()
    for (const [index, kind] of ['usage', 'redemption', 'order'].entries()) {
      await wrapper.findAll('[role="radio"]')[index + 1].trigger('click')
      await flushPromises()
      expectRequest(kind)
    }
    await router.push('/orders')
    expect(wrapper.find('portal-redeem-history-stub').exists()).toBe(true)
    expect(mocks.get).toHaveBeenCalledTimes(5)
  })

  it('ignores stale pages and distinguishes retry from an empty history', async () => {
    let complete!: (value: ReturnType<typeof response>) => void
    mocks.get.mockImplementationOnce(() => new Promise(resolve => { complete = resolve }))
    const { wrapper } = await render('/orders?source=original')
    await vi.dynamicImportSettled()
    expect(wrapper.text()).toContain('正在加载')
    mocks.get.mockRejectedValueOnce(new Error('unavailable'))
    await wrapper.findAll('[role="radio"]')[1].trigger('click')
    await flushPromises()
    expect(mocks.get.mock.calls[0][1].signal.aborted).toBe(true)
    complete(response())
    await flushPromises()
    expect(wrapper.text()).not.toContain(record.label)
    mocks.get.mockResolvedValueOnce(response(1, []))
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(mocks.get.mock.lastCall?.[1].params.kind).toBe('usage')
    expect(wrapper.text()).toContain('原站暂无此类记录')
    expect(wrapper.find('footer').exists()).toBe(false)
  })
})
