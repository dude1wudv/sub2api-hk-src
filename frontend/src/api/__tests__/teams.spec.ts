import { beforeEach, describe, expect, it, vi } from 'vitest'
import { apiClient } from '@/api/client'
import { teamsAPI } from '@/api/teams'
import { adminTeamsAPI } from '@/api/admin/teams'

vi.mock('@/api/client', () => ({
  apiClient: { get: vi.fn(), post: vi.fn(), delete: vi.fn() },
}))

beforeEach(() => vi.resetAllMocks())

describe('Teams API', () => {
  it('sends invitation tokens in preview params and acceptance bodies', async () => {
    vi.mocked(apiClient.get).mockResolvedValue({ data: { valid: true } })
    vi.mocked(apiClient.post).mockResolvedValue({ data: { team_id: 17 } })

    await expect(teamsAPI.getInvitationPreview('invite-token')).resolves.toEqual({ valid: true })
    await expect(teamsAPI.acceptInvitationByToken('invite-token')).resolves.toEqual({ team_id: 17 })
    expect(apiClient.get).toHaveBeenCalledWith('/teams/invitations/preview', { params: { token: 'invite-token' } })
    expect(apiClient.post).toHaveBeenCalledWith('/teams/invitations/accept', { token: 'invite-token' })
  })

  it('preserves wallet idempotency and admin ledger pagination', async () => {
    vi.mocked(apiClient.post).mockResolvedValue({ data: {} })
    vi.mocked(apiClient.get).mockResolvedValue({ data: { items: [], total: 0 } })
    const transfer = { amount: 12.5, note: 'Owner withdrawal', ref_id: 'transfer-ref', verification: { totp_code: '123456' } }
    const adjustment = { amount: -3, note: 'Correction', ref_id: 'adjustment-ref' }

    await teamsAPI.withdrawFromTeam(17, transfer)
    await adminTeamsAPI.adjustBalance(17, adjustment)
    await adminTeamsAPI.listLedger(17, { page: 2, page_size: 20 })

    expect(apiClient.post).toHaveBeenNthCalledWith(1, '/teams/17/wallet/withdraw', transfer)
    expect(apiClient.post).toHaveBeenNthCalledWith(2, '/admin/teams/17/balance', adjustment)
    expect(apiClient.get).toHaveBeenCalledWith('/admin/teams/17/ledger', { params: { page: 2, page_size: 20 } })
  })

  it('sends Teams key verification in the backend verification object', async () => {
    vi.mocked(apiClient.post).mockResolvedValue({ data: { secret: 'one-time-key' } })
    const payload = { name: 'CI', group_id: 4, verification: { password: 'test-password' } }
    await expect(teamsAPI.createTeamAPIKey(17, payload)).resolves.toEqual({ secret: 'one-time-key' })
    expect(apiClient.post).toHaveBeenCalledWith('/teams/17/api-keys', payload)
  })
})
