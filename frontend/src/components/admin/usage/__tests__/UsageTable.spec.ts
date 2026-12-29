const ipGeoMocks = vi.hoisted(() => ({
  getEntry: vi.fn(() => ({ status: 'idle' as const })),
  fetchOne: vi.fn(),
  fetchBatch: vi.fn(),
}))

const appStoreMocks = vi.hoisted(() => ({
  showSuccess: vi.fn(),
  showError: vi.fn(),
}))

vi.mock('@/utils/ipGeoLookup', () => ipGeoMocks)
vi.mock('@/stores/app', () => ({ useAppStore: () => appStoreMocks }))

import { describe, expect, it, vi, beforeEach } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'

import en from '@/i18n/locales/en/admin/resources'
import zh from '@/i18n/locales/zh/admin/resources'
import UsageTable from '../UsageTable.vue'
import PortalUsageDetail from '@/components/portal/PortalUsageDetail.vue'
import type { ChatAuxiliaryUsage, UsageLog } from '@/types'

let locale: 'en' | 'zh' = 'en'
const localizedMessages: Record<'en' | 'zh', Record<string, string>> = {
  en: {
    'admin.usage.longContext': en.usage.longContext,
    'admin.usage.longContextPricingTooltip': en.usage.longContextPricingTooltip,
    'admin.usage.serviceTierDowngraded': en.usage.serviceTierDowngraded,
    'admin.usage.requestedServiceTier': en.usage.requestedServiceTier,
    'admin.usage.upstreamServiceTier': en.usage.upstreamServiceTier,
    'admin.usage.billedServiceTier': en.usage.billedServiceTier,
  },
  zh: {
    'admin.usage.longContext': zh.usage.longContext,
    'admin.usage.longContextPricingTooltip': zh.usage.longContextPricingTooltip,
    'admin.usage.serviceTierDowngraded': zh.usage.serviceTierDowngraded,
    'admin.usage.requestedServiceTier': zh.usage.requestedServiceTier,
    'admin.usage.upstreamServiceTier': zh.usage.upstreamServiceTier,
    'admin.usage.billedServiceTier': zh.usage.billedServiceTier,
  },
}

const messages: Record<string, string> = {
  'admin.usage.sessionMarkerAriaLabel': 'Session marker {number}',
  'admin.usage.accountSwitchWarning': 'Upstream account switched in the same session: {previous} → {current}',
  'usage.outputTps': 'Output TPS',
  'admin.usage.userDeletedBadge': 'Deleted',
  'usage.costDetails': 'Cost Breakdown',
  'usage.tokenDetails': 'Token Breakdown',
  'admin.usage.inputCost': 'Input Cost',
  'admin.usage.outputCost': 'Output Cost',
  'admin.usage.cacheCreationCost': 'Cache Creation Cost',
  'admin.usage.cacheReadCost': 'Cache Read Cost',
  'admin.usage.inputTokens': 'Input Tokens',
  'admin.usage.outputTokens': 'Output Tokens',
  'admin.usage.cacheCreationTokens': 'Cache Creation Tokens',
  'admin.usage.cacheCreation5mTokens': 'Cache Write',
  'admin.usage.cacheCreation1hTokens': 'Cache Write',
  'admin.usage.cacheReadTokens': 'Cache Read Tokens',
  'usage.inputTokenPrice': 'Input price',
  'usage.outputTokenPrice': 'Output price',
  'usage.perMillionTokens': '/ 1M tokens',
  'usage.serviceTier': 'Service tier',
  'usage.reasoningEffortSources.default': 'Gateway default',
  'usage.serviceTierPriority': 'Fast',
  'usage.serviceTierUltrafast': 'Ultrafast',
  'usage.serviceTierFlex': 'Flex',
  'usage.serviceTierStandard': 'Standard',
  'usage.cacheTtlOverriddenLabel': 'TTL Override',
  'usage.cacheTtlOverridden5m': 'Billed as 5m',
  'usage.cacheTtlOverridden1h': 'Billed as 1h',
  'usage.totalTokens': 'Total Tokens',
  'usage.cacheReadRate': 'Cache Read Rate',
  'usage.cacheReadRateFormula': 'Cache Read ÷ (Input + Cache Creation + Cache Read)',
  'usage.outputPhaseTps': 'Output-phase TPS',
  'usage.rate': 'Rate',
  'usage.accountMultiplier': 'Account rate',
  'usage.original': 'Original',
  'usage.userBilled': 'User billed',
  'usage.accountBilled': 'Account billed',
  'usage.imageUnit': ' images',
  'usage.imageCount': 'Image count',
  'usage.imageBillingSize': 'Billing size',
  'usage.imageInputSize': 'Input size',
  'usage.imageOutputSize': 'Output size',
  'usage.imageSizeSource': 'Size source',
  'usage.imageSizeBreakdown': 'Size breakdown',
  'usage.imageSizeSourceOutput': 'Upstream output',
  'usage.imageSizeSourceInput': 'Request input',
  'usage.imageSizeSourceDefault': 'Default billing tier',
  'usage.imageSizeSourceLegacy': 'Legacy record',
  'usage.imageSizeSourceMissing': 'Not recorded',
  'usage.imageSizeNotRecorded': 'not recorded',
  'usage.imageSizeLegacyUnstandardized': 'legacy unstandardized',
  'usage.imageSizeUnknown': 'unknown',
  'usage.imageUnitPrice': 'Per-image price',
  'usage.imageTotalPrice': 'Image total price',
  'usage.stream': 'Stream',
  'usage.sync': 'Sync',
  'usage.nativeCompactionV2': 'Compaction',
  'admin.usage.billingModeToken': 'Token',
  'admin.usage.billingModePerRequest': 'Per request',
  'admin.usage.billingModeImage': 'Image',
	'admin.usage.requestIdCopied': 'Request ID copied',
	'admin.usage.upstreamRequestIdCopied': 'Upstream ID copied',
	'keys.copied': 'Copied',
	'keys.copyToClipboard': 'Copy to clipboard',
	'common.copyFailed': 'Copy failed',
	'usage.requestedModel': 'Requested',
	'usage.sentUpstreamModel': 'Sent upstream',
	'usage.upstreamResponseModel': 'Upstream response',
	'usage.modelVariant': 'Possible version variant',
	'usage.modelMismatch': 'Different model',
	'usage.outputTpsShort': 'Output',
	'usage.outputTpsFormula': 'Output tokens ÷ (total duration − time to first token)',
	'usage.latencyFirstToken': 'First',
	'usage.latencyDuration': 'Total',
}

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      locale: { get value() { return locale } },
      t: (key: string, params?: Record<string, unknown>) => {
        let message = localizedMessages[locale][key] ?? messages[key] ?? key
        for (const [name, value] of Object.entries(params ?? {})) {
          message = message.replace(`{${name}}`, String(value))
        }
        return message
      },
    }),
  }
})

const DataTableStub = {
  props: ['data'],
  template: `
    <div>
      <div v-for="row in data" :key="row.request_id" :data-request-id="row.request_id">
        <slot name="cell-model" :row="row" :value="row.model" />
        <slot name="cell-reasoning_effort" :row="row" :value="row.reasoning_effort" />
        <slot name="cell-reasoning_effort_source" :row="row" />
        <slot name="cell-billing_mode" :row="row" />
        <slot name="cell-tokens" :row="row" />
        <slot name="cell-cost" :row="row" />
        <slot name="cell-latency" :row="row" />
        <slot name="cell-request_id" :row="row" />
        <slot name="cell-upstream_request_id" :row="row" />
      </div>
    </div>
  `,
}

