import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'
import PortalApiKeyTable from '../PortalApiKeyTable.vue'
import type { ApiKey } from '@/types'

const mobile = ref(false)
vi.mock('@vueuse/core', () => ({ useMediaQuery: () => mobile }))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  const { ref } = await import('vue')
  return { ...actual, useI18n: () => ({ locale: ref('zh-CN'), t: (key: string) => key }) }
})

function key(overrides: Partial<ApiKey> = {}): ApiKey {
  return {
    id: 3,
    user_id: 1,
    key: 'sk-test-key-value-1234',
    name: 'pro',
    group_id: 7,
    status: 'active',
    ip_whitelist: [],
    ip_blacklist: [],
    last_used_at: null,
    last_used_ip: null,
    quota: 0,
    quota_used: 0,
    expires_at: null,
    created_at: '2026-10-10T11:01:38Z',
    updated_at: '2026-10-10T11:01:38Z',
    current_concurrency: 1,
    rate_limit_5h: 0,
    rate_limit_1d: 0,
    rate_limit_7d: 0,
    usage_5h: 0,
    usage_1d: 0,
    usage_7d: 0,
    window_5h_start: null,
    window_1d_start: null,
    window_7d_start: null,
    reset_5h_at: null,
    reset_1d_at: null,
    reset_7d_at: null,
    routing_group_ids: [7, 8],
    group: { id: 7, name: 'ChatGPT-Pro', platform: 'openai', rate_multiplier: 1 } as ApiKey['group'],
    ...overrides,
  }
}

function render(apiKey = key(), props: Record<string, unknown> = {}) {
  return mount(PortalApiKeyTable, {
    props: {
      keys: [apiKey],
      groups: [],
      groupRates: {},
      usageStats: {},
      busyIds: new Set<number>(),
      selectedIds: [],
      ...props,
    },
    global: {
      stubs: {
        Icon: true,
        GroupBadge: { props: ['name'], template: '<span class="group-badge">{{ name }}</span>' },
      },
    },
  })
}

describe('PortalApiKeyTable groups and mobile cards', () => {
  beforeEach(() => { mobile.value = false })

  it.each([true, false])('shows remaining groups separately from editing on mobile=%s', async isMobile => {
    mobile.value = isMobile
    const wrapper = render(key({ routing_group_ids: [], group_ids: [7, 8, 9], route_mode: 'smart', route_group_count: 3 }), {
      groups: [{ id: 8, name: 'Gemini', rate_multiplier: 2 }], groupRates: { 8: 0.5 },
    })
    await wrapper.get('.portal-api-routing').trigger('click')
    expect(wrapper.get('ol').text()).toContain('Gemini')
    expect(wrapper.get('ol').text()).toContain('0.5×')
    expect(wrapper.get('ol').text()).toContain('#9')
    expect(wrapper.emitted('edit')).toBeUndefined()
    wrapper.unmount()
  })

  it('shows independent concurrency, queue length and quota warning progress', () => {
    const wrapper = render(key({ concurrency_limit: 2, quota: 10, quota_used: 8 }), {
      queueCounts: { 3: { id: 3, current_concurrency: 2, current_waiting: 4 } },
    })
    expect(wrapper.get('.portal-api-concurrency').text()).toBe('2 / 2')
    expect(wrapper.get('.portal-api-waiting').text()).toBe('排队 4')
    expect(wrapper.get('.key-limit').attributes('data-level')).toBe('warning')
    expect(wrapper.get('[role="progressbar"]').attributes('aria-valuenow')).toBe('80')
    wrapper.unmount()
  })

  it('distinguishes measured zero concurrency from unavailable metrics', () => {
    const available = render(key({ current_concurrency: 0, current_concurrency_status: 'available' }))
    expect(available.get('.portal-api-concurrency').text()).toBe('0')
    available.unmount()
    const unavailable = render(key({ current_concurrency: 0, current_concurrency_status: 'unavailable' }))
    expect(unavailable.get('.portal-api-concurrency').text()).toBe('暂不可用')
    unavailable.unmount()
    const legacy = render(key({ current_concurrency: 0 }))
    expect(legacy.get('.portal-api-concurrency').text()).toBe('暂不可用')
    legacy.unmount()
  })

  it('opens the editor when the group is clicked on desktop', async () => {
    const apiKey = key()
    const wrapper = render(apiKey)
    expect(wrapper.find('table').exists()).toBe(true)
    expect(wrapper.find('[data-test="api-key-card"]').exists()).toBe(false)
    expect(wrapper.get('.portal-api-routing').text()).toBe('智能路由 · 2')
    await wrapper.get('[data-test="edit-group"]').trigger('click')
    expect(wrapper.emitted('edit')?.[0]).toEqual([apiKey])
    wrapper.unmount()
  })

  it('renders a mobile card with every action and a clickable group', async () => {
    mobile.value = true
    const apiKey = key()
    const wrapper = render(apiKey)
    expect(wrapper.find('table').exists()).toBe(false)
    const card = wrapper.get('[data-test="api-key-card"]')
    expect(card.get('.portal-api-card-name').text()).toBe('pro')
    expect(card.get('.group-badge').text()).toBe('ChatGPT-Pro')
    for (const label of ['使用密钥', '导入到 CCS', '禁用', '编辑', '删除']) {
      expect(card.text()).toContain(label)
    }
    await card.get('[data-test="edit-group"]').trigger('click')
    expect(wrapper.emitted('edit')?.[0]).toEqual([apiKey])
    wrapper.unmount()
  })

  it('keeps low-frequency dates behind an explicit mobile disclosure', async () => {
    mobile.value = true
    const wrapper = render(key())
    const summary = wrapper.get('[data-test="key-secondary-details"]')
    expect(summary.element.parentElement?.open).toBe(false)
    expect(summary.text()).toContain('更多密钥信息')
    expect(wrapper.get('[data-test="api-key-card"]').text()).toContain('今日')
    await summary.trigger('click')
    expect(summary.element.parentElement?.open).toBe(true)
    expect(wrapper.get('[data-test="api-key-card"]').text()).toContain('最近使用')
    wrapper.unmount()
  })

  it('disables the group button while the key is busy and hides CCS import when requested', () => {
    mobile.value = true
    const wrapper = render(key(), { hideCcs: true, busyIds: new Set([3]) })
    expect(wrapper.find('[data-test="import-ccs"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="edit-group"]').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('applies desktop column visibility and exposes the active server sort', async () => {
    const wrapper = render(key(), { hiddenColumns: ['usage', 'concurrency'], sortBy: 'group', sortOrder: 'asc' })
    expect(wrapper.find('.portal-api-concurrency').exists()).toBe(false)
    expect(wrapper.get('th[aria-sort="ascending"]').text()).toBe('分组与路由')
    await wrapper.get('[data-test="sort-key-name"]').trigger('click')
    expect(wrapper.emitted('sort')).toEqual([['name']])
    wrapper.unmount()
  })

  it.each([false, true])('keeps Magpie on both layouts and emits only the ID (mobile=%s)', async (isMobile) => {
    mobile.value = isMobile
    const wrapper = render(key(), { hiddenColumns: ['concurrency'] })
    await wrapper.get('[data-test="magpie-key"]').trigger('click')
    expect(wrapper.emitted('magpie')).toEqual([[3]])
    expect(wrapper.find('.portal-api-concurrency').exists()).toBe(isMobile)
    wrapper.unmount()
  })
})
