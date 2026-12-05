import { describe, expect, it } from 'vitest'
import type { UserPricingInterval, UserSupportedModelPricing } from '@/api/channels'
import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'
import { catalogue, displayBand, PER_MILLION, standardPrice } from '../catalogue'

const interval: UserPricingInterval = {
  min_tokens: 0, max_tokens: 272_000, input_price: null, output_price: null,
  cache_write_price: null, cache_read_price: null, per_request_price: null
}

function pricing(overrides: Partial<UserSupportedModelPricing> = {}): UserSupportedModelPricing {
  return {
    billing_mode: 'token', input_price: 0.000002, output_price: 0.00001,
    cache_write_price: null, cache_read_price: null, image_input_price: null,
    image_output_price: null, per_request_price: null, intervals: [], ...overrides
  }
}

function group(id: number, modelPricing: PlazaModel['pricing'], overrides: Partial<ModelPlazaGroup> = {}): ModelPlazaGroup {
  return {
    id, name: `Group ${id}`, description: '', platform: 'openai', subscription_type: 'standard',
    rate_multiplier: 2, peak_rate_enabled: true, peak_start: '08:00', peak_end: '12:00',
    peak_rate_multiplier: 3, is_exclusive: false, image_rate_independent: false, image_rate_multiplier: 1,
    video_rate_independent: false, video_rate_multiplier: 1, long_context_pricing_enabled: true,
    models: [{ name: 'model-test', platform: 'openai', pricing: modelPricing, official_pricing: null }],
    ...overrides
  }
}

describe('model catalogue sale prices', () => {
  it('merges exact IDs and shows the base-tier range across groups at their own rates', () => {
    const rows = catalogue([
      group(1, pricing({ intervals: [
        { ...interval, min_tokens: 272_000, max_tokens: null, input_multiplier: 5 },
        { ...interval, input_multiplier: 0.5, output_price: 0 }
      ] }), { user_rate_multiplier: 0.75 }),
      group(2, pricing({ rate_independent: true })),
      group(3, null)
    ])
    expect(rows).toHaveLength(1)
    expect(rows[0].offers.map(offer => offer.group.id)).toEqual([1, 2, 3])
    const price = standardPrice(rows[0].offers)
    expect(price.kind).toBe('token')
    if (price.kind !== 'token') return
    expect(displayBand(price.input, PER_MILLION)).toBe('$0.75–$2.00*')
    expect(displayBand(price.output, PER_MILLION)).toBe('$0.00–$10.00*')
  })

  it('uses the separate image rate and keeps per-image tiers out of token columns', () => {
    const [row] = catalogue([group(1, pricing({ billing_mode: 'image', intervals: [
      { ...interval, tier_label: '1K', per_request_price: 0.1 },
      { ...interval, tier_label: '4K', per_request_price: 0.4 }
    ] }), { image_rate_independent: true, image_rate_multiplier: 0.5, user_rate_multiplier: 2 })])
    const price = standardPrice(row.offers)
    expect(price.kind).toBe('metered')
    if (price.kind !== 'metered') return
    expect(price.unit).toBe('image')
    expect(displayBand(price.band, 1)).toBe('$0.05–$0.20')
  })

  it('keeps unlike units separate and leaves missing prices blank', () => {
    const [mixed] = catalogue([
      group(1, pricing()),
      group(2, pricing({ billing_mode: 'per_request', metered_unit: 'page', per_request_price: 0.01 }))
    ])
    expect(standardPrice(mixed.offers)).toEqual({ kind: 'mixed' })

    const [unpriced] = catalogue([group(3, null)])
    const price = standardPrice(unpriced.offers)
    expect(price.kind).toBe('token')
    if (price.kind === 'token') expect(displayBand(price.input, PER_MILLION)).toBe('—')
  })
})
