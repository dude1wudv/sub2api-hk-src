import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import UiSelect from '../UiSelect.vue'

describe('UiSelect', () => {
  it('updates the rendered trigger label immediately when option labels change while closed', async () => {
    const wrapper = mount(UiSelect, {
      props: {
        modelValue: '',
        ariaLabel: 'Status filter',
        options: [
          { value: '', label: '全部状态' },
          { value: 'active', label: '已启用' }
        ]
      }
    })

    expect(wrapper.text()).toContain('全部状态')

    await wrapper.setProps({
      options: [
        { value: '', label: 'All statuses' },
        { value: 'active', label: 'Active' }
      ]
    })

    expect(wrapper.text()).toContain('All statuses')
    expect(wrapper.text()).not.toContain('全部状态')
  })

  it('falls back to placeholder when no option matches the current value', () => {
    const wrapper = mount(UiSelect, {
      props: {
        modelValue: 'missing',
        placeholder: 'Choose an option',
        options: [{ value: 'a', label: 'Option A' }]
      }
    })

    expect(wrapper.text()).toContain('Choose an option')
  })
})
