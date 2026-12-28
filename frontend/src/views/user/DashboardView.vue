<template>
  <div class="desk-page usage-overview space-y-4">
    <header class="overview-header">
      <div class="flex min-w-0 flex-wrap items-baseline gap-x-3">
        <h1>{{ zh ? '工作台' : 'Dashboard' }}</h1>
        <span class="whitespace-nowrap text-xs text-[var(--atelier-ink-muted)]">{{ formattedToday }}</span>
      </div>
      <div class="overview-tools">
        <UiButton variant="ghost" size="sm" :aria-label="t('common.refresh')" :title="t('common.refresh')" :loading="loading" @click="refreshAll">
          <Icon v-if="!loading" name="refresh" size="sm" />
          <span class="hidden sm:inline">{{ t('common.refresh') }}</span>
        </UiButton>
        <UiButton variant="secondary" size="sm" @click="router.push('/playground')">
          <Icon name="play" size="xs" />
          {{ zh ? '调试台' : 'Playground' }}
        </UiButton>
        <UiButton size="sm" @click="router.push('/keys?create=1')">
          <Icon name="plus" size="sm" />
          {{ zh ? '创建密钥' : 'Create key' }}
        </UiButton>
      </div>
    </header>

    <!-- Error Alert -->
    <div
      v-if="error"
      role="alert"
      class="flex items-center justify-between gap-3 rounded-xl border border-[var(--atelier-err)]/25 bg-[var(--atelier-err-bg)] px-4 py-3 text-sm text-[var(--atelier-err)]"
    >
      <span>{{ error }}</span>
      <UiButton variant="secondary" size="sm" :disabled="loading" @click="refreshAll">
        {{ zh ? '重试' : 'Retry' }}
      </UiButton>
    </div>

    <!-- Initial Loading Skeleton -->
    <div
      v-if="loading && !stats"
      class="atelier-surface flex items-center justify-center py-14"
      role="status"
    >
      <LoadingSpinner />
    </div>

    <template v-if="stats">
      <UiMetricRibbon
        class="dashboard-metrics"
        :primary-label="zh ? '今日消费' : 'Spent today'"
        :primary-value="money(stats.today_actual_cost, 4)"
        :primary-meta="spendMeta"
        :primary-icon="Wallet"
        :metrics="ribbonMetrics"
        :aria-label="zh ? '用量统计' : 'Usage statistics'"
      >
        <div class="overview-status">
          <RouterLink
            to="/keys"
            class="key-state"
            :data-state="stats.active_api_keys ? 'active' : 'inactive'"
          >
            <CircleCheck v-if="stats.active_api_keys" :size="15" aria-hidden="true" />
            <TriangleAlert v-else :size="15" aria-hidden="true" />
            {{ stats.active_api_keys ? (zh ? '已启用密钥' : 'Active keys') : (zh ? '无可用密钥' : 'No active keys') }}
            <strong>{{ stats.active_api_keys }} / {{ stats.total_api_keys }}</strong>
            <Icon name="chevronRight" size="xs" />
          </RouterLink>
          <div v-if="!authStore.isSimpleMode" class="overview-wallet">
            <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
              <span class="overview-balance" :class="{ 'text-[var(--atelier-err)]': balance < 0 }">
                {{ zh ? '可用余额' : 'Balance' }} <strong>{{ money(balance, 2) }}</strong>
              </span>
              <span v-if="balanceHint" :class="{ 'balance-alert': balance <= 0 }">
                {{ balanceHint }}
              </span>
            </div>
            <div class="flex shrink-0 items-center gap-4">
              <RouterLink to="/redeem">{{ zh ? '兑换卡密' : 'Redeem' }}</RouterLink>
              <RouterLink v-if="!isBranchSite" to="/purchase">{{ zh ? '充值' : 'Top up' }}</RouterLink>
            </div>
          </div>
        </div>
      </UiMetricRibbon>

      <!-- Onboarding Checklist for Zero-Usage New Accounts -->
      <UserOnboardingChecklist
        v-if="stats.total_requests === 0"
        :key-count="stats.total_api_keys"
      />

      <div v-else class="overview-grid">
        <section class="overview-panel atelier-surface trend-panel">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h2>{{ zh ? '用量趋势' : 'Usage trend' }}</h2>
            <div class="chart-options">
              <UiSegmented
                v-model="rangePreset"
                :options="rangeOptions"
                size="sm"
                :aria-label="zh ? '时间范围' : 'Time range'"
                @update:model-value="onRangeChange"
              />
              <UiSegmented
                v-model="chartMetric"
                :options="metricOptions"
                size="sm"
                :aria-label="zh ? '指标维度' : 'Metric'"
              />
            </div>
          </div>

          <div class="period-summary">
            <strong v-if="trendSummaryText" :aria-label="(zh ? '区间合计 ' : 'Period total ') + trendSummaryText">
              {{ trendSummaryText }}
            </strong>
            <span>{{ startDate }} – {{ endDate }}</span>
          </div>

          <div
            v-if="chartError"
            role="alert"
            class="mt-4 flex items-center justify-between gap-2 rounded-lg border border-[var(--atelier-err)]/25 bg-[var(--atelier-err-bg)] px-3 py-2 text-xs text-[var(--atelier-err)]"
          >
            <span>{{ chartError }}</span>
            <UiButton variant="ghost" size="sm" @click="loadCharts">
              {{ zh ? '重试' : 'Retry' }}
            </UiButton>
          </div>

          <div class="usage-chart" :aria-busy="loadingCharts">
            <div
              v-if="loadingCharts && !trendData.length"
              class="flex h-full items-center justify-center"
              role="status"
            >
              <LoadingSpinner />
            </div>
            <div
              v-else-if="!trendData.length"
              class="flex h-full flex-col items-center justify-center px-4 text-center"
            >
              <p class="text-sm font-medium text-[var(--atelier-ink-secondary)]">
                {{ zh ? '还没有用量趋势' : 'No usage trend yet' }}
              </p>
              <p class="mt-1 max-w-sm text-xs leading-relaxed text-[var(--atelier-ink-muted)]">
                {{ zh ? '发送一次 API 请求后，这里会按时间显示用量变化。' : 'Send an API request to see usage change over time.' }}
              </p>
              <RouterLink
                to="/playground"
                class="mt-3 inline-flex items-center gap-1 text-xs font-medium text-[var(--atelier-accent-text)] transition-colors hover:text-[var(--atelier-accent-hover)]"
              >
                {{ zh ? '打开 API 调试台' : 'Open playground' }}
                <Icon name="arrowRight" size="xs" aria-hidden="true" />
              </RouterLink>
            </div>
            <Line
              v-else
              :data="chartJsData"
              :options="chartJsOptions"
              role="img"
              :aria-label="zh ? '所选时间内的用量趋势，点击数据点查看明细' : 'Usage trend over the selected period. Click a point to view details.'"
            />
          </div>

          <footer class="chart-footer">
            <span>{{ zh ? '点选日期查看明细' : 'Select a point for details' }}</span>
            <RouterLink to="/usage" class="overview-link">
              {{ zh ? '全部用量' : 'All usage' }} <Icon name="arrowRight" size="xs" />
            </RouterLink>
          </footer>
        </section>

        <section class="overview-panel atelier-surface models-panel">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h2>{{ zh ? '模型用量' : 'Model usage' }}</h2>
            <span class="text-xs text-[var(--atelier-ink-muted)]">
              {{ totalModelCost > 0 ? (zh ? '费用占比' : 'Spend share') : (zh ? '请求占比' : 'Request share') }}
            </span>
          </div>

          <div
            v-if="loadingCharts && !modelStats.length"
            class="flex flex-1 items-center justify-center py-10"
            role="status"
          >
            <LoadingSpinner />
          </div>
          <div
            v-else-if="!rankedModels.length"
            class="flex flex-1 items-center justify-center py-10 text-sm text-[var(--atelier-ink-muted)]"
          >
            {{ t('dashboard.noDataAvailable') }}
          </div>
          <ul v-else class="model-list">
            <li v-for="item in rankedModels" :key="item.model">
              <button
                type="button"
                class="model-row"
                :title="item.model"
                @click="drilldown({ start: startDate, end: endDate, model: item.model })"
              >
                <BrandModelIcon :model="item.model" size="sm" />
                <span class="truncate text-left text-sm font-medium">{{ item.model }}</span>
                <strong>{{ money(item.actual_cost, 2) }}</strong>
                <div class="model-row-meta">
                  <span class="model-requests">{{ formatCompact(item.requests) }} {{ zh ? '次' : 'req' }}</span>
                  <UiProgressBar :value="item.sharePct" tone="ok" :aria-label="item.model" />
                  <span class="model-share">{{ item.sharePct }}%</span>
                </div>
              </button>
            </li>
          </ul>

          <!-- Compact Platform Quota Watermarks (when configured) -->
          <div
            v-if="!authStore.isSimpleMode && platformQuotaRows.length"
            class="mt-5 border-t border-[var(--atelier-border-subtle)] pt-4"
          >
            <h3 class="text-xs font-medium text-[var(--atelier-ink-muted)]">
              {{ t('dashboard.platformQuota.title') }}
            </h3>
            <div class="mt-2.5 space-y-2.5">
              <div
                v-for="row in platformQuotaRows"
                :key="row.key"
                class="space-y-1"
              >
                <div class="flex items-center justify-between gap-2 text-xs">
                  <span class="flex min-w-0 items-center gap-1.5 font-medium text-[var(--atelier-ink)]">
                    <BrandPlatformIcon :platform="row.platform" size="xs" />
                    <span class="truncate">{{ row.label }}</span>
                    <span v-if="row.pct >= 80" class="quota-flag" :class="{ exhausted: row.pct >= 100 }">
                      <TriangleAlert :size="13" aria-hidden="true" />
                      {{ row.pct >= 100 ? (zh ? '已用尽' : 'Exhausted') : (zh ? '即将用尽' : 'Near limit') }}
                    </span>
                  </span>
                  <span class="shrink-0 font-mono tabular-nums">
                    <span class="text-[var(--atelier-ink)]">${{ row.used.toFixed(2) }}</span>
                    <span class="text-[var(--atelier-ink-muted)]"> / ${{ row.limit.toFixed(2) }}</span>
                  </span>
                </div>
                <UiProgressBar
                  :aria-label="row.label"
                  :value="row.pct"
                  :tone="row.pct >= 100 ? 'err' : row.pct >= 80 ? 'warn' : 'ok'"
                />
              </div>
            </div>
          </div>
        </section>
      </div>

      <div class="overview-grid">
        <section class="overview-panel atelier-surface">
          <div class="panel-heading">
            <h2>{{ zh ? 'API 接入' : 'API access' }}</h2>
            <RouterLink to="/keys" class="overview-link">
              {{ zh ? '管理密钥' : 'Manage keys' }}
              <Icon name="arrowRight" size="xs" />
            </RouterLink>
          </div>
          <div v-if="openAIBase" class="quick-connect">
            <span class="text-xs font-medium">Base URL</span>
            <code :title="openAIBase">{{ openAIBase }}</code>
            <UiButton
              variant="ghost" size="sm"
              :title="zh ? '复制地址' : 'Copy URL'"
              :aria-label="zh ? '复制地址' : 'Copy URL'"
              @click="copyBaseUrl"
            >
              <Icon name="copy" size="sm" />
            </UiButton>
            <UiButton variant="secondary" size="sm" @click="router.push('/keys?quickstart=1')">
              <Icon name="bolt" size="xs" />
              {{ zh ? '一键接入' : 'Quickstart' }}
            </UiButton>
          </div>

          <div v-if="keysError" class="overview-error" role="alert">
            {{ zh ? '密钥加载失败' : 'Could not load keys' }}
            <UiButton variant="secondary" size="sm" @click="loadQuickKeys">{{ zh ? '重试' : 'Retry' }}</UiButton>
          </div>
          <div
            v-else-if="loadingKeys && !quickKeys.length"
            class="flex items-center justify-center py-10"
            role="status"
          >
            <LoadingSpinner />
          </div>
          <div
            v-else-if="!quickKeys.length"
            class="py-5 text-center text-sm text-[var(--atelier-ink-muted)]"
          >
            {{ zh ? '暂无启用的密钥' : 'No active keys' }}
            <RouterLink class="overview-link ml-2" to="/keys?create=1">{{ zh ? '创建密钥' : 'Create key' }}</RouterLink>
          </div>
          <ul
            v-else
            class="divide-y divide-[var(--atelier-border-subtle)]"
          >
            <li
              v-for="apiKey in quickKeys"
              :key="apiKey.id"
              class="flex items-center justify-between gap-3 py-3 transition-colors hover:bg-[var(--atelier-hover)]"
            >
              <div class="flex min-w-0 items-center gap-3">
                <BrandPlatformIcon :platform="apiKey.group?.platform" size="sm" />
                <div class="min-w-0">
                  <div class="flex items-center gap-2">
                    <span class="truncate text-sm font-medium text-[var(--atelier-ink)]">
                      {{ apiKey.name }}
                    </span>
                    <UiStatusDot :tone="apiKey.status === 'active' ? 'ok' : 'neutral'" />
                    <span
                      v-if="apiKey.group?.name"
                      class="hidden truncate text-xs text-[var(--atelier-ink-muted)] sm:inline"
                    >
                      {{ apiKey.group.name }}
                    </span>
                  </div>
                  <div class="mt-0.5 flex flex-wrap items-center gap-x-2 font-mono text-xs text-[var(--atelier-ink-muted)]">
                    <span class="truncate">{{ maskApiKey(apiKey.key) }}</span>
                    <span v-if="apiKey.quota > 0" class="tabular-nums">
                      · ${{ apiKey.quota_used.toFixed(2) }} / ${{ apiKey.quota.toFixed(2) }}
                    </span>
                  </div>
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-1.5">
                <UiButton
                  variant="secondary"
                  size="sm"
                  :aria-label="(zh ? '复制密钥 ' : 'Copy key ') + apiKey.name"
                  @click="copyQuickKey(apiKey)"
                >
                  <Icon :name="copiedKeyId === apiKey.id ? 'check' : 'copy'" size="xs" aria-hidden="true" />
                  {{ copiedKeyId === apiKey.id ? (zh ? '已复制' : 'Copied') : (zh ? '复制' : 'Copy') }}
                </UiButton>
              </div>
            </li>
          </ul>
        </section>

        <section class="overview-panel atelier-surface">
          <div class="panel-heading">
            <h2>{{ zh ? '近期动态' : 'Recent activity' }}</h2>
            <UiSegmented
              v-model="feedTab"
              :options="feedTabOptions"
              size="sm"
              :aria-label="zh ? '动态视图' : 'Activity view'"
            />
          </div>

          <!-- Recent Usage Activity -->
          <div v-if="feedTab === 'activity'" class="min-w-0">
            <div
              v-if="recentError"
              role="alert"
              class="flex items-center justify-between gap-2 px-4 py-3 text-xs text-[var(--atelier-err)]"
            >
              <span>{{ recentError }}</span>
              <UiButton variant="ghost" size="sm" @click="loadRecent">
                {{ zh ? '重试' : 'Retry' }}
              </UiButton>
            </div>
            <div
              v-else-if="loadingUsage && !recentUsage.length"
              class="flex items-center justify-center py-10"
              role="status"
            >
              <LoadingSpinner />
            </div>
            <div
              v-else-if="!recentUsage.length"
              class="px-4 py-8 text-center text-xs text-[var(--atelier-ink-muted)]"
            >
              {{ t('dashboard.noUsageRecords') }}
            </div>
            <ul v-else class="grid gap-2 md:block md:divide-y md:divide-[var(--atelier-border-subtle)] md:gap-0">
              <li v-for="log in recentUsage" :key="log.id" class="atelier-surface-subtle md:rounded-none md:border-0 md:bg-transparent md:shadow-none">
                <RouterLink
                  :to="usageLocation(log)"
                  class="flex min-w-0 items-center justify-between gap-3 p-3 transition-colors hover:bg-[var(--atelier-hover)] md:px-0 md:py-3"
                >
                  <div class="flex min-w-0 items-center gap-2.5">
                      <BrandModelIcon :model="log.model" size="xs" />
                    <div class="min-w-0">
                      <p class="break-words text-sm font-medium text-[var(--atelier-ink)] sm:truncate">
                        {{ log.model }}
                      </p>
                      <p class="font-mono text-[11px] tabular-nums text-[var(--atelier-ink-muted)]">
                        {{ formatDateTime(log.created_at) }}
                      </p>
                    </div>
                  </div>
                  <div class="shrink-0 text-right font-mono tabular-nums">
                    <p class="text-xs font-medium text-[var(--atelier-ink)]">
                      {{ formatUsageMoney(log.actual_cost, 4) }}
                    </p>
                    <p class="text-[11px] text-[var(--atelier-ink-muted)]">
                      {{ formatCompact(logTotalTokens(log)) }} tok
                    </p>
                  </div>
                </RouterLink>
              </li>
            </ul>
          </div>

          <!-- System Announcements Feed -->
          <div v-else class="min-w-0">
            <div v-if="noticesError" class="overview-error" role="alert">
              {{ zh ? '公告加载失败' : 'Could not load notices' }}
              <UiButton variant="secondary" size="sm" @click="loadAnnouncements">{{ zh ? '重试' : 'Retry' }}</UiButton>
            </div>
            <div
              v-else-if="loadingAnnouncements && !announcements.length"
              class="flex items-center justify-center py-10"
              role="status"
            >
              <LoadingSpinner />
            </div>
            <div
              v-else-if="!announcements.length"
              class="px-4 py-8 text-center text-xs text-[var(--atelier-ink-muted)]"
            >
              {{ zh ? '暂无系统公告' : 'No announcements right now' }}
            </div>
            <ul v-else class="grid gap-2 md:block md:divide-y md:divide-[var(--atelier-border-subtle)] md:gap-0">
              <li v-for="item in announcements" :key="item.id" class="atelier-surface-subtle md:rounded-none md:border-0 md:bg-transparent md:shadow-none">
                <button
                  type="button"
                  class="block w-full min-w-0 p-3 text-left transition-colors hover:bg-[var(--atelier-hover)] md:px-0 md:py-3"
                  :aria-expanded="expandedAnnouncementId === item.id"
                  @click="toggleAnnouncement(item)"
                >
                  <div class="flex items-center justify-between gap-3">
                    <div class="flex min-w-0 items-center gap-2.5">
                      <UiStatusDot :tone="item.read_at ? 'neutral' : 'info'" />
                      <span
                        class="min-w-0 break-words text-sm text-[var(--atelier-ink)] sm:truncate"
                        :class="item.read_at ? 'font-normal' : 'font-medium'"
                      >
                        {{ item.title }}
                      </span>
                    </div>
                    <span class="shrink-0 font-mono text-[11px] tabular-nums text-[var(--atelier-ink-muted)]">
                      {{ formatDateTime(item.created_at) }}
                    </span>
                  </div>
                  <p
                    v-if="expandedAnnouncementId === item.id"
                    class="mt-2 whitespace-pre-line pl-4 text-xs leading-relaxed text-[var(--atelier-ink-secondary)]"
                  >
                    {{ item.content }}
                  </p>
                </button>
              </li>
            </ul>
          </div>
        </section>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { isBranchSite } from '@/hk/branchSite'
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Line } from 'vue-chartjs'
import {
  Chart as ChartJS,
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Tooltip,
  Filler,
  type ChartOptions,
  type ScriptableContext
} from 'chart.js'
import {
  UiMetricRibbon,
  UiButton,
  UiSegmented,
  UiProgressBar,
  UiStatusDot,
  BrandModelIcon,
  BrandPlatformIcon,
  type RibbonMetric,
  type SegmentedOption
} from '@/ui'
import { usageDrilldownQuery, validUsageDate, type UsageDrilldown } from '@/views/portal/usageRoute'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { usageAPI, type UserDashboardStats as UserStatsType } from '@/api/usage'
import { keysAPI } from '@/api/keys'
import announcementsAPI from '@/api/announcements'
import { getMyPlatformQuotas } from '@/api/user'
import { useChartPalette, useChartTheme } from '@/composables/useChartPalette'
import { Activity, CircleCheck, Coins, Timer, TriangleAlert, Wallet } from '@lucide/vue'
import { usePatrickApiBase } from '@/composables/usePatrickApiBase'
import { useClipboard } from '@/composables/useClipboard'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Icon from '@/components/icons/Icon.vue'
import UserOnboardingChecklist from '@/components/user/dashboard/UserOnboardingChecklist.vue'
import { formatDateLocalInput, formatDateTime } from '@/utils/format'
import { formatUsageMoney } from '@/utils/portalUsage'
import { maskApiKey } from '@/utils/maskApiKey'
import type {
  ApiKey,
  UsageLog,
  TrendDataPoint,
  ModelStat,
  PlatformQuotaItem,
  UserAnnouncement
} from '@/types'

ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Filler)

