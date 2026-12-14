<template>
  <div class="model-detail">
    <header class="detail-header">
      <div class="detail-heading">
        <BrandPlatformIcon :platform="model.platform" size="md" />
        <h2 :id="headingId">{{ model.name }}</h2>
        <button
          v-if="closable"
          type="button"
          class="atelier-btn atelier-btn-ghost close-button"
          :aria-label="text('关闭模型详情', 'Close model details')"
          @click="emit('close')"
        >
          <Icon name="x" size="sm" aria-hidden="true" />
        </button>
      </div>
      <p class="detail-platform">{{ platformLabel(model.platform) }}</p>
      <div class="desk-toolbar detail-actions">
        <RouterLink
          v-if="authenticated"
          class="atelier-btn atelier-btn-secondary"
          :to="{ path: '/playground', query: { model: model.name } }"
        >
          <Icon name="terminal" size="xs" aria-hidden="true" />
          {{ text('在线调试', 'Playground') }}
        </RouterLink>
        <button type="button" class="atelier-btn atelier-btn-secondary" @click="copyToClipboard(model.name)">
          <Icon name="copy" size="xs" aria-hidden="true" />
          {{ text('复制 ID', 'Copy ID') }}
        </button>
        <button
          v-if="comparedKeys && canEstimate"
          type="button"
          class="atelier-btn atelier-btn-ghost"
          :aria-pressed="comparedKeys.includes(compareKey)"
          @click="emit('toggle-compare', compareKey)"
        >
          <Icon name="calculator" size="xs" aria-hidden="true" />
          {{ comparedKeys.includes(compareKey) ? text('移出对比', 'Remove') : text('加入对比', 'Compare') }}
        </button>
      </div>
    </header>

    <div class="detail-body">
      <section class="price-section">
        <div class="price-heading">
          <h3>{{ text('实付价格', 'Sale price') }}</h3>
          <span>{{ text('标准时段', 'Standard period') }} {{ hasTokenOffers ? t('modelPlaza.table.unitPerMillion') : saleUnit }}</span>
        </div>
        <div v-if="offers.length > 1" class="offer-list" role="group" :aria-label="t('modelPlaza.filters.groupLabel')">
          <div class="offer-row offer-labels">
            <span>{{ t('modelPlaza.filters.groupLabel') }}</span>
            <template v-if="hasTokenOffers">
              <span>{{ t('modelPlaza.table.input') }}</span>
              <span>{{ t('modelPlaza.table.output') }}</span>
            </template>
          </div>
          <button
            v-for="option in groupOptions"
            :key="option.key"
            type="button"
            class="offer-row"
            :aria-pressed="option.key === compareKey"
            @click="emit('update:selectedOffer', option.key)"
          >
            <span class="offer-name">
              <Icon v-if="option.key === compareKey" name="check" size="xs" aria-hidden="true" />
              {{ option.label }}
            </span>
            <template v-if="option.price.kind === 'token'">
              <span>{{ displayBand(option.price.input, PER_MILLION) }}</span>
              <span>{{ displayBand(option.price.output, PER_MILLION) }}</span>
            </template>
            <span v-else-if="option.price.kind === 'metered'" class="offer-metered">
              {{ displayBand(option.price.band, 1) }} / {{ unitLabel(option.price.unit, chinese) }}
            </span>
          </button>
        </div>
        <p v-else class="single-group">{{ group.name }}</p>
        <p v-if="group.description" class="price-note">{{ group.description }}</p>
        <p class="rate-note">
          <span>{{ t('modelPlaza.table.rate') }} <strong>{{ rate }}×</strong></span>
          <span v-if="model.pricing && !independent && group.user_rate_multiplier != null && group.user_rate_multiplier !== group.rate_multiplier">
            {{ text('分组默认', 'Group default') }} {{ group.rate_multiplier }}×
          </span>
          <span v-if="group.is_exclusive">{{ t('modelPlaza.badges.exclusive') }}</span>
          <span v-if="group.subscription_type === 'subscription'">{{ t('modelPlaza.badges.subscription') }}</span>
        </p>
        <p v-if="!model.pricing" class="price-note">{{ t('modelPlaza.detail.noPricing') }}</p>
        <template v-else>
          <p v-if="saleRows.length > 1 && token" class="price-note">{{ tierHint }}</p>
          <div v-for="(row, index) in saleRows" :key="index" class="price-block">
            <h4 v-if="row.label">{{ row.label }}</h4>
            <dl>
              <div v-for="item in row.items" :key="item.label">
                <dt>{{ item.label }}<template v-if="!token && hasTokenOffers"> {{ saleUnit }}</template></dt>
                <dd>{{ formatPrice(item.value, rate, token) }}</dd>
              </div>
            </dl>
          </div>
        </template>
        <p v-if="peakWindow" class="price-note">
          {{ t('modelPlaza.detail.peakNote', { window: peakWindow, multiplier: group.peak_rate_multiplier }) }}
        </p>
        <p v-if="group.long_context_pricing_enabled === false && officialRows.length > 1" class="price-note">
          {{ t('modelPlaza.detail.longContextDisabledNote') }}
        </p>
        <p v-if="effortRates.length" class="price-note">
          {{ text('推理档位倍率', 'Reasoning effort multipliers') }}:
          <span
            v-for="[effort, multiplier] in effortRates"
            :key="effort"
            class="effort-rate"
            :title="t('modelPlaza.table.reasoningMultiplierHint', { effort, multiplier })"
          >{{ effort }} ×{{ multiplier }}</span>
        </p>
      </section>

      <details v-if="token && periods.length" class="detail-disclosure">
        <summary>{{ text('分时价格', 'Time-based prices') }}</summary>
        <p class="price-note">{{ t('modelPlaza.table.unitPerMillion') }}</p>
        <p class="price-note">{{ timeHint }}</p>
        <div v-for="period in periods" :key="period.start_time" class="period">
          <h4>{{ period.start_time }} {{ text('至', 'to') }} {{ period.end_time }} ×{{ period.multiplier }}</h4>
          <div v-for="(row, index) in saleRows" :key="index" class="price-block">
            <h4 v-if="row.label">{{ row.label }}</h4>
            <dl>
              <div v-for="item in row.items" :key="item.label">
                <dt>{{ item.label }}</dt>
                <dd>{{ formatPrice(item.value, rate * period.multiplier, true) }}</dd>
              </div>
            </dl>
          </div>
        </div>
      </details>

      <details :key="compareKey" class="detail-disclosure">
        <summary>{{ text('官方参考价', 'Official reference price') }}</summary>
        <p v-if="!officialRows.length" class="price-note">{{ text('暂无官方参考价', 'No official reference price available') }}</p>
        <template v-else>
          <p class="price-note">{{ t('modelPlaza.table.unitPerMillion') }}</p>
          <p v-if="officialRows.length > 1" class="price-note">{{ t('modelPlaza.table.tierHint') }}</p>
          <div v-for="(row, index) in officialRows" :key="index" class="price-block">
            <h4 v-if="row.label">{{ row.label }}</h4>
            <dl>
              <div v-for="item in row.items" :key="item.label">
                <dt>{{ item.label }}</dt>
                <dd>{{ formatPrice(item.value, 1, true) }}</dd>
              </div>
            </dl>
          </div>
        </template>
      </details>

      <ModelCapabilities :key="`${group.id}:${model.platform}`" class="detail-disclosure" :model="model" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import type { UserPricingInterval } from '@/api/channels'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { BILLING_MODE_IMAGE, BILLING_MODE_TOKEN, BILLING_MODE_VIDEO, REASONING_EFFORT_LEVELS } from '@/constants/channel'
