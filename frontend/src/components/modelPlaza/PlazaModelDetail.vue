<template>
  <div ref="overlayHost" class="model-detail">
    <header class="detail-header">
      <div class="detail-heading">
        <span class="atelier-section-kicker detail-kicker">{{ text('模型详情', 'Model details') }}</span>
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
      <h2 :id="headingId"><code>{{ model.name }}</code></h2>
      <p class="detail-platform">
        <span class="atelier-plat-chip" :data-platform="platformTone">{{ platformLabel(model.platform) }}</span>
      </p>
      <div class="detail-actions">
        <RouterLink
          v-if="authenticated"
          class="atelier-btn atelier-btn-primary"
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
      <div class="group-picker">
        <label class="group-label" :for="`${headingId}-group`">{{ t('modelPlaza.filters.groupLabel') }}</label>
        <UiSelect
          :id="`${headingId}-group`"
          :model-value="selectedIndex"
          :options="groupOptions"
          :aria-label="t('modelPlaza.filters.groupLabel')"
          @update:model-value="selectedIndex = Number($event)"
        />
        <p v-if="group.description">{{ group.description }}</p>
        <p class="rate-note">
          <span>{{ t('modelPlaza.table.rate') }} <strong>{{ rate }}×</strong></span>
          <span v-if="model.pricing && !independent && group.user_rate_multiplier != null && group.user_rate_multiplier !== group.rate_multiplier">
            {{ text('分组默认', 'Group default') }} {{ group.rate_multiplier }}×
          </span>
          <span v-if="group.is_exclusive">{{ t('modelPlaza.badges.exclusive') }}</span>
          <span v-if="group.subscription_type === 'subscription'">{{ t('modelPlaza.badges.subscription') }}</span>
        </p>
      </div>

      <section class="price-section">
        <h3>{{ text('实付价格', 'Sale price') }}</h3>
        <p class="price-note">{{ text('标准时段', 'Standard period') }} · {{ saleUnit }}</p>
        <p v-if="!model.pricing" class="price-note">{{ t('modelPlaza.detail.noPricing') }}</p>
        <template v-else>
          <p v-if="saleRows.length > 1 && token" class="price-note">{{ tierHint }}</p>
          <div v-for="(row, index) in saleRows" :key="index" class="price-block">
            <h4 v-if="row.label">{{ row.label }}</h4>
            <dl>
              <div v-for="item in row.items" :key="item.label">
                <dt>{{ item.label }}</dt>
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
        <p class="price-note">{{ timeHint }}</p>
        <div v-for="period in periods" :key="period.start_time" class="period">
          <h4>{{ period.start_time }}–{{ period.end_time }} · ×{{ period.multiplier }}</h4>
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

      <details class="detail-disclosure">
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
import { computed, provide, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import type { UserPricingInterval } from '@/api/channels'
import Icon from '@/components/icons/Icon.vue'
import { overlayHostKey } from '@/composables/overlayHost'
import { useClipboard } from '@/composables/useClipboard'
import { BILLING_MODE_IMAGE, BILLING_MODE_TOKEN, BILLING_MODE_VIDEO, REASONING_EFFORT_LEVELS } from '@/constants/channel'
import { useAppStore } from '@/stores/app'
import UiSelect from '@/ui/UiSelect.vue'
import { formatPeakRateWindow, hasPeakRate, serverTimezoneLabel } from '@/utils/peak-rate'
import { platformLabel } from '@/utils/platformLabel'
import { formatScaled } from '@/utils/pricing'
import ModelCapabilities from './ModelCapabilities.vue'
import { billedUnit, billingMode, PER_MILLION, saleRate, tokenTiers, unitLabel, type ModelOffer } from './catalogue'

const props = defineProps<{
  offers: ModelOffer[]
  headingId: string
  authenticated: boolean
  closable: boolean
  comparedKeys?: string[]
}>()
const emit = defineEmits<{ close: []; 'toggle-compare': [key: string] }>()
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const app = useAppStore()
const chinese = computed(() => locale.value.startsWith('zh'))
const text = (zh: string, en: string) => chinese.value ? zh : en

const selectedIndex = ref(0)
const overlayHost = ref<HTMLElement | null>(null)
provide(overlayHostKey, overlayHost)
const groupOptions = computed(() => props.offers.map(({ group, model }, index) => ({
  value: index,
  label: model.platform === group.platform ? group.name : `${group.name} · ${platformLabel(model.platform)}`
})))
watch(() => props.offers, (offers, previous) => {
  const selected = previous[selectedIndex.value]
  selectedIndex.value = Math.max(0, offers.findIndex(offer =>
    offer.group.id === selected?.group.id && offer.model.platform === selected?.model.platform
  ))
})
const offer = computed(() => props.offers[selectedIndex.value] ?? props.offers[0])
const group = computed(() => offer.value.group)
const model = computed(() => offer.value.model)
const platformTone = computed(() => {
  const p = String(model.value.platform || '').toLowerCase()
  if (p.includes('openai')) return 'openai'
  if (p.includes('anthropic') || p.includes('claude')) return 'anthropic'
  if (p.includes('gemini')) return 'gemini'
  return 'creative'
})
const compareKey = computed(() => `${group.value.id}::${model.value.platform}::${model.value.name}`)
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

function tokenItems(prices: TokenPrices) {
  const cache = t('modelPlaza.table.cache')
  const write = t('modelPlaza.table.cacheWrite')
  return [
    { label: t('modelPlaza.table.input'), value: prices.input_price },
    { label: t('modelPlaza.table.output'), value: prices.output_price },
    ...([
      [`${cache} · ${write}`, prices.cache_write_price],
      [`${cache} · ${write} 1h`, prices.cache_write_1h_price],
      [`${cache} · ${write} 12h`, prices.cache_write_12h_price],
      [`${cache} · ${t('modelPlaza.table.cacheRead')}`, prices.cache_read_price]
    ] as const).flatMap(([label, value]) => value == null ? [] : [{ label, value }])
  ]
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
    return tiers.length
      ? tiers.map(tier => ({ label: tierLabel(tier), items: tokenItems(tier) }))
      : [{ label: '', items: tokenItems(pricing) }]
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
  if (!tiers.length) return [{ label: '', items: tokenItems(prices) }]
  const hasTierCache = tiers.some(tier =>
    [tier.cache_write_price, tier.cache_write_1h_price, tier.cache_write_12h_price, tier.cache_read_price]
      .some(value => value != null)
  )
  return tiers.map(tier => ({
    label: tierLabel(tier),
    items: tokenItems(hasTierCache ? tier : { ...prices, input_price: tier.input_price, output_price: tier.output_price })
  }))
})
</script>

