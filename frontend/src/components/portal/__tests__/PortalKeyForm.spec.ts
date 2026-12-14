import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PortalKeyForm from '../PortalKeyForm.vue'
import { UiSelect, UiSwitch } from '@/ui'

const { update, create, getIpWhitelistAssist } = vi.hoisted(() => ({
  update: vi.fn(),
  create: vi.fn(),
  getIpWhitelistAssist: vi.fn().mockResolvedValue({ current_ip: '192.0.2.1', recent_ips: [] }),
}))
vi.mock('@/api/keys', () => ({ keysAPI: { update, create } }))
vi.mock('@/api/user', () => ({ getIpWhitelistAssist }))
vi.mock('@/api/channelMonitorV2', () => ({ getMatrix: vi.fn().mockResolvedValue({ items: [], coverage: { data_through: '', bucket_seconds: 60 } }) }))
vi.mock('@/stores/onboarding', () => ({
  useOnboardingStore: () => ({ isCurrentStep: () => false, nextStep: vi.fn() }),
}))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  const { ref } = await import('vue')
  return { ...actual, useI18n: () => ({ locale: ref('en-US'), t: (key: string) => key }) }
})
const groups = [
  { id: 3, name: 'Standard group', description: 'Reliable coding', platform: 'openai', status: 'active', rate_multiplier: 2 },
  { id: 7, name: 'Smart route group', description: 'Large context', platform: 'anthropic', status: 'active', rate_multiplier: 3 },
  { id: 9, name: 'Gemini group', platform: 'gemini', status: 'active', rate_multiplier: 1 },
  { id: 11, name: 'Inactive group', platform: 'openai', status: 'inactive', rate_multiplier: 1 },
] as any
const editing = { id: 42, name: 'Production key', group_id: 3, quota: 18, expires_at: '2030-03-04T12:30:00.000Z', rate_limit_5h: 4, rate_limit_1d: 5, rate_limit_7d: 6, ip_whitelist: ['192.0.2.1', '198.51.100.0/24'], ip_blacklist: ['203.0.113.7'], routing_group_ids: [] } as any
const render = (props: Record<string, unknown> = {}) => mount(PortalKeyForm, {
  props: { open: true, groups, editing: null, ...props } as any,
  global: { stubs: { Teleport: true } },
})
describe('PortalKeyForm', () => {
  it('persists an explicitly changed Anthropic cache TTL while retaining inherited settings by default', async () => {
    const wrapper = render({ editing: { ...editing, anthropic_cache_ttl_mode: '1h' } })
    const cacheSelect = wrapper.findComponent(UiSelect)
    expect(cacheSelect.props('modelValue')).toBe('1h')
    cacheSelect.vm.$emit('update:modelValue', 'off')
    await flushPromises()
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(update).toHaveBeenCalledWith(42, expect.objectContaining({ anthropic_cache_ttl_mode: 'off' }))
    wrapper.unmount()
  })
  it('edits an independent concurrency limit and rejects negative values', async () => {
    const wrapper = render({ editing: { ...editing, concurrency_limit: 4 } })
    const input = wrapper.get('[data-test="key-concurrency"]')
    expect((input.element as HTMLInputElement).value).toBe('4')
    await input.setValue(-1)
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(update).not.toHaveBeenCalled()
    await input.setValue(2)
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(update).toHaveBeenCalledWith(42, expect.objectContaining({ concurrency_limit: 2 }))
    wrapper.unmount()
  })
  beforeEach(() => { vi.clearAllMocks(); create.mockResolvedValue({ id: 43 }); update.mockResolvedValue({ id: 42 }) })
  it('loads the IP assistant when IP restrictions are enabled and fills the allowlist', async () => {
    const wrapper = render()
    await flushPromises()
    expect(getIpWhitelistAssist).not.toHaveBeenCalled()

    const ipSwitch = wrapper.findAllComponents(UiSwitch)
      .find(control => control.props('label') === 'Configure IP allowlist / blocklist')!
    ipSwitch.vm.$emit('update:modelValue', true)
    await flushPromises()
    expect(getIpWhitelistAssist).toHaveBeenCalledTimes(1)

    const addIp = wrapper.findAll('button').find(button => button.text() === '+ Add current IP')!
    await addIp.trigger('click')
    expect(wrapper.get('textarea').element.value).toBe('192.0.2.1')
    wrapper.unmount()
  })
  it.each([null, editing])('shows multiline group notes in cards and the selected summary when editing=%s', async (key) => {
    const description = 'Supports long context\nUse the compatible endpoint'
    const wrapper = render({ groups: [{ ...groups[0], description }, groups[1]], editing: key })
    expect(wrapper.get('[data-group-id="3"] .key-description').element.textContent).toContain(description)
    if (!key) await wrapper.get('[data-group-id="3"]').trigger('click')
    expect(wrapper.get('.key-selected-summary small').element.textContent).toContain(description)
    await wrapper.get('[aria-label="Search groups"]').setValue('compatible endpoint')
    expect(wrapper.findAll('.key-group-card').map(card => card.attributes('data-group-id'))).toEqual(['3'])
    wrapper.unmount()
  })
  it('uses searchable group cards, description search and provider filters with user-specific rates', async () => {
    const wrapper = render({ groupRates: { 3: 0.8 } })
    expect(wrapper.get('[data-group-id="3"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-group-id="3"]').text()).toContain('0.8×')
    expect(wrapper.get('[data-group-id="3"]').text()).toContain('Your rate')
    expect(wrapper.findComponent(UiSelect).exists()).toBe(true)
    expect(wrapper.find('.key-routing input[type="checkbox"]').exists()).toBe(false)
    await wrapper.get('[aria-label="Search groups"]').setValue('large context')
    expect(wrapper.findAll('.key-group-card')).toHaveLength(1)
    expect(wrapper.get('.key-group-card').text()).toContain('Smart route group')
    await wrapper.get('[aria-label="Search groups"]').setValue('')
    await wrapper.findAll('.key-providers button').find(button => button.text().includes('OpenAI'))!.trigger('click')
    expect(wrapper.findAll('.key-group-card').map(card => card.attributes('data-group-id'))).toEqual(['3', '11'])
    await wrapper.get('[data-group-id="3"]').trigger('click')
    expect(wrapper.get('.key-selected-summary').text()).toContain('0.8×')
    expect(wrapper.get('.key-common-fields').text()).toContain('Quota (USD)')
    expect(wrapper.get('.key-advanced').attributes('open')).toBeUndefined()
    wrapper.unmount()
  })
  it('preserves selected group, expiry, IP restrictions and limits without unsolicited resets', async () => {
    const wrapper = render({ editing })
    expect((wrapper.get('input[type="datetime-local"]').element as HTMLInputElement).value).toMatch(/^2030-03-04T/)
    expect((wrapper.findAll('textarea')[0].element as HTMLTextAreaElement).value).toBe('192.0.2.1\n198.51.100.0/24')
    await wrapper.get('input[type="datetime-local"]').setValue('')
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(update).toHaveBeenCalledWith(42, { name: 'Production key', group_id: 3, quota: 18, expires_at: '', ip_whitelist: ['192.0.2.1', '198.51.100.0/24'], ip_blacklist: ['203.0.113.7'], routing_group_ids: [], concurrency_limit: 0, rate_limit_5h: 4, rate_limit_1d: 5, rate_limit_7d: 6 })
    expect(wrapper.emitted('saved')).toHaveLength(1)
    wrapper.unmount()
  })
  it('keeps stale routing candidates visible, rejects saving them, then allows removal and replacement', async () => {
    const wrapper = render({ editing: { ...editing, routing_group_ids: [11, 7] } })
    expect(wrapper.get('.routing-order').text()).toContain('Inactive group')
    expect(wrapper.get('.routing-order').text()).toContain('Unavailable')
    expect(wrapper.findAll('.key-group-card').map(card => card.attributes('data-group-id'))).toEqual(['3', '7', '9'])
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('remove unavailable ones')
    expect(update).not.toHaveBeenCalled()
    await wrapper.get('[aria-label="Remove group 1"]').trigger('click')
    await wrapper.get('[aria-label="Remove group 1"]').trigger('click')
    await wrapper.get('form').trigger('submit')
    expect(update).not.toHaveBeenCalled()
    await wrapper.get('[data-group-id="7"]').trigger('click')
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(update).toHaveBeenCalledWith(42, expect.objectContaining({ group_id: 7, routing_group_ids: [] }))
    wrapper.unmount()
  })
  it('initializes routes from the fixed group, preserves order and explicitly switches back to fixed mode', async () => {
    const wrapper = render({ editing })
    await wrapper.findAll('.key-mode button')[1].trigger('click')
    expect(wrapper.get('.routing-order').text()).toContain('Standard group')
    await wrapper.get('[data-group-id="7"]').trigger('click')
    await wrapper.get('[aria-label="Move group 1 down"]').trigger('click')
    expect(wrapper.findAll('.routing-order li')[0].text()).toContain('Smart route group')
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(update).toHaveBeenLastCalledWith(42, expect.objectContaining({ group_id: 7, routing_group_ids: [7, 3] }))
    await wrapper.findAll('.key-mode button')[0].trigger('click')
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(update).toHaveBeenLastCalledWith(42, expect.objectContaining({ group_id: 7, routing_group_ids: [] }))
    wrapper.unmount()
  })
  it('sends reset flags only when opted in and clears them when reopening', async () => {
    const wrapper = render({ editing })
    const resetInputs = wrapper.findAll('.key-resets input')
    expect((resetInputs[0].element as HTMLInputElement).checked).toBe(false)
    await resetInputs[0].setValue(true); await resetInputs[1].setValue(true)
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(update).toHaveBeenCalledWith(42, expect.objectContaining({ reset_quota: true, reset_rate_limit_usage: true }))
    await wrapper.setProps({ open: false }); await wrapper.setProps({ open: true })
    const reopenedResetInputs = wrapper.findAll('.key-resets input')
    expect((reopenedResetInputs[0].element as HTMLInputElement).checked).toBe(false)
    expect((reopenedResetInputs[1].element as HTMLInputElement).checked).toBe(false)
    wrapper.unmount()
  })
  it('expands an ordered receipt and displays the effective rate for each group', async () => {
    const wrapper = render({
      editing: { ...editing, group_ids: [7, 3, 9], route_mode: 'smart', route_group_count: 3 },
      groupRates: { 7: 0.8 },
    })
    expect(wrapper.findAll('.routing-order li')).toHaveLength(1)
    expect(wrapper.get('.routing-order').text()).toContain('0.8×')
    await wrapper.get('.key-routing [aria-expanded=false]').trigger('click')
    expect(wrapper.findAll('.routing-order li')).toHaveLength(3)
    await wrapper.get('[aria-label="Move group 3 up"]').trigger('click')
    await wrapper.get('form').trigger('submit')
    expect(update).toHaveBeenCalledWith(42, expect.objectContaining({ group_id: 7, routing_group_ids: [7, 9, 3] }))
    wrapper.unmount()
  })
  it('allows more than ten distinct active groups across platforms', async () => {
    const manyGroups = Array.from({ length: 11 }, (_, index) => ({
      ...groups[0], id: index + 1, name: `Group ${index + 1}`,
      platform: ['gemini', 'antigravity', 'composite'][index] ?? 'openai',
    }))
    const wrapper = render({ groups: manyGroups })
    await wrapper.get('[data-test="key-name"]').setValue('Smart')
    await wrapper.findAll('.key-mode button')[1].trigger('click')
    for (let id = 1; id <= 11; id++) await wrapper.get(`[data-group-id="${id}"]`).trigger('click')
    expect(wrapper.findAll('.routing-order li')).toHaveLength(11)
    expect(wrapper.get('[data-group-id="1"]').attributes('disabled')).toBeDefined()
    await wrapper.get('form').trigger('submit')
    expect(create.mock.calls[0][8]).toEqual(manyGroups.map(group => group.id))
    wrapper.unmount()
  })
  it('creates through the existing API contract and prevents duplicate saves', async () => {
    let resolveCreate!: (key: any) => void
    create.mockReturnValue(new Promise(resolve => { resolveCreate = resolve }))
    const wrapper = render({ selectedGroup: 3 })
    await wrapper.get('[data-test="key-name"]').setValue('New key')
    await wrapper.get('[data-test="key-days"]').setValue('30')
    await wrapper.get('[data-test="key-quota"]').setValue('12')
    await wrapper.get('input[type="password"]').setValue('my_private_key_123')
    await wrapper.get('form').trigger('submit'); await wrapper.get('form').trigger('submit')
    expect(create).toHaveBeenCalledTimes(1)
    expect(create).toHaveBeenCalledWith('New key', 3, 'my_private_key_123', [], [], 12, 30, { rate_limit_5h: 0, rate_limit_1d: 0, rate_limit_7d: 0 }, [], 0, 'inherit', undefined)
    resolveCreate({ id: 43 }); await flushPromises()
    expect(wrapper.emitted('saved')).toHaveLength(1)
    wrapper.unmount()
  })
  it('rejects custom keys that violate the backend format', async () => {
    const wrapper = render({ selectedGroup: 3 })
    await wrapper.get('[data-test="key-name"]').setValue('New key')
    await wrapper.get('input[type="password"]').setValue('short')
    await wrapper.get('form').trigger('submit')
    expect(create).not.toHaveBeenCalled()
    expect(wrapper.get('[role="alert"]').text()).toContain('at least 16')
    wrapper.unmount()
  })
})
