<script setup lang="ts">
import { isBranchSite } from '@/hk/branchSite'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import subscriptionsAPI, { type SubscriptionSummary } from '@/api/subscriptions'
import { ArrowRight, CircleAlert, Layers, Wallet } from '@lucide/vue'
import PortalBillingHistory from '@/components/portal/PortalBillingHistory.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import { formatPortalBalance } from '@/utils/portalPurchase'

const { locale } = useI18n()
const text = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const app = useAppStore()
const auth = useAuthStore()
const subscriptionEnabled = computed(() => resolveFeatureFlag(app.cachedPublicSettings, FeatureFlags.subscription))
const balanceLoading = ref(true)
const balanceError = ref('')
const summary = ref<SubscriptionSummary | null>(null)
const subscriptionsLoading = ref(false)
const subscriptionError = ref('')
let subscriptionRequest = 0

async function loadBalance() {
  balanceLoading.value = true
  balanceError.value = ''
  try {
    await auth.refreshUser()
  } catch {
    balanceError.value = text('余额刷新失败。', 'Could not refresh your balance.')
  } finally {
    balanceLoading.value = false
  }
}

async function loadSubscriptions() {
  const request = ++subscriptionRequest
  subscriptionsLoading.value = true
  subscriptionError.value = ''
  try {
    const result = await subscriptionsAPI.getSubscriptionSummary()
    if (request === subscriptionRequest) summary.value = result
  } catch {
    if (request === subscriptionRequest) subscriptionError.value = text('订阅加载失败。', 'Could not load subscriptions.')
  } finally {
    if (request === subscriptionRequest) subscriptionsLoading.value = false
  }
}

function expiryDate(value: string) {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium' }).format(date)
}

watch(subscriptionEnabled, (enabled) => {
  if (enabled) void loadSubscriptions()
  else subscriptionRequest++
}, { immediate: true })
onMounted(loadBalance)
onBeforeUnmount(() => { subscriptionRequest++ })
</script>

<template>
  <div class="mx-auto min-w-0 max-w-[1240px] space-y-4 pb-8 text-sm text-[var(--atelier-ink)] [overflow-wrap:anywhere]">
    <h1 class="text-2xl font-semibold tracking-tight">{{ text('账单概览', 'Billing overview') }}</h1>

    <div
      class="atelier-surface grid min-w-0 divide-y divide-[var(--atelier-border)] md:divide-x md:divide-y-0"
      :class="{ 'md:grid-cols-2': subscriptionEnabled }"
    >
      <section class="min-w-0 p-4 sm:p-5" aria-labelledby="billing-balance-title">
        <h2 id="billing-balance-title" class="metric-label">
          <Wallet :size="16" aria-hidden="true" />
          {{ text('可用余额', 'Available balance') }}
        </h2>
        <div class="mt-1" :aria-busy="balanceLoading">
          <p class="font-mono text-[26px] font-semibold leading-9 tabular-nums sm:text-[28px]" data-test="billing-balance">
            {{ auth.user ? formatPortalBalance(auth.user.balance, locale) : '—' }}
          </p>
          <p v-if="balanceLoading && !auth.user" role="status">
            {{ text('正在读取余额…', 'Loading your balance…') }}
          </p>
          <p v-if="balanceError" class="billing-error" role="alert">
            <CircleAlert :size="16" aria-hidden="true" />
            {{ balanceError }}
            <button type="button" class="underline" :disabled="balanceLoading" @click="loadBalance">{{ text('重试', 'Retry') }}</button>
          </p>
        </div>
        <nav v-if="!auth.isSimpleMode" class="mt-3 flex flex-wrap items-center gap-2" :aria-label="text('余额操作', 'Balance actions')">
          <RouterLink v-if="!isBranchSite" to="/purchase" class="atelier-btn atelier-btn-primary billing-link">
            {{ text('购买兑换码', 'Buy a code') }}
          </RouterLink>
          <RouterLink to="/redeem" class="atelier-btn billing-link" :class="isBranchSite ? 'atelier-btn-primary' : 'atelier-btn-secondary'">
            {{ text('使用兑换码', 'Redeem a code') }}
          </RouterLink>
          <RouterLink to="/orders" class="atelier-btn atelier-btn-ghost billing-link">
            {{ text('订单记录', 'Orders & redemptions') }}
          </RouterLink>
        </nav>
      </section>

      <section v-if="subscriptionEnabled" class="min-w-0 p-4 sm:p-5" aria-labelledby="billing-subscriptions-title">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 id="billing-subscriptions-title" class="metric-label">
              <Layers :size="16" aria-hidden="true" />
              {{ text('活跃订阅', 'Active subscriptions') }}
            </h2>
            <p v-if="summary" class="mt-1 font-mono text-[26px] font-semibold leading-9 tabular-nums sm:text-[28px]" data-test="billing-active-subscriptions">{{ summary.active_count }}</p>
          </div>
          <RouterLink to="/subscriptions" class="atelier-btn atelier-btn-ghost billing-link">
            {{ text('订阅详情', 'Subscription details') }}
            <ArrowRight :size="15" aria-hidden="true" />
          </RouterLink>
        </div>
        <p v-if="subscriptionError" class="billing-error" role="alert">
          <CircleAlert :size="16" aria-hidden="true" />
          {{ subscriptionError }}
          <button type="button" class="underline" @click="loadSubscriptions">{{ text('重试', 'Retry') }}</button>
        </p>
        <p v-else-if="subscriptionsLoading" class="mt-2" role="status">{{ text('正在加载订阅…', 'Loading subscriptions…') }}</p>
        <p v-else-if="!summary?.active_count" class="mt-2 text-[var(--atelier-ink-secondary)]">
          {{ text('当前没有活跃订阅。', 'You have no active subscriptions.') }}
        </p>
        <ul v-if="summary?.subscriptions.length" class="mt-3 grid gap-2 border-t border-[var(--atelier-border)] pt-3">
          <li v-for="subscription in summary.subscriptions" :key="subscription.id" class="atelier-surface-subtle flex min-w-0 flex-wrap items-baseline justify-between gap-x-3 gap-y-1 p-2.5">
            <span class="min-w-0 break-words font-medium">{{ subscription.group_name }}</span>
            <span v-if="subscription.expires_at" class="text-[13px] tabular-nums text-[var(--atelier-ink-secondary)]">
              {{ text('到期', 'Expires') }} <time :datetime="subscription.expires_at">{{ expiryDate(subscription.expires_at) }}</time>
            </span>
          </li>
        </ul>
      </section>
    </div>

    <PortalBillingHistory v-if="!auth.isSimpleMode" compact />
  </div>
</template>

<style scoped>
.metric-label, .billing-error {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--atelier-ink-secondary);
}
.billing-error { flex-wrap: wrap; margin-top: 8px; color: var(--atelier-err); }
.billing-link { min-height: 40px; padding: 8px 12px; font-size: 13px; white-space: normal; }
</style>