const baseImageRow = {
  request_id: 'req-admin-image',
  model: 'gpt-image-2',
  actual_cost: 0.4,
  total_cost: 0.4,
  account_rate_multiplier: 1,
  rate_multiplier: 1,
  service_tier: null,
  input_cost: 0,
  output_cost: 0,
  cache_creation_cost: 0,
  cache_read_cost: 0,
  input_tokens: 0,
  output_tokens: 0,
  cache_creation_tokens: 0,
  cache_read_tokens: 0,
  cache_creation_5m_tokens: 0,
  cache_creation_1h_tokens: 0,
  cache_ttl_overridden: false,
  billing_mode: 'image',
  image_count: 2,
  image_size: '2K',
  image_input_size: null,
  image_output_size: null,
  image_size_source: null,
  image_size_breakdown: null,
  session_account_switched: false,
}

function tooltipFor(trigger: VueWrapper) {
  const id = trigger.attributes('aria-controls')
  const tooltip = id ? document.getElementById(id) : null
  if (!(tooltip instanceof HTMLDivElement)) {
    throw new Error(`tooltip not found for trigger ${trigger.attributes('data-testid')}`)
  }
  return tooltip
}

async function openUsageDetails(wrapper: VueWrapper, testId: string) {
  const trigger = wrapper.get(`[data-testid="${testId}"]`)
  await trigger.trigger('click')
  await flushPromises()
  return { trigger, tooltip: tooltipFor(trigger) }
}

it('shows zero-output diagnosis for both token and media rows', () => {
  const wrapper = mount(UsageTable, {
    props: {
      data: [
        { ...baseImageRow, output_tokens: 0, zero_output_reason: 'media' },
        { ...baseImageRow, image_count: 0, billing_mode: 'token', output_tokens: 0, zero_output_reason: 'unknown' },
        { ...baseImageRow, image_count: 0, billing_mode: 'token', output_tokens: 1, zero_output_reason: 'refusal' }
      ],
      loading: false,
      columns: []
    },
    global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true, Teleport: true } }
  })
  expect(wrapper.text()).toContain('cacheStats.reasons.media')
  expect(wrapper.text()).toContain('cacheStats.reasons.unknown')
  expect(wrapper.text()).not.toContain('cacheStats.reasons.refusal')
  wrapper.unmount()
})

describe('admin UsageTable TPS metrics', () => {
  it('shows the stage estimate and keeps the average based on total duration', async () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [{ ...baseImageRow, image_count: 0, billing_mode: 'token', output_tokens: 100,
          duration_ms: 2_000, first_token_ms: 1_500, upstream_first_byte_ms: 90, downstream_write_ms: 7 }],
        loading: false,
        columns: [],
      },
      global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true } },
    })
    try {
      const trigger = wrapper.get('[data-testid="usage-timing"]')
      expect(trigger.text()).toContain('usage.upstreamFirstByte90ms')
      expect(trigger.text()).not.toMatch(/FirstToken|1\.50s/)
      expect(trigger.text()).toContain('50.0 tok/s')
      expect(trigger.get('[data-testid="stage-tps"]').text()).toBe('200.0 tok/s')
      trigger.element.parentElement!.dispatchEvent(new MouseEvent('mouseenter'))
      await flushPromises()
      expect(trigger.attributes('aria-expanded')).toBe('true')
      const dialog = document.getElementById(trigger.attributes('aria-controls'))!
      expect(Array.from(dialog.querySelectorAll('dd'), el => el.textContent)).toEqual(['90 ms', '1500 ms', '7 ms', '2000 ms', '50.0 tok/s', '200.0 tok/s'])
      expect(dialog.textContent).toContain('usage.timingWriteHint')
    } finally {
      wrapper.unmount()
    }
  })

  it.each([
    { tokens: 120, first: 1597, duration: 1997, stage: '300.0 tok/s', overall: '60.1 tok/s' },
    { tokens: 51, first: 1913, duration: 2073, stage: null, overall: '24.6 tok/s' },
  ])('filters short generation windows for $tokens tokens without hiding total TPS', ({ tokens, first, duration, stage, overall }) => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [{ ...baseImageRow, image_count: 0, billing_mode: 'token', output_tokens: tokens, duration_ms: duration, first_token_ms: first }],
        loading: false,
        columns: [],
      },
      global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true, Teleport: true } },
    })

    if (stage) expect(wrapper.get('[data-testid="stage-tps"]').text()).toBe(stage)
    else expect(wrapper.find('[data-testid="stage-tps"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="output-tps"]').text()).toBe(overall)
    wrapper.unmount()
  })

  it('shows total-duration output TPS alongside first-token and total latency', () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [{
          request_id: 'req-tps',
          session_account_switched: false,
          input_tokens: 3951,
          output_tokens: 1604,
          cache_creation_tokens: 0,
          cache_read_tokens: 68992,
          duration_ms: 37475,
          first_token_ms: 36644,
          billing_mode: 'token',
        }],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    const text = wrapper.text()
    expect(text).toContain('First36.64s')
    expect(text).toContain('Total37.48s')
    expect(wrapper.get('[data-testid="output-tps"]').text()).toBe('42.8 tok/s')
    expect(text).not.toContain('Overall')
  })

  it('colors the bar from the response, independently of the effective first token', () => {
    const row = { ...baseImageRow, image_count: 0, billing_mode: 'token', output_tokens: 100, duration_ms: 80_008 }
    const wrapper = mount(UsageTable, {
      props: {
        data: [
          { ...row, first_token_ms: null, upstream_first_byte_ms: 24_442 },
          { ...row, request_id: 'different-origins', first_token_ms: 65_000, upstream_first_byte_ms: 0 },
        ],
        loading: false, columns: [],
      },
      global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true } },
    })
    const [missing, measured] = wrapper.findAll('[data-testid="usage-timing"]')
    expect(missing.text()).toContain('usage.upstreamFirstByte24.44s')
    expect(missing.text()).toContain('Total1m 20s')
    expect(missing.find('.from-amber-400').exists()).toBe(true)
    expect(measured.text()).toContain('usage.upstreamFirstByte0ms')
    expect(measured.find('.from-emerald-500').exists()).toBe(true)
    expect(wrapper.text()).toContain('Output 6.7 tok/s')
    wrapper.unmount()
  })

  it('opens the duration without substituting the first byte for a missing token', async () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [{
          request_id: 'req-tps-no-first-token',
          session_account_switched: false,
          input_tokens: 1,
          output_tokens: 100,
          cache_creation_tokens: 0,
          cache_read_tokens: 0,
          duration_ms: 2000,
          first_token_ms: null,
          upstream_first_byte_ms: null,
          downstream_write_ms: 0,
          billing_mode: 'token',
        }],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    const text = wrapper.text()
    expect(wrapper.get('[data-testid="output-tps"]').text()).toBe('50.0 tok/s')
    expect(text).not.toContain('Output —')
    const trigger = wrapper.get('[data-testid="usage-timing"]')
    expect(trigger.text()).toContain('Total2.00s')
    expect(trigger.text()).not.toMatch(/First|—/)
    await trigger.trigger('click')
    await flushPromises()
    const details = wrapper.get('#' + trigger.attributes('aria-controls')).text()
    expect(details).toContain('2000 ms')
    expect(details).toContain('0 ms')
    expect(details).not.toContain('usage.upstreamFirstToken')
    expect(details).not.toContain('Output-phase TPS')
    expect(text).not.toContain('Overall')
    wrapper.unmount()
  })
})

