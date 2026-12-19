import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { apiClient } from '@/api/client'
import { passkeyAPI, totpAPI } from '@/api'
import type { TeamDetail } from '@/types/teams'
import TeamWalletPanel from '../TeamWalletPanel.vue'

vi.mock('@/api/client', () => ({ apiClient: { get: vi.fn(), post: vi.fn() } }))
vi.mock('@/api', () => ({
  passkeyAPI: { getStepUpMethods: vi.fn(), isSupported: () => true },
  totpAPI: { stepUp: vi.fn() },
}))

enableAutoUnmount(afterEach)
beforeEach(() => {
  vi.resetAllMocks()
  vi.mocked(apiClient.get).mockResolvedValue({ data: { items: [], total: 0 } })
  vi.mocked(apiClient.post).mockResolvedValue({ data: {} })
  vi.mocked(passkeyAPI.getStepUpMethods).mockResolvedValue({
    totp_enabled: true, passkey_enabled: false, methods: ['totp'],
  })
})

const required = { status: 403, code: 403, reason: 'VERIFICATION_REQUIRED' }
const deposit = '/teams/7/wallet/deposit'

async function openWallet(mode: 'deposit' | 'withdraw' = 'deposit') {
  const team: TeamDetail = {
    id: 7, name: 'Core', description: '', owner_user_id: 1, status: 'active',
    my_role: 'owner', my_status: 'active', my_quota_limit: 0, my_quota_used: 0,
    member_count: 3, max_members: 10, max_api_keys: 25, allow_member_key_creation: true,
    created_at: '', updated_at: '',
  }
  const i18n = createI18n({ legacy: false, missingWarn: false, fallbackWarn: false })
  const wrapper = mount(TeamWalletPanel, {
    props: { team },
    global: { plugins: [createPinia(), i18n], stubs: { teleport: true } },
  })
  await flushPromises()
  await wrapper.findAll('button').find(button => button.text() === `teams.billing.${mode}Action`)!.trigger('click')
  await flushPromises()
  await wrapper.get('dialog[open] input[type=number]').setValue('10')
  await wrapper.get('form input[maxlength="500"]').setValue('  test  ')
  return wrapper
}

it.each(['deposit', 'withdraw'] as const)('sends the password with the %s request', async mode => {
  const wrapper = await openWallet(mode)
  await wrapper.get('input[type=password]').setValue('test-password')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(apiClient.post).toHaveBeenCalledTimes(1)
  expect(apiClient.post).toHaveBeenCalledWith(`/teams/7/wallet/${mode}`, {
    amount: 10, note: 'test', ref_id: expect.any(String), verification: { password: 'test-password' },
  })
  expect(wrapper.emitted('changed')).toHaveLength(1)
  expect(wrapper.find('dialog[open]').exists()).toBe(false)
})

it('submits an inline one-time code without an extra challenge', async () => {
  const wrapper = await openWallet()
  await wrapper.get('form input[autocomplete=one-time-code]').setValue('012345')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(apiClient.post).toHaveBeenCalledTimes(1)
  expect(apiClient.post).toHaveBeenCalledWith(deposit,
    expect.objectContaining({ verification: { totp_code: '012345' } }))
  expect(passkeyAPI.getStepUpMethods).not.toHaveBeenCalled()
})

it('retries the same deposit once after successful step-up', async () => {
  vi.mocked(apiClient.post).mockRejectedValueOnce(required)
  const wrapper = await openWallet()
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(wrapper.find('dialog[open]').exists()).toBe(false)
  expect(apiClient.post).toHaveBeenCalledTimes(1)
  await wrapper.get('input[aria-hidden=true][autocomplete=one-time-code]').setValue('123456')
  await flushPromises()
  expect(totpAPI.stepUp).toHaveBeenCalledWith('123456')
  expect(apiClient.post).toHaveBeenCalledTimes(2)
  expect(apiClient.post).toHaveBeenNthCalledWith(2, deposit, vi.mocked(apiClient.post).mock.calls[0][1])
  expect(wrapper.emitted('changed')).toHaveLength(1)
})

it('returns to the filled form without retrying when verification is cancelled', async () => {
  vi.mocked(apiClient.post).mockRejectedValueOnce(required)
  const wrapper = await openWallet()
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  await wrapper.get('button.btn-secondary').trigger('click')
  await flushPromises()
  expect(wrapper.get<HTMLInputElement>('dialog input[type=number]').element.value).toBe('10')
  expect(wrapper.find('[role=alert]').exists()).toBe(false)
  expect(apiClient.post).toHaveBeenCalledTimes(1)
  expect(wrapper.emitted('changed')).toBeUndefined()
})

it('returns password-only users to the password field when verification is required', async () => {
  vi.mocked(passkeyAPI.getStepUpMethods).mockResolvedValue({ totp_enabled: false, passkey_enabled: false, methods: [] })
  vi.mocked(apiClient.post).mockRejectedValueOnce(required)
  const wrapper = await openWallet()
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(wrapper.get('dialog [role=alert]').text()).toBe('auth.passwordRequired')
  expect(apiClient.post).toHaveBeenCalledTimes(1)
})
