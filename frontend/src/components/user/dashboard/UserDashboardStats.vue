<template>
  <div class="workspace-metrics" :class="{ 'workspace-metrics-simple': isSimple }">
    <article v-if="!isSimple" data-metric="balance" class="workspace-metric workspace-metric-balance">
      <div class="workspace-metric-label"><span>{{ t('dashboard.balance') }}</span><Icon name="creditCard" size="sm" /></div>
      <strong class="metric-value">USD {{ formatBalance(balance) }}</strong>
      <div class="workspace-metric-note"><span>{{ t('common.available') }}</span><RouterLink to="/purchase">{{ tx('充值余额', 'Top up') }} <span aria-hidden="true">↗</span></RouterLink></div>
    </article>
    <article data-metric="requests" class="workspace-metric">
      <div class="workspace-metric-label"><span>{{ t('dashboard.todayRequests') }}</span><Icon name="chart" size="sm" /></div>
      <strong class="metric-value">{{ formatNumber(stats.today_requests) }}</strong>
      <p v-if="stats.total_requests !== stats.today_requests" class="workspace-metric-note">{{ t('common.total') }} · {{ formatNumber(stats.total_requests) }}</p>
    </article>
    <article data-metric="cost" class="workspace-metric">
      <div class="workspace-metric-label"><span>{{ t('dashboard.todayCost') }}</span><Icon name="dollar" size="sm" /></div>
      <strong class="metric-value">{{ formatCost(stats.today_actual_cost) }}</strong>
      <p v-if="stats.today_cost !== stats.today_actual_cost" class="workspace-metric-note">{{ t('dashboard.standard') }} · {{ formatCost(stats.today_cost) }}</p>
    </article>
    <article data-metric="latency" class="workspace-metric">
      <div class="workspace-metric-label"><span>{{ t('dashboard.avgResponse') }}</span><Icon name="clock" size="sm" /></div>
      <strong class="metric-value">{{ formatDuration(stats.average_duration_ms) }}</strong>
      <p class="workspace-metric-note">{{ tx('累计请求平均总耗时', 'Average duration across all requests') }}</p>
    </article>
  </div>
  <div class="workspace-facts" :aria-label="tx('更多账户数据', 'More account statistics')">
    <RouterLink to="/keys" data-metric="keys"><Icon name="key" size="sm" /><span>{{ t('dashboard.apiKeys') }}</span><strong>{{ stats.active_api_keys }} / {{ stats.total_api_keys }}</strong><small>{{ t('common.active') }}</small><span aria-hidden="true">↗</span></RouterLink>
    <div data-metric="tokens"><span>{{ t('dashboard.todayTokens') }}</span><strong>{{ formatTokens(stats.today_tokens) }}</strong><small>{{ t('dashboard.cache') }}: {{ formatTokens(stats.today_cache_creation_tokens + stats.today_cache_read_tokens) }}</small></div>
    <div data-metric="tokens"><span>{{ t('dashboard.totalTokens') }}</span><strong>{{ formatTokens(stats.total_tokens) }}</strong><small>{{ t('dashboard.cache') }}: {{ formatTokens(stats.total_cache_creation_tokens + stats.total_cache_read_tokens) }}</small></div>
    <div data-metric="performance"><span>RPM / TPM</span><strong>{{ formatTokens(stats.rpm) }} / {{ formatTokens(stats.tpm) }}</strong><small>{{ tx('当前吞吐', 'Current throughput') }}</small></div>
  </div>
  <section v-if="!isSimple && platformCards.length" class="workspace-platforms">
    <header class="workspace-section-title"><div><h2>{{ t('dashboard.platformBreakdown') }}</h2></div><span class="portal-tag">{{ t('dashboard.platformCount', { count: platformCount }) }}</span></header>
    <div class="workspace-platform-grid">
      <article v-for="item in platformCards" :key="item.platform" data-testid="platform-card" :data-platform="item.platform" class="workspace-platform" :class="{ 'workspace-platform-other': item.isOther }">
        <header>
          <span v-if="!item.isOther" class="workspace-platform-icon" aria-hidden="true">
            <PlatformIcon :platform="(item.platform as any)" size="sm" />
          </span>
          <span v-else class="platform-ink-dot" aria-hidden="true"></span>
          <h3>{{ item.isOther ? t('dashboard.platformOther') : platformLabel(item.platform) }}</h3>
          <strong :title="t('dashboard.actual')">{{ formatCost(item.total_actual_cost) }}</strong>
        </header>
        <dl><div><dt>{{ t('dashboard.todayCost') }}</dt><dd>{{ formatCost(item.today_actual_cost) }}</dd></div><div><dt>{{ t('dashboard.requests') }}</dt><dd>{{ item.total_requests > 0 ? formatNumber(item.total_requests) : '—' }}</dd></div><div><dt>{{ t('dashboard.tokens') }}</dt><dd>{{ item.total_tokens > 0 ? formatTokens(item.total_tokens) : '—' }}</dd></div></dl>
        <div v-if="hasAnyLimit(item.quota) && !item.isOther" class="workspace-quotas">
          <h4>{{ t('dashboard.platformQuota.title') }}</h4>
          <div v-for="w in (['daily', 'weekly', 'monthly'] as const)" :key="w" class="workspace-quota-row">
            <div class="workspace-quota-copy"><span>{{ t(`dashboard.platformQuota.${w}`) }}</span>
              <strong v-if="quotaVal(item.quota, `${w}_limit_usd`) == null">{{ tx('无限制', 'Unlimited') }}</strong>
              <strong v-else-if="quotaVal(item.quota, `${w}_limit_usd`) === 0" class="quota-disabled">{{ t('dashboard.platformQuota.disabled') }}</strong>
              <strong v-else>USD {{ formatUsd(Number(quotaVal(item.quota, `${w}_usage_usd`)) || 0) }} / USD {{ formatUsd(Number(quotaVal(item.quota, `${w}_limit_usd`))) }}</strong>
              <small v-if="quotaVal(item.quota, `${w}_window_resets_at`)">{{ t('dashboard.platformQuota.resetsAt', { time: formatResetTime(String(quotaVal(item.quota, `${w}_window_resets_at`))) }) }}</small>
            </div>
            <div v-if="Number(quotaVal(item.quota, `${w}_limit_usd`)) > 0" class="quota-vessel" role="progressbar" :aria-label="`${platformLabel(item.platform)} ${t(`dashboard.platformQuota.${w}`)}`" :aria-valuenow="calcPercent(Number(quotaVal(item.quota, `${w}_usage_usd`)) || 0, Number(quotaVal(item.quota, `${w}_limit_usd`)))" :aria-valuemin="0" :aria-valuemax="100"><span :style="{ width: calcPercent(Number(quotaVal(item.quota, `${w}_usage_usd`)) || 0, Number(quotaVal(item.quota, `${w}_limit_usd`))) + '%' }"></span></div>
          </div>
        </div>
        <p v-else-if="!item.isOther" class="workspace-unlimited">{{ platformQuotas === null ? tx('额度信息暂不可用', 'Quota information unavailable') : `${tx('平台额度', 'Platform quota')} · ${tx('无限制', 'Unlimited')}` }}</p>
      </article>
    </div>
  </section>