import { useAppStore } from '@/stores/app'
import { BrandPlatformIcon } from '@/ui'
import { formatPeakRateWindow, hasPeakRate, serverTimezoneLabel } from '@/utils/peak-rate'
import { platformLabel } from '@/utils/platformLabel'
import { formatScaled } from '@/utils/pricing'
import ModelCapabilities from './ModelCapabilities.vue'
import { billedUnit, billingMode, displayBand, PER_MILLION, saleRate, standardPrice, tokenTiers, unitLabel, type ModelOffer } from './catalogue'

const props = defineProps<{
  offers: ModelOffer[]
  selectedOffer?: string
  headingId: string
  authenticated: boolean
  closable: boolean
  comparedKeys?: string[]
}>()
const emit = defineEmits<{ close: []; 'update:selectedOffer': [key: string]; 'toggle-compare': [key: string] }>()
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const app = useAppStore()
const chinese = computed(() => locale.value.startsWith('zh'))
const text = (zh: string, en: string) => chinese.value ? zh : en

function offerKey({ group, model }: ModelOffer) {
  return `${group.id}::${model.platform}::${model.name}`
}
const hasTokenOffers = computed(() => props.offers.some(({ model }) => billingMode(model) === BILLING_MODE_TOKEN))
const groupOptions = computed(() => props.offers.map(item => ({
  key: offerKey(item),
  label: item.model.platform === item.group.platform
    ? item.group.name
    : `${item.group.name} (${platformLabel(item.model.platform)})`,
  price: standardPrice([item])
})))
const offer = computed(() => props.offers.find(item => offerKey(item) === props.selectedOffer) ?? props.offers[0])
const group = computed(() => offer.value.group)
const model = computed(() => offer.value.model)
const compareKey = computed(() => offerKey(offer.value))
const canEstimate = computed(() => {
  const prices = model.value.pricing ?? model.value.official_pricing
  return token.value && (Number(prices?.input_price) > 0 || Number(prices?.output_price) > 0)
})
const rate = computed(() => saleRate(offer.value))
const token = computed(() => billingMode(model.value) === BILLING_MODE_TOKEN)
const independent = computed(() => model.value.pricing?.rate_independent ||
  (billingMode(model.value) === BILLING_MODE_IMAGE && group.value.image_rate_independent) ||
  (billingMode(model.value) === BILLING_MODE_VIDEO && group.value.video_rate_independent))
