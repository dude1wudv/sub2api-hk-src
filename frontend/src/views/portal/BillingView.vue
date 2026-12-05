<script setup lang="ts">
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
  <div class="mx-auto max-w-[1240px] space-y-4 pb-8">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="atelier-serif text-2xl font-semibold text-[var(--atelier-ink)]">
        {{ text('账单概览', 'Billing overview') }}
      </h1>
      <nav v-if="!auth.isSimpleMode" class="flex flex-wrap gap-2" :aria-label="text('计费操作', 'Billing actions')">
        <RouterLink to="/purchase" class="atelier-btn atelier-btn-primary h-9 px-3.5 text-sm">
          {{ text('充值', 'Top up') }}
        </RouterLink>
        <RouterLink to="/redeem" class="atelier-btn atelier-btn-secondary h-9 px-3.5 text-sm">
          {{ text('兑换码', 'Redeem code') }}
        </RouterLink>
        <RouterLink to="/orders" class="atelier-btn atelier-btn-secondary h-9 px-3.5 text-sm">
          {{ text('订单与兑换记录', 'Orders & redemptions') }}
        </RouterLink>
      </nav>
    </header>

    <div class="grid gap-4" :class="{ 'md:grid-cols-2': subscriptionEnabled }">
      <section class="atelier-surface min-w-0 space-y-3 p-4 sm:p-5" aria-labelledby="billing-balance-title" :aria-busy="balanceLoading">
        <h2 id="billing-balance-title" class="text-sm font-semibold text-[var(--atelier-ink)]">
          {{ text('可用余额', 'Available balance') }}
        </h2>
        <p class="break-words font-mono text-2xl font-semibold tabular-nums text-[var(--atelier-ink)]" data-test="billing-balance">
          {{ auth.user ? formatPortalBalance(auth.user.balance, locale) : '—' }}
        </p>
        <PortalDataState
          v-if="balanceError"
          :error="balanceError"
          :retry-label="text('重试', 'Retry')"
          :retry-disabled="balanceLoading"
          @retry="loadBalance"
        />
      </section>

      <section v-if="subscriptionEnabled" class="atelier-surface min-w-0 space-y-3 p-4 sm:p-5" aria-labelledby="billing-subscriptions-title">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h2 id="billing-subscriptions-title" class="text-sm font-semibold text-[var(--atelier-ink)]">
            {{ text('活跃订阅', 'Active subscriptions') }}
            <span v-if="summary" class="ml-1 font-mono tabular-nums" data-test="billing-active-subscriptions">{{ summary.active_count }}</span>
          </h2>
          <RouterLink to="/subscriptions" class="atelier-btn atelier-btn-ghost h-8 px-2 text-xs">
            {{ text('查看订阅', 'View subscriptions') }}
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
        <ul v-if="summary?.subscriptions.length" class="divide-y divide-[var(--atelier-border)] text-sm">
          <li v-for="subscription in summary.subscriptions" :key="subscription.id" class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 py-2">
            <span class="min-w-0 break-words text-[var(--atelier-ink)]">{{ subscription.group_name }}</span>
            <span v-if="subscription.expires_at" class="text-xs text-[var(--atelier-ink-secondary)]">
              {{ text('到期', 'Expires') }} <time :datetime="subscription.expires_at">{{ expiryDate(subscription.expires_at) }}</time>
            </span>
          </li>
        </ul>
      </section>
    </div>

    <PortalRedeemHistory v-if="!auth.isSimpleMode" compact />
  </div>
</template>

<style scoped>
/* shape: portal overview | theme: Atelier | focus: balance and existing billing actions */
h1, h2 {
  min-width: 0;
  overflow-wrap: break-word;
  text-wrap: balance;
}

a:focus-visible {
  outline: 2px solid var(--atelier-focus);
  outline-offset: 2px;
}

a:active {
  box-shadow: inset 0 0 0 1px currentColor;
}
</style>