</template>

<script setup lang="ts">
import { formatUsageMoney } from '@/utils/portalUsage'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import type { PlatformDashboardStats, UserDashboardStats as UserStatsType } from '@/api/usage'
import type { PlatformQuotaItem } from '@/types'

interface FusedPlatformCard {
  platform: string
  total_actual_cost: number
  today_actual_cost: number
  total_requests: number
  total_tokens: number
  isOther?: boolean
  quota?: PlatformQuotaItem
}

const props = defineProps<{
  stats: UserStatsType
  balance: number
  isSimple: boolean
  platformQuotas?: PlatformQuotaItem[] | null
}>()
const { t, locale } = useI18n()
const tx = (zh: string, en: string) => locale?.value.startsWith('zh') ? zh : en

const PLATFORM_LABELS: Record<string, string> = {
  anthropic: 'Claude',
  openai: 'OpenAI',
  gemini: 'Gemini',
  antigravity: 'Antigravity',
  grok: 'Grok',
  kimi: 'Kimi',
  zhipu: 'Zhipu GLM',
  deepseek: 'DeepSeek',
  minimax: 'MiniMax',
  typesafe: 'TypeSafe / Jev',
}

const platformLabel = (p: string) => PLATFORM_LABELS[p] ?? p

// 处理"各平台之和 < 总值"的差值：后端按平台聚合时过滤了无法归属平台的行
// （group 与 account 都缺 platform）。这里把差值作为"其他"卡片显式展示，
// 避免 Row 1 总值与 Row 3 平台拆分加总对不上、用户困惑。
const OTHER_THRESHOLD = 0.0001
const platformCards = computed<FusedPlatformCard[]>(() => {
  // 建立 by_platform Map
  const byPlat = new Map<string, PlatformDashboardStats>()
  for (const item of props.stats?.by_platform ?? []) byPlat.set(item.platform, item)

  // 建立 quota Map。三档全空的记录不产生卡片，挂到卡片上也不渲染配额区。
  const byQuota = new Map<string, PlatformQuotaItem>()
  for (const q of props.platformQuotas ?? []) byQuota.set(q.platform, q)

  // 卡片集合 = 有用量的平台 ∪ 至少配置了一档限额的平台。
  // 三档全空的限额记录等价于不限额，不单独产生卡片。
  // 后端 by_platform / quota 接口均不会返回 platform='__other__'，
  // 无需显式排除；__other__ 由下方差值补差逻辑单独追加。
  const platforms = new Set<string>(byPlat.keys())
  for (const [platform, q] of byQuota) {
    if (hasAnyLimit(q)) platforms.add(platform)
  }

  const PLATFORM_ORDER = ['anthropic', 'openai', 'gemini', 'antigravity', 'grok', 'typesafe']
  const cards: FusedPlatformCard[] = []

  for (const p of platforms) {
    const stat = byPlat.get(p)
    cards.push({
      platform: p,
      total_actual_cost: stat?.total_actual_cost ?? 0,
      today_actual_cost: stat?.today_actual_cost ?? 0,
      total_requests: stat?.total_requests ?? 0,
      total_tokens: stat?.total_tokens ?? 0,
      quota: byQuota.get(p),
    })
  }

  // 排序：按 PLATFORM_ORDER，未知平台按名称排序
  cards.sort((a, b) => {
    const ai = PLATFORM_ORDER.indexOf(a.platform)
    const bi = PLATFORM_ORDER.indexOf(b.platform)
    if (ai === -1 && bi === -1) return a.platform.localeCompare(b.platform)
    if (ai === -1) return 1
    if (bi === -1) return -1
    return ai - bi
  })

  // __other__ 补差逻辑：只对 by_platform 有 usage 数据的总和计算
  const total = props.stats?.total_actual_cost ?? 0
  const today = props.stats?.today_actual_cost ?? 0
  const sumTotal = cards.reduce((s, c) => s + c.total_actual_cost, 0)
  const sumToday = cards.reduce((s, c) => s + c.today_actual_cost, 0)
  const diffTotal = Math.max(0, total - sumTotal)
  const diffToday = Math.max(0, today - sumToday)

  if (diffTotal > OTHER_THRESHOLD || diffToday > OTHER_THRESHOLD) {
    cards.push({
      platform: '__other__',
      total_actual_cost: diffTotal,
      today_actual_cost: diffToday,
      total_requests: 0,
      total_tokens: 0,
      isOther: true,
    })
  }

  return cards
})