const saleUnit = computed(() => token.value
  ? t('modelPlaza.table.unitPerMillion')
  : `USD / ${unitLabel(billedUnit(model.value), chinese.value)}`)
const periods = computed(() => model.value.time_pricing?.periods ?? [])
const peakWindow = computed(() => hasPeakRate(group.value)
  ? formatPeakRateWindow(group.value, serverTimezoneLabel(app.cachedPublicSettings?.server_utc_offset))
  : '')
const tierHint = computed(() => t(model.value.long_context_basis === 'marginal'
  ? 'modelPlaza.table.tierHintMarginal'
  : 'modelPlaza.table.tierHint'))
const timeHint = computed(() => {
  const key = model.value.time_pricing?.weekdays_only
    ? 'modelPlaza.table.timePricingRowHintWeekdays'
    : 'modelPlaza.table.timePricingRowHint'
  const hint = t(key, { timezone: model.value.time_pricing?.timezone })
  return peakWindow.value ? hint + t('modelPlaza.table.timePricingRowHintPeak', {
    window: peakWindow.value, multiplier: group.value.peak_rate_multiplier
  }) : hint
})
const effortRates = computed(() => REASONING_EFFORT_LEVELS.flatMap(effort => {
  const multiplier = model.value.pricing?.reasoning_effort_multipliers?.[effort]
  return multiplier != null && Number.isFinite(multiplier) && multiplier > 0 ? [[effort, multiplier] as const] : []
}))

type TokenPrices = Pick<UserPricingInterval, 'input_price' | 'output_price' | 'cache_write_price' |
  'cache_write_1h_price' | 'cache_write_12h_price' | 'cache_read_price'>

function tokenRows(tiers: { label: string; prices: TokenPrices }[]) {
  const cache = t('modelPlaza.table.cache')
  const write = t('modelPlaza.table.cacheWrite')
  const columns = ([
    ['input_price', t('modelPlaza.table.input')],
    ['output_price', t('modelPlaza.table.output')],
    ['cache_read_price', `${cache} ${t('modelPlaza.table.cacheRead')}`],
    ['cache_write_price', `${cache} ${write}`],
    ['cache_write_1h_price', `${cache} ${write} 1h`],
    ['cache_write_12h_price', `${cache} ${write} 12h`],
  ] as const).filter(([field], index) => index < 2 || tiers.some(({ prices }) => prices[field] != null))
  return tiers.map(({ label, prices }) => ({
    label,
    items: columns.map(([field, label]) => ({ label, value: prices[field] ?? null })),
  }))
}

function tierLabel(tier: UserPricingInterval) {
  const count = (value: number) => new Intl.NumberFormat(locale.value).format(value)
  return tier.tier_label || (tier.max_tokens == null ? `> ${count(tier.min_tokens)}` : `≤ ${count(tier.max_tokens)}`)
}

function formatPrice(value: number | null, multiplier: number, perMillion: boolean) {
  return value == null ? '—' : formatScaled(value * multiplier, perMillion ? PER_MILLION : 1, 2)
}

const saleRows = computed(() => {
  const pricing = model.value.pricing
  if (!pricing) return []
  if (token.value) {
    const tiers = tokenTiers(model.value)
    return tokenRows(tiers.length
      ? tiers.map(tier => ({ label: tierLabel(tier), prices: tier }))
      : [{ label: '', prices: pricing }])
  }
  const label = text('单价', 'Unit price')
  const tiers = (pricing.intervals ?? []).filter(tier => tier.per_request_price != null)
  return tiers.length
    ? tiers.map(tier => ({ label: tierLabel(tier), items: [{ label, value: tier.per_request_price }] }))
    : [{ label: '', items: [{ label, value: pricing.per_request_price }] }]
})

