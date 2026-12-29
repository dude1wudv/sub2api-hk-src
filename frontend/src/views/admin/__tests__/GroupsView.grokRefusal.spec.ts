import { defineComponent, h } from 'vue'
import { flushPromises, shallowMount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import GroupI18nField from '@/components/admin/group/GroupI18nField.vue'
import Select from '@/components/common/Select.vue'
import type { AdminGroup } from '@/types'
import GroupsView from '@/views/admin/hk/GroupsView.vue'

const { groups } = vi.hoisted(() => ({
  groups: {
    list: vi.fn(),
    getAll: vi.fn().mockResolvedValue([]),
    getModelAllowlistCandidates: vi.fn().mockResolvedValue([]),
    getUsageSummary: vi.fn().mockResolvedValue([]),
    getCapacitySummary: vi.fn().mockResolvedValue([]),
    getLiveCapability: vi.fn().mockResolvedValue({ supported: false }),
    create: vi.fn().mockResolvedValue({}),
    update: vi.fn().mockResolvedValue({})
  }
}))

vi.mock('@/api/admin', () => ({ adminAPI: { groups } }))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn() })
}))
vi.mock('@/stores/onboarding', () => ({
  useOnboardingStore: () => ({ isCurrentStep: () => false })
}))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key })
}))

const validatingField = defineComponent({
  setup(_, { expose }) {
    expose({ validate: () => true, resetValidation: () => undefined })
    return () => h('div')
  }
})

const mountView = (group?: Partial<AdminGroup>) => {
  groups.list.mockResolvedValue({ items: group ? [group] : [], total: group ? 1 : 0, pages: 1 })
  return shallowMount(GroupsView, {
    global: {
      plugins: [createPinia()],
      renderStubDefaultSlot: true,
      stubs: {
        TablePageLayout: { template: '<div><slot name="filters" /><slot name="table" /></div>' },
        DataTable: {
          props: ['data'],
          template: '<div v-if="data.length"><slot name="cell-actions" :row="data[0]" /></div>'
        },
        BaseDialog: {
          props: ['show'],
          template: '<div v-if="show"><slot /></div>'
        },
        GroupI18nField: false,
        ChatModelPoliciesEditor: validatingField,
        ReasoningEffortPolicyFields: validatingField,
        CodexManifestAccountsField: validatingField
      }
    }
  })
}

const priceKey = 'grok_moderation_refusal_price'

describe('GroupsView Grok moderation refusal charge', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
  })

  it('sets Gemini grounding pricing on create without showing Grok voice controls', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('[data-tour="groups-create-btn"]').trigger('click')
    await wrapper.getComponent(GroupI18nField).get('input').setValue('Grounding')
    wrapper.getComponent<typeof Select>('[data-tour="group-form-platform"]').vm.$emit('update:modelValue', 'gemini')
    await flushPromises()
    expect(wrapper.text()).toContain('admin.groups.geminiGroundingPricing.price')
    expect(wrapper.find('[data-testid^="create-audio-"]').exists()).toBe(false)
    await wrapper.get('[data-testid="create-search-price"]').setValue('1.25')
    await wrapper.get('#create-group-form').trigger('submit')
    await flushPromises()
    expect(groups.create.mock.calls[0][0].search_price_per_1k).toBe(1.25)
    wrapper.unmount()
  })

  it('clears the saved Gemini grounding price on edit', async () => {
    const wrapper = mountView({ id: 42, name: 'Grounding', platform: 'gemini', rate_multiplier: 1, status: 'active', model_pricing: [], search_price_per_1k: 1.25 })
    await flushPromises()
    await wrapper.findAll('button').find(button => button.text().includes('common.edit'))!.trigger('click')
    await flushPromises()
    const field = wrapper.get<HTMLInputElement>('[data-testid="edit-search-price"]')
    expect(field.element.value).toBe('1.25')
    expect(wrapper.find('[data-testid^="edit-audio-"]').exists()).toBe(false)
    await field.setValue('')
    await wrapper.get('#edit-group-form').trigger('submit')
    await flushPromises()
    expect(groups.update.mock.calls[0][1].search_price_per_1k).toBe(-1)
    wrapper.unmount()
  })

  it.each([
    ['grok', '', null],
    ['grok', '0', 0],
    ['composite', '0.025', 0.025],
    ['openai', undefined, undefined]
  ] as const)('serializes %s create price %s', async (platform, input, expected) => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('[data-tour="groups-create-btn"]').trigger('click')
    await wrapper.getComponent(GroupI18nField).get('input').setValue('Refusal price test')
    const platformSelect = wrapper.getComponent<typeof Select>('[data-tour="group-form-platform"]')
    platformSelect.vm.$emit('update:modelValue', platform)
    await flushPromises()

    const field = wrapper.find('#create-grok-moderation-refusal-price')
    expect(field.exists()).toBe(input !== undefined)
    if (input !== undefined) await field.setValue(input)
    await wrapper.get('#create-group-form').trigger('submit')
    await flushPromises()

    expect(groups.create).toHaveBeenCalledTimes(1)
    const body = JSON.parse(JSON.stringify(groups.create.mock.calls[0][0]))
    expect(body[priceKey]).toBe(expected)
    expect(Object.prototype.hasOwnProperty.call(body, priceKey)).toBe(expected !== undefined)
    wrapper.unmount()
  })

  it.each([
    ['grok', 0, undefined, undefined],
    ['grok', 0, '', null],
    ['grok', 0.2, '0', 0],
    ['composite', null, '0.025', 0.025],
    ['composite', undefined, undefined, undefined]
  ] as const)('serializes %s edit price %s with input %s', async (platform, stored, input, expected) => {
    const wrapper = mountView({
      id: 42,
      name: 'Refusal price test',
      platform,
      rate_multiplier: 1,
      status: 'active',
      model_pricing: [],
      grok_moderation_refusal_price: stored
    })
    await flushPromises()
    const editButton = wrapper.findAll('button').find((button) => button.text().includes('common.edit'))
    expect(editButton).toBeDefined()
    await editButton!.trigger('click')
    await flushPromises()

    const field = wrapper.get<HTMLInputElement>('#edit-grok-moderation-refusal-price')
    expect(field.element.value).toBe(String(stored ?? ''))
    if (input !== undefined) await field.setValue(input)
    await wrapper.get('#edit-group-form').trigger('submit')
    await flushPromises()

    expect(groups.update).toHaveBeenCalledTimes(1)
    const [id, request] = groups.update.mock.calls[0]
    const body = JSON.parse(JSON.stringify(request))
    expect(id).toBe(42)
    expect(body[priceKey]).toBe(expected)
    expect(Object.prototype.hasOwnProperty.call(body, priceKey)).toBe(expected !== undefined)
    wrapper.unmount()
  })
})