describe('admin UsageTable tooltip', () => {
  it('shows the two OpenAI cache-write buckets without Anthropic lifetime labels', async () => {
    const row = { ...baseImageRow, image_count: 0, billing_mode: 'token', cache_creation_tokens: 2399, cache_creation_30m_tokens: 9, cache_creation_12h_tokens: 2390 }
    const wrapper = mount(UsageTable, {
      props: { data: [row], loading: false, columns: [] },
      global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true, Teleport: true } },
    })
    try {
      await wrapper.find('.group.relative').trigger('mouseenter')
      await nextTick()
      const text = wrapper.get('.fixed').text()
      expect(text).toContain('30m')
      expect(text).toContain('12h')
      expect(text).toContain('2,390')
      expect(text).not.toContain('5m')
      expect(text).not.toMatch(/\b1h\b/)
    } finally {
      wrapper.unmount()
    }
  })

  it('shows output TPS in the latency cell using total duration', () => {
    const row = { ...baseImageRow, image_count: 0, billing_mode: 'token', output_tokens: 1000, duration_ms: 20_000, first_token_ms: 10_000 }
    const wrapper = mount(UsageTable, {
      props: {
        data: [row, { ...row, request_id: 'no-duration', duration_ms: null }, { ...row, request_id: 'image', image_count: 1 }],
        loading: false,
        columns: [{ key: 'latency', label: 'Latency' }],
      },
      global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true, Teleport: true } },
    })
    expect(wrapper.findAll('[data-testid="output-tps"]').map(cell => cell.text())).toEqual(['50.0 tok/s'])
    expect(wrapper.text()).toContain('Output TPS')
  })

  beforeEach(() => {
    locale = 'en'
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({
      x: 0,
      y: 0,
      top: 20,
      left: 20,
      right: 120,
      bottom: 40,
      width: 100,
      height: 20,
      toJSON: () => ({}),
    } as DOMRect)
  })

  it.each([
    ['en', 'Long context', 'Long-context pricing was applied. Input and output rates depend on the pricing tier, not a uniform multiplier.'],
    ['zh', '长上下文', '已应用长上下文计费。输入和输出费率取决于定价档位，并非统一倍率。'],
  ] as const)('marks only applied long-context billing with localized text in %s', (language, label, tooltip) => {
    locale = language
    const wrapper = mount(UsageTable, {
      props: {
        data: [
          {
            ...baseImageRow,
            request_id: 'req-long-context-enabled',
            long_context_billing_applied: true,
          },
          {
            ...baseImageRow,
            request_id: 'req-long-context-disabled',
            long_context_billing_applied: false,
          },
          {
            ...baseImageRow,
            request_id: 'req-long-context-absent',
          },
        ],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    expect(wrapper.findAll('[data-testid="long-context-billing-marker"]')).toHaveLength(1)
    const marker = wrapper.get('[data-request-id="req-long-context-enabled"] [data-testid="long-context-billing-marker"]')
    expect(marker.text()).toBe(label)
    expect(marker.attributes('title')).toBe(tooltip)
    expect(wrapper.find('[data-request-id="req-long-context-disabled"] [data-testid="long-context-billing-marker"]').exists()).toBe(false)
    expect(wrapper.find('[data-request-id="req-long-context-absent"] [data-testid="long-context-billing-marker"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('x2')
  })

  it('keeps the request type badge and adds a separate badge only for native compaction rows', () => {
    const DataTableStreamStub = {
      props: ['data'],
      template: `
        <div>
          <div v-for="row in data" :key="row.request_id">
            <slot name="cell-stream" :row="row" />
          </div>
        </div>
      `,
    }
    const wrapper = mount(UsageTable, {
      props: {
        data: [
          {
            ...baseImageRow,
            request_id: 'req-compaction-stream',
            request_type: 'stream',
            stream: true,
            native_compaction_v2: true,
          },
          {
            ...baseImageRow,
            request_id: 'req-historical-sync',
            request_type: 'sync',
            stream: false,
            native_compaction_v2: false,
          },
        ],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStreamStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    const requestBadges = wrapper.findAll('[data-testid="request-type-badge"]')
    expect(requestBadges).toHaveLength(2)
    expect(requestBadges[0].text()).toBe('Stream')
    expect(requestBadges[1].text()).toBe('Sync')
    expect(wrapper.findAll('[data-testid="native-compaction-badge"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="native-compaction-badge"]').text()).toBe('Compaction')
  })

  it.each([
    [0, '0.0x'],
    [0.5, '0.50x'],
    [undefined, '1.00x'],
  ])('shows the stored user rate %s in cost details', async (rate, expected) => {
    const wrapper = mount(UsageTable, {
      attachTo: document.body,
      props: { data: [{ ...baseImageRow, rate_multiplier: rate }], loading: false, columns: [] },
      global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true } },
    })
    try {
      const { tooltip } = await openUsageDetails(wrapper, 'usage-cost-details-trigger')
      const rateLabel = Array.from(tooltip.querySelectorAll('span')).find(span => span.textContent === 'Rate')!
      expect(rateLabel.parentElement?.textContent).toContain(expected)
    } finally {
      wrapper.unmount()
    }
  })

  it('keeps the cost tooltip inside a narrow mobile viewport', async () => {
    const originalWidth = window.innerWidth
    const rectSpy = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      // 浮层宽 260，触发图标贴在 375px 视口右侧
      if (this.classList.contains('fixed')) return { left: 0, top: 0, right: 260, bottom: 200, width: 260, height: 200 } as DOMRect
      return { left: 340, top: 100, right: 356, bottom: 116, width: 16, height: 16 } as DOMRect
    })
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 375 })
    const wrapper = mount(UsageTable, {
      props: { data: [{ ...baseImageRow, billing_mode: 'token', image_count: 0, input_cost: 0.01, input_tokens: 100 }], loading: false, columns: [] },
      global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true, Teleport: true } },
    })
    try {
      const triggers = wrapper.findAll('.group.relative')
      await triggers[triggers.length - 1].trigger('mouseenter')
      await nextTick()
      await nextTick()
      const style = wrapper.get('.fixed').attributes('style') ?? ''
      const left = Number(style.match(/left:\s*([\d.]+)px/)?.[1])
      const top = Number(style.match(/top:\s*([\d.]+)px/)?.[1])
      expect(left).toBeGreaterThanOrEqual(0)
      expect(left + 260).toBeLessThanOrEqual(375)
      expect(top).toBeGreaterThanOrEqual(0)
      expect(top + 200).toBeLessThanOrEqual(window.innerHeight)
    } finally {
      wrapper.unmount()
      rectSpy.mockRestore()
      Object.defineProperty(window, 'innerWidth', { configurable: true, value: originalWidth })
    }
  })

  it('shows service tier and billing breakdown in cost tooltip', async () => {
    const row = {
      request_id: 'req-admin-1',
      session_account_switched: false,
      actual_cost: 0.092883,
      total_cost: 0.092883,
      account_rate_multiplier: 1,
      rate_multiplier: 1,
      service_tier: 'priority',
      input_cost: 0.020285,
      output_cost: 0.00303,
      cache_creation_cost: 0,
      cache_read_cost: 0.069568,
      input_tokens: 4057,
      output_tokens: 101,
    }

    const wrapper = mount(UsageTable, {
      attachTo: document.body,
      props: {
        data: [row],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
        },
      },
    })
    try {
      const { tooltip } = await openUsageDetails(wrapper, 'usage-cost-details-trigger')
      const text = tooltip.textContent ?? ''
      expect(text).toContain('Service tier')
      expect(text).toContain('Fast')
      expect(text).toContain('Rate')
      expect(text).toContain('1.00x')
      expect(text).toContain('Account rate')
      expect(text).toContain('User billed')
      expect(text).toContain('Account billed')
      expect(text).toContain('$0.092883')
      expect(text).toContain('$5.0000 / 1M tokens')
      expect(text).toContain('$30.0000 / 1M tokens')
      expect(text).toContain('$0.069568')
    } finally {
      wrapper.unmount()
    }
  })

  it.each(['token', 'image', 'per_request'])('keeps eight decimal places in %s cost details', async (billingMode) => {
    const row = {
      ...baseImageRow,
      billing_mode: billingMode,
      image_count: billingMode === 'image' ? 2 : 0,
      input_cost: 0.00000001,
      image_input_cost: 0.00000002,
      output_cost: 0.00000003,
      image_output_cost: 0.00000004,
      cache_creation_cost: 0.00000005,
      cache_read_cost: 0.00000006,
      total_cost: 0.00000022,
      actual_cost: 0.00000042,
      account_stats_cost: 0.00000012,
      account_rate_multiplier: 1.5,
    }
    const wrapper = mount(UsageTable, {
      attachTo: document.body,
      props: { data: [row], loading: false, columns: [] },
      global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true } },
    })
    try {
      const { tooltip } = await openUsageDetails(wrapper, 'usage-cost-details-trigger')
      const amounts = Array.from(tooltip.querySelectorAll('span')).map(span => span.textContent?.trim() ?? '')
      expect(amounts).toEqual(expect.arrayContaining([
        '$0.00000001', '$0.00000002', '$0.00000003', '$0.00000004',
        '$0.00000005', '$0.00000006', '$0.00000022', '$0.00000042', '$0.00000018',
      ]))
      if (billingMode === 'image') expect(amounts).toContain('$0.00000011')
    } finally {
      wrapper.unmount()
    }
  })

  it('uses eight decimal places for missing cost values', async () => {
    const wrapper = mount(UsageTable, {
      attachTo: document.body,
      props: {
        data: [{ ...baseImageRow, billing_mode: 'per_request', image_count: 0, total_cost: undefined, actual_cost: undefined }],
        loading: false,
        columns: [],
      },
      global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true } },
    })
    try {
      const { tooltip } = await openUsageDetails(wrapper, 'usage-cost-details-trigger')
      const amounts = Array.from(tooltip.querySelectorAll('span')).map(span => span.textContent?.trim() ?? '').filter(text => text.startsWith('$'))
      expect(amounts).toEqual(['$0.00000000', '$0.00000000', '$0.00000000', '$0.00000000'])
    } finally {
      wrapper.unmount()
    }
  })

  it('opens the token details tooltip with full token, cache, rate, and total information', async () => {
    const row = {
      ...baseImageRow,
      request_id: 'req-token-details',
      image_count: 0,
      billing_mode: 'token',
      input_tokens: 1200,
      output_tokens: 300,
      cache_creation_tokens: 25,
      cache_creation_5m_tokens: 25,
      cache_creation_1h_tokens: 0,
      cache_read_tokens: 500,
      cache_ttl_overridden: false,
      duration_ms: 20_000,
      first_token_ms: 5_000,
    }
    const wrapper = mount(UsageTable, {
      attachTo: document.body,
      props: { data: [row], loading: false, columns: [] },
      global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true } },
    })

    try {
      const { trigger, tooltip } = await openUsageDetails(wrapper, 'usage-token-details-trigger')
      const text = tooltip.textContent ?? ''
      expect(trigger.attributes('aria-expanded')).toBe('true')
      expect(tooltip.getAttribute('role')).toBe('dialog')
      expect(text).toContain('Token Breakdown')
      expect(text).toContain('Input Tokens')
      expect(text).toContain('1,200')
      expect(text).toContain('Output Tokens')
      expect(text).toContain('300')
      expect(text).toContain('Cache Write')
      expect(text).toContain('5m')
      expect(text).toContain('25')
      expect(text).toContain('Cache Read Tokens')
      expect(text).toContain('500')
      expect(text).toContain('Cache Read Rate')
      expect(text).toContain('Output-phase TPS')
      expect(text).toContain('Total Tokens')
      expect(text).toContain('2,025')
    } finally {
      wrapper.unmount()
    }
  })

  it.each([
    [0, 25, 'R-5m', 'Billed as 5m'],
    [25, 0, 'R-1H', 'Billed as 1h'],
  ] as const)('matches the TTL override marker and explanation to the %s 1h-token count', async (
    cacheCreation1hTokens, cacheCreation5mTokens, marker, explanation,
  ) => {
    const row = {
      ...baseImageRow,
      request_id: `req-ttl-${marker}`,
      billing_mode: 'token',
      cache_creation_tokens: cacheCreation1hTokens + cacheCreation5mTokens,
      cache_creation_5m_tokens: cacheCreation5mTokens,
      cache_creation_1h_tokens: cacheCreation1hTokens,
      cache_ttl_overridden: true,
    }
    const wrapper = mount(UsageTable, {
      attachTo: document.body,
      props: { data: [row], loading: false, columns: [] },
      global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true } },
    })

    try {
      const { tooltip } = await openUsageDetails(wrapper, 'usage-token-details-trigger')
      expect(tooltip.textContent).toContain('TTL Override')
      expect(tooltip.textContent).toContain(marker)
      expect(tooltip.textContent).toContain(explanation)
    } finally {
      wrapper.unmount()
    }
  })

  it('shows requested and upstream models separately for admin rows', () => {
    const row = {
      request_id: 'req-admin-model-1',
      session_account_switched: false,
      model: 'claude-sonnet-4',
      upstream_model: 'claude-sonnet-4-20250514',
      actual_cost: 0,
      total_cost: 0,
      account_rate_multiplier: 1,
      rate_multiplier: 1,
      input_cost: 0,
      output_cost: 0,
      cache_creation_cost: 0,
      cache_read_cost: 0,
      input_tokens: 0,
      output_tokens: 0,
    }

    const wrapper = mount(UsageTable, {
      props: {
        data: [row],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    const text = wrapper.text()
    expect(text).toContain('claude-sonnet-4')
    expect(text).toContain('claude-sonnet-4-20250514')
  })

  it.each([
    ['shows', 'gpt-5.5-2026-01-01', true],
    ['hides', null, false],
  ])('%s the actual response model for user rows', (_label, responseModel, visible) => {
    const row = {
      request_id: 'req-user-model-1',
      model: 'gpt-5.5',
      response_model: responseModel,
      actual_cost: 0,
      total_cost: 0,
      rate_multiplier: 1,
      input_cost: 0,
      output_cost: 0,
      cache_creation_cost: 0,
      cache_read_cost: 0,
      input_tokens: 0,
      output_tokens: 0,
    }

    const wrapper = mount(UsageTable, {
      props: {
        data: [row],
        loading: false,
        columns: [],
        showAccountBilling: false,
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    const text = wrapper.text()
    expect(text).toContain('gpt-5.5')
    expect(text.includes('gpt-5.5-2026-01-01')).toBe(visible)
  })

  it('shows requested and forwarded reasoning effort separately when they differ', () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [{
          request_id: 'req-admin-effort-1',
          session_account_switched: false,
          model: 'gpt-5.4',
          reasoning_effort: 'max',
          upstream_reasoning_effort: 'xhigh',
        }],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    const text = wrapper.text()
    expect(text).toContain('Max')
    expect(text).toContain('XHigh')
    expect(text).toContain('↳')
  })

  it('shows gateway default separately without inventing a requested effort', () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [{
          request_id: 'req-default-effort',
          model: 'gpt-6.1-sol',
          reasoning_effort_source: 'default',
          upstream_reasoning_effort: 'medium',
        }],
        loading: false,
        columns: [],
      },
      global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true, Teleport: true } },
    })
    expect(wrapper.get('[data-testid="reasoning-effort-cell"]').text()).toMatch(/^-\s*↳Medium$/)
    expect(wrapper.text()).toContain('Gateway default')
  })

  it('shows a single reasoning effort when requested matches forwarded', () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [{
          request_id: 'req-admin-effort-2',
          session_account_switched: false,
          model: 'gpt-5.6-sol',
          reasoning_effort: 'max',
        }],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    const text = wrapper.text()
    expect(text).toContain('Max')
    expect(text).not.toContain('↳')
  })

  it('hides mapped reasoning effort for user rows that only have the requested value', () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [{
          request_id: 'req-user-effort-1',
          session_account_switched: false,
          model: 'gpt-5.4',
          reasoning_effort: 'max',
        }],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    expect(wrapper.text()).toContain('Max')
    expect(wrapper.text()).not.toContain('XHigh')
    expect(wrapper.text()).not.toContain('↳')
  })

	it.each([
		{
			name: 'possible version variant',
			responseModel: 'gpt-5.5-2026-08-01',
			expectedBadge: 'Possible version variant',
		},
		{
			name: 'different upstream model',
			responseModel: 'gpt-5.4',
			expectedBadge: 'Different model',
		},
	])('shows a compact upstream response audit marker for $name', ({ responseModel, expectedBadge }) => {
		const wrapper = mount(UsageTable, {
			props: {
				data: [{
					request_id: `req-${responseModel}`,
					session_account_switched: false,
					model: 'gpt-5.6-sol',
					upstream_model: 'gpt-5.5',
					model_mapping_chain: 'gpt-5.6-sol→gpt-5.5',
					upstream_response_model: responseModel,
					upstream_model_mismatch: true,
				}],
				loading: false,
				columns: [],
			},
			global: {
				stubs: {
					DataTable: DataTableStub,
					EmptyState: true,
					Icon: true,
					Teleport: true,
				},
			},
		})

		const text = wrapper.text()
		expect(text).toContain('gpt-5.6-sol')
		expect(text).toContain('gpt-5.5')
		expect(text).toContain(responseModel)
		expect(text).toContain(expectedBadge)
	})

	it.each([
		{ sent: 'gemini-4-carbon-high', responseModel: 'gemini-4-carbon', expectedBadge: 'Possible version variant' },
		{ sent: 'gemini-4-neon-xhigh', responseModel: 'gemini-4-neon', expectedBadge: 'Possible version variant' },
		{ sent: 'gemini-4-neon-high', responseModel: 'gemini-4-neon-low', expectedBadge: 'Different model' },
		{ sent: 'gemini-4-carbon-high', responseModel: 'gemini-4-neon', expectedBadge: 'Different model' },
	])('classifies legacy Gemini tier audit rows $sent -> $responseModel', ({ sent, responseModel, expectedBadge }) => {
		const wrapper = mount(UsageTable, {
			props: {
				data: [{
					request_id: `req-${sent}-${responseModel}`,
					model: sent,
					upstream_model: sent,
					upstream_response_model: responseModel,
					upstream_model_mismatch: true,
				}],
				loading: false,
				columns: [],
			},
			global: {
				stubs: {
					DataTable: DataTableStub,
					EmptyState: true,
					Icon: true,
					Teleport: true,
				},
			},
		})

		const text = wrapper.text()
		expect(text).toContain(responseModel)
		expect(text).toContain(expectedBadge)
	})

  it.each([
    {
      name: 'defaulted row',
      row: {
        ...baseImageRow,
        request_id: 'req-admin-default-image',
        image_size: '2K',
        image_input_size: 'auto',
        image_output_size: null,
        image_size_source: 'default',
      },
      expected: ['2K', 'Default billing tier', 'auto', 'unknown'],
    },
    {
      name: 'output-sourced row',
      row: {
        ...baseImageRow,
        request_id: 'req-admin-output-image',
        image_size: '4K',
        image_input_size: '1024x1024',
        image_output_size: '3840x2160',
        image_size_source: 'output',
        image_size_breakdown: { '4K': 1 },
      },
      expected: ['4K', 'Upstream output', '1024x1024', '3840x2160', '4K x 1'],
    },
    {
      name: 'input-sourced row',
      row: {
        ...baseImageRow,
        request_id: 'req-admin-input-image',
        image_size: '1K',
        image_input_size: '1024x1024',
        image_output_size: null,
        image_size_source: 'input',
      },
      expected: ['1K', 'Request input', '1024x1024', 'unknown'],
    },
    {
      name: 'legacy unstandardized row',
      row: {
        ...baseImageRow,
        request_id: 'req-admin-legacy-unstandardized-image',
        image_size: '512x512',
        image_input_size: null,
        image_output_size: null,
        image_size_source: null,
      },
      expected: ['legacy unstandardized: 512x512', 'Legacy record', 'unknown'],
    },
  ])('shows image usage metadata for $name', async ({ row, expected }) => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [row],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    await wrapper.find('.group.relative').trigger('mouseenter')
    await nextTick()

    const text = wrapper.text()
    expect(text).toContain('Image count')
    expect(text).toContain('Billing size')
    expect(text).toContain('Size source')
    expect(text).toContain('Input size')
    expect(text).toContain('Output size')
    expect(text).toContain('Per-image price')
    expect(text).toContain('Image total price')
    for (const value of expected) {
      expect(text).toContain(value)
    }
  })

  it('displays historical image rows with missing billing_mode as image usage without a 2K fallback', async () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [
          {
            ...baseImageRow,
            request_id: 'req-admin-legacy-missing-image',
            billing_mode: null,
            image_size: null,
            image_input_size: null,
            image_output_size: null,
            image_size_source: null,
            image_size_breakdown: null,
          },
        ],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    await wrapper.find('.group.relative').trigger('mouseenter')
    await nextTick()

    const text = wrapper.text()
    expect(text).toContain('Image')
    expect(text).toContain('Image count')
    expect(text).toContain('Per-image price')
    expect(text).toContain('not recorded')
    expect(text).not.toContain('(2K)')
  })
})

