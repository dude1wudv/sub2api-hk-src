import { flushPromises, shallowMount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { expect, it, vi } from 'vitest'
import { adminTeamsAPI } from '@/api/admin/teams'
import TeamsView from '@/views/admin/TeamsView.vue'
import type { TeamAdminDetail, TeamAdminListItem } from '@/types/teams'

vi.mock('@/api/admin/teams', () => {
  const api = { list: vi.fn(), getById: vi.fn() }
  return { adminTeamsAPI: api, default: api }
})

it('loads the global list and fetches the selected team for the detail drawer', async () => {
  const team = { id: 17, name: 'Core', owner_user_id: 4, status: 'active', balance: 10 } as TeamAdminListItem
  vi.mocked(adminTeamsAPI.list).mockResolvedValue({ items: [team], total: 1, page: 1, page_size: 20, pages: 1 })
  vi.mocked(adminTeamsAPI.getById).mockResolvedValue({ team, members: [] } as TeamAdminDetail)
  const wrapper = shallowMount(TeamsView, {
    global: {
      plugins: [createI18n({ legacy: false, missingWarn: false, fallbackWarn: false })],
      stubs: { UiButton: { template: '<button><slot /></button>' } },
    },
  })
  await flushPromises()

  expect(adminTeamsAPI.list).toHaveBeenCalledWith(expect.objectContaining({ page: 1, include_deleted: false }))
  expect(wrapper.get('tbody').text()).toContain('Core')
  await wrapper.get('tbody button').trigger('click')
  await flushPromises()
  expect(adminTeamsAPI.getById).toHaveBeenCalledWith(17)
  expect(wrapper.getComponent({ name: 'UiDrawer' }).props('open')).toBe(true)
  wrapper.unmount()
})
