<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import { PATRICK_CARD_ORDER_URL } from '@/utils/portalPurchase'
import PortalRedeemHistory from '@/components/portal/PortalRedeemHistory.vue'
import { UiTabs } from '@/ui'

const { locale } = useI18n()
const router = useRouter()
const auth = useAuthStore()
const app = useAppStore()
const copy = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const subscriptionEnabled = computed(() => resolveFeatureFlag(app.cachedPublicSettings, FeatureFlags.subscription))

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
  if (val === 'purchase') void router.push('/purchase')
  else if (val === 'subscriptions') void router.push('/subscriptions')
}
</script>

<template>
  <div class="mx-auto min-w-0 max-w-[1240px] space-y-5 pb-10">
    <header>
      <h1 class="break-words text-2xl font-semibold tracking-tight text-[var(--atelier-ink)] sm:text-3xl">
        {{ copy('兑换记录', 'Redemption history') }}
      </h1>
      <p class="mt-1 text-sm text-[var(--atelier-ink-secondary)]">
        {{ copy('查看已使用的兑换码和账户额度调整。', 'Review redeemed codes and changes to your account allowance.') }}
      </p>
    </header>

    <UiTabs
      v-if="billingTabs.length > 1"
      model-value="orders"
      :tabs="billingTabs"
      :aria-label="copy('计费与兑换导航', 'Billing and redemption navigation')"
      @update:model-value="handleTabChange"
    />

    <aside class="flex min-w-0 flex-wrap items-center justify-between gap-3 border-y border-[var(--atelier-border)] bg-[var(--atelier-subtle)] px-3 py-3 sm:px-4">
      <div class="min-w-0 max-w-2xl">
        <h2 class="break-words text-sm font-semibold text-[var(--atelier-ink)]">
          {{ copy('发卡网订单', 'Card-shop orders') }}
        </h2>
        <p class="mt-1 text-sm leading-relaxed text-[var(--atelier-ink-secondary)]">
          {{ copy('可在发卡网查看购买、付款和发货记录。', 'Find purchases, payments, and deliveries in the card shop.') }}
        </p>
      </div>
      <a
        :href="PATRICK_CARD_ORDER_URL"
        target="_blank"
        rel="noopener noreferrer"
        class="atelier-btn atelier-btn-secondary min-h-11 max-w-full whitespace-normal px-3.5 text-sm"
      >
        {{ copy('前往发卡网查询', 'Look up an order') }}
        <span aria-hidden="true">↗</span>
      </a>
    </aside>

    <PortalRedeemHistory class="min-w-0 [overflow-wrap:anywhere]" />
  </div>
</template>