describe('admin UsageTable request ID column', () => {
  beforeEach(() => {
    appStoreMocks.showSuccess.mockReset()
    appStoreMocks.showError.mockReset()
  })

  it('renders and copies the request ID', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })

    const wrapper = mount(UsageTable, {
      props: {
        data: [{ ...baseImageRow, request_id: 'req-admin-visible-id' }],
        loading: false,
        columns: [{ key: 'request_id', label: 'Request ID' }],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    expect(wrapper.text()).toContain('req-admin-visible-id')
    await wrapper.get('button[title="Copy to clipboard"]').trigger('click')

    expect(writeText).toHaveBeenCalledWith('req-admin-visible-id')
    expect(appStoreMocks.showSuccess).toHaveBeenCalledWith('Request ID copied')
  })

  it('renders and copies the upstream ID', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })

    const wrapper = mount(UsageTable, {
      props: {
        data: [{ ...baseImageRow, request_id: '', upstream_request_id: '20260903082826779695' }],
        loading: false,
        columns: [{ key: 'upstream_request_id', label: 'Upstream ID' }],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    expect(wrapper.text()).toContain('20260903082826779695')
    const copyButtons = wrapper.findAll('button[title="Copy to clipboard"]')
    expect(copyButtons).toHaveLength(1)
    await copyButtons[0].trigger('click')

    expect(writeText).toHaveBeenCalledWith('20260903082826779695')
    expect(appStoreMocks.showSuccess).toHaveBeenCalledWith('Upstream ID copied')
  })
})

