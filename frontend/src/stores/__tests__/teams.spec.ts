import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, expect, it, vi } from 'vitest'
import { teamsAPI } from '@/api/teams'
import { useTeamsStore } from '@/stores/teams'
import type { TeamInvitation } from '@/types/teams'

vi.mock('@/api/teams', () => ({ teamsAPI: { listMyInvitations: vi.fn() } }))

beforeEach(() => {
  setActivePinia(createPinia())
  vi.resetAllMocks()
})

it('counts pending invitations and discards a refresh started before acceptance', async () => {
  const store = useTeamsStore()
  const pending = { id: 1, status: 'pending' } as TeamInvitation
  const expired = { id: 2, status: 'expired' } as TeamInvitation
  vi.mocked(teamsAPI.listMyInvitations).mockResolvedValueOnce([pending, expired])
  await store.fetchMyInvitations()
  expect(store.pendingInvitesCount).toBe(1)

  let finishRefresh!: (items: TeamInvitation[]) => void
  vi.mocked(teamsAPI.listMyInvitations).mockImplementationOnce(() => new Promise(resolve => { finishRefresh = resolve }))
  const refresh = store.fetchMyInvitations()
  store.removeInvitation(pending.id)
  finishRefresh([pending, expired])
  await refresh

  expect(store.pendingInvites).toEqual([expired])
  expect(store.pendingInvitesCount).toBe(0)
  expect(store.invitesLoading).toBe(false)
})
