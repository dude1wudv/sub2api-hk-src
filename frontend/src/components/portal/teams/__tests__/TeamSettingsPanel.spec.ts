import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import { flushPromises, mount } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import { teamsAPI } from '@/api/teams'
import type { TeamDetail } from '@/types/teams'
import TeamSettingsPanel from '../TeamSettingsPanel.vue'

vi.mock('@/api/teams', () => ({
  teamsAPI: { listMembers: vi.fn().mockResolvedValue([]), updateTeam: vi.fn() },
}))

function render(overrides: Partial<TeamDetail>) {
  const team: TeamDetail = {
    id: 7, name: 'Core', description: '', owner_user_id: 1, status: 'active',
    my_role: 'owner', my_status: 'active', my_quota_limit: 0, my_quota_used: 0,
    member_count: 3, max_members: 10, max_api_keys: 25, allow_member_key_creation: true,
    daily_limit_usd: 10, monthly_limit_usd: null, created_at: '', updated_at: '', ...overrides,
  }
  const i18n = createI18n({ legacy: false, missingWarn: false, fallbackWarn: false })
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: { render: () => null } }] })
  return mount(TeamSettingsPanel, {
    props: { team, keyCount: 5 },
    global: { plugins: [createPinia(), i18n, router], stubs: { PortalDialog: true, TotpStepUpDialog: true } },
  })
}

it.each([
  ['owner', 'active', 'active', true, ['transfer', 'dissolve']],
  ['admin', 'active', 'active', true, ['leave']],
  ['member', 'active', 'active', false, ['leave']],
  ['admin', 'active', 'suspended', false, ['leave']],
  ['owner', 'disabled', 'active', false, ['dissolve']],
] as const)('preserves %s actions with team=%s and membership=%s', (my_role, status, my_status, editable, actions) => {
  const wrapper = render({ my_role, status, my_status })
  expect(wrapper.find('form').exists()).toBe(editable)
  const buttons = wrapper.findAll('button').filter(button => !button.element.closest('form'))
  expect(buttons.map(button => button.text())).toEqual(actions.map(action => `teams.settings.${action}Action`))
  wrapper.unmount()
})

it('sends changed capacity, clears a blank daily limit and preserves a zero monthly limit', async () => {
  const wrapper = render({})
  await wrapper.get('[name=max_members]').setValue('15')
  await wrapper.get('[name=max_api_keys]').setValue('30')
  await wrapper.get('[name=daily_limit_usd]').setValue('')
  await wrapper.get('[name=monthly_limit_usd]').setValue('0')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(teamsAPI.updateTeam).toHaveBeenCalledWith(7, {
    name: 'Core', description: '', max_members: 15, max_api_keys: 30, allow_member_key_creation: true,
    daily_limit_usd: undefined, monthly_limit_usd: 0, clear_daily_limit: true, clear_monthly_limit: false,
  })
  expect(wrapper.emitted('changed')).toHaveLength(1)
  wrapper.unmount()
})
