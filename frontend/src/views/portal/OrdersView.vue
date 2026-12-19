<script setup lang="ts">
import PortalBillingTabs from '@/components/portal/PortalBillingTabs.vue'
import { isBranchSite } from '@/hk/branchSite'
import { computed, defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { PATRICK_CARD_ORDER_URL } from '@/utils/portalPurchase'
import PortalRedeemHistory from '@/components/portal/PortalRedeemHistory.vue'

const PortalBranchHistory = isBranchSite
  ? defineAsyncComponent(() => import('@/components/portal/PortalBranchHistory.vue'))
  : null
const { locale } = useI18n()
const router = useRouter()
const original = computed(() => isBranchSite && router.currentRoute.value.query.source === 'original')
const copy = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
</script>

<template>
  <div class="mx-auto min-w-0 max-w-[1240px] space-y-5 pb-10">
    <header>
      <h1 class="break-words text-2xl font-semibold tracking-tight text-[var(--atelier-ink)] sm:text-3xl">
        {{ original ? copy('原站历史', 'Original site history') : copy('兑换记录', 'Redemption history') }}
      </h1>
      <p class="mt-1 text-sm text-[var(--atelier-ink-secondary)]">
        {{ original ? copy('仅供查阅，记录中的金额不计入本站余额。', 'Read only. These amounts do not affect your balance here.') : copy('查看已使用的兑换码和账户额度调整。', 'Review redeemed codes and changes to your account allowance.') }}
      </p>
    </header>

    <PortalBillingTabs :active="original ? 'original' : 'orders'" />

    <aside v-if="!isBranchSite" class="flex min-w-0 flex-wrap items-center justify-between gap-3 border-y border-[var(--atelier-border)] bg-[var(--atelier-subtle)] px-3 py-3 sm:px-4">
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

    <PortalBranchHistory v-if="original" />
    <PortalRedeemHistory v-else class="min-w-0 [overflow-wrap:anywhere]" />
  </div>
</template>
