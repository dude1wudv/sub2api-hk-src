<script setup lang="ts">
import PortalBillingTabs from '@/components/portal/PortalBillingTabs.vue'
import { isBranchSite } from '@/hk/branchSite'
import { ArrowRight, ExternalLink, Wallet } from '@lucide/vue'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { formatPortalBalance, PATRICK_CARD_ORDER_URL, PATRICK_CARD_SHOP_URL } from '@/utils/portalPurchase'
import PortalRedeemForm from '@/components/portal/PortalRedeemForm.vue'
import PortalBillingHistory from '@/components/portal/PortalBillingHistory.vue'

const { locale } = useI18n()
const auth = useAuthStore()
const app = useAppStore()
const denominations = computed(() => app.cachedPublicSettings?.card_shop_denominations_usd ?? [1, 10, 50])
const copy = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const balance = computed(() => auth.user ? formatPortalBalance(auth.user.balance, locale.value) : '—')
const historyVersion = ref(0)
</script>

<template>
  <div class="mx-auto min-w-0 max-w-[1240px] space-y-4 pb-8 text-sm text-[var(--atelier-ink)] [overflow-wrap:anywhere]">
    <h1 class="text-2xl font-semibold tracking-tight">
      {{ isBranchSite ? copy('兑换', 'Redeem') : copy('充值与兑换', 'Top up & redeem') }}
    </h1>
    <PortalBillingTabs active="purchase" />

    <section class="wallet-band atelier-surface flex min-w-0 p-5 sm:px-7 flex-wrap items-center justify-between gap-x-3 gap-y-1" aria-labelledby="purchase-balance-title">
      <div class="min-w-0">
        <h2 id="purchase-balance-title" class="flex items-center gap-2 text-[13px] text-[var(--atelier-ink-secondary)]">
          <Wallet :size="16" aria-hidden="true" />
          {{ copy('当前余额', 'Current balance') }}
        </h2>
        <p class="mt-1 font-mono text-2xl font-semibold tabular-nums sm:text-[28px]">{{ balance }}</p>
      </div>
      <RouterLink to="/usage" class="atelier-btn min-h-10 px-3 text-[13px]">
        {{ copy('查看用量', 'View usage') }}
        <ArrowRight :size="15" aria-hidden="true" />
      </RouterLink>
    </section>

    <PortalRedeemForm v-if="isBranchSite" @redeemed="historyVersion++" />
    <div v-else class="grid min-w-0 gap-4 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
      <section class="atelier-surface min-w-0 p-4 sm:p-6" aria-labelledby="purchase-shop-title">
        <div class="atelier-section-kicker mb-1.5">{{ copy('步骤 1 · 获取兑换码', 'Step 1 · Purchase') }}</div>
        <h2 id="purchase-shop-title" class="text-lg font-semibold">{{ copy('购买兑换码', 'Purchase a code') }}</h2>
        <p class="mt-2 text-[var(--atelier-ink-secondary)]">
          {{ copy('在发卡网 patrickapi 店铺购码，返回本站兑换。', 'Buy a code from the patrickapi card shop, then return here to redeem it.') }}
        </p>
        <div v-if="denominations.length" class="mt-3">
          <p class="text-[13px] text-[var(--atelier-ink-secondary)]">{{ copy('到账面额', 'Balance denominations') }}</p>
          <ul class="denominations mt-2 flex flex-wrap gap-2 font-mono text-sm font-semibold tabular-nums">
            <li v-for="amount in denominations" :key="amount">{{ formatPortalBalance(amount, locale) }}</li>
          </ul>
        </div>
        <p class="mt-2 text-[13px] text-[var(--atelier-ink-secondary)]">
          {{ copy('面额、售价和库存以发卡网页面为准。', 'Check the shop for current denominations, prices and stock.') }}
        </p>
        <div class="mt-3 flex flex-wrap items-center gap-x-3 gap-y-1">
          <a
            :href="PATRICK_CARD_SHOP_URL"
            target="_blank"
            rel="noopener noreferrer"
            class="atelier-btn atelier-btn-secondary min-h-11 max-w-full whitespace-normal px-3 text-[13px]"
          >
            {{ copy('前往发卡网购买', 'Visit card shop') }}
            <ExternalLink :size="14" aria-hidden="true" />
          </a>
          <a
            :href="PATRICK_CARD_ORDER_URL"
            target="_blank"
            rel="noopener noreferrer"
            class="atelier-btn atelier-btn-ghost min-h-11 max-w-full whitespace-normal px-1 text-[13px]"
          >
            {{ copy('查询发卡网订单', 'Find your card-shop order') }}
            <ExternalLink :size="14" aria-hidden="true" />
          </a>
        </div>
      </section>
      <PortalRedeemForm embedded @redeemed="historyVersion++" />
    </div>

    <PortalBillingHistory compact :refresh-key="historyVersion" />
  </div>
</template>

<style scoped>
.wallet-band .atelier-btn {
  border: 1px solid color-mix(in srgb, currentColor 45%, transparent);
  background-color: var(--atelier-showcase);
}
.wallet-band .atelier-btn:hover { text-decoration: underline; text-underline-offset: 4px; }
.wallet-band .atelier-btn:focus-visible { outline-color: currentColor; }
.denominations li {
  background: var(--atelier-header-band);
  border: 1px dashed var(--atelier-border-strong);
  border-radius: var(--radius-control);
  padding: 6px 12px;
}
</style>