// 标题右侧的平台计数 = 实际渲染的平台卡片数，不含"其他"差额卡。
const platformCount = computed(() => platformCards.value.filter((c) => !c.isOther).length)

// Quota helpers

type QuotaWindow = 'daily' | 'weekly' | 'monthly'
type QuotaField = `${QuotaWindow}_limit_usd` | `${QuotaWindow}_usage_usd` | `${QuotaWindow}_window_resets_at`

function quotaVal(q: PlatformQuotaItem | undefined, key: QuotaField): PlatformQuotaItem[QuotaField] {
  return q?.[key]
}

function hasAnyLimit(q: PlatformQuotaItem | undefined): boolean {
  if (!q) return false
  return q.daily_limit_usd != null || q.weekly_limit_usd != null || q.monthly_limit_usd != null
}

function calcPercent(usage: number, limit: number): number {
  if (!limit || limit <= 0) return 0
  return Math.min(100, Math.max(0, Math.round((usage / limit) * 100)))
}

// 与 formatBalance 一致使用 Intl.NumberFormat 做半偶舍入，避免 toFixed 在不同 JS 引擎
// 下偶发截断而非四舍五入（与后端展示精度不一致）。
const usdFormatter = new Intl.NumberFormat('en-US', {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})
function formatUsd(n: number): string {
  if (!Number.isFinite(n)) return '0.00'
  return usdFormatter.format(n)
}