const officialRows = computed(() => {
  const prices = model.value.official_pricing
  if (!prices) return []
  const tiers = [...(prices.intervals ?? [])].sort((left, right) => left.min_tokens - right.min_tokens)
  if (!tiers.length) return tokenRows([{ label: '', prices }])
  const hasTierCache = tiers.some(tier =>
    [tier.cache_write_price, tier.cache_write_1h_price, tier.cache_write_12h_price, tier.cache_read_price]
      .some(value => value != null)
  )
  return tokenRows(tiers.map(tier => ({
    label: tierLabel(tier),
    prices: hasTierCache ? tier : { ...prices, input_price: tier.input_price, output_price: tier.output_price }
  })))
})
</script>

<style scoped>
.model-detail { min-width: 0; overflow-wrap: anywhere; color: var(--atelier-ink); font-size: 14px; font-variant-numeric: tabular-nums; }
.model-detail :is(a, button, summary):focus-visible { outline: 2px solid var(--atelier-focus); outline-offset: 2px; }
.detail-heading, .price-heading, .rate-note { display: flex; gap: 8px; align-items: center; }
.detail-heading h2 { min-width: 0; font: 600 16px/1.4 var(--font-mono); }
.detail-platform { margin: 4px 0 0 28px; font-size: 12px; color: var(--atelier-ink-secondary); }
.detail-actions { margin: 16px 0; }
.detail-actions > * { height: 36px; padding-inline: 8px; font-size: 13px; }
.close-button { margin-inline-start: auto; width: 36px; height: 36px; padding: 0; flex-shrink: 0; }
.detail-body { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; }
.price-section, .detail-disclosure { border-top: 1px solid var(--atelier-border); padding-top: 16px; }
.price-heading { flex-wrap: wrap; justify-content: space-between; }
.price-heading h3, .detail-disclosure > summary { font-size: 14px; font-weight: 600; color: var(--atelier-ink); }
.detail-disclosure > summary { cursor: pointer; }
.price-heading span, .price-note, .rate-note, .offer-labels, .price-block dt, h4 { font-size: 12px; color: var(--atelier-ink-secondary); }
.price-note, .rate-note, .single-group { margin-top: 8px; }
.rate-note { flex-wrap: wrap; }
.rate-note strong { color: var(--atelier-ink); font-weight: 500; }
.offer-list { margin-top: 12px; max-height: 240px; overflow-y: auto; }
.offer-list button:focus-visible { outline-offset: -2px; }
.offer-row { display: grid; grid-template-columns: minmax(0, 1fr) repeat(2, 27%); align-items: center; gap: 8px; width: 100%; min-height: 36px; padding-block: 8px; text-align: end; border-bottom: 1px solid var(--atelier-border); }
.offer-row > :first-child { text-align: start; }
.offer-labels { position: sticky; top: 0; font-weight: 500; min-height: 0; background: var(--atelier-surface); }
button.offer-row { font: 400 14px/1.4 var(--font-mono); font-variant-numeric: tabular-nums; }
button.offer-row:hover { background: var(--atelier-hover); }
.offer-row[aria-pressed=true] { font-weight: 600; }
.offer-name { font-family: var(--font-sans); font-size: 13px; }
.offer-name svg { display: inline; vertical-align: middle; color: var(--atelier-accent); }
.offer-metered { grid-column: span 2; }
.price-block { margin-top: 16px; }
.price-block + .price-block { border-top: 1px solid var(--atelier-border-subtle); padding-top: 12px; }
.price-block dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 7rem), 1fr)); gap: 10px 12px; }
.price-block dl > div { min-width: 0; display: grid; grid-template-rows: subgrid; grid-row: span 2; row-gap: 4px; }
.price-block dd { margin-top: 4px; font: 500 14px/1.35 var(--font-mono); font-variant-numeric: tabular-nums; }
.price-section .price-block dl > div:nth-child(-n+2) dd { font-size: 18px; font-weight: 600; }
.price-block dl > div:nth-child(n+3) dd { color: var(--atelier-ink-secondary); font-weight: 400; }
.price-block h4 { margin-bottom: 8px; font-weight: 600; }
.period { margin-top: 12px; }
.effort-rate { display: inline-block; margin-inline: 4px; }
</style>
