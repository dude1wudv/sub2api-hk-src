import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import PortalBarkCard from '../PortalBarkCard.vue'
import PortalPersonalApiKeyCard from '../PortalPersonalApiKeyCard.vue'

const { barkMocks, personalKeyMocks } = vi.hoisted(() => ({
  barkMocks: {
    getSettings: vi.fn(),
    updateSettings: vi.fn(),
    testPush: vi.fn(),
  },
  personalKeyMocks: {
    getStatus: vi.fn(),
    createOrRegenerate: vi.fn(),
    updatePermissions: vi.fn(),
    revoke: vi.fn(),
  },
}))

vi.mock('@/api/bark', () => ({ barkAPI: barkMocks }))
vi.mock('@/api/personalApiKey', () => ({ personalApiKeyAPI: personalKeyMocks }))
vi.mock('vue-i18n', async importOriginal => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ locale: { value: 'zh-CN' } }),
}))

describe('Phase 1 Portal Account Cards', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    barkMocks.getSettings.mockResolvedValue({ configured: true, enabled: true })
    barkMocks.updateSettings.mockResolvedValue({ saved: true })
    barkMocks.testPush.mockResolvedValue({ sent: true })

    personalKeyMocks.getStatus.mockResolvedValue({
      exists: true,
      key_prefix: 'uak_ab12****',
      allow_api_key_write: false,
      last_used_at: null,
      last_used_ip: null,
    })
    personalKeyMocks.createOrRegenerate.mockResolvedValue({
      key: 'uak_secret_once_token_1234567890',
      regenerated: true,
      status: {
        exists: true,
        key_prefix: 'uak_secr****',
        allow_api_key_write: false,
      },
    })
    personalKeyMocks.updatePermissions.mockResolvedValue({
      exists: true,
      key_prefix: 'uak_ab12****',
      allow_api_key_write: true,
    })
    personalKeyMocks.revoke.mockResolvedValue({ deleted: true, message: 'ok' })
  })

  it('PortalBarkCard loads status and triggers test push', async () => {
    const wrapper = mount(PortalBarkCard)
    await flushPromises()
    expect(wrapper.text()).toContain('已启用')
    await wrapper.get('[data-testid="bark-test-btn"]').trigger('click')
    await flushPromises()
    expect(barkMocks.testPush).toHaveBeenCalledOnce()
    expect(wrapper.text()).toContain('测试推送已发送')
    wrapper.unmount()
  })

  it('PortalPersonalApiKeyCard rotates key and shows one-time secret reveal', async () => {
    const wrapper = mount(PortalPersonalApiKeyCard, {
      global: {
        stubs: {
          PortalAccountDialog: { template: '<div role="dialog"><slot /></div>' },
        },
      },
    })
    await flushPromises()
    expect(wrapper.text()).toContain('uak_ab12****')
    await wrapper.get('[data-testid="personal-key-generate-btn"]').trigger('click')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(personalKeyMocks.createOrRegenerate).toHaveBeenCalledOnce()
    expect(wrapper.get('[data-testid="personal-key-reveal"]').text()).toContain('uak_secret_once_token_1234567890')
    wrapper.unmount()
  })
})
