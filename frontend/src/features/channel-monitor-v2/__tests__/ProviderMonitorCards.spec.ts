import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { describe, expect, it, vi } from 'vitest'
import type { MonitorCoverage, MonitorMatrixRow } from '@/api/channelMonitorV2'
import ProviderMonitorCards from '../ProviderMonitorCards.vue'

vi.mock('@/api/groups', () => ({
  userGroupsAPI: {
    getAvailable: async () => [{ id: 208, rate_multiplier: 0.14 }, { id: 252, rate_multiplier: 0.25 }],
    getUserGroupRates: async () => ({ 208: 0.12 }),
  },
}))

function monitor(platform: string, groupId: number, name: string, model?: string): MonitorMatrixRow {
  return {
    platform, group_id: groupId, group_name: name, model,
    health: { overall: 'unknown' },
    metrics: { error_rate: 0, cache_rate: 0, ttft: { p50_ms: null } },
    buckets: [],
  } as MonitorMatrixRow
}

describe('ProviderMonitorCards quality entry', () => {
  it('reveals the current bucket by mouse, touch and keyboard and keeps gaps empty', async () => {
    const row = monitor('openai', 208, 'ProMax')
    row.buckets = [{
      bucket_start: '2026-12-05T00:00:00Z',
      health: { overall: 'healthy' },
      metrics: { request_count: 0, cache_rate_denominator: 0, error_rate: 0.1, cache_rate: 0.4, ttft: { p50_ms: 123 } },
    }] as MonitorMatrixRow['buckets']
    const wrapper = mount(ProviderMonitorCards, {
      attachTo: document.body,
      props: {
        rows: [row],
        coverage: { bucket_seconds: 300, requested_start: '2026-12-05T00:00:00Z', requested_end: '2026-12-05T00:10:00Z' } as MonitorCoverage,
        canWatch: false, watchedGroupIds: [], watchBusyGroupIds: [],
      },
      global: { plugins: [createI18n({ legacy: false, locale: 'en', missingWarn: false, fallbackWarn: false })] },
    })
    const [first, gap] = wrapper.findAll<HTMLButtonElement>('[role=group] button')
    const tooltip = () => document.querySelector('[role=tooltip]')?.textContent
    await first.trigger('mouseenter')
    expect(tooltip()).toContain('90.0%')
    expect(tooltip()).toContain('40.0%')
    expect(tooltip()).toContain('123ms')
    await first.trigger('click')
    await first.trigger('mouseleave')
    expect(tooltip()).toContain('123ms')
    await first.trigger('keydown', { key: 'Escape' })
    expect(tooltip()).toBeUndefined()
    gap.element.focus()
    await wrapper.vm.$nextTick()
    expect(tooltip()).toContain('No data')
    await gap.trigger('keydown', { key: 'ArrowLeft' })
    expect(tooltip()).toContain('123ms')
    wrapper.unmount()
  })
  it('pins OpenAI and opens only the eligible group or exact GPT model', async () => {
    const proMax = monitor('openai', 208, 'ProMax')
    const ultra = monitor('openai', 252, 'Ultra Fast', 'gpt-6.1-sol')
    const wrapper = mount(ProviderMonitorCards, {
      props: {
        rows: [
          monitor('anthropic', 1, 'Claude'),
          proMax,
          monitor('openai', 242, 'Plus'),
          monitor('openai', 252, 'Non-GPT', 'deepseek-v4.1-flash'),
          ultra,
          monitor('grok', 2, 'Grok'),
        ],
        coverage: { bucket_seconds: 300, requested_start: '2026-12-05T00:00:00Z', requested_end: '2026-12-05T00:10:00Z' } as MonitorCoverage,
        canWatch: false, watchedGroupIds: [], watchBusyGroupIds: [], qualityGroupIds: [208, 252],
      },
      global: {
        plugins: [createI18n({
          legacy: false,
          locale: 'en',
          messages: { en: { monitorCommon: { providers: { openai: 'OpenAI', anthropic: 'Anthropic', grok: 'Grok' } } } },
          missingWarn: false,
          fallbackWarn: false,
        })],
      },
    })
    expect(wrapper.findAll('h2').map((heading) => heading.text())).toEqual(['OpenAI', 'Anthropic', 'Grok'])
    await flushPromises()
    expect(wrapper.text()).toContain('Rate 0.12×')
    expect(wrapper.text()).toContain('Rate 0.25×')
    expect(wrapper.text()).not.toMatch(/upstream|上游/i)
    const buttons = wrapper.findAll('button[aria-haspopup="dialog"]')
    expect(buttons).toHaveLength(2)
    await buttons[0].trigger('click')
    await buttons[1].trigger('click')
    expect(wrapper.emitted('quality')).toEqual([[{ ...proMax, model: 'gpt-6.3-astra' }], [ultra]])
    expect(wrapper.emitted('drill')).toBeUndefined()
  })
})
