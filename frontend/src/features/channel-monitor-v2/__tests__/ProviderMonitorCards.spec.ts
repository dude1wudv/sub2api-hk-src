import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { describe, expect, it } from 'vitest'
import type { MonitorCoverage, MonitorMatrixRow } from '@/api/channelMonitorV2'
import ProviderMonitorCards from '../ProviderMonitorCards.vue'

function monitor(platform: string, groupId: number, name: string, model?: string): MonitorMatrixRow {
  return {
    platform, group_id: groupId, group_name: name, model,
    health: { overall: 'unknown' },
    metrics: { error_rate: 0, cache_rate: 0, ttft: { p50_ms: null } },
    buckets: [],
  } as MonitorMatrixRow
}

describe('ProviderMonitorCards quality entry', () => {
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
    const buttons = wrapper.findAll('button[aria-haspopup="dialog"]')
    expect(buttons).toHaveLength(2)
    await buttons[0].trigger('click')
    await buttons[1].trigger('click')
    expect(wrapper.emitted('quality')).toEqual([[proMax], [ultra]])
    expect(wrapper.emitted('drill')).toBeUndefined()
  })
})
