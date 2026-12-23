import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import ApiView from '../ApiView.vue'
import PortalKeyForm from '@/components/portal/PortalKeyForm.vue'
import PortalApiKeyTable from '@/components/portal/PortalApiKeyTable.vue'
import PortalQuickstartDrawer from '@/components/portal/PortalQuickstartDrawer.vue'
import UseKeyModal from '@/components/keys/UseKeyModal.vue'

const api = vi.hoisted(() => ({ list: vi.fn(), getById: vi.fn(), factors: vi.fn(), groups: vi.fn(), rates: vi.fn() }))
const copy = vi.hoisted(() => vi.fn())
const usage = vi.hoisted(() => ({ batch: vi.fn() }))
const navigation = vi.hoisted(() => ({ route: { path: '/keys', hash: '', query: {} as Record<string, string> }, replace: vi.fn(), push: vi.fn() }))
const auth = vi.hoisted(() => ({ isSimpleMode: false, user: { id: 1 } }))
const app = vi.hoisted(() => ({
  docUrl: '',
  siteName: 'sub2api',
  cachedPublicSettings: {
    model_plaza_enabled: true,
    api_base_url: 'https://api.example.com',
    hide_ccs_import_button: false,
    site_name: 'sub2api',
  },
  showSuccess: vi.fn(),
  showError: vi.fn(),
}))
vi.mock('@/api/keys', () => ({ keysAPI: { list: api.list, getById: api.getById, getVerificationFactors: api.factors } }))
vi.mock('@/api/usage', () => ({ usageAPI: { getDashboardApiKeysUsage: usage.batch } }))
vi.mock('@/api/groups', () => ({ userGroupsAPI: { getAvailable: api.groups, getUserGroupRates: api.rates } }))
vi.mock('@/api/channelMonitorV2', () => ({ getMatrix: vi.fn().mockResolvedValue({ items: [], coverage: { data_through: '', bucket_seconds: 60 } }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => app }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: copy }) }))
vi.mock('vue-router', async () => ({ ...await vi.importActual('vue-router'), useRoute: () => navigation.route, useRouter: () => ({ replace: navigation.replace, push: navigation.push }) }))
vi.mock('vue-i18n', async importOriginal => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ locale: { value: 'zh-CN' }, t: (key: string) => key })
}))

function render(withTable = false) {
  return mount(ApiView, { attachTo: withTable ? document.body : undefined, global: { stubs: {
    RouterLink: RouterLinkStub, Icon: true, PortalKeyForm: true, PortalApiKeyTable: !withTable,
    UseKeyModal: true, PortalApiBulkForm: true, KeyFactorVerification: true, MagpieImportButton: true,
    PortalDialog: { props: ['open', 'title'], template: '<div v-if="open"><slot /><slot name="footer" /></div>' },
    PortalApiExamples: true, PortalQuickstartDrawer: true,
  } } })
}

