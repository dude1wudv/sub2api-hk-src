import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'
import { BILLING_MODE_IMAGE, BILLING_MODE_TOKEN, BILLING_MODE_VIDEO } from '@/constants/channel'
import { formatScaled, resolveIntervalPrices } from '@/utils/pricing'

export interface ModelOffer {
  group: ModelPlazaGroup
  model: PlazaModel
}

export interface CatalogueEntry {
  id: string
  offers: ModelOffer[]
}

export type CatalogueSort = 'name' | 'groups' | 'input' | 'output'

export interface CatalogueFilters {
  search: string
  platform: string
  groupId: number | null
  groupRate: number | null
  sort: string
  page: number
  selectedId: string
  selectedOffer: string
}

export const PER_MILLION = 1_000_000

export function effectiveGroupRate(group: ModelPlazaGroup) {
  return group.user_rate_multiplier ?? group.rate_multiplier
}

export function billingMode(model: PlazaModel) {
  return model.pricing?.billing_mode || BILLING_MODE_TOKEN
}

export function saleRate(offer: ModelOffer) {
  const { group, model } = offer
  if (model.pricing?.rate_independent) return 1
  if (billingMode(model) === BILLING_MODE_IMAGE && group.image_rate_independent) {
    return group.image_rate_multiplier ?? 1
  }
  if (billingMode(model) === BILLING_MODE_VIDEO && group.video_rate_independent) {
    return Math.max(0, group.video_rate_multiplier ?? 1)
  }
  return effectiveGroupRate(group)
}

export function billedUnit(model: PlazaModel) {
  return model.pricing?.metered_unit || (billingMode(model) === BILLING_MODE_IMAGE ? 'image' : 'request')
}

export function unitLabel(unit: string, chinese: boolean) {
  const labels: Record<string, [string, string]> = {
    call: ['次', 'call'],
    page: ['页', 'page'],
    hour: ['小时（按秒计）', 'hour (billed per second)'],
    '10k_characters': ['万计费字符', '10k billable characters'],
    image: ['张', 'image'],
    request: ['次', 'request']
  }
  return labels[unit]?.[chinese ? 0 : 1] ?? unit
}

export function tokenTiers(model: PlazaModel) {
  const pricing = model.pricing
  return !pricing ? [] : [...(pricing.intervals ?? [])]
    .sort((left, right) => left.min_tokens - right.min_tokens)
    .map(interval => resolveIntervalPrices(interval, pricing))
}

export function catalogue(groups: ModelPlazaGroup[]): CatalogueEntry[] {
  const entries = new Map<string, CatalogueEntry>()
  for (const group of groups) {
    for (const model of group.models) {
      const entry = entries.get(model.name) ?? { id: model.name, offers: [] }
      entry.offers.push({ group, model })
      entries.set(model.name, entry)
    }
  }
  return [...entries.values()]
}

function priceBand(values: (number | null | undefined)[]) {
  const known = values.filter((value): value is number => value != null)
  return {
    low: known.length ? Math.min(...known) : null,
    high: known.length ? Math.max(...known) : null,
    incomplete: known.length > 0 && known.length < values.length
  }
}

export function standardPrice(offers: ModelOffer[]) {
  const configured = offers.filter(({ model }) => model.pricing)
  const token = configured.filter(({ model }) => billingMode(model) === BILLING_MODE_TOKEN)
  const metered = configured.filter(({ model }) => billingMode(model) !== BILLING_MODE_TOKEN)
  const units = new Set(metered.map(({ model }) => billedUnit(model)))
  if ((token.length && metered.length) || units.size > 1) return { kind: 'mixed' as const }
  if (metered.length) {
    const band = priceBand(offers.flatMap(offer => {
      const pricing = offer.model.pricing
      const tiers = pricing?.intervals?.flatMap(interval =>
        interval.per_request_price == null ? [] : [interval.per_request_price * saleRate(offer)]
      )
      if (tiers?.length) return tiers
      return [pricing?.per_request_price == null ? null : pricing.per_request_price * saleRate(offer)]
    }))
    return {
      kind: 'metered' as const,
      band,
      unit: billedUnit(metered[0].model)
    }
  }
  const rateFor = (field: 'input_price' | 'output_price', offer: ModelOffer) => {
    const value = (tokenTiers(offer.model)[0] ?? offer.model.pricing)?.[field]
    return value == null ? null : value * saleRate(offer)
  }
  return {
    kind: 'token' as const,
    input: priceBand(offers.map(offer => rateFor('input_price', offer))),
    output: priceBand(offers.map(offer => rateFor('output_price', offer)))
  }
}

// A column-wide USD unit is already shown above token prices.
export function displayBand(band: ReturnType<typeof priceBand>, scale: number) {
  if (band.low == null) return '—'
  const low = formatScaled(band.low, scale, 2)
  const high = formatScaled(band.high, scale, 2)
  const amount = low === high ? low : `${low}–${high}`
  return amount + (band.incomplete ? '*' : '')
}
