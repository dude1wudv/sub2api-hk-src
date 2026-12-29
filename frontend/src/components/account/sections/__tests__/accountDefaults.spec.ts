import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { readSyncOptions, syncExtra } from '../accountDefaults'
import { useModelRestrictionEdits } from '../modelRestrictionEdits'
import AccountDefaultsSettings from '../AccountDefaultsSettings.vue'
import AccountSyncOptions from '../AccountSyncOptions.vue'

const api = vi.hoisted(() => ({
  get: vi.fn(async (path: string) => ({ data: path.endsWith('create-defaults') ? {
    pool_mode_enabled: false, pool_mode_retry_count: 3, upstream_billing_probe_enabled: null, upstream_billing_rate_sync_enabled: false
  } : path.includes('model-whitelist') ? { enabled: true, default_enabled: false, default_interval_hours: 12 } : { enabled: true, interval_minutes: 25, balance_interval_minutes: 55 } })),
  put: vi.fn(async (_: string, data: unknown) => ({ data })),
  post: vi.fn(async () => ({ data: { affected: 10 } }))
}))
vi.mock('@/api/client', () => ({ apiClient: api }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn(), showError: vi.fn() }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale: { value: 'zh' }, t: (key: string) => key }) }))

describe('account sync settings', () => {
  it('uses the last valid edit per key without mutating unrelated entries', () => {
    const allowed = ref<string[]>([])
    const redirects = ref<{ from: string; to: string }[]>([])
    const tab = ref<'whitelist' | 'mapping'>('mapping')
    const { loadModelRestrictionFromMapping: load, buildModelRestrictionMapping: build } = useModelRestrictionEdits(allowed, redirects, tab)
    load({ a: 'a', b: 'old', c: 'c' })
    redirects.value.push({ from: 'a', to: 'new' })
    allowed.value.push('b')
    tab.value = 'mapping'
    expect(build()).toEqual({ a: 'new', b: 'b', c: 'c' })
    tab.value = 'whitelist'
    expect(build()).toEqual({ a: 'new', b: 'b', c: 'c' })
    redirects.value[1].to = 'bad*'
    expect(build()?.a).toBe('a')
    redirects.value[1].from = 'typo'
    redirects.value[1].to = 'fixed'
    expect(build()?.a).toBe('a')
    load({ a: 'second' })
    allowed.value.push('a')
    expect(build()).toEqual({ a: 'a' })
    redirects.value[0].to = 'third'
    expect(build()).toEqual({ a: 'third' })
  })
  it('sends explicit resets and limits fallback to Anthropic', () => {
    const original = { model_whitelist_auto_sync: { enabled: true, interval_hours: 48 }, upstream_billing_probe_interval_minutes: 10 }
    const opts = readSyncOptions(original)
    expect(syncExtra(opts, true, original)).toEqual({})
    opts.whitelist = 'inherit'
    opts.rateMinutes = ''
    opts.balanceMinutes = 0
    opts.fallback = 'local_estimate'
    expect(syncExtra(opts, false, original)).toEqual({ model_whitelist_auto_sync: null, upstream_billing_probe_interval_minutes: null, upstream_billing_probe_balance_interval_minutes: 0 })
    expect(syncExtra(opts, true, original).count_tokens_rate_limit_fallback).toBe('local_estimate')
    opts.whitelist = 'on'
    opts.hours = ''
    expect(syncExtra(opts, true, original).model_whitelist_auto_sync).toEqual({ enabled: true, mode: 'whitelist', use_global_default_interval: true })
  })
  it('shows inherited periods and hides Anthropic fallback on other providers', async () => {
    const wrapper = mount(AccountSyncOptions, { props: { platform: 'anthropic', probe: true, modelValue: readSyncOptions() }, global: { stubs: { Select: true } } })
    await flushPromises()
    expect(wrapper.find('[data-testid="count-tokens-fallback"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('12 h')
    expect(wrapper.findAll('input').map(input => input.attributes('placeholder'))).toEqual(['25', '55'])
    await wrapper.setProps({ platform: 'openai' })
    expect(wrapper.find('[data-testid="count-tokens-fallback"]').exists()).toBe(false)
    wrapper.unmount()
  })
  it('saves coupled probe settings and waits for explicit reset confirmation', async () => {
    const wrapper = mount(AccountDefaultsSettings, { global: { stubs: { Select: true, ConfirmDialog: true } } })
    await flushPromises()
    await wrapper.get('[aria-label="自动写回上游倍率"]').trigger('click')
    const button = (label: string) => wrapper.findAll('button').find(b => b.text() === label)!
    await button('保存创建默认值').trigger('click')
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith('/admin/accounts/create-defaults', expect.objectContaining({ upstream_billing_probe_enabled: true, upstream_billing_rate_sync_enabled: true }))
    await button('重置已有账号白名单同步设置').trigger('click')
    expect(api.post).not.toHaveBeenCalled()
    wrapper.getComponent({ name: 'ConfirmDialog' }).vm.$emit('confirm')
    await flushPromises()
    expect(api.post).toHaveBeenCalledWith('/admin/accounts/model-whitelist-auto-sync/apply-defaults', { reset_overrides: true })
    wrapper.unmount()
  })
})
