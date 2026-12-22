<script setup lang="ts">
import PortalBillingTabs from '@/components/portal/PortalBillingTabs.vue'
import { ExternalLink, Info, ReceiptText } from '@lucide/vue'
import { isBranchSite } from '@/hk/branchSite'
import { computed, defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { PATRICK_CARD_ORDER_URL } from '@/utils/portalPurchase'
import PortalBillingHistory from '@/components/portal/PortalBillingHistory.vue'

const PortalBranchHistory = isBranchSite
  ? defineAsyncComponent(() => import('@/components/portal/PortalBranchHistory.vue'))
  : null
const { locale } = useI18n()
const router = useRouter()
const original = computed(() => isBranchSite && router.currentRoute.value.query.source === 'original')
const copy = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
</script>

<template>
  <div class="mx-auto min-w-0 max-w-[1240px] space-y-4 pb-8 text-sm text-[var(--atelier-ink)] [overflow-wrap:anywhere]">
    <h1 class="text-2xl font-semibold tracking-tight">
      {{ original ? copy('原站历史', 'Original site history') : copy('兑换记录', 'Redemption history') }}
    </h1>
    <PortalBillingTabs :active="original ? 'original' : 'orders'" />

    <p v-if="original" class="flex items-start gap-2 text-[var(--atelier-ink-secondary)]">
      <Info :size="16" class="mt-0.5 shrink-0" aria-hidden="true" />
      {{ copy('仅供查阅，记录中的金额不计入本站余额。', 'Read only. These amounts do not affect your balance here.') }}
    </p>
    <aside v-if="!isBranchSite" class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
      <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
        <h2 class="flex items-center gap-2 font-semibold">
          <ReceiptText :size="16" aria-hidden="true" />
          {{ copy('发卡网订单', 'Card-shop orders') }}
        </h2>
        <p class="text-[13px] text-[var(--atelier-ink-secondary)]">
          {{ copy('查看购买、付款和发货记录', 'Check purchases, payments and deliveries') }}
        </p>
      </div>
      <a
        :href="PATRICK_CARD_ORDER_URL"
        target="_blank"
        rel="noopener noreferrer"
        class="atelier-btn atelier-btn-secondary min-h-10 max-w-full whitespace-normal px-3 text-[13px]"
      >
        {{ copy('前往发卡网查询', 'Look up an order') }}
        <ExternalLink :size="15" aria-hidden="true" />
      </a>
    </aside>

    <PortalBranchHistory v-if="original" />
    <PortalBillingHistory v-else />
  </div>
</template>
