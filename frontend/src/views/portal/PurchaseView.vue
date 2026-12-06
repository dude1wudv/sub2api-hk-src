<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import { formatPortalBalance, PATRICK_CARD_ORDER_URL, PATRICK_CARD_SHOP_URL } from '@/utils/portalPurchase'
import PortalRedeemForm from '@/components/portal/PortalRedeemForm.vue'
import PortalRedeemHistory from '@/components/portal/PortalRedeemHistory.vue'
import { UiTabs } from '@/ui'

const { locale } = useI18n()
const router = useRouter()
const auth = useAuthStore()
const app = useAppStore()
const denominations = computed(() => app.cachedPublicSettings?.card_shop_denominations_usd ?? [1, 10, 50])
const copy = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const balance = computed(() => auth.user ? formatPortalBalance(auth.user.balance, locale.value) : '—')
const subscriptionEnabled = computed(() => resolveFeatureFlag(app.cachedPublicSettings, FeatureFlags.subscription))
const historyVersion = ref(0)

const billingTabs = computed(() => {
  const tabs: Array<{ value: string; label: string }> = []
  if (!auth.isSimpleMode) {
    tabs.push({ value: 'purchase', label: copy('充值与兑换', 'Top up & redeem') })
    tabs.push({ value: 'orders', label: copy('兑换记录', 'Redemption history') })
  }
  if (subscriptionEnabled.value) {
    tabs.push({ value: 'subscriptions', label: copy('订阅计划', 'Subscriptions') })
  }
  return tabs
})

function handleTabChange(val: string) {
  if (val === 'orders') void router.push('/orders')
  else if (val === 'subscriptions') void router.push('/subscriptions')
}
</script>

<template>
  <div class="mx-auto min-w-0 max-w-[1240px] space-y-5 pb-10">
    <header>
      <h1 class="break-words text-2xl font-semibold tracking-tight text-[var(--atelier-ink)] sm:text-3xl">
        {{ copy('充值与兑换', 'Top up & redeem') }}
      </h1>
      <p class="mt-1 text-sm text-[var(--atelier-ink-secondary)]">
        {{ copy('通过兑换码快速为账户充值余额或激活权益。', 'Top up your account balance or activate allowances using redemption codes.') }}
      </p>
    </header>

    <UiTabs
      v-if="billingTabs.length > 1"
      model-value="purchase"
      :tabs="billingTabs"
      :aria-label="copy('计费与兑换导航', 'Billing and redemption navigation')"
      @update:model-value="handleTabChange"
    />

    <section
      class="atelier-surface flex min-w-0 flex-wrap items-center justify-between gap-3 border-t-2 border-t-[var(--atelier-accent)] px-4 py-4 sm:px-5"
      aria-labelledby="purchase-balance-title"
    >
      <div class="min-w-0 space-y-1">
        <h2 id="purchase-balance-title" class="atelier-section-kicker">
          {{ copy('当前余额', 'Current balance') }}
        </h2>
        <p class="break-words font-mono text-3xl font-semibold leading-tight tabular-nums text-[var(--atelier-ink)] sm:text-4xl">
          {{ balance }}
        </p>
        <p class="text-xs text-[var(--atelier-ink-muted)]">
          {{ copy('可用于按量计费的模型调用', 'Available for pay-as-you-go model requests') }}
        </p>
      </div>
      <RouterLink to="/usage" class="atelier-btn atelier-btn-secondary min-h-11 shrink-0 px-3.5 text-sm sm:min-h-9">
        {{ copy('查看用量', 'View usage') }}
      </RouterLink>
    </section>

    <div class="atelier-surface grid min-w-0 grid-cols-1 divide-y divide-[var(--atelier-border)] overflow-hidden lg:grid-cols-2 lg:divide-x lg:divide-y-0">
      <section class="min-w-0 p-4 sm:p-5" aria-labelledby="purchase-shop-title">
        <div class="atelier-section-kicker mb-1.5">{{ copy('步骤 1 · 获取兑换码', 'Step 1 · Purchase') }}</div>
        <h2 id="purchase-shop-title" class="break-words text-lg font-semibold text-[var(--atelier-ink)]">
          {{ copy('购买兑换码', 'Purchase a code') }}
        </h2>

        <p class="mt-2 max-w-prose text-sm leading-relaxed text-[var(--atelier-ink-secondary)]">
          {{ copy('在发卡网 patrickapi 店铺购买兑换码，完成后返回本站兑换。', 'Buy a code from the patrickapi card shop, then return here to redeem it.') }}
        </p>

        <div class="mt-4 flex flex-wrap items-center gap-2 text-xs text-[var(--atelier-ink-secondary)]">
          <span class="mr-1">{{ copy('到账面额', 'Balance denominations') }}</span>
          <strong
            v-for="amount in denominations"
            :key="amount"
            class="rounded-lg border border-[var(--atelier-border)] bg-[var(--atelier-subtle)] px-2.5 py-1 font-mono text-xs font-semibold tabular-nums text-[var(--atelier-ink)]"
          >
            {{ formatPortalBalance(amount, locale) }}
          </strong>
        </div>

        <div class="mt-4">
          <a
            :href="PATRICK_CARD_SHOP_URL"
            target="_blank"
            rel="noopener noreferrer"
            class="atelier-btn atelier-btn-secondary min-h-11 max-w-full whitespace-normal px-4 text-sm"
          >
            {{ copy('前往发卡网购买', 'Visit card shop') }}
            <span aria-hidden="true">↗</span>
          </a>
        </div>

        <p class="mt-3 text-xs text-[var(--atelier-ink-muted)]">
          {{ copy('面额、售价和库存以发卡网页面为准。', 'Available denominations, prices, and stock are shown in the card shop.') }}
        </p>

        <div class="mt-4 flex flex-wrap items-baseline gap-x-3 gap-y-1 border-t border-[var(--atelier-border)] pt-3 text-xs text-[var(--atelier-ink-secondary)]">
          <span>{{ copy('已购买但找不到兑换码？', 'Already purchased but cannot find your code?') }}</span>
          <a
            :href="PATRICK_CARD_ORDER_URL"
            target="_blank"
            rel="noopener noreferrer"
            class="min-w-0 break-words rounded-sm font-medium text-[var(--atelier-ink)] underline underline-offset-4 hover:opacity-80 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--atelier-focus)]"
          >
            {{ copy('查询发卡网订单', 'Find your card-shop order') }} <span aria-hidden="true">↗</span>
          </a>
        </div>
      </section>

      <PortalRedeemForm embedded @redeemed="historyVersion++" />
    </div>

    <PortalRedeemHistory class="min-w-0 [overflow-wrap:anywhere]" compact :refresh-key="historyVersion" />
  </div>
</template>