const { t, locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const authStore = useAuthStore()
const appStore = useAppStore()
const router = useRouter()
const palette = useChartPalette()
const chartTheme = useChartTheme()
const { openAIBase } = usePatrickApiBase()
const { copyToClipboard } = useClipboard()

const user = computed(() => authStore.user)
const formattedToday = computed(() =>
  new Date().toLocaleDateString(locale.value, { month: 'short', day: 'numeric', weekday: 'short' })
)

const stats = ref<UserStatsType | null>(null)
const loading = ref(false)
const loadingUsage = ref(false)
const loadingCharts = ref(false)
const loadingKeys = ref(false)
const loadingAnnouncements = ref(false)
const error = ref('')
const chartError = ref('')
const recentError = ref('')
const keysError = ref(false)
const noticesError = ref(false)

const trendData = ref<TrendDataPoint[]>([])
const modelStats = ref<ModelStat[]>([])
const recentUsage = ref<UsageLog[]>([])
const platformQuotas = ref<PlatformQuotaItem[] | null>(null)
const quickKeys = ref<ApiKey[]>([])
const announcements = ref<UserAnnouncement[]>([])
const expandedAnnouncementId = ref<number | null>(null)
const copiedKeyId = ref<number | null>(null)

type RangePreset = '24h' | '7d' | '30d'
type ChartMetric = 'cost' | 'tokens'
type FeedTab = 'activity' | 'notices'

const rangePreset = ref<RangePreset>('7d')
const chartMetric = ref<ChartMetric>('cost')
const feedTab = ref<FeedTab>('activity')

const startDate = ref(formatDateLocalInput(new Date(Date.now() - 6 * 86400000)))
const endDate = ref(formatDateLocalInput(new Date()))
const granularity = ref<'day' | 'hour'>('day')

let chartRequest = 0
let disposed = false
let copyResetTimer: ReturnType<typeof setTimeout> | undefined
const today = formatDateLocalInput(new Date())

const rangeOptions = computed<SegmentedOption<RangePreset>[]>(() => [
  { value: '24h', label: '24h' },
  { value: '7d', label: '7d' },
  { value: '30d', label: '30d' }
])

const metricOptions = computed<SegmentedOption<ChartMetric>[]>(() => [
  { value: 'cost', label: zh.value ? '费用' : 'Cost' },
  { value: 'tokens', label: 'Tokens' }
])

const unreadNoticeCount = computed(() => announcements.value.filter((a) => !a.read_at).length)

const feedTabOptions = computed<SegmentedOption<FeedTab>[]>(() => [
  { value: 'activity', label: zh.value ? '最近请求' : 'Activity' },
  {
    value: 'notices',
    label: unreadNoticeCount.value > 0
      ? (zh.value ? `系统公告 (${unreadNoticeCount.value})` : `Notices (${unreadNoticeCount.value})`)
      : (zh.value ? '系统公告' : 'Notices')
  }
])

function onRangeChange(next: RangePreset) {
  const now = Date.now()
  if (next === '24h') {
    startDate.value = formatDateLocalInput(new Date(now - 86400000))
    endDate.value = formatDateLocalInput(new Date(now))
    granularity.value = 'hour'
  } else if (next === '30d') {
    startDate.value = formatDateLocalInput(new Date(now - 29 * 86400000))
    endDate.value = formatDateLocalInput(new Date(now))
    granularity.value = 'day'
  } else {
    startDate.value = formatDateLocalInput(new Date(now - 6 * 86400000))
    endDate.value = formatDateLocalInput(new Date(now))
    granularity.value = 'day'
  }
  void loadCharts()
}

function drilldown(value: UsageDrilldown) {
  void router.push({ path: '/usage', query: usageDrilldownQuery(value) })
}

async function copyBaseUrl() {
  if (openAIBase.value && (await copyToClipboard(openAIBase.value))) {
    appStore.showSuccess(zh.value ? '已复制 API Base URL' : 'API Base URL copied')
  }
}

async function copyQuickKey(apiKey: ApiKey) {
  if (await copyToClipboard(apiKey.key)) {
    copiedKeyId.value = apiKey.id
    appStore.showSuccess(zh.value ? `已复制密钥：${apiKey.name}` : `Copied key: ${apiKey.name}`)
    clearTimeout(copyResetTimer)
    copyResetTimer = setTimeout(() => {
      if (copiedKeyId.value === apiKey.id) copiedKeyId.value = null
    }, 1800)
  }
}

async function toggleAnnouncement(item: UserAnnouncement) {
  expandedAnnouncementId.value = expandedAnnouncementId.value === item.id ? null : item.id
  if (!item.read_at) {
    try {
      await announcementsAPI.markRead(item.id)
      item.read_at = new Date().toISOString()
    } catch {
      // Non-critical read marker failure
    }
  }
}

// Formatting helpers
function money(val: number, digits: number): string {
  return formatUsageMoney(val, digits).replace('USD ', '$')
}

function formatNumber(val: number): string {
  return Number.isFinite(val) ? val.toLocaleString() : '0'
}

function formatCompact(val: number): string {
  if (!Number.isFinite(val)) return '0'
  if (val >= 1_000_000) return `${(val / 1_000_000).toFixed(1)}M`
  if (val >= 1_000) return `${(val / 1_000).toFixed(1)}K`
  return val.toLocaleString()
}

function formatDuration(ms: number): string {
  if (!Number.isFinite(ms) || ms <= 0) return '—'
  if (ms >= 1000) return `${(ms / 1000).toFixed(2)}s`
  return `${Math.round(ms)}ms`
}

function logTotalTokens(log: UsageLog): number {
  return (
    (log.input_tokens || 0) +
    (log.output_tokens || 0) +
    (log.cache_creation_tokens || 0) +
    (log.cache_read_tokens || 0)
  )
}

function usageLocation(log: UsageLog) {
  const day = formatDateLocalInput(new Date(log.created_at))
  return {
    path: '/usage',
    query: usageDrilldownQuery({ start: day, end: day, model: log.model, key: log.api_key_id })
  }
}

const balance = computed(() => user.value?.balance ?? 0)
const balanceHint = computed(() => {
  if (!stats.value) return ''
  if (balance.value <= 0) return zh.value ? '余额不足' : 'Low balance'
  const daysInRange = rangePreset.value === '30d' ? 30 : rangePreset.value === '24h' ? 1 : 7
  const avgDaily = trendData.value.length
    ? trendData.value.reduce((sum, d) => sum + (d.actual_cost || 0), 0) / daysInRange
    : stats.value.today_actual_cost
  if (avgDaily <= 0.01) return ''
  const days = Math.floor(balance.value / avgDaily)
  if (days < 1) return zh.value ? '预计可用不足 1 天' : 'Less than a day left'
  if (days > 999) return zh.value ? '预计可用 999 天以上' : 'Over 999 days left'
  return zh.value ? `预计可用 ${days} 天` : `~${days} days left`
})

const spendMeta = computed(() => {
  const s = stats.value
  if (!s) return ''
  return s.today_cost > s.today_actual_cost
    ? `${zh.value ? '标准价' : 'List price'} ${money(s.today_cost, 2)}`
    : `${t('common.total')} ${money(s.total_actual_cost, 2)}`
})

const ribbonMetrics = computed<RibbonMetric[]>(() => {
  const s = stats.value
  if (!s) return []
  const cache = (s.today_cache_creation_tokens || 0) + (s.today_cache_read_tokens || 0)
  return [
    {
      label: zh.value ? '今日请求' : 'Requests today',
      value: formatNumber(s.today_requests),
      icon: Activity,
      sub: `${t('common.total')} ${formatNumber(s.total_requests)}`
    },
    {
      label: zh.value ? '今日 Token' : 'Tokens today',
      value: formatCompact(s.today_tokens),
      title: formatNumber(s.today_tokens),
      icon: Coins,
      sub: `${zh.value ? '缓存' : 'Cached'} ${formatCompact(cache)}`
    },
    {
      label: zh.value ? '平均响应' : 'Avg. response',
      value: formatDuration(s.average_duration_ms),
      icon: Timer,
      sub: `RPM ${formatCompact(s.rpm)} · TPM ${formatCompact(s.tpm)}`
    }
  ]
})

const trendSummaryText = computed(() => {
  if (!trendData.value.length) return ''
  if (chartMetric.value === 'cost') {
    const sum = trendData.value.reduce((acc, item) => acc + (item.actual_cost || 0), 0)
    return money(sum, 4)
  }
  const sumTokens = trendData.value.reduce((acc, item) => acc + (item.total_tokens || 0), 0)
  return `${formatCompact(sumTokens)} tokens`
})

const chartJsData = computed(() => {
  const stroke = palette.value[0]
  const values = trendData.value.map((item) =>
    chartMetric.value === 'cost' ? Number(item.actual_cost || 0) : Number(item.total_tokens || 0)
  )
  return {
    labels: trendData.value.map((item) =>
      granularity.value === 'hour' ? item.date.slice(11, 16) || item.date : item.date.slice(5)
    ),
    datasets: [
      {
        label: chartMetric.value === 'cost'
          ? (zh.value ? '实际消费 (USD)' : 'Actual spend (USD)')
          : (zh.value ? '总 Tokens' : 'Total tokens'),
        data: values,
        borderColor: stroke,
        borderWidth: 2.25,
        fill: true,
        cubicInterpolationMode: 'monotone' as const,
        tension: 0.35,
        pointRadius: trendData.value.length > 36 ? 0 : 2.5,
        pointHoverRadius: 5,
        pointHitRadius: 14,
        pointBackgroundColor: chartTheme.value.tooltip.backgroundColor,
        pointBorderColor: stroke,
        pointBorderWidth: 1.75,
        backgroundColor: (ctx: ScriptableContext<'line'>) => {
          const chart = ctx.chart
          const { ctx: canvasCtx, chartArea } = chart
          if (!chartArea) return stroke + '12'
          const gradient = canvasCtx.createLinearGradient(0, chartArea.top, 0, chartArea.bottom)
          gradient.addColorStop(0, stroke + '36')
          gradient.addColorStop(1, stroke + '03')
          return gradient
        }
      }
    ]
  }
})

const chartJsOptions = computed<ChartOptions<'line'>>(() => {
  const { text: tickColor, grid: gridColor, tooltip } = chartTheme.value
  return {
    responsive: true,
    maintainAspectRatio: false,
    animation: false,
    interaction: { intersect: false, mode: 'index' },
    onClick: (_event, items) => {
      const point = trendData.value[items[0]?.index ?? -1]
      if (!point) return
      const day = point.date.slice(0, 10)
      if (validUsageDate(day)) drilldown({ start: day, end: day })
    },
    plugins: {
      legend: { display: false },
      tooltip: {
        ...tooltip,
        displayColors: false,
        callbacks: {
          title: (items) => {
            const idx = items[0]?.dataIndex ?? -1
            return trendData.value[idx]?.date || items[0]?.label || ''
          },
          label: (item) => {
            const val = Number(item.parsed.y || 0)
            return chartMetric.value === 'cost'
              ? formatUsageMoney(val, 4)
              : `${val.toLocaleString()} tokens`
          }
        }
      }
    },
    scales: {
      x: {
        border: { display: false },
        grid: { display: false },
        ticks: {
          color: tickColor,
          maxTicksLimit: 7,
          maxRotation: 0,
          font: { size: 11, family: "'IBM Plex Mono', ui-monospace, monospace" }
        }
      },
      y: {
        beginAtZero: true,
        border: { display: false },
        grid: { color: gridColor },
        ticks: {
          color: tickColor,
          padding: 8,
          maxTicksLimit: 5,
          font: { size: 11, family: "'IBM Plex Mono', ui-monospace, monospace" },
          callback: (value) => {
            const n = Number(value)
            return chartMetric.value === 'cost' ? `$${n < 1 ? n.toFixed(2) : n.toFixed(0)}` : formatCompact(n)
          }
        }
      }
    }
  }
})

// Active Model Breakdown
const totalModelCost = computed(() =>
  modelStats.value.reduce((sum, item) => sum + (item.actual_cost || 0), 0)
)
const totalModelRequests = computed(() =>
  modelStats.value.reduce((sum, item) => sum + (item.requests || 0), 0)
)

const rankedModels = computed(() => {
  const sorted = [...modelStats.value].sort((a, b) => {
    const diff = (b.actual_cost || 0) - (a.actual_cost || 0)
    return diff !== 0 ? diff : (b.requests || 0) - (a.requests || 0)
  })
  const useCost = totalModelCost.value > 0
  const denom = useCost ? totalModelCost.value : totalModelRequests.value
  return sorted.slice(0, 6).map((item) => {
    const numer = useCost ? (item.actual_cost || 0) : (item.requests || 0)
    const sharePct = denom > 0 ? Math.round((numer / denom) * 100) : 0
    return { ...item, sharePct }
  })
})

// Platform Quotas (only configured limits)
const PLATFORM_LABELS: Record<string, string> = {
  anthropic: 'Claude',
  openai: 'OpenAI',
  gemini: 'Gemini',
  antigravity: 'Antigravity',
  grok: 'Grok',
  kimi: 'Kimi',
  zhipu: 'Zhipu GLM',
  deepseek: 'DeepSeek',
  minimax: 'MiniMax'
}

const platformQuotaRows = computed(() => {
  const rows: Array<{ key: string; platform: string; label: string; used: number; limit: number; pct: number }> = []
  for (const q of platformQuotas.value ?? []) {
    const windows: Array<{ k: 'daily' | 'weekly' | 'monthly'; zh: string; en: string }> = [
      { k: 'daily', zh: '日额', en: 'Daily' },
      { k: 'weekly', zh: '周额', en: 'Weekly' },
      { k: 'monthly', zh: '月额', en: 'Monthly' }
    ]
    for (const w of windows) {
      const limit = Number(q[`${w.k}_limit_usd` as keyof PlatformQuotaItem])
      if (Number.isFinite(limit) && limit > 0) {
        const used = Number(q[`${w.k}_usage_usd` as keyof PlatformQuotaItem]) || 0
        const pct = Math.min(100, Math.floor((used / limit) * 100))
        rows.push({
          key: `${q.platform}-${w.k}`,
          platform: q.platform,
          label: `${PLATFORM_LABELS[q.platform] ?? q.platform} · ${zh.value ? w.zh : w.en}`,
          used,
          limit,
          pct
        })
      }
    }
  }
  return rows.sort((a, b) => b.pct - a.pct).slice(0, 4)
})

// Real API Data Loaders
async function loadStats() {
  loading.value = true
  error.value = ''
  try {
    await authStore.refreshUser()
    const data = await usageAPI.getDashboardStats()
    if (!disposed) stats.value = data
  } catch (cause) {
    if (!disposed) {
      error.value = zh.value ? '暂时无法获取账户概览，请重试。' : 'Unable to load your overview. Please try again.'
    }
    console.error('Failed to load dashboard stats:', cause)
  } finally {
    if (!disposed) loading.value = false
  }
}

async function loadCharts() {
  const request = ++chartRequest
  loadingCharts.value = true
  chartError.value = ''
  try {
    const [trend, models] = await Promise.all([
      usageAPI.getDashboardTrend({
        start_date: startDate.value,
        end_date: endDate.value,
        granularity: granularity.value
      }),
      usageAPI.getDashboardModels({
        start_date: startDate.value,
        end_date: endDate.value
      })
    ])
    if (disposed || request !== chartRequest) return
    trendData.value = trend.trend || []
    modelStats.value = models.models || []
  } catch (cause) {
    if (!disposed && request === chartRequest) {
      chartError.value = zh.value ? '趋势暂时无法加载，请重试。' : 'Unable to load trends. Please retry.'
    }
    console.error('Failed to load charts:', cause)
  } finally {
    if (!disposed && request === chartRequest) loadingCharts.value = false
  }
}

async function loadRecent() {
  loadingUsage.value = true
  recentError.value = ''
  try {
    const res = await usageAPI.getByDateRange(
      formatDateLocalInput(new Date(Date.now() - 6 * 86400000)),
      today
    )
    if (!disposed) recentUsage.value = res.items.slice(0, 5)
  } catch (cause) {
    if (!disposed) {
      recentError.value = zh.value ? '最近请求加载失败，请重试。' : 'Unable to load recent requests. Please retry.'
    }
    console.error('Failed to load recent usage:', cause)
  } finally {
    if (!disposed) loadingUsage.value = false
  }
}

async function loadPlatformQuotas() {
  try {
    const data = await getMyPlatformQuotas()
    if (!disposed) platformQuotas.value = data.platform_quotas ?? []
  } catch (cause) {
    console.warn('Failed to load platform quotas:', cause)
    if (!disposed) platformQuotas.value = null
  }
}

async function loadQuickKeys() {
  keysError.value = false
  loadingKeys.value = true
  try {
    const res = await keysAPI.list(1, 3, {
      status: 'active',
      sort_by: 'created_at',
      sort_order: 'desc'
    })
    if (!disposed) quickKeys.value = res.items || []
  } catch {
    if (!disposed) keysError.value = true
  } finally {
    if (!disposed) loadingKeys.value = false
  }
}

async function loadAnnouncements() {
  noticesError.value = false
  loadingAnnouncements.value = true
  try {
    const items = await announcementsAPI.list()
    if (!disposed) announcements.value = (items || []).slice(0, 5)
  } catch {
    if (!disposed) noticesError.value = true
  } finally {
    if (!disposed) loadingAnnouncements.value = false
  }
}

function refreshAll() {
  void loadStats()
  void loadCharts()
  void loadRecent()
  void loadPlatformQuotas()
  void loadQuickKeys()
  void loadAnnouncements()
}

onMounted(refreshAll)
onBeforeUnmount(() => {
  disposed = true
  chartRequest++
  clearTimeout(copyResetTimer)
})
</script>

<style scoped>
.overview-header, .overview-tools, .overview-status, .overview-wallet, .key-state,
.panel-heading, .overview-link, .chart-options, .chart-footer, .overview-error, .period-summary {
  display: flex;
  align-items: center;
  gap: 8px;
}

.usage-overview {
  container: dashboard / inline-size;
}

.overview-header, .overview-status, .panel-heading, .chart-footer, .overview-error {
  justify-content: space-between;
}

.overview-header, .overview-status, .overview-wallet, .panel-heading, .period-summary {
  flex-wrap: wrap;
}

.overview-tools :deep(.atelier-btn) {
  min-height: 36px;
  white-space: nowrap;
  font-size: 13px;
}

.dashboard-metrics {
  border: 0;
  background: transparent;
}
.dashboard-metrics :deep(.metric-grid) { padding: 0; gap: 12px; }
.dashboard-metrics :deep(.metric) { padding: clamp(12px, 1.6cqi, 20px); }
.overview-status {
  margin-top: 12px;
  background: var(--atelier-surface);
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-card);
  padding: 4px clamp(16px, 2cqi, 28px);
  color: var(--atelier-ink-secondary);
  font-size: 13px;
}