<style scoped>
.model-detail { min-width: 0; overflow-wrap: anywhere; color: var(--atelier-ink); }
.detail-header, .detail-body { padding: 1rem; }
.detail-header { background-color: var(--atelier-header-band); border-bottom: 1px solid var(--atelier-border); border-radius: var(--radius-card) var(--radius-card) 0 0; }
.detail-heading { display: flex; justify-content: space-between; align-items: center; gap: 0.5rem; }
.detail-kicker { font-size: 0.75rem; font-weight: 600; color: var(--atelier-ink-secondary); }
.detail-header h2 { margin: 0.375rem 0 0; font-size: 1.0625rem; font-weight: 650; line-height: 1.35; }
.detail-platform { margin-top: 0.35rem; }
.detail-actions { display: flex; flex-wrap: wrap; gap: 0.45rem; margin-top: 0.875rem; }
.detail-actions > * { min-height: 2rem; padding-inline: 0.65rem; font-size: 0.78rem; }
.close-button { width: 2.25rem; height: 2.25rem; padding: 0; }
.detail-body { display: grid; grid-template-columns: minmax(0, 1fr); gap: 1rem; }
.group-label { display: block; margin-bottom: 0.375rem; font-size: 0.8125rem; font-weight: 600; }
.group-picker p, .price-note { margin-top: 0.375rem; font-size: 0.75rem; color: var(--atelier-ink-secondary); }
.group-picker .rate-note { display: flex; flex-wrap: wrap; gap: 0.25rem 0.625rem; }
.price-section, .detail-disclosure { border-top: 1px solid var(--atelier-border); padding-top: 0.85rem; }
.price-section h3, .detail-disclosure > summary { font-size: 0.875rem; font-weight: 600; color: var(--atelier-ink); }
.detail-disclosure > summary { cursor: pointer; }
.price-block { margin-top: 0.55rem; border: 1px solid var(--atelier-border); border-radius: var(--radius-control); padding: 0.65rem 0.75rem; background-color: var(--atelier-header-band); }
.price-block dl { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0.65rem 0.85rem; }
.price-block dt, h4 { font-size: 0.75rem; color: var(--atelier-ink-muted); }
.price-block dd { margin: 0.125rem 0 0; font: 600 0.9375rem/1.35 var(--font-mono); font-variant-numeric: tabular-nums; color: var(--atelier-ink); }
.price-section .price-block dl > div:nth-child(-n+2) dd { font-size: 1.0625rem; color: var(--atelier-ink); }
.price-section .price-block dl > div:nth-child(n+3) { padding-top: 0.45rem; border-top: 1px solid var(--atelier-border-subtle); }
.price-section .price-block dl > div:nth-child(n+3) dd { font-size: 0.8125rem; font-weight: 500; color: var(--atelier-ink-secondary); }
.price-block h4 { margin-bottom: 0.375rem; font-weight: 600; }
.period { margin-top: 0.75rem; }
.effort-rate { display: inline-block; margin-inline: 0.25rem; }
</style>
