<template>
  <div class="admin-page admin-page--analysis" data-admin-page="payment-dashboard">
    <div class="min-w-0 space-y-4 tabular-nums">
      <!-- Header with Day Switcher -->
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h1 class="text-2xl font-semibold tracking-tight text-[var(--atelier-ink)]">{{ t('nav.paymentDashboard') }}</h1>
        <div class="flex items-center gap-2">
          <UiSegmented
            v-model="days"
            :options="daysSegmentedOptions"
            size="sm"
            :aria-label="t('admin.dashboard.timeRange')"
          />
          <UiButton variant="secondary" size="sm" :disabled="loading" :aria-label="t('common.refresh')" :title="t('common.refresh')" @click="loadDashboard">
            <Icon name="refresh" size="sm" :class="loading ? 'motion-safe:animate-spin' : ''" />
          </UiButton>
        </div>
      </div>

      <!-- Dashboard Content -->
      <div v-if="loading" class="flex items-center justify-center py-12">
        <LoadingSpinner />
      </div>
      <template v-else-if="stats">
        <UiMetricRibbon
          :primary-label="t('payment.admin.totalRevenue')"
          :primary-value="formatCurrencySummary(stats.total_amount)"
          :primary-icon="Wallet"
          :metrics="ribbonMetrics"
        />

        <DailyRevenueChart :data="stats.daily_series || []" :loading="loading" />

        <div class="grid grid-cols-1 gap-4 lg:grid-cols-12">
          <div class="atelier-surface min-w-0 p-4 lg:col-span-5">
            <h3 class="mb-4 text-[15px] font-semibold tracking-[-0.015em] text-[var(--atelier-ink)]">{{ t('payment.admin.paymentDistribution') }}</h3>
            <div v-if="!stats.payment_methods?.length" class="flex h-20 items-center justify-center text-sm text-[var(--atelier-ink-muted)]">{{ t('payment.admin.noData') }}</div>
            <div v-else class="grid gap-2 sm:block sm:divide-y sm:divide-[var(--atelier-border-subtle)] sm:gap-0">
              <div v-for="method in stats.payment_methods" :key="method.type" class="atelier-surface-subtle flex flex-wrap items-center justify-between gap-2 p-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:p-3 sm:shadow-none sm:first:pt-0 sm:last:pb-0">
                <div class="flex items-center gap-2.5">
                  <UiStatusDot :tone="methodTone(method.type)" />
                  <span class="text-sm text-[var(--atelier-ink)]">{{ t('payment.methods.' + method.type, method.type) }}</span>
                </div>
                <div class="text-right">
                  <span v-for="[currency, amount] in sortedAmounts(method.amount)" :key="currency" class="block font-mono text-sm font-medium tabular-nums text-[var(--atelier-ink)]">{{ formatMoney(currency, amount) }}</span>
                  <span class="font-mono text-xs tabular-nums text-[var(--atelier-ink-muted)]">{{ method.count.toLocaleString() }} {{ t('payment.admin.orders') }}</span>
                </div>
              </div>
            </div>
          </div>

          <div class="atelier-surface min-w-0 p-4 lg:col-span-7">
            <h3 class="mb-4 text-[15px] font-semibold tracking-[-0.015em] text-[var(--atelier-ink)]">{{ t('payment.admin.topUsers') }}</h3>
            <div v-if="!hasTopUsers(stats.top_users)" class="flex h-20 items-center justify-center text-sm text-[var(--atelier-ink-muted)]">{{ t('payment.admin.noData') }}</div>
            <div v-else class="space-y-4">
              <div v-for="[currency, users] in sortedTopUsers(stats.top_users)" :key="currency" class="space-y-1.5">
                <p class="font-mono text-xs font-medium uppercase tracking-wider text-[var(--atelier-ink-muted)]">{{ currency }}</p>
                <div class="grid gap-2 sm:block sm:divide-y sm:divide-[var(--atelier-border-subtle)] sm:gap-0">
                  <div v-for="(user, idx) in users" :key="user.user_id" class="atelier-surface-subtle flex items-start justify-between gap-3 p-2.5 transition-colors hover:bg-[var(--atelier-hover)] sm:rounded-none sm:border-0 sm:bg-transparent sm:p-2.5 sm:shadow-none">
                    <div class="flex min-w-0 items-center gap-3">
                      <span class="payment-rank-badge flex h-6 w-6 shrink-0 items-center justify-center rounded-md font-mono text-xs font-semibold tabular-nums" :class="rankClass(idx)" :aria-label="`${t('payment.admin.rank')} ${idx + 1}`">{{ idx + 1 }}</span>
                      <span class="min-w-0 break-words text-sm leading-relaxed text-[var(--atelier-ink)]" :title="user.email">{{ user.email }}</span>
                    </div>
                    <span class="shrink-0 text-right font-mono text-sm font-medium tabular-nums text-[var(--atelier-ink)]">{{ formatMoney(currency, user.amount) }}</span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </template>
      <p v-else role="alert" class="flex items-center gap-2 text-sm text-[var(--atelier-err)]">
        <CircleAlert :size="16" />{{ t('admin.dashboard.failedToLoad') }}
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { CalendarDays, CircleAlert, CreditCard, ReceiptText, Wallet } from '@lucide/vue'
import { computed, ref, watch, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminPaymentAPI } from '@/api/admin/payment'
import { extractI18nErrorMessage } from '@/utils/apiError'
import type { CurrencyAmounts, DashboardStats, TopUserPaymentStats } from '@/types/payment'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Icon from '@/components/icons/Icon.vue'
import DailyRevenueChart from '@/components/admin/payment/DailyRevenueChart.vue'
import { UiButton, UiMetricRibbon, UiSegmented, UiStatusDot, type RibbonMetric, type SegmentedOption } from '@/ui'