.key-state, .overview-wallet a, .overview-link {
  display: inline-flex;
  align-items: center;
  min-height: 36px;
  white-space: nowrap;
  font-weight: 540;
}

.key-state[data-state='active'] > :first-child { color: var(--atelier-ok); }
.key-state[data-state='inactive'], .balance-alert, .quota-flag { color: var(--atelier-warn); }
.overview-wallet { gap: 4px 20px; font-size: 12px; }
.overview-wallet a, .overview-link { font-size: 13px; color: var(--atelier-accent-text); }
.overview-wallet a:hover, .key-state:hover, .overview-link:hover { text-decoration: underline; }
.overview-balance { white-space: nowrap; }
:global(.user-portal[data-navigation-mode='desktop'][data-sidebar-collapsed='false'] .overview-balance) { display: none; }

.overview-grid {
  display: grid;
  gap: 16px;
  grid-template-columns: minmax(0, 1.48fr) minmax(0, 1fr);
}

.overview-panel {
  min-width: 0;

  padding: 16px 20px;
}

.overview-panel h2 {
  font-size: 16px;
  font-weight: 650;
  letter-spacing: -0.015em;
}

.panel-heading { margin-bottom: 8px; }
.trend-panel, .models-panel { display: flex; flex-direction: column; }
.period-summary { align-items: baseline; margin-top: 8px; gap: 4px 12px; }
.period-summary strong { font-weight: 620; font-size: 21px; line-height: 1.2; }
.period-summary span, .chart-footer, .model-requests, .model-share {
  font-size: 12px;
  color: var(--atelier-ink-muted);
}
.usage-chart {
  position: relative;
  min-width: 0;
  margin-top: 16px;
  width: 100%;
  min-height: 180px;
  flex: 1 1 180px;
  max-height: 360px;
  overflow: hidden;
}
.chart-footer { padding-top: 8px; }
.quota-flag { display: inline-flex; align-items: center; gap: 4px; white-space: nowrap; }
.quota-flag.exhausted, .overview-error { color: var(--atelier-err); }
.models-panel > :first-child { min-height: 36px; }
.model-list { margin: 12px -8px 0; }
.model-row {
  display: grid;
  grid-template-columns: 20px minmax(0, 1fr) auto;
  align-items: center;
  min-width: 0;
  gap: 6px 8px;
  padding: 10px 8px;
  border-radius: 8px;
  border-top: 1px solid var(--atelier-border-subtle);
  overflow: hidden;
  width: 100%;
  text-align: end;
  transition: background-color var(--motion-fast);
}
.model-row:first-child { border-top-color: transparent; }
.model-row:hover { background: var(--atelier-hover); }
.model-row:focus-visible {
  outline: 2px solid var(--atelier-focus);
  outline-offset: -2px;
  background: var(--atelier-accent-soft);
}
.model-row strong {
  color: var(--atelier-ink);
  font-family: var(--font-mono);
  font-size: 14px;
  font-variant-numeric: tabular-nums;
  font-weight: 620;
}
.model-row-meta {
  grid-column: 2 / -1;
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  min-width: 0;
  gap: 8px;
}
.model-row :deep(.atelier-progress-track) { width: 100%; min-width: 0; height: 5px; }
.quick-connect {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto auto;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  margin-bottom: 4px;
  border-radius: 8px;
  background: var(--atelier-header-band);
  color: var(--atelier-ink-secondary);
}
.quick-connect code {
  min-width: 0;
  max-width: 100%;
  overflow-x: auto;
  white-space: nowrap;
  overflow-wrap: normal;
  font-size: 12px;
  scrollbar-width: thin;
}
.quick-connect :deep(.atelier-btn-ghost) { padding: 0; width: 32px; }