function formatResetTime(iso: string | null | undefined): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString(undefined, {
    month: 'numeric',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
}

const formatBalance = (b: number) =>
  new Intl.NumberFormat('en-US', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2
  }).format(b)

const formatNumber = (n: number) => n.toLocaleString()
const formatCost = (c: number) => formatUsageMoney(c, 4)
const formatTokens = (t: number) => {
  if (t >= 1_000_000) return `${(t / 1_000_000).toFixed(1)}M`
  if (t >= 1000) return `${(t / 1000).toFixed(1)}K`
  return t.toString()
}
const formatDuration = (ms: number) => ms >= 1000 ? `${(ms / 1000).toFixed(2)}s` : `${ms.toFixed(0)}ms`
</script>

<style scoped>
.workspace-metrics {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}

.workspace-metric,
.workspace-facts > *,
.workspace-platform {
  min-width: 0;
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-card);
  background: var(--atelier-surface);
  box-shadow: var(--atelier-shadow-xs);
}

.workspace-metric {
  display: grid;
  min-height: 122px;
  gap: 10px;
  padding: 16px;
}

.workspace-metric-balance {
  background: var(--atelier-showcase);
  color: var(--atelier-showcase-ink);
  border-color: color-mix(in srgb, var(--atelier-showcase) 72%, var(--atelier-border));
}

.workspace-metric-label,
.workspace-metric-note {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
}

.workspace-metric-label {
  color: var(--atelier-ink-muted);
  font-size: 12px;
  font-weight: 620;
}

.workspace-metric-balance .workspace-metric-label,
.workspace-metric-balance .workspace-metric-note {
  color: color-mix(in srgb, var(--atelier-showcase-ink) 78%, transparent);
}

.workspace-metric-label svg { color: var(--atelier-accent-text); }
.workspace-metric-balance .workspace-metric-label svg { color: var(--atelier-showcase-ink); }

.metric-value {
  min-width: 0;
  align-self: center;
  overflow-wrap: anywhere;
  color: var(--atelier-ink);
  font-family: var(--font-mono);
  font-size: clamp(19px, 2vw, 25px);
  font-weight: 650;
  letter-spacing: -0.025em;
  line-height: 1.1;
}

.workspace-metric-balance .metric-value { color: var(--atelier-showcase-ink); }

.workspace-metric-note {
  align-self: end;
  color: var(--atelier-ink-muted);
  font-size: 11px;
  line-height: 1.35;
}

.workspace-metric-note a {
  color: var(--atelier-accent-text);
  font-weight: 620;
  white-space: nowrap;
}

.workspace-metric-balance .workspace-metric-note a { color: var(--atelier-showcase-ink); }

.workspace-facts {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 1px;
  margin-top: 12px;
  overflow: hidden;
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-card);
  background: var(--atelier-border);
  box-shadow: var(--atelier-shadow-xs);
}

.workspace-facts > * {
  display: grid;
  min-height: 78px;
  gap: 5px;
  align-content: center;
  padding: 12px 14px;
  border: 0;
  border-radius: 0;
  box-shadow: none;
}

.workspace-facts > * > :first-child,
.workspace-facts > a > :first-child {
  color: var(--atelier-ink-muted);
  font-size: 11px;
  font-weight: 620;
}

.workspace-facts > * > strong {
  color: var(--atelier-ink);
  font-family: var(--font-mono);
  font-size: 14px;
  font-variant-numeric: tabular-nums;
  line-height: 1.2;
}

.workspace-facts > * > small {
  color: var(--atelier-ink-muted);
  font-size: 10px;
  line-height: 1.25;
}

.workspace-facts > a {
  position: relative;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  column-gap: 8px;
  color: inherit;
  text-decoration: none;
}

.workspace-facts > a > :nth-child(2) { grid-column: 2; }
.workspace-facts > a > strong { grid-column: 2; }
.workspace-facts > a > small { grid-column: 2; }
.workspace-facts > a > :last-child { grid-column: 3; grid-row: 1 / span 3; color: var(--atelier-accent-text); }
.workspace-facts > a:hover { background: var(--atelier-hover); }
.workspace-facts > a > svg { color: var(--atelier-accent-text); }

.workspace-platforms { margin-top: 20px; }
.workspace-section-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 10px;
}
.workspace-section-title h2 { margin: 0; color: var(--atelier-ink); font-size: 15px; font-weight: 650; }
.workspace-platform-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(230px, 1fr)); gap: 12px; }