const { t } = useI18n()
const appStore = useAppStore()

const DAYS_OPTIONS = [7, 30, 90] as const
const days = ref<number>(30)
const loading = ref(false)
let loadSequence = 0
const stats = ref<DashboardStats | null>(null)

const daysSegmentedOptions = computed<SegmentedOption<number>[]>(() =>
  DAYS_OPTIONS.map((d) => ({ value: d, label: `${d}${t('payment.admin.daySuffix')}` }))
)

const ribbonMetrics = computed<RibbonMetric[]>(() => {
  if (!stats.value) return []
  return [
    {
      icon: ReceiptText,
      label: t('payment.admin.orderCount'),
      value: stats.value.total_count.toLocaleString(),
    },
    {
      icon: CalendarDays,
      label: t('payment.admin.todayRevenue'),
      value: formatCurrencySummary(stats.value.today_amount),
      sub: `${t('payment.admin.todayOrders')} ${stats.value.today_count.toLocaleString()}`,
    },
    {
      icon: CreditCard,
      label: t('payment.admin.avgAmount'),
      value: formatCurrencySummary(stats.value.avg_amount),
    },
  ]
})

function methodTone(type: string): 'ok' | 'info' | 'warn' | 'neutral' {
  if (type === 'wxpay' || type === 'wxpay_direct') return 'ok'
  if (type === 'alipay' || type === 'alipay_direct' || type === 'alipay_manual') return 'info'
  if (type === 'stripe' || type === 'airwallex') return 'warn'
  return 'neutral'
}

function rankClass(idx: number): string {
  if (idx === 0) return 'is-gold'
  if (idx === 1) return 'is-silver'
  if (idx === 2) return 'is-bronze'
  return 'is-default'
}

function sortedAmounts(amounts: CurrencyAmounts): [string, number][] {
  return Object.entries(amounts).sort(([left], [right]) => left.localeCompare(right))
}

function formatCurrencySummary(amounts: CurrencyAmounts): string {
  const entries = sortedAmounts(amounts)
  if (!entries.length) return formatMoney('USD', 0)
  return entries.map(([currency, amount]) => formatMoney(currency, amount)).join(' · ')
}

function sortedTopUsers(usersByCurrency: Record<string, TopUserPaymentStats[]>): [string, TopUserPaymentStats[]][] {
  return Object.entries(usersByCurrency).sort(([left], [right]) => left.localeCompare(right))
}

function hasTopUsers(usersByCurrency: Record<string, TopUserPaymentStats[]>): boolean {
  return Object.values(usersByCurrency).some(users => users.length > 0)
}

function formatMoney(currency: string, amount: number): string {
  return new Intl.NumberFormat(undefined, { style: 'currency', currency }).format(amount)
}

async function loadDashboard() {
  const sequence = ++loadSequence
  loading.value = true
  try {
    const res = await adminPaymentAPI.getDashboard(days.value)
    if (sequence === loadSequence) stats.value = res.data
  } catch (err: unknown) {
    if (sequence !== loadSequence) return
    stats.value = null
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    if (sequence === loadSequence) loading.value = false
  }
}

watch(days, () => loadDashboard())
onMounted(() => loadDashboard())
</script>

<style scoped>
.payment-rank-badge { border: 1px solid var(--atelier-border); }
.payment-rank-badge.is-gold { border-color: #d9ad43; background: #f8edc9; color: #6e4c00; }
.payment-rank-badge.is-silver { border-color: #aeb3b7; background: #eef0f1; color: #4e565b; }
.payment-rank-badge.is-bronze { border-color: #d28b5a; background: #fae8dc; color: #8a431b; }
.payment-rank-badge.is-default { background: var(--atelier-subtle); color: var(--atelier-ink-secondary); }
</style>
