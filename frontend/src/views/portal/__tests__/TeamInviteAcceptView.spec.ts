import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import { flushPromises, mount } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import { teamsAPI } from '@/api/teams'
import TeamInviteAcceptView from '@/views/portal/TeamInviteAcceptView.vue'

const auth = vi.hoisted(() => ({ isAuthenticated: false }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/api/teams', () => ({
  teamsAPI: {
    getInvitationPreview: vi.fn(),
    acceptInvitationByToken: vi.fn(),
    listMyTeams: vi.fn(),
    listMyInvitations: vi.fn(),
  },
}))

it.each([false, true])('handles an invite with authenticated=%s', async (authenticated) => {
  auth.isAuthenticated = authenticated
  vi.clearAllMocks()
  vi.mocked(teamsAPI.getInvitationPreview).mockResolvedValue({ valid: true, team_id: 17, team_name: 'Core' } as Awaited<ReturnType<typeof teamsAPI.getInvitationPreview>>)
  vi.mocked(teamsAPI.acceptInvitationByToken).mockResolvedValue({ team_id: 17 } as Awaited<ReturnType<typeof teamsAPI.acceptInvitationByToken>>)
  vi.mocked(teamsAPI.listMyTeams).mockResolvedValue([])
  vi.mocked(teamsAPI.listMyInvitations).mockResolvedValue([])
  const placeholder = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/teams/invite/:token', component: TeamInviteAcceptView },
      { path: '/login', component: placeholder },
      { path: '/teams/:id', component: placeholder },
    ],
  })
  await router.push('/teams/invite/invite-token')
  const i18n = createI18n({ legacy: false, missingWarn: false, fallbackWarn: false })
  const wrapper = mount(TeamInviteAcceptView, { global: { plugins: [createPinia(), i18n, router] } })
  await flushPromises()

  expect(teamsAPI.getInvitationPreview).toHaveBeenCalledWith('invite-token')
  expect(wrapper.text()).toContain('Core')
  if (authenticated) {
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(teamsAPI.acceptInvitationByToken).toHaveBeenCalledWith('invite-token')
    expect(router.currentRoute.value.path).toBe('/teams/17')
  } else {
    const href = wrapper.get('a').attributes('href')
    expect(router.resolve(href).query.redirect).toBe('/teams/invite/invite-token')
    expect(teamsAPI.acceptInvitationByToken).not.toHaveBeenCalled()
  }
  wrapper.unmount()
})