describe('admin UsageTable IP geolocation batch toolbar', () => {
  const DataTableStubWithIp = {
    props: ['data'],
    template: `
      <div>
        <div v-for="row in data" :key="row.request_id">
          <slot name="cell-ip_address" :row="row" />
        </div>
      </div>
    `,
  }

  beforeEach(() => {
    ipGeoMocks.getEntry.mockReset()
    ipGeoMocks.fetchOne.mockReset()
    ipGeoMocks.fetchBatch.mockReset()
    ipGeoMocks.getEntry.mockReturnValue({ status: 'idle' })
  })

  it('does not render the batch toolbar when the ip_address column is not visible', () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [{ request_id: 'r1', ip_address: '8.8.8.8', session_account_switched: false }],
        loading: false,
        columns: [],
      },
      global: { stubs: { DataTable: DataTableStubWithIp, EmptyState: true, Teleport: true } },
    })
    expect(wrapper.text()).not.toContain('usage.ipGeo.batchFetch')
  })

  it('renders the batch toolbar with a pending count when the ip_address column is visible', () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [
          { request_id: 'r1', ip_address: '8.8.8.8', session_account_switched: false },
          { request_id: 'r2', ip_address: '8.8.8.8', session_account_switched: false },
          { request_id: 'r3', ip_address: '1.1.1.1', session_account_switched: false },
        ],
        loading: false,
        columns: [{ key: 'ip_address', label: 'IP' }],
      },
      global: { stubs: { DataTable: DataTableStubWithIp, EmptyState: true, Teleport: true } },
    })
    expect(wrapper.text()).toContain('usage.ipGeo.pending')
    const button = wrapper.find('button')
    expect(button.exists()).toBe(true)
    expect((button.element as HTMLButtonElement).disabled).toBe(false)
  })

  it('fetches deduplicated IPs from the current page when the batch button is clicked', async () => {
    ipGeoMocks.fetchBatch.mockResolvedValue(true)
    const wrapper = mount(UsageTable, {
      props: {
        data: [
          { request_id: 'r1', ip_address: '8.8.8.8', session_account_switched: false },
          { request_id: 'r2', ip_address: '8.8.8.8', session_account_switched: false },
          { request_id: 'r3', ip_address: '1.1.1.1', session_account_switched: false },
        ],
        loading: false,
        columns: [{ key: 'ip_address', label: 'IP' }],
      },
      global: { stubs: { DataTable: DataTableStubWithIp, EmptyState: true, Teleport: true } },
    })
    await wrapper.find('button').trigger('click')
    expect(ipGeoMocks.fetchBatch).toHaveBeenCalledWith(['8.8.8.8', '1.1.1.1'])
    expect(wrapper.emitted('ipGeoBatchFailed')).toBeUndefined()
  })

  it('emits ipGeoBatchFailed when the batch request reports a network-level failure', async () => {
    ipGeoMocks.fetchBatch.mockResolvedValue(false)
    const wrapper = mount(UsageTable, {
      props: {
        data: [{ request_id: 'r1', ip_address: '8.8.8.8', session_account_switched: false }],
        loading: false,
        columns: [{ key: 'ip_address', label: 'IP' }],
      },
      global: { stubs: { DataTable: DataTableStubWithIp, EmptyState: true, Teleport: true } },
    })
    await wrapper.find('button').trigger('click')
    expect(wrapper.emitted('ipGeoBatchFailed')).toHaveLength(1)
  })

  it('renders IpGeoCell content for ip_address cells', () => {
    ipGeoMocks.getEntry.mockReturnValue({ status: 'success', label: 'CN · Guangdong · Shenzhen', detail: {} })
    const wrapper = mount(UsageTable, {
      props: {
        data: [{ request_id: 'r1', ip_address: '121.35.47.43', session_account_switched: false }],
        loading: false,
        columns: [{ key: 'ip_address', label: 'IP' }],
      },
      global: { stubs: { DataTable: DataTableStubWithIp, EmptyState: true, Teleport: true } },
    })
    expect(wrapper.text()).toContain('121.35.47.43')
    expect(wrapper.text()).toContain('CN · Guangdong · Shenzhen')
  })
})

