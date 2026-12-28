import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import PortalUsageTable from '../PortalUsageTable.vue'

const mobile = ref(false)
vi.mock('@vueuse/core', () => ({ useMediaQuery: () => mobile }))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  const { ref } = await import('vue')
  const { default: zh } = await import('@/i18n/locales/zh/dashboard')
  const t = (key: string) => key === 'usage.upstreamFirstByte' ? zh.usage.upstreamFirstByte : key
  return { ...actual, useI18n: () => ({ locale: ref('en-US'), t }) }
})

function row(first_token_ms: number | null, duration_ms: number | null) {
  return {
    id: `${first_token_ms}-${duration_ms}`,
    created_at: '2026-03-08T00:00:00Z',
    request_type: 'stream',
    billing_mode: 'token',
    input_tokens: 10,
    output_tokens: 20,
    cache_creation_tokens: 0,
    cache_read_tokens: 0,
    actual_cost: 0,
    total_cost: 0,
    first_token_ms,
    duration_ms,
    image_count: 0,
    image_input_tokens: 0,
    image_output_tokens: 0,
  } as any
}

describe('PortalUsageTable latency states', () => {
  beforeEach(() => { mobile.value = false })

  it.each([false, true])('opens timing details for partial capture, including zero (mobile=%s)', async isMobile => {
    mobile.value = isMobile
    const wrapper = mount(PortalUsageTable, {
      attachTo: document.body,
      props: {
        rows: [{ ...row(1_000, 4_000), upstream_first_byte_ms: null, downstream_write_ms: 0 }],
        columns: ['latency', 'tokens'], sortBy: 'created_at', sortOrder: 'desc',
      },
    })
    try {
      const trigger = wrapper.get('[data-testid="usage-timing"]')
      expect(trigger.text()).not.toMatch(/上游首包|FirstToken|1\.00s|—/)
      expect(trigger.text()).toContain('4.00s')
      expect(trigger.text()).toContain('5.0 tok/s')
      expect(wrapper.get('.usage-output-rate').text()).toContain('6.7 tok/s')
      expect(trigger.attributes('aria-expanded')).toBe('false')
      if (isMobile) trigger.element.dispatchEvent(new MouseEvent('click', { detail: 1, bubbles: true }))
      else await trigger.trigger('keydown', { key: 'ArrowDown' })
      await flushPromises()
      expect(trigger.attributes('aria-expanded')).toBe('true')
      const dialog = document.getElementById(trigger.attributes('aria-controls'))!
      expect(Array.from(dialog.querySelectorAll('dd'), el => el.textContent)).toEqual(['—', '1000 ms', '0 ms', '4000 ms', '5.0 tok/s', '6.7 tok/s'])
      expect(dialog.textContent).toContain('usage.upstreamFirstToken')
      expect(dialog.textContent).toContain('usage.timingWriteHint')
      expect(dialog.textContent).toContain('usage.outputTpsHint')
      expect(dialog.textContent).toContain('usage.outputTpsFormula')
      if (!isMobile) expect(document.activeElement).toBe(dialog)
      dialog.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await flushPromises()
      expect(trigger.attributes('aria-expanded')).toBe('false')
      expect(document.activeElement).toBe(trigger.element)
    } finally {
      wrapper.unmount()
    }
  })

  it.each([false, true])('shows upstream first response without inventing a first token or stage estimate (mobile=%s)', async isMobile => {
    mobile.value = isMobile
    const wrapper = mount(PortalUsageTable, {
      props: {
        rows: [{ ...row(null, 80_008), upstream_first_byte_ms: 24_442, downstream_write_ms: 0 }, { ...row(null, 700), output_tokens: 0 }],
        columns: ['latency', 'tokens'], sortBy: 'created_at', sortOrder: 'desc',
      },
    })
    try {
      const [measured, historical] = wrapper.findAll('[data-testid="usage-timing"]')
      expect(measured.text()).toMatch(/上游首包\s*24\.44s/)
      expect(measured.text()).toContain('1m 20s')
      expect(measured.get('b').element.style.color).toBe('rgb(var(--text-warn))')
      expect(measured.text()).not.toMatch(/FirstToken|—/)
      expect(historical.text()).toMatch(/^Duration\s*700ms$/)
      expect(wrapper.find('.usage-output-rate').exists()).toBe(false)
      await measured.trigger('click')
      await flushPromises()
      const dialog = document.getElementById(measured.attributes('aria-controls'))!
      expect(dialog.textContent).toContain('usage.timingFirstByteHint')
      expect(dialog.textContent).toContain('24442 ms')
      expect(dialog.textContent).not.toMatch(/FirstToken|outputPhaseTps|outputTpsFormula/)
      await historical.trigger('keydown', { key: 'ArrowDown' })
      await flushPromises()
      const old = document.getElementById(historical.attributes('aria-controls'))!
      expect(old.textContent).toContain('700 ms')
      expect(old.textContent).not.toMatch(/FirstToken|outputPhaseTps|outputTpsFormula|timingLegacyHint/)
    } finally {
      wrapper.unmount()
    }
  })

  it('retains the original first-token basis on older or uncaptured rows', async () => {
    const wrapper = mount(PortalUsageTable, {
      props: {
        rows: [{ ...row(120, 400), upstream_first_byte_ms: null, downstream_write_ms: null }],
        columns: ['latency'], sortBy: 'created_at', sortOrder: 'desc',
      },
    })
    try {
      const trigger = wrapper.get('[data-testid="usage-timing"]')
      expect(trigger.text()).toContain('usage.latencyFirstToken')
      expect(trigger.text()).not.toContain('上游首包')
      await trigger.trigger('focusin')
      await flushPromises()
      const dialog = document.getElementById(trigger.attributes('aria-controls'))!
      expect(dialog.textContent).toContain('usage.timingLegacyHint')
      expect(dialog.textContent).not.toContain('usage.upstreamFirstToken')
      expect(dialog.textContent).not.toContain('usage.downstreamWrite')
      expect(dialog.textContent).toContain('120 ms')
    } finally {
      wrapper.unmount()
    }
  })

  it.each([false, true])('distinguishes input discounts from measured cache hits (mobile=%s)', (isMobile) => {
    mobile.value = isMobile
    const wrapper = mount(PortalUsageTable, {
      props: {
        rows: [{ ...row(null, 3_000), input_tokens: 5, cache_read_tokens: 95, input_tokens_estimated: true, cache_read_tokens_estimated: true }],
        columns: ['tokens'], sortBy: 'created_at', sortOrder: 'desc',
      },
    })
    expect(wrapper.get('[data-testid="input-tokens-estimated"]').text()).toBe('usage.inputTokensEstimated')
    expect(wrapper.get('[data-testid="cache-read-tokens-estimated"]').text()).toBe('usage.cacheReadTokensEstimated')
    expect(wrapper.find('[data-testid="output-tokens-estimated"]').exists()).toBe(false)
    expect(wrapper.find('.usage-cache-rate').exists()).toBe(false)
    expect(wrapper.get('.usage-cache-read').text()).toBe('95')
    wrapper.unmount()
  })

  it.each([false, true])('shows the measured cache hit rate with cache creation included (mobile=%s)', async (isMobile) => {
    mobile.value = isMobile
    const wrapper = mount(PortalUsageTable, {
      props: {
        rows: [{ ...row(1_000, 3_000), input_tokens: 200, cache_creation_tokens: 300, cache_read_tokens: 500 }],
        columns: ['tokens'], sortBy: 'created_at', sortOrder: 'desc',
      },
    })

    const rate = wrapper.get('[data-testid="usage-cache-hit-rate-badge"]')
    expect(rate.text()).toBe('usage.cacheHitRate 50.00%')
    expect(rate.attributes('title')).toBe('usage.cacheReadRateFormula')
    wrapper.unmount()
  })

  it.each([false, true])('labels estimated output in desktop/mobile usage (mobile=%s)', (isMobile) => {
    mobile.value = isMobile
    const wrapper = mount(PortalUsageTable, {
      props: {
        rows: [{ ...row(1_000, 3_000), output_tokens_estimated: true }, { ...row(2_000, 4_000), output_tokens_estimated: false }],
        columns: ['tokens'], sortBy: 'created_at', sortOrder: 'desc',
      },
    })
    const badges = wrapper.findAll('[data-testid="output-tokens-estimated"]')
    expect(badges).toHaveLength(1)
    expect(badges[0].text()).toBe('usage.outputTokensEstimated')
    expect(badges[0].attributes('title')).toBe('usage.outputTokensEstimatedHint')
    expect(wrapper.findAll('.usage-estimate-note')).toHaveLength(1)
    wrapper.unmount()
  })

  it('shows provider and semantic token icons without losing cache, pricing, or request details', () => {
    const wrapper = mount(PortalUsageTable, {
      props: {
        rows: [{ ...row(1_000, 3_000), model: 'claude-sonnet-4', stream: true, cache_read_tokens: 90, cache_creation_tokens: 5, actual_cost: 0.12, total_cost: 0.24 }],
        columns: ['model', 'type', 'tokens', 'cost'], sortBy: 'created_at', sortOrder: 'desc',
      },
    })
    expect(wrapper.get('.model-icon path').attributes('fill')).toBe('#D97757')
    expect(wrapper.get('.usage-input-icon').attributes('aria-hidden')).toBe('true')
    expect(wrapper.find('.usage-output-icon').exists()).toBe(true)
    expect(wrapper.get('.usage-cache-read').text()).toBe('90')
    expect(wrapper.get('.usage-cache-write').text()).toBe('5')
    expect(wrapper.get('.usage-token-rates').text()).toContain('85.71%')
    expect(wrapper.get('.usage-token-rates').text()).toContain('10.0 tok/s')
    expect(wrapper.get('.usage-actual-cost').text()).toContain('0.12')
    expect(wrapper.get('.usage-standard-cost').text()).toContain('0.24')
    expect(wrapper.find('.usage-request-stream svg').exists()).toBe(true)
    wrapper.unmount()
  })

  it('preserves the four latency health thresholds and a neutral state for missing values', () => {
    const wrapper = mount(PortalUsageTable, {
      props: {
        rows: [row(5_000, 30_000), row(10_000, 60_000), row(30_000, 180_000), row(60_000, 300_000), row(null, null)].map(item => ({ ...item, output_tokens: 0 })),
        columns: ['latency'] as any,
        sortBy: 'created_at',
        sortOrder: 'desc',
      },
    })
    const cells = wrapper.findAll('.usage-latency-values')
    const firstColors = cells.slice(0, 4).map(cell => cell.get('b').element.style.color)
    const durationColors = cells.map(cell => cell.get('b:last-of-type').element.style.color)

    expect(firstColors).toEqual(['rgb(var(--text-ok))', 'rgb(var(--text-warn))', 'rgb(var(--text-warn))', 'rgb(var(--text-err))'])
    expect(durationColors).toEqual(['rgb(var(--text-ok))', 'rgb(var(--text-warn))', 'rgb(var(--text-warn))', 'rgb(var(--text-err))', 'rgb(var(--ink-3))'])
    wrapper.unmount()
  })

  it('renders a mobile card with the full model name in one element', async () => {
    mobile.value = true
    const wrapper = mount(PortalUsageTable, {
      props: {
        rows: [{ ...row(1_000, 3_000), model: 'gpt-6.1-sol', stream: true, api_key: { name: 'pro' } }],
        columns: ['created_at', 'model', 'tokens', 'api_key'],
        sortBy: 'created_at',
        sortOrder: 'desc',
      },
    })
    expect(wrapper.find('table').exists()).toBe(false)
    const model = wrapper.get('.usage-card .usage-model-text')
    expect(model.text()).toBe('gpt-6.1-sol')
    expect(model.element.childElementCount).toBe(0)
    expect(wrapper.get('.usage-card-extra').text()).toContain('pro')
    await wrapper.get('.usage-card .usage-detail-link').trigger('click')
    expect(wrapper.emitted('detail')?.[0]?.[0]).toMatchObject({ model: 'gpt-6.1-sol' })
    wrapper.unmount()
  })

  it('keeps long technical metadata behind an accessible mobile disclosure', () => {
    mobile.value = true
    const wrapper = mount(PortalUsageTable, {
      props: {
        rows: [{ ...row(1_000, 3_000), model: 'gpt-6.1-sol', api_key: { name: 'pro' }, group: { name: 'OpenAI' } }],
        columns: ['created_at', 'model', 'tokens', 'cost', 'api_key', 'group', 'endpoint', 'reasoning_effort'] as any,
        sortBy: 'created_at',
        sortOrder: 'desc',
      },
    })
    const disclosure = wrapper.get('.usage-card-more')
    expect((disclosure.element as HTMLDetailsElement).open).toBe(false)
    expect(disclosure.get('summary').text()).toContain('More fields')
    expect(wrapper.get('.usage-model-text').text()).toBe('gpt-6.1-sol')
    wrapper.unmount()
  })

  it('renders a full provider-qualified model name in the desktop table', () => {
    const wrapper = mount(PortalUsageTable, {
      props: {
        rows: [{ ...row(1_000, 3_000), model: 'deepseek/deepseek-v4-1-flash-1017' }],
        columns: ['model', 'type'],
        sortBy: 'created_at',
        sortOrder: 'desc',
      },
    })
    expect(wrapper.get('.usage-table .usage-model-text').text()).toBe('deepseek/deepseek-v4-1-flash-1017')
    wrapper.unmount()
  })
})