@container dashboard (max-width: 840px) {
  .overview-grid { grid-template-columns: minmax(0, 1fr); }
  .overview-wallet { justify-content: space-between; }
}

@media (max-width: 767px) {
  .overview-status { gap: 0; padding: 4px 14px; }
  .overview-wallet { width: 100%; flex-wrap: nowrap; gap: 8px; }
  .overview-panel { padding: 12px 14px; }
  .overview-header, .chart-options { gap: 4px; }
  .overview-tools { gap: 6px; }
  .overview-tools :deep(.atelier-btn) { padding-inline: 10px; }
  .overview-tools :deep(.atelier-btn-ghost) { padding: 0; width: 40px; }
  .usage-overview :deep(.atelier-btn), .overview-link, .overview-wallet a, .key-state { min-height: 40px; }
  .usage-overview :deep(.atelier-segmented-item) { min-height: 34px; }
  .usage-overview :deep(.atelier-segmented) { padding: 3px; }
  .quick-connect { grid-template-columns: minmax(0, 1fr) auto; padding: 4px 8px; gap: 0 8px; }
  .quick-connect code { grid-row: 2; grid-column: 1 / -1; padding: 4px 0 8px; }
  .quick-connect :deep(.atelier-btn-ghost) { grid-row: 1; grid-column: 1; margin-left: 64px; }
  .quick-connect > span { grid-row: 1; grid-column: 1; width: max-content; }
  .usage-chart { min-height: 210px; margin-top: 12px; }
}

@media (max-width: 540px) {
  .overview-grid { gap: 12px; }
  .overview-header { display: grid; grid-template-columns: minmax(0, 1fr) auto; }
  .overview-header > :first-child { flex-direction: column; }
  .overview-tools :deep(.atelier-btn) { font-size: 12px; padding-inline: 8px; gap: 4px; }
  .overview-tools :deep(.atelier-btn-ghost) { width: 32px; }
  .chart-options { flex-wrap: wrap; width: 100%; justify-content: space-between; }
  .period-summary strong { font-size: 18px; }
  .period-summary span { font-size: 11px; }
}

@media (max-width: 359px) {
  .overview-header { display: flex; }
  .overview-header > :first-child { flex-direction: row; }
}

@media (max-width: 420px) {
  .overview-header { display: flex; }
  .overview-header > :first-child {
    flex: 0 0 100%;
    flex-direction: row;
    min-width: 0;
  }
  .overview-tools { margin-left: auto; }
}
</style>
