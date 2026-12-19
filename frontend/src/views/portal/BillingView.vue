<script setup lang="ts">
import { isBranchSite } from '@/hk/branchSite'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import subscriptionsAPI, { type SubscriptionSummary } from '@/api/subscriptions'
import PortalDataState from '@/components/portal/PortalDataState.vue'
import PortalRedeemHistory from '@/components/portal/PortalRedeemHistory.vue'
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
  <div class="mx-auto min-w-0 max-w-[1240px] space-y-6 pb-8">
    <header>
      <h1 class="text-2xl font-semibold tracking-tight text-[var(--atelier-ink)] sm:text-3xl">
        {{ text('账单概览', 'Billing overview') }}
      </h1>
    </header>

    <div class="atelier-surface grid min-w-0 divide-y divide-[var(--atelier-border)] overflow-hidden border-t-2 border-t-[var(--atelier-accent)] lg:divide-x lg:divide-y-0" :class="{ 'lg:grid-cols-2': subscriptionEnabled }">
      <section class="min-w-0 p-4 sm:p-5" aria-labelledby="billing-balance-title">
        <h2 id="billing-balance-title" class="atelier-section-kicker">
          {{ text('可用余额', 'Available balance') }}
        </h2>
        <div class="mt-2 space-y-3" :aria-busy="balanceLoading">
          <p class="break-words font-mono text-3xl font-semibold leading-tight tabular-nums text-[var(--atelier-ink)] sm:text-4xl" data-test="billing-balance">
            {{ auth.user ? formatPortalBalance(auth.user.balance, locale) : '—' }}
          </p>
          <p v-if="balanceLoading && !auth.user" class="text-sm text-[var(--atelier-ink-secondary)]" role="status">
            {{ text('正在读取余额…', 'Loading your balance…') }}
          </p>
          <PortalDataState
            v-if="balanceError"
            :error="balanceError"
            :retry-label="text('重试', 'Retry')"
            :retry-disabled="balanceLoading"
            @retry="loadBalance"
          />
        </div>
        <nav
          v-if="!auth.isSimpleMode"
          class="mt-4 flex flex-wrap gap-2"
          :aria-label="text('余额操作', 'Balance actions')"
        >
          <RouterLink v-if="!isBranchSite" to="/purchase" class="atelier-btn atelier-btn-primary billing-link">
            {{ text('购买兑换码', 'Buy a code') }}
          </RouterLink>
          <RouterLink to="/redeem" class="atelier-btn billing-link" :class="isBranchSite ? 'atelier-btn-primary' : 'atelier-btn-secondary'">
            {{ text('使用兑换码', 'Redeem a code') }}
          </RouterLink>
          <RouterLink to="/orders" class="atelier-btn atelier-btn-ghost billing-link">
            {{ text('订单与兑换记录', 'Orders & redemptions') }}
          </RouterLink>
        </nav>
      </section>

      <section v-if="subscriptionEnabled" class="min-w-0 space-y-3 px-3 py-4 sm:px-4" aria-labelledby="billing-subscriptions-title">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h2 id="billing-subscriptions-title" class="text-base font-semibold text-[var(--atelier-ink)]">
            {{ text('活跃订阅', 'Active subscriptions') }}
            <span v-if="summary" class="ml-1 text-xl font-semibold tabular-nums text-[var(--atelier-ink)]" data-test="billing-active-subscriptions">{{ summary.active_count }}</span>
          </h2>
          <RouterLink to="/subscriptions" class="atelier-btn atelier-btn-secondary billing-link">
            {{ text('订阅详情', 'Subscription details') }}
          </RouterLink>
        </div>
        <PortalDataState
          v-if="subscriptionsLoading || subscriptionError"
          :loading="subscriptionsLoading"
          :error="subscriptionError"
          :message="text('正在加载订阅…', 'Loading subscriptions…')"
          :retry-label="text('重试', 'Retry')"
          @retry="loadSubscriptions"
        />
        <p v-else-if="!summary?.active_count" class="text-sm text-[var(--atelier-ink-secondary)]">
          {{ text('当前没有活跃订阅。', 'You have no active subscriptions.') }}
        </p>
        <ul v-if="summary?.subscriptions.length" class="divide-y divide-[var(--atelier-border)] border-t border-[var(--atelier-border)] text-sm">
          <li v-for="subscription in summary.subscriptions" :key="subscription.id" class="grid min-w-0 gap-1 py-3 last:pb-0 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-baseline sm:gap-4">
            <span class="billing-plan-name min-w-0 font-medium text-[var(--atelier-ink)]">{{ subscription.group_name }}</span>
            <span v-if="subscription.expires_at" class="text-sm tabular-nums text-[var(--atelier-ink-secondary)]">
              {{ text('到期', 'Expires') }} <time :datetime="subscription.expires_at">{{ expiryDate(subscription.expires_at) }}</time>
            </span>
          </li>
        </ul>
      </section>
    </div>

    <PortalRedeemHistory v-if="!auth.isSimpleMode" class="min-w-0 [overflow-wrap:anywhere]" compact />
  </div>
</template>

<style scoped>
/* shape: app screen | theme: Atelier | focus: balance, billing actions, subscription details */
/* critique: balance and its actions share a surface, with plan names and expiry aligned below their heading. */
h1, h2 {
  min-width: 0;
  overflow-wrap: break-word;
  text-wrap: balance;
}

.billing-link {
  min-height: 2.75rem;
  min-width: 0;
  max-width: 100%;
  padding: 0.5rem 0.75rem;
  line-height: 1.25;
  text-align: center;
  white-space: normal;
  overflow-wrap: anywhere;
}

.billing-plan-name {
  overflow-wrap: anywhere;
}

.billing-link:focus-visible {
  outline: 2px solid var(--atelier-focus);
  outline-offset: 2px;
}

.billing-link:active {
  box-shadow: inset 0 0 0 1px currentColor;
}
</style>