// A DataTable stub that also renders cell-user, so the deleted badge can be asserted.
const DataTableStubWithUser = {
  props: ['data'],
  template: `
    <div>
      <div v-for="row in data" :key="row.request_id">
        <slot name="cell-user" :row="row" />
        <slot name="cell-model" :row="row" :value="row.model" />
        <slot name="cell-reasoning_effort" :row="row" :value="row.reasoning_effort" />
        <slot name="cell-billing_mode" :row="row" />
        <slot name="cell-tokens" :row="row" />
        <slot name="cell-cost" :row="row" />
        <slot name="cell-latency" :row="row" />
      </div>
    </div>
  `,
}

describe('admin UsageTable deleted-user badge', () => {
  it('renders deleted badge for a soft-deleted user row', () => {
    const row = {
      request_id: 'req-deleted-user-1',
      session_account_switched: false,
      model: 'claude-3',
      user_id: 2,
      user: { id: 2, email: 'd@test.com', deleted_at: '2026-05-28T00:00:00Z' },
      actual_cost: 0,
      total_cost: 0,
      input_cost: 0,
      output_cost: 0,
      rate_multiplier: 1,
      input_tokens: 1,
      output_tokens: 1,
    }

    const wrapper = mount(UsageTable, {
      props: {
        data: [row],
        loading: false,
        columns: [{ key: 'user', label: 'User' }],
      },
      global: {
        stubs: {
          DataTable: DataTableStubWithUser,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    expect(wrapper.text()).toContain('Deleted')
    expect(wrapper.text()).toContain('d@test.com')
  })

  it('does NOT render deleted badge for an active user row', () => {
    const row = {
      request_id: 'req-active-user-1',
      session_account_switched: false,
      model: 'claude-3',
      user_id: 3,
      user: { id: 3, email: 'active@test.com', deleted_at: null },
      actual_cost: 0,
      total_cost: 0,
      input_cost: 0,
      output_cost: 0,
      rate_multiplier: 1,
      input_tokens: 1,
      output_tokens: 1,
    }

    const wrapper = mount(UsageTable, {
      props: {
        data: [row],
        loading: false,
        columns: [{ key: 'user', label: 'User' }],
      },
      global: {
        stubs: {
          DataTable: DataTableStubWithUser,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    expect(wrapper.text()).not.toContain('Deleted')
    expect(wrapper.text()).toContain('active@test.com')
  })
})

const DataTableStubWithSession = {
  props: ['data'],
  template: `
    <div>
      <div v-for="row in data" :key="row.id" :data-request-id="row.request_id">
        <slot name="cell-user" :row="row" />
        <slot name="cell-request_id" :row="row" />
      </div>
    </div>
  `,
}
type SessionRow = typeof baseImageRow & {
  id: number
  user_id: number
  session_id: string | null
  account_id: number | null
  session_account_switched: boolean
  account?: { id: number; name: string } | null
  previous_account_id?: number | null
  previous_account?: { id: number; name: string } | null
}

const sessionRow = (overrides: Partial<SessionRow> = {}): SessionRow => ({
  ...baseImageRow,
  id: 1,
  user_id: 1,
  session_id: 'a',
  request_id: 'req-session-a',
  account_id: 10,
  session_account_switched: false,
  ...overrides,
})

describe('admin UsageTable session markers and account switch warnings', () => {
  const mountSessionTable = (data: SessionRow[]) => mount(UsageTable, {
    attachTo: document.body,
    props: {
      data,
      loading: false,
      columns: [
        { key: 'user', label: 'User' },
        { key: 'request_id', label: 'Request ID' },
      ],
    },
    global: {
      stubs: {
        DataTable: DataTableStubWithSession,
        EmptyState: true,
        Icon: true,
      },
    },
  })

  const markerFor = (wrapper: VueWrapper, requestId: string) =>
    wrapper.get(`[data-request-id="${requestId}"] [data-testid="session-marker"]`)

  it('uses the fixed FNV vectors and assigns their documented color slots', () => {
    const wrapper = mountSessionTable([
      sessionRow({ id: 101, request_id: 'vector-a', session_id: 'a' }),
      sessionRow({ id: 102, request_id: 'vector-b', session_id: 'b' }),
    ])

    const markerA = markerFor(wrapper, 'vector-a')
    const markerB = markerFor(wrapper, 'vector-b')
    expect(markerA.text()).toBe('68')
    expect(markerA.attributes('aria-label')).toBe('Session marker 68')
    expect(markerA.classes()).toContain('bg-link-100')
    expect(markerB.text()).toBe('58')
    expect(markerB.attributes('aria-label')).toBe('Session marker 58')
    expect(markerB.classes()).toContain('bg-ok-100')

    wrapper.unmount()
  })

  it('keeps each session visual stable when rows are reordered without requiring unique values', async () => {
    const rows = [
      sessionRow({ id: 111, request_id: 'stable-a', session_id: 'stable-a' }),
      sessionRow({ id: 112, request_id: 'stable-b', session_id: 'stable-b' }),
      sessionRow({ id: 113, request_id: 'stable-a-duplicate', session_id: 'stable-a' }),
    ]
    const wrapper = mountSessionTable(rows)
    const firstValues = new Map(rows.map((row) => [row.request_id, markerFor(wrapper, row.request_id).text()]))
    await wrapper.setProps({ data: [...rows].reverse() })
    for (const row of rows) {
      expect(markerFor(wrapper, row.request_id).text()).toBe(firstValues.get(row.request_id))
    }
    expect(markerFor(wrapper, 'stable-a').text()).toBe(
      markerFor(wrapper, 'stable-a-duplicate').text(),
    )

    wrapper.unmount()
  })

  it('keeps marker numbers within 1..99 and omits markers for empty sessions', () => {
    const sessionRows = Array.from({ length: 24 }, (_, index) =>
      sessionRow({
        id: 200 + index,
        request_id: `range-${index}`,
        session_id: `range-session-${index}`,
      }),
    )
    const emptyRows = [
      sessionRow({ id: 300, request_id: 'empty-null', session_id: null }),
      sessionRow({ id: 301, request_id: 'empty-string', session_id: '' }),
    ]
    const wrapper = mountSessionTable([...sessionRows, ...emptyRows])

    expect(wrapper.findAll('[data-testid="session-marker"]')).toHaveLength(sessionRows.length)
    for (const marker of wrapper.findAll('[data-testid="session-marker"]')) {
      const number = Number(marker.text())
      expect(number).toBeGreaterThanOrEqual(1)
      expect(number).toBeLessThanOrEqual(99)
    }
    expect(wrapper.find('[data-request-id="empty-null"] [data-testid="session-marker"]').exists()).toBe(false)
    expect(wrapper.find('[data-request-id="empty-string"] [data-testid="session-marker"]').exists()).toBe(false)

    wrapper.unmount()
  })

  it('shows only switched rows and opens their named warning with mouse and keyboard focus', async () => {
    const row = sessionRow({
      id: 401,
      request_id: 'switch-named',
      account_id: 20,
      account: { id: 20, name: 'B' },
      previous_account_id: 10,
      previous_account: { id: 10, name: 'A' },
      session_account_switched: true,
    })
    const wrapper = mountSessionTable([
      row,
      sessionRow({ id: 402, request_id: 'switch-unchanged', session_account_switched: false }),
    ])
    const warnings = wrapper.findAll('[data-testid="session-switch-warning"]')
    expect(warnings).toHaveLength(1)
    const warning = warnings[0]
    const warningTrigger = wrapper.findAll('.group').find((group) => group.find('[data-testid="session-switch-warning"]').exists())
    if (!warningTrigger) {
      throw new Error('session warning trigger not found')
    }
    const expectedMessage = 'Upstream account switched in the same session: A → B'
    expect(warning.attributes('aria-label')).toBe(expectedMessage)
    expect(warning.attributes('title')).toBe(expectedMessage)
    expect(warning.attributes('aria-describedby')).toBe('usage-session-switch-401')

    const tooltip = document.getElementById('usage-session-switch-401')
    expect(tooltip).not.toBeNull()
    expect(tooltip?.getAttribute('role')).toBe('tooltip')

    await warningTrigger.trigger('mouseenter')
    await nextTick()
    expect(tooltip?.style.display).not.toBe('none')
    expect(tooltip?.textContent).toContain('A → B')

    await warning.trigger('focusin')
    await nextTick()
    expect(tooltip?.style.display).not.toBe('none')

    await warning.trigger('keydown', { key: 'Escape' })
    await nextTick()
    expect(tooltip?.style.display).toBe('none')

    wrapper.unmount()
  })

  it('falls back to persisted account IDs when either account summary is missing', async () => {
    const wrapper = mountSessionTable([
      sessionRow({
        id: 403,
        request_id: 'switch-fallback',
        account_id: 22,
        previous_account_id: 11,
        account: null,
        previous_account: null,
        session_account_switched: true,
      }),
    ])
    const warning = wrapper.get('[data-testid="session-switch-warning"]')
    const expectedMessage = 'Upstream account switched in the same session: #11 → #22'
    expect(warning.attributes('aria-label')).toBe(expectedMessage)
    expect(warning.attributes('title')).toBe(expectedMessage)
    expect(warning.attributes('aria-describedby')).toBe('usage-session-switch-403')

    await warning.trigger('focusin')
    await nextTick()
    const tooltip = document.getElementById('usage-session-switch-403')
    expect(tooltip?.textContent).toContain('#11 → #22')

    wrapper.unmount()
  })
})

describe('admin UsageTable service tier downgrade audit', () => {
  beforeEach(() => { locale = 'en' })

  const auditRow = (id: number, overrides: Record<string, unknown> = {}) => ({
    ...baseImageRow,
    id,
    request_id: `tier-audit-${id}`,
    model: 'gpt-5.5',
    image_count: 0,
    billing_mode: 'token',
    requested_service_tier: 'priority',
    upstream_service_tier: 'default',
    service_tier: 'priority',
    service_tier_downgraded: true,
    ...overrides,
  })

  const mountAuditTable = (data: ReturnType<typeof auditRow>[]) => mount(UsageTable, {
    attachTo: document.body,
    props: {
      data,
      loading: false,
      columns: [{ key: 'model', label: 'Model' }, { key: 'cost', label: 'Cost' }],
    },
    global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true } },
  })

  it.each([
    ['en', 'priority', 'default', 'priority', 'Fast', 'Standard', 'Fast', 2.5],
    ['zh', 'priority', 'default', 'priority', 'Fast', 'Standard', 'Fast', 2.5],
    ['en', 'ultrafast', 'priority', 'ultrafast', 'Ultrafast', 'Fast', 'Ultrafast', 8],
    ['zh', 'ultrafast', 'priority', 'ultrafast', 'Ultrafast', 'Fast', 'Ultrafast', 8],
    ['en', 'priority', 'flex', 'priority', 'Fast', 'Flex', 'Fast', 2.5],
    ['zh', 'priority', 'flex', 'priority', 'Fast', 'Flex', 'Fast', 2.5],
  ] as const)('shows %s audit for %s → %s while retaining %s billing', async (
    language, requested, upstream, billed, requestedLabel, upstreamLabel, billedLabel, actualCost,
  ) => {
    locale = language
    const row = auditRow(701, {
      requested_service_tier: requested,
      upstream_service_tier: upstream,
      service_tier: billed,
      actual_cost: actualCost,
    })
    const wrapper = mountAuditTable([row])
    try {
      const badge = wrapper.get('[data-testid="service-tier-downgrade-badge"]')
      const labels = language === 'zh' ? zh.usage : en.usage
      expect(badge.text()).toBe(labels.serviceTierDowngraded)
      expect(badge.isVisible()).toBe(true)
      expect(badge.attributes('title')).toBe([
        labels.serviceTierDowngraded,
        `${labels.requestedServiceTier}: ${requestedLabel}`,
        `${labels.upstreamServiceTier}: ${upstreamLabel}`,
        `${labels.billedServiceTier}: ${billedLabel}`,
      ].join('\n'))
      expect(badge.attributes('aria-label')).toBe(badge.attributes('title'))
      const tooltip = document.getElementById(badge.attributes('aria-controls'))!
      expect(tooltip.style.display).toBe('none')
      expect(wrapper.element.contains(tooltip)).toBe(false)
      await badge.trigger('keydown', { key: 'ArrowDown' })
      await flushPromises()
      expect(badge.attributes('aria-expanded')).toBe('true')
      expect(tooltip.style.display).not.toBe('none')
      expect(Array.from(tooltip.querySelectorAll('dt')).map(element => element.textContent)).toEqual([
        labels.requestedServiceTier, labels.upstreamServiceTier, labels.billedServiceTier,
      ])
      expect(Array.from(tooltip.querySelectorAll('dd')).map(element => element.textContent)).toEqual([
        requestedLabel, upstreamLabel, billedLabel,
      ])
      expect(wrapper.text()).toContain(`$${actualCost.toFixed(6)}`)
      expect(row.service_tier).toBe(billed)
    } finally {
      wrapper.unmount()
    }
  })

  it('does not infer a downgrade from historical null, missing, or explicitly false flags', () => {
    const wrapper = mountAuditTable([
      auditRow(711, { service_tier_downgraded: null }),
      auditRow(712, { service_tier_downgraded: undefined }),
      auditRow(713, { service_tier_downgraded: false }),
    ])
    try {
      expect(wrapper.find('[data-testid="service-tier-downgrade-badge"]').exists()).toBe(false)
    } finally {
      wrapper.unmount()
    }
  })

  it('leaves missing audit tiers unrecorded instead of inventing Standard', async () => {
    const wrapper = mountAuditTable([auditRow(721, {
      requested_service_tier: null,
      upstream_service_tier: null,
      service_tier: 'ultrafast',
    })])
    try {
      const badge = wrapper.get('[data-testid="service-tier-downgrade-badge"]')
      await badge.trigger('click')
      await flushPromises()
      const tooltip = document.getElementById(badge.attributes('aria-controls'))!
      expect(tooltip.style.display).not.toBe('none')
      expect(Array.from(tooltip.querySelectorAll('dd')).map(element => element.textContent)).toEqual(['—', '—', 'Ultrafast'])
    } finally {
      wrapper.unmount()
    }
  })
})

describe('chat auxiliary usage details', () => {
  const usage: ChatAuxiliaryUsage = {
    price_basis: 'deepseek-cny-list-1to1-v1', provider: 'deepseek',
    items: [
      { kind: 'ocr', quantity: 2, unit: 'page', unit_price: '0.0015', price_quantity: 1, charged_cost: '0.00300000', metering_status: 'confirmed', quantity_source: 'provider_usage' },
      { kind: 'native_files', quantity: null, unit: 'page', unit_price: '0', price_quantity: 1, charged_cost: '0.00000000', metering_status: 'unreported', quantity_source: 'provider_unreported' },
    ],
  }
  it('shows unmultiplied fees and unknown pages in the administrator popover', async () => {
    locale = 'zh'
    const wrapper = mount(UsageTable, {
      props: { data: [{ ...baseImageRow, image_count: 0, billing_mode: 'per_request', chat_auxiliary_usage: usage }], loading: false, columns: [] },
      global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true } },
    })
    try {
      const { tooltip } = await openUsageDetails(wrapper, 'usage-cost-details-trigger')
      expect(tooltip.textContent).toContain('人民币刊例数值1:1记账，无倍率')
      expect(tooltip.textContent).toContain('0.00300000')
      expect(tooltip.textContent).toContain('未公开')
      expect(tooltip.textContent).toContain('解析由平台承担，引用token另计')
      expect(tooltip.textContent).not.toContain('0 页')
    } finally { wrapper.unmount() }
  })
  it('uses the same audited auxiliary metadata in the user detail', () => {
    locale = 'zh'
    const wrapper = mount(PortalUsageDetail, {
      props: { open: true, row: { ...baseImageRow, image_count: 0, billing_mode: 'per_request', created_at: '2026-11-13T00:00:00Z', chat_auxiliary_usage: usage } as unknown as UsageLog },
      global: { stubs: { PortalDialog: { template: '<div><slot /></div>' }, ModelIcon: true, Icon: true } },
    })
    expect(wrapper.text()).toContain('独立辅助服务')
    expect(wrapper.text()).toContain('0.00300000')
    expect(wrapper.text()).toContain('未公开')
    expect(wrapper.text()).toContain('deepseek-cny-list-1to1-v1')
    wrapper.unmount()
  })
})