.workspace-platform {
  position: relative;
  overflow: hidden;
  padding: 15px;
  border-top: 3px solid var(--workspace-platform-accent, var(--atelier-accent));
}

.workspace-platform::after {
  position: absolute;
  inset: 0 0 auto auto;
  width: 56px;
  height: 56px;
  border-radius: 0 0 0 100%;
  background: var(--workspace-platform-bg, var(--atelier-accent-soft));
  content: '';
  pointer-events: none;
}

.workspace-platform header { position: relative; z-index: 1; display: flex; align-items: center; gap: 8px; min-width: 0; }
.workspace-platform header h3 { min-width: 0; margin: 0; overflow-wrap: anywhere; color: var(--atelier-ink); font-size: 14px; font-weight: 650; }
.workspace-platform header > strong { margin-left: auto; color: var(--workspace-platform-accent, var(--atelier-accent-text)); font-family: var(--font-mono); font-size: 13px; white-space: nowrap; }
.workspace-platform-icon { display: grid; flex: none; width: 30px; height: 30px; place-items: center; border: 1px solid var(--workspace-platform-border, var(--atelier-border)); border-radius: 9px; background: var(--workspace-platform-bg, var(--atelier-subtle)); color: var(--workspace-platform-accent, var(--atelier-accent-text)); }
.platform-ink-dot { width: 9px; height: 9px; margin-inline: 10px 11px; border-radius: 50%; background: var(--atelier-ink-muted); }
.workspace-platform dl { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; margin: 15px 0 0; }
.workspace-platform dl > div { min-width: 0; }
.workspace-platform dt { color: var(--atelier-ink-muted); font-size: 10px; }
.workspace-platform dd { margin: 3px 0 0; overflow-wrap: anywhere; color: var(--atelier-ink-secondary); font-family: var(--font-mono); font-size: 12px; font-weight: 600; }
.workspace-quotas { margin-top: 14px; padding-top: 12px; border-top: 1px solid var(--atelier-border-subtle); }
.workspace-quotas h4 { margin: 0 0 9px; color: var(--atelier-ink-muted); font-size: 11px; font-weight: 620; }
.workspace-quota-row { display: grid; gap: 6px; margin-top: 9px; }
.workspace-quota-copy { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; color: var(--atelier-ink-muted); font-size: 10px; }
.workspace-quota-copy strong { color: var(--atelier-ink-secondary); font-family: var(--font-mono); font-size: 10px; text-align: right; }
.workspace-quota-copy small { grid-column: 1 / -1; color: var(--atelier-ink-muted); font-size: 9px; }
.quota-disabled { color: var(--atelier-warn-text) !important; }
.quota-vessel { height: 5px; overflow: hidden; border-radius: 99px; background: var(--atelier-subtle); }
.quota-vessel span { display: block; height: 100%; border-radius: inherit; background: var(--atelier-ok); }
.workspace-unlimited { margin: 14px 0 0; padding-top: 12px; border-top: 1px solid var(--atelier-border-subtle); color: var(--atelier-ink-muted); font-size: 11px; }

.workspace-platform[data-platform='openai'] { --workspace-platform-accent: var(--atelier-plat-openai); --workspace-platform-bg: var(--atelier-plat-openai-bg); --workspace-platform-border: var(--atelier-plat-openai-border); }
.workspace-platform[data-platform='anthropic'] { --workspace-platform-accent: var(--atelier-plat-anthropic); --workspace-platform-bg: var(--atelier-plat-anthropic-bg); --workspace-platform-border: var(--atelier-plat-anthropic-border); }
.workspace-platform[data-platform='gemini'] { --workspace-platform-accent: var(--atelier-plat-gemini); --workspace-platform-bg: var(--atelier-plat-gemini-bg); --workspace-platform-border: var(--atelier-plat-gemini-border); }
.workspace-platform[data-platform='__other__'] { --workspace-platform-accent: var(--atelier-ink-muted); --workspace-platform-bg: var(--atelier-subtle); --workspace-platform-border: var(--atelier-border-subtle); }

@media (max-width: 980px) {
  .workspace-metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .workspace-facts { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@media (max-width: 560px) {
  .workspace-metrics,
  .workspace-facts { grid-template-columns: 1fr; }
  .workspace-metric { min-height: 104px; padding: 14px; }
  .workspace-facts > * { min-height: 68px; }
  .workspace-platform-grid { grid-template-columns: 1fr; }
}
</style>