describe('API key workspace', () => {
  let nextUser = 100
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    auth.user.id = nextUser++
    navigation.route.query = {}
    navigation.route.hash = ''
    navigation.replace.mockImplementation(async ({ query }) => { navigation.route.query = query })
    app.cachedPublicSettings.hide_ccs_import_button = false
    app.cachedPublicSettings.api_base_url = 'https://api.example.com'
    api.list.mockResolvedValue({ items: [], total: 0 })
    api.groups.mockResolvedValue([{ id: 7, name: 'OpenAI', rate_multiplier: 1 }])
    api.rates.mockResolvedValue({ 7: 0.7 })
    usage.batch.mockResolvedValue({ stats: {} })
  })

  it('copies setup on demand with the configured endpoint and a placeholder only', async () => {
    const secret = 'sk-test-secret-value'
    app.cachedPublicSettings.api_base_url = 'https://api.example.com/proxy/v1/'
    api.list.mockResolvedValue({ items: [{ id: 3, name: 'pro', key: secret, status: 'active' }], total: 1 })
    const wrapper = render(true)
    await flushPromises()
    expect(copy).not.toHaveBeenCalled()
    expect(wrapper.text()).not.toContain(secret)
    await wrapper.get('[data-test="copy-assistant-setup"]').trigger('click')
    expect(copy).toHaveBeenCalledOnce()
    expect(copy.mock.calls[0][0]).toContain('OPENAI_BASE_URL=https://api.example.com/proxy/v1\nOPENAI_API_KEY=YOUR_API_KEY')
    expect(JSON.stringify(copy.mock.calls)).not.toContain(secret)
    expect(api.factors).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('restores a submitted search, sort, filters and page for the same account only', async () => {
    api.list.mockResolvedValue({ items: [{ id: 4, name: 'demo' }], total: 75 })
    const first = render()
    await flushPromises()
    await first.get('input[type="search"]').setValue('demo')
    await first.get('[data-test="more-filters-toggle"]').trigger('click')
    const scope = first.findAllComponents({ name: 'UiSelect' }).find(select => select.props('ariaLabel') === '密钥用途')!
    scope.vm.$emit('update:modelValue', 'self')
    await flushPromises()
    first.getComponent(PortalApiKeyTable).vm.$emit('sort', 'name')
    await flushPromises()
    await first.get('[aria-label="下一页"]').trigger('click')
    await flushPromises()
    first.unmount()

    api.list.mockClear()
    const returning = render()
    await flushPromises()
    expect(api.list).toHaveBeenCalledOnce()
    expect(api.list).toHaveBeenCalledWith(2, 20, expect.objectContaining({
      search: 'demo', key_scope: 'self', sort_by: 'name', sort_order: 'asc'
    }), expect.anything())
    expect(returning.get<HTMLInputElement>('input[type="search"]').element.value).toBe('demo')
    expect(returning.get('[data-test="more-filters-toggle"]').attributes('aria-expanded')).toBe('true')
    returning.unmount()

    auth.user.id = 9
    const other = render()
    await flushPromises()
    expect(api.list).toHaveBeenLastCalledWith(1, 20, expect.objectContaining({
      search: undefined, key_scope: undefined, sort_by: 'created_at'
    }), expect.anything())
    other.unmount()
  })

  it.each(['sk-test', 'abcDEF_123456789', 'Bearer sk-user-custom-secret'])('drops sensitive searches on return (%s)', async search => {
    api.list.mockResolvedValue({ items: [{ id: 4, name: 'demo', key: search }], total: 45 })
    const first = render()
    await flushPromises()
    await first.get('input[type="search"]').setValue(search)
    await first.get('form').trigger('submit')
    await flushPromises()
    await first.get('[aria-label="下一页"]').trigger('click')
    await flushPromises()
    expect(api.list).toHaveBeenLastCalledWith(2, 20, expect.objectContaining({ search }), expect.anything())
    first.unmount()

    const returning = render()
    await flushPromises()
    expect(api.list).toHaveBeenLastCalledWith(1, 20, expect.objectContaining({ search: undefined }), expect.anything())
    expect(returning.get<HTMLInputElement>('input[type="search"]').element.value).toBe('')
    expect(JSON.stringify([localStorage, sessionStorage, navigation.route.query])).not.toContain(search)
    returning.unmount()
  })

  it('skips duplicate queries and reuses recent costs until refresh or mutation', async () => {
    const key = { id: 3, name: 'demo' }
    api.list.mockResolvedValue({ items: [key], total: 1 })
    usage.batch.mockResolvedValue({ stats: { 3: { api_key_id: 3, today_actual_cost: 1, total_actual_cost: 3 } } })
    const wrapper = render()
    await flushPromises()
    await wrapper.get('input[type="search"]').setValue('demo')
    await wrapper.get('form').trigger('submit')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await wrapper.get('form').trigger('submit')
    expect(api.list).toHaveBeenCalledTimes(2)
    expect(usage.batch).toHaveBeenCalledOnce()
    await wrapper.get('[data-test="refresh-keys"]').trigger('click')
    await flushPromises()
    expect(api.list).toHaveBeenCalledTimes(3)
    expect(usage.batch).toHaveBeenCalledTimes(2)
    wrapper.getComponent(PortalApiKeyTable).vm.$emit('edit', key)
    wrapper.getComponent(PortalKeyForm).vm.$emit('saved', key)
    await flushPromises()
    expect(api.list).toHaveBeenCalledTimes(4)
    expect(usage.batch).toHaveBeenCalledTimes(3)
    wrapper.unmount()
  })

  it('hands Magpie a personal key ID and links to the connection center', async () => {
    api.list.mockResolvedValue({ items: [{ id: 3, name: 'pro', key: 'sk-test-key-value' }], total: 1 })
    const wrapper = render()
    await flushPromises()
    wrapper.getComponent(PortalApiKeyTable).vm.$emit('magpie', 3)
    expect(navigation.push.mock.calls).toEqual([[{ path: '/connect/magpie', query: { keyId: '3' } }]])
    expect(wrapper.findAllComponents(RouterLinkStub).some(link => link.props('to') === '/connect')).toBe(true)
    wrapper.unmount()
  })

  it('keeps connect and usage visible and exposes Magpie and management via keyboard', async () => {
    api.list.mockResolvedValue({ items: [{ id: 3, name: 'pro', key_prefix: 'sk-qa', status: 'active', quota: 0 }], total: 1 })
    const wrapper = render(true)
    try {
      await flushPromises()
      const actions = wrapper.get('[data-test="key-row-actions"]')
      expect(actions.findAll('button').map(button => button.text())).toEqual(['接入', '用量', '更多'])
      const trigger = actions.get('[data-test="key-more"]')
      expect(trigger.attributes('aria-label')).toBe('更多密钥操作：pro')
      await trigger.trigger('keydown', { key: 'Enter' })
      await flushPromises()
      const menu = document.body.querySelector('[role="menu"]')
      expect(menu?.querySelectorAll('[role="menuitem"]')).toHaveLength(5)
      expect(menu?.querySelector('[data-test="magpie-key"]')?.textContent).toContain('Magpie')
      expect(menu?.querySelector('[data-test="toggle-key"]')?.textContent).toBe('禁用密钥')
      expect(menu?.querySelector('[data-test="import-ccs"]')).toBeNull()
      const edit = menu?.querySelector<HTMLElement>('[data-test="edit-key"]')
      expect(edit).toBeTruthy()
      edit?.click()
      await flushPromises()
      expect(wrapper.getComponent(PortalKeyForm).props('editing')).toMatchObject({ id: 3 })
    } finally {
      wrapper.unmount()
    }
  })

  it('opens quickstart on the client selected by the Codex setup link', () => {
    navigation.route.query = { quickstart: '1', client: 'codex' }
    const wrapper = render()
    expect(wrapper.getComponent(PortalQuickstartDrawer).props()).toMatchObject({ open: true, initialClient: 'codex' })
    wrapper.unmount()
  })

  it('opens verified reveal from an owned sealed key lookup and consumes only its query parameter', async () => {
    navigation.route.query = { revealKey: '35', source: 'connect' }
    navigation.route.hash = '#portal-api-keys'
    api.getById.mockResolvedValue({ id: 35, key: 'sk-...', name: 'pro', status: 'active', has_sealed_secret: true })
    api.factors.mockResolvedValue({})
    const wrapper = render()
    await flushPromises()
    expect(api.getById.mock.calls).toEqual([[35]])
    expect(navigation.replace.mock.calls).toEqual([[{
      path: '/keys', hash: '#portal-api-keys', query: { source: 'connect' }
    }]])
    expect(api.factors).toHaveBeenCalledOnce()
    expect(wrapper.text()).toContain('完成身份验证后获取加密密文')
    expect(wrapper.find('[data-test="reveal-key-plaintext"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it.each([
    ['3e2', undefined],
    ['9007199254740992', undefined],
    ['52', { id: 52, status: 'inactive', has_sealed_secret: true }],
    ['52', { id: 52, status: 'active', has_sealed_secret: false }]
  ])('rejects an unusable reveal shortcut (%s)', async (id, key) => {
    navigation.route.query = { revealKey: id }
    api.getById.mockResolvedValue(key)
    const wrapper = render()
    await flushPromises()
    expect(api.getById).toHaveBeenCalledTimes(key ? 1 : 0)
    expect(api.factors).not.toHaveBeenCalled()
    expect(navigation.route.query).toEqual({})
    expect(wrapper.text()).toContain('请选择仍在使用且已封存的个人密钥')
    wrapper.unmount()
  })

  it('sorts through the list API, preserving filter scope and resetting pagination', async () => {
    api.list.mockResolvedValue({ items: [{ id: 3, name: 'pro' }], total: 45 })
    const wrapper = render()
    await flushPromises()
    await wrapper.get('input[type="search"]').setValue('pro')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await wrapper.get('[aria-label="下一页"]').trigger('click')
    await flushPromises()
    expect(api.list).toHaveBeenLastCalledWith(2, 20, expect.objectContaining({ search: 'pro' }), expect.anything())
    wrapper.getComponent(PortalApiKeyTable).vm.$emit('sort', 'group')
    await flushPromises()
    expect(api.list).toHaveBeenLastCalledWith(1, 20, expect.objectContaining({ search: 'pro', sort_by: 'group', sort_order: 'asc' }), expect.anything())
    await wrapper.get('[data-test="key-sort-direction"]').trigger('click')
    await flushPromises()
    expect(api.list).toHaveBeenLastCalledWith(1, 20, expect.objectContaining({ sort_by: 'group', sort_order: 'desc' }), expect.anything())
    wrapper.unmount()
  })

  it('restores desktop columns per account', async () => {
    api.list.mockResolvedValue({ items: [{ id: 3, name: 'pro' }], total: 1 })
    const first = render()
    await flushPromises()
    await first.get('[data-test="key-column-usage"]').setValue(false)
    expect(first.getComponent(PortalApiKeyTable).props('hiddenColumns')).toEqual(['usage'])
    first.unmount()
    const returning = render()
    await flushPromises()
    expect(returning.getComponent(PortalApiKeyTable).props('hiddenColumns')).toEqual(['usage'])
    returning.unmount()
    auth.user.id = 2
    const second = render()
    await flushPromises()
    expect(second.getComponent(PortalApiKeyTable).props('hiddenColumns')).toEqual([])
    second.unmount()
  }, 30_000)

  it('keeps an unknown count when the first list request fails', async () => {
    api.list.mockRejectedValueOnce({ status: 429, message: 'Too many requests' })
    const wrapper = render()
    await flushPromises()
    expect(wrapper.get('.portal-api-count').text()).toBe('—')
    expect(wrapper.text()).toContain('操作过于频繁')
    expect(wrapper.text()).not.toContain('还没有 API Key')
    wrapper.unmount()
  })

  it('retains the key list and exposes a separate usage retry after statistics fail', async () => {
    api.list.mockResolvedValue({ items: [{ id: 3, key: 'sk-test-key-value', name: 'pro' }], total: 1 })
    usage.batch.mockRejectedValueOnce(new Error('temporary network error'))
    const wrapper = render()
    await flushPromises()
    expect(wrapper.get('.portal-api-count').text()).toBe('1')
    expect(wrapper.getComponent(PortalApiKeyTable).props('keys')).toHaveLength(1)
    expect(wrapper.text()).toContain('用量加载失败')
    const retry = wrapper.findAll('button').find(button => button.text().includes('重试用量'))!
    usage.batch.mockResolvedValueOnce({ stats: { '3': { today_actual_cost: 0, total_actual_cost: 0 } } })
    await retry.trigger('click')
    await flushPromises()
    expect(wrapper.text()).not.toContain('用量加载失败')
    expect(wrapper.getComponent(PortalApiKeyTable).props('usageStats')['3'].today_actual_cost).toBe(0)
    usage.batch.mockRejectedValueOnce(new Error('temporary network error'))
    await wrapper.get('[data-test="refresh-keys"]').trigger('click')
    await flushPromises()
    expect(wrapper.getComponent(PortalApiKeyTable).props('usageStats')).toEqual({})
    wrapper.unmount()
  })

  it('shows the usage retry cooldown and prevents another request before Retry-After elapses', async () => {
    api.list.mockResolvedValue({ items: [{ id: 3, key: 'sk-test-key-value', name: 'pro' }], total: 1 })
    usage.batch.mockRejectedValueOnce({ status: 429, retry_after: 60 })
    const wrapper = render()
    await flushPromises()
    const retry = wrapper.findAll('button').find(button => button.text().includes('重试用量'))!
    expect(retry.text()).toContain('60s')
    expect(retry.attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-test="refresh-keys"]').attributes('disabled')).toBeDefined()
    await retry.trigger('click')
    expect(usage.batch).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it.each(['empty', 'failure'])('clears obsolete usage loading when the next key result is %s', async (result) => {
    let finishUsage!: (value: unknown) => void
    api.list.mockResolvedValueOnce({ items: [{ id: 3, key: 'sk-test-key-value', name: 'pro' }], total: 1 })
    usage.batch.mockImplementationOnce(() => new Promise(resolve => { finishUsage = resolve }))
    const wrapper = render()
    await flushPromises()
    expect(wrapper.text()).toContain('正在刷新密钥用量')
    if (result === 'empty') api.list.mockResolvedValueOnce({ items: [], total: 0 })
    else api.list.mockRejectedValueOnce(new Error('list unavailable'))
    await wrapper.get('[data-test="refresh-keys"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).not.toContain('正在刷新密钥用量')
    finishUsage({ stats: { '3': { today_actual_cost: 123 } } })
    await flushPromises()
    if (result === 'empty') expect(wrapper.findComponent(PortalApiKeyTable).exists()).toBe(false)
    else expect(wrapper.getComponent(PortalApiKeyTable).props('usageStats')).toEqual({})
    wrapper.unmount()
  })

  it('waits for available groups before opening and consuming a create shortcut', async () => {
    navigation.route.query = { create: '1', source: 'command' }
    let finishGroups!: (value: unknown) => void
    api.groups.mockImplementationOnce(() => new Promise(resolve => { finishGroups = resolve }))
    const wrapper = render()
    await flushPromises()
    expect(wrapper.getComponent(PortalKeyForm).props('open')).toBe(false)
    expect(navigation.replace).not.toHaveBeenCalled()
    finishGroups([{ id: 7, name: 'OpenAI', rate_multiplier: 1 }])
    await flushPromises()
    expect(wrapper.getComponent(PortalKeyForm).props('open')).toBe(true)
    expect(navigation.replace).toHaveBeenCalledOnce()
    expect(navigation.replace).toHaveBeenCalledWith({ path: '/keys', hash: '', query: { source: 'command' } })
    wrapper.unmount()
  })

  it('explains why a creation shortcut is unavailable when there are no groups', async () => {
    navigation.route.query = { create: '1' }
    api.groups.mockResolvedValue([])
    const wrapper = render()
    await flushPromises()
    expect(wrapper.getComponent(PortalKeyForm).props('open')).toBe(false)
    expect(wrapper.text()).toContain('当前账户没有可绑定分组')
    expect(navigation.replace).toHaveBeenCalledWith({ path: '/keys', hash: '', query: {} })
    wrapper.unmount()
  })

  it('starts with key management and opens group configuration only on create', async () => {
    const wrapper = render()
    await flushPromises()
    expect(wrapper.find('#portal-api-models-title').exists()).toBe(false)
    expect(wrapper.find('portal-api-examples-stub').exists()).toBe(false)
    expect(wrapper.getComponent(PortalKeyForm).props('open')).toBe(false)
    const create = wrapper.findAll('button').find(button => button.text().includes('创建密钥'))!
    await create.trigger('click')
    expect(wrapper.getComponent(PortalKeyForm).props()).toMatchObject({ open: true, groupRates: { 7: 0.7 } })
    expect(wrapper.findAllComponents(RouterLinkStub).some(link => link.props('to') === '/model-plaza?embedded=1')).toBe(true)
    expect(api.list).toHaveBeenCalledWith(1, 20, expect.objectContaining({ sort_by: 'created_at' }), expect.anything())
    expect(usage.batch).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('does not show misleading default multipliers when personal rates fail to load', async () => {
    api.rates.mockRejectedValue(new Error('倍率读取失败'))
    const wrapper = render()
    await flushPromises()
    expect(wrapper.text()).toContain('倍率读取失败')
    const create = wrapper.findAll('button').find(button => button.text().includes('创建密钥'))!
    expect(create.attributes('disabled')).toBeDefined()
    expect(wrapper.getComponent(PortalKeyForm).props('open')).toBe(false)
    wrapper.unmount()
  })

  it('opens the key editor when a group is clicked', async () => {
    const key = { id: 3, key: 'sk-test-key-value', name: 'pro', group_id: 7 }
    api.list.mockResolvedValue({ items: [key], total: 1 })
    const wrapper = render()
    await flushPromises()
    wrapper.getComponent(PortalApiKeyTable).vm.$emit('edit', key)
    await flushPromises()
    expect(wrapper.getComponent(PortalKeyForm).props()).toMatchObject({ open: true, editing: key })
    wrapper.unmount()
  })

  it('opens the use-key dialog from a table row', async () => {
    api.list.mockResolvedValue({ items: [{ id: 3, key: 'sk-test-key-value', name: 'pro' }], total: 1 })
    const wrapper = render()
    await flushPromises()
    const key = { id: 3, key: 'sk-test-key-value', name: 'pro', group: { platform: 'openai', claude_code_only: true, allow_messages_dispatch: false } }
    wrapper.getComponent(PortalApiKeyTable).vm.$emit('use', key)
    await flushPromises()
    expect(wrapper.getComponent(UseKeyModal).props()).toMatchObject({
      show: true,
      apiKey: 'sk-test-key-value',
      baseUrl: 'https://api.example.com',
      platform: 'openai',
      claudeCodeOnly: true,
    })
    wrapper.unmount()
  })

  it.each([
    ['anthropic', 'claude', 'https://api.example.com'],
    ['gemini', 'gemini', 'https://api.example.com'],
    ['antigravity', 'claude', 'https://api.example.com/antigravity', 'claudeCode'],
    ['antigravity', 'gemini', 'https://api.example.com/antigravity', 'geminiCli'],
    ['openai', 'codex', 'https://api.example.com', 'codexHttp'],
    ['openai', 'codex', 'https://api.example.com', 'codexWebSocket'],
    ['composite', 'codex', 'https://api.example.com', 'codexHttp'],
    ['composite', 'claude', 'https://api.example.com', 'claudeCode'],
    ['composite', 'gemini', 'https://api.example.com', 'geminiCli'],
    ['grok', 'grokbuild', 'https://api.example.com/v1'],
  ])('keeps protocol-specific base paths for %s / %s imports', async (platform, client, endpoint, choice) => {
    // The public setting may already contain /v1; the display is OpenAI-specific,
    // while both integrations expect a root and select their own protocol paths.
    app.cachedPublicSettings.api_base_url = 'https://api.example.com/v1/'
    const key = { id: 3, key: 'sk-test-key-value', name: 'pro', group: { platform } }
    api.list.mockResolvedValue({ items: [key], total: 1 })
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    const wrapper = render()
    await flushPromises()
    expect(wrapper.get('.portal-api-endpoint code').text()).toBe('https://api.example.com/v1')
    wrapper.getComponent(PortalApiKeyTable).vm.$emit('use', key)
    await flushPromises()
    expect(wrapper.getComponent(UseKeyModal).props('baseUrl')).toBe('https://api.example.com')
    wrapper.getComponent(PortalApiKeyTable).vm.$emit('import-ccs', key)
    await flushPromises()
    if (choice) {
      expect(open).not.toHaveBeenCalled()
      if (platform === 'composite') expect(wrapper.get('.portal-api-ccs-choices').text()).not.toContain('codexWebSocket')
      const choiceKey = `keys.ccsClientSelect.${choice}`
      await wrapper.findAll('.portal-api-ccs-choices button').find(button => button.text().includes(choiceKey))!.trigger('click')
    }
    expect(open).toHaveBeenCalledOnce()
    const link = new URL(String(open.mock.calls[0][0]))
    expect(link.searchParams.get('app')).toBe(client)
    if (client === 'codex') {
      const { config } = JSON.parse(atob(link.searchParams.get('config') || ''))
      expect(config).toContain(`supports_websockets = ${choice === 'codexWebSocket'}`)
    }
    expect(link.searchParams.get('endpoint')).toBe(endpoint)
    expect(link.searchParams.get('apiKey')).toBe(key.key)
    expect(link.searchParams.get('endpoint')).not.toContain('/v1/v1')
    wrapper.unmount()
    open.mockRestore()
  })

  it('hides CCS import when the public setting disables it', async () => {
    app.cachedPublicSettings.hide_ccs_import_button = true
    api.list.mockResolvedValue({ items: [{ id: 3, name: 'pro' }], total: 1 })
    const wrapper = render()
    await flushPromises()
    expect(wrapper.getComponent(PortalApiKeyTable).props('hideCcs')).toBe(true)
    wrapper.unmount()
  })

  it('still renders keys when usage stats fail to load', async () => {
    usage.batch.mockRejectedValue(new Error('用量失败'))
    api.list.mockResolvedValue({ items: [{ id: 9, name: 'pro', key: 'sk-1234567890abcd' }], total: 1 })
    const wrapper = render()
    await flushPromises()
    expect(wrapper.text()).not.toContain('密钥加载失败')
    expect(wrapper.getComponent(PortalApiKeyTable).props('keys')).toEqual([expect.objectContaining({ id: 9 })])
    expect(usage.batch).toHaveBeenCalledWith([9], expect.anything())
    wrapper.unmount()
  })
})
