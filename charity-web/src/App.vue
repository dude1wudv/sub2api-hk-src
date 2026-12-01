<template>
  <div class="page">
    <header class="topbar">
      <div class="brand">
        <div class="brand-mark">AI</div>
        <div>
          <h1>{{ overview?.site_title || 'XJTU Free AI' }}</h1>
          <p class="brand-sub">
            无需登录 · 阅读使用说明后获取公共 Key
          </p>
        </div>
      </div>

      <div class="topbar-actions">
        <a href="/docs" class="btn btn-sm">使用文档</a>
        <button type="button" class="btn btn-sm" :disabled="loading" @click="loadOverview">
          {{ loading ? '刷新中…' : '刷新状态' }}
        </button>
        <button type="button" class="btn btn-sm" @click="toggleTheme">
          {{ theme === 'dark' ? '浅色' : '深色' }}
        </button>
      </div>
    </header>

    <div v-if="overview?.site_notice" class="notice-banner">
      {{ overview.site_notice }}
    </div>

    <div v-if="errorMessage" class="alert-banner">
      {{ errorMessage }}
    </div>

    <div v-if="overview && !overview.enabled" class="alert-banner">
      公益池当前由管理员暂时关闭，请稍后再试。
    </div>

    <section class="card hero">
      <div class="hero-top">
        <div>
          <div class="eyebrow">
            共享额度剩余 · {{ overview?.usage_date || '加载中' }}
          </div>
          <div class="hero-amount">
            <span class="hero-big tabular">
              {{ !overview ? '—' : overview.daily_budget_usd > 0 ? formatQuota(overview.remaining_today_usd) : '不限' }}
            </span>
            <span v-if="overview && overview.daily_budget_usd > 0" class="hero-cap tabular">
              上限 {{ formatQuota(overview.daily_budget_usd) }}
            </span>
          </div>
        </div>

        <div class="countdown-box">
          <div class="countdown-label">
            {{ overview?.auto_rotate_daily ? '额度重置与 Key 轮换倒计时' : '额度重置倒计时' }}
          </div>
          <div class="countdown-val mono tabular">
            {{ overview ? formatCountdown(remainingSeconds) : '—' }}
          </div>
        </div>
      </div>

      <div v-if="overview && overview.daily_budget_usd > 0" class="progress-track">
        <div
          class="progress-fill"
          :class="{ warn: poolPercent >= 90 }"
          :style="{ width: `${poolPercent}%` }"
        />
      </div>

      <p v-if="overview?.enabled && overview.pool_exhausted" class="pool-status">
        共享额度已用完，使用共享额度的分组将在重置后恢复。
        <template v-if="ipQuotaExhausted">当前网络的日额度也已用完。</template>
        <template v-else-if="availableGroups.length">
          仍有独立额度：
          <a v-for="group in availableGroups" :key="group.id" :href="`#group-${group.id}`">{{ group.name }}</a>
        </template>
      </p>

      <div class="hero-stats">
        <div class="stat-item">
          <span class="stat-label">今日全站用量（含独立分组）</span>
          <span class="stat-value tabular">
            {{ overview ? formatQuota(overview.used_today_usd) : '—' }}
          </span>
        </div>
        <div class="stat-item">
          <span class="stat-label">全站实时并发</span>
          <span class="stat-value tabular">
            {{ overview?.current_concurrency ?? 0 }} /
            {{ (overview?.max_concurrency ?? 0) > 0 ? overview?.max_concurrency : '不限' }}
          </span>
        </div>
        <div class="stat-item">
          <span class="stat-label">今日全站请求</span>
          <span class="stat-value tabular">
            {{ (overview?.request_count_today ?? 0).toLocaleString() }} 次
          </span>
        </div>
        <div class="stat-item">
          <span class="stat-label">额度计价</span>
          <span class="stat-value">折前 1× 原价</span>
        </div>
      </div>
    </section>

    <!-- 各公益分组卡片 -->
    <div id="groups" class="section-head">
      <h2>公益通道与今日公共 API Key</h2>
      <p>所有分组的用量都计入总池。共享额度用完后，独立分组仍可用到本组上限。</p>
    </div>

    <div v-if="overview && overview.groups.length === 0" class="card panel">
      当前暂未开放可用的公益通道，请稍后再访问。
    </div>

    <section v-else class="groups-grid">
      <article
        v-for="group in overview?.groups ?? []"
        :key="group.id"
        :id="`group-${group.id}`"
        class="card group-card"
        :class="{ selected: selectedGroupId === group.id }"
      >
        <div class="group-header">
          <div>
            <h3 class="group-title">{{ group.name }}</h3>
            <p v-if="group.description" class="group-desc">{{ group.description }}</p>
          </div>
          <div class="badges">
            <span class="pill">{{ group.platform }}</span>
            <span v-if="group.responses_only" class="pill">仅 Responses</span>
            <span class="pill mode-pill" :class="{ independent: group.daily_limit_usd }">
              {{ group.daily_limit_usd ? '独立额度' : '共享总池' }}
            </span>
            <span class="pill" :class="{ danger: overview?.enabled && group.exhausted, ok: canUseGroup(group) }">
              {{ groupStatus(group) }}
            </span>
          </div>
        </div>

        <div class="quota-box">
          <div class="quota-row">
            <span>
              <template v-if="group.daily_limit_usd !== null && group.daily_limit_usd > 0">
                本组独立额度
              </template>
              <template v-else>
                本组使用共享总池
              </template>
            </span>
            <strong class="tabular">
              <template v-if="group.daily_limit_usd !== null && group.daily_limit_usd > 0">
                {{ formatQuota(group.used_today_usd) }} / {{ formatQuota(group.daily_limit_usd) }}
              </template>
              <template v-else>
                本组已用 {{ formatQuota(group.used_today_usd) }}
              </template>
            </strong>
          </div>

          <div
            v-if="group.daily_limit_usd !== null && group.daily_limit_usd > 0"
            class="progress-track thin"
          >
            <div
              class="progress-fill"
              :class="{ warn: computePercent(group.used_today_usd, group.daily_limit_usd) >= 90 }"
              :style="{ width: `${computePercent(group.used_today_usd, group.daily_limit_usd)}%` }"
            />
          </div>

          <div class="quota-meta tabular">
            <span>
              {{ group.daily_limit_usd ? '本组剩余' : '共享剩余' }}
              <strong>
                {{ group.remaining_today_usd !== null ? formatQuota(group.remaining_today_usd) : '不限' }}
              </strong>
            </span>
            <span>
              在线并发：{{ group.current_concurrency }} /
              {{ group.max_concurrency > 0 ? group.max_concurrency : '跟随总池' }}
            </span>
          </div>
        </div>

        <!-- 今日公共 API Key -->
        <div class="key-box">
          <div class="key-line">
            <code class="key-value">
              {{ isKeyRevealed(group) ? group.public_api_key : maskAPIKey(group.public_api_key) }}
            </code>
          </div>
          <div class="key-actions">
            <button
              type="button"
              class="btn btn-primary btn-sm"
              :disabled="!canUseGroup(group)"
              @click="requestKeyAction(group, 'copy')"
            >
              复制今日 Key
            </button>
            <button
              type="button"
              class="btn btn-sm"
              :disabled="!group.public_api_key"
              @click="requestKeyAction(group, 'reveal')"
            >
              {{ isKeyRevealed(group) ? '隐藏' : '显示完整 Key' }}
            </button>
            <button
              type="button"
              class="btn btn-sm"
              :disabled="!canUseGroup(group)"
              @click="requestKeyAction(group, 'guide')"
            >
              {{ selectedGroupId === group.id && hasReadKeyInstructions(group) ? '已选为接入示例' : '填入接入指南' }}
            </button>
          </div>
        </div>

        <!-- 可用模型与折前 1x 单价 -->
        <div>
          <button type="button" class="models-toggle" @click="toggleModels(group.id)">
            {{
              expandedModels[group.id]
                ? `收起可用模型与折前单价（${group.models.length}）`
                : `查看可用模型与折前 1× 单价（${group.models.length} 个模型）`
            }}
          </button>

          <div v-if="expandedModels[group.id]" class="models-table-wrap" style="margin-top: 8px">
            <table v-if="group.models.length > 0" class="models-table">
              <thead>
                <tr>
                  <th>模型</th>
                  <th>输入 / 1M</th>
                  <th>输出 / 1M</th>
                  <th>缓存读 / 1M</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="m in group.models" :key="`${m.platform}:${m.name}`">
                  <td class="mono">{{ m.name }}</td>
                  <td class="tabular">{{ formatPricePerMillion(m.input_price_per_million, m.price_currency) }}</td>
                  <td class="tabular">{{ formatPricePerMillion(m.output_price_per_million, m.price_currency) }}</td>
                  <td class="tabular">{{ formatPricePerMillion(m.cache_read_per_million, m.price_currency) }}</td>
                </tr>
              </tbody>
            </table>
            <div v-else style="padding: 10px; font-size: 12px; color: var(--text-muted)">
              该分组当前由上游动态提供模型列表，可直接请求 /v1/models 查看。
            </div>
          </div>
        </div>
      </article>
    </section>

    <!-- 当前网络状态 + Key 状态查询 -->
    <section class="two-col">
      <div class="card panel">
        <h3>当前网络（IP）今日状态</h3>
        <p class="panel-sub">
          当前出口：<code>{{ overview?.ip_status.masked_ip || '—' }}</code>（若处于校园网 NAT 出口，以下统计反映该出口总使用情况）
        </p>
        <div class="kv-list tabular">
          <div class="kv-item">
            <div class="kv-k">今日已用（折前）</div>
            <div class="kv-v">{{ formatQuota(overview?.ip_status.used_today_usd) }}</div>
          </div>
          <div class="kv-item">
            <div class="kv-k">单 IP 日限额</div>
            <div class="kv-v">
              {{
                (overview?.ip_status.daily_limit_usd ?? 0) > 0
                  ? formatQuota(overview?.ip_status.daily_limit_usd)
                  : '不限'
              }}
            </div>
          </div>
          <div class="kv-item">
            <div class="kv-k">单 IP 并发 / 上限</div>
            <div class="kv-v">
              {{ overview?.ip_status.current_concurrency ?? 0 }} /
              {{ (overview?.ip_status.max_concurrency ?? 0) > 0 ? overview?.ip_status.max_concurrency : '不限' }}
            </div>
          </div>
          <div class="kv-item">
            <div class="kv-k">单 IP 速率上限（RPM）</div>
            <div class="kv-v">
              {{ (overview?.ip_status.rpm_limit ?? 0) > 0 ? `${overview?.ip_status.rpm_limit} 次/分` : '不限' }}
            </div>
          </div>
        </div>
      </div>

      <div class="card panel">
        <h3>查询 Key 实时状态</h3>
        <p class="panel-sub">粘贴正在使用的公益 Key，查看轮换状态、所属额度类型和本组剩余。</p>
        <form class="lookup-form" @submit.prevent="handleLookupKey">
          <input
            v-model="lookupInput"
            type="text"
            class="input mono"
            placeholder="sk-free-..."
          />
          <button type="submit" class="btn btn-primary" :disabled="lookupLoading || !lookupInput.trim()">
            {{ lookupLoading ? '查询中…' : '查询' }}
          </button>
        </form>

        <div v-if="lookupResult" class="lookup-result">
          <template v-if="!lookupResult.found">
            未找到该公益 Key，请确认是否已复制正确，或上方直接获取今日新 Key。
          </template>
          <template v-else>
            <div>
              <strong>{{ lookupResult.group_name }}</strong>
              （状态：
              <strong v-if="lookupResult.status === 'active'" style="color: var(--accent-text)">今日有效</strong>
              <strong v-else-if="lookupResult.status === 'rotated_expired'" style="color: var(--warn)">已轮换失效，请复制上方今日新 Key</strong>
              <strong v-else style="color: var(--danger)">已停用</strong>
              ）
            </div>
            <dl class="lookup-quota tabular">
              <div>
                <dt>{{ lookupResult.group_daily_limit_usd ? '本组独立额度剩余' : '共享额度剩余' }}</dt>
                <dd>{{ lookupResult.group_remaining_usd === null ? '不限' : formatQuota(lookupResult.group_remaining_usd) }}</dd>
              </div>
              <div>
                <dt>本组今日已用</dt>
                <dd>
                  {{ formatQuota(lookupResult.group_used_today_usd) }}
                  <template v-if="lookupResult.group_daily_limit_usd">/ {{ formatQuota(lookupResult.group_daily_limit_usd) }}</template>
                </dd>
              </div>
            </dl>
          </template>
        </div>
      </div>
    </section>

    <!-- 快速接入指南 -->
    <div class="section-head">
      <h2>快速接入指南</h2>
      <p>
        <template v-if="activeGroup">
          <strong>{{ activeGroup.name }}</strong> · {{ activeGroup.daily_limit_usd ? '独立额度' : '共享总池' }}
        </template>
        <template v-else-if="overview">当前没有可生成接入配置的分组。</template>
      </p>
    </div>

    <section v-if="activeGroup" class="card panel">
      <p v-if="activeGroup.responses_only" class="panel-sub">
        {{ responsesOnlyInstructions }}
        <a href="/docs?page=responses#responses">查看 Responses 文档</a>
      </p>
      <p v-if="!hasReadKeyInstructions(activeGroup)" class="panel-sub">
        示例使用占位符。确认阅读后，此处会填入当前分组的公共 Key。
      </p>
      <div class="tabs">
        <button
          v-for="tab in availableClientTabs"
          :key="tab.id"
          type="button"
          class="tab"
          :class="{ active: activeClient === tab.id }"
          :aria-pressed="activeClient === tab.id"
          @click="selectedClient = tab.id"
        >
          {{ tab.label }}
        </button>
      </div>

      <p v-if="activeGroup.responses_only && activeClient === 'codex'" class="panel-sub">
        {{ codexContextInstructions }}
      </p>
      <div class="code-block">
        <pre><code>{{ activeSnippet }}</code></pre>
      </div>

      <div style="margin-top: 10px; display: flex; justify-content: flex-end">
        <button
          type="button"
          class="btn btn-sm"
          @click="copyValue(activeSnippet, '已复制接入配置')"
        >
          复制代码片段
        </button>
      </div>
    </section>

    <footer class="footer">
      本站仅用于公益与技术学习交流 · 请合理使用，避免恶意并发与自动化刷量
    </footer>

    <dialog
      ref="keyInstructionsDialog"
      class="card panel key-instructions"
      aria-labelledby="key-instructions-title"
      @cancel.prevent="dismissKeyInstructions"
    >
      <h3 id="key-instructions-title" tabindex="-1" autofocus>公共 Key 使用说明</h3>
      <p class="panel-sub">{{ pendingGroup?.name }}</p>
      <ul>
        <li v-for="instruction in publicKeyInstructions" :key="instruction">{{ instruction }}</li>
        <template v-if="pendingGroup?.responses_only">
          <li>{{ responsesOnlyInstructions }}</li>
          <li>{{ responsesRequestInstructions }}</li>
        </template>
      </ul>
      <p class="instruction-links">
        <a href="/docs?page=quick-start#quickstart" target="_blank" rel="noopener">完整使用文档（新标签页）</a>
        <a
          v-if="pendingGroup?.responses_only"
          href="/docs?page=responses#responses"
          target="_blank"
          rel="noopener"
        >Responses 示例（新标签页）</a>
        <a
          v-else-if="pendingGroup?.platform === 'anthropic'"
          href="/docs?page=protocols#anthropic-messages"
          target="_blank"
          rel="noopener"
        >Anthropic Messages 示例（新标签页）</a>
        <a
          v-else-if="pendingGroup?.platform === 'openai'"
          href="/docs?page=chat-completions#chat"
          target="_blank"
          rel="noopener"
        >Chat Completions 示例（新标签页）</a>
      </p>
      <label class="read-confirmation">
        <input v-model="readConfirmed" type="checkbox" />
        我已阅读并理解以上说明
      </label>
      <div class="dialog-actions">
        <button type="button" class="btn btn-sm" @click="dismissKeyInstructions">取消</button>
        <button
          type="button"
          class="btn btn-primary btn-sm"
          :disabled="!readConfirmed || !pendingGroup?.public_api_key"
          @click="confirmKeyInstructions"
        >
          {{ keyActionLabels[pendingKeyAction?.action ?? 'copy'] }}
        </button>
      </div>
    </dialog>

    <div v-if="toastMessage" class="toast" role="status">{{ toastMessage }}</div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useCharityTheme } from './useCharityTheme'
import {
  codexContextInstructions,
  publicKeyInstructions,
  responsesOnlyInstructions,
  responsesRequestInstructions
} from './charityDocs'
import {
  fetchCharityOverview,
  lookupCharityKeyStatus,
  type CharityKeyLookupResult,
  type CharityPublicGroup,
  type CharityPublicOverview
} from './api'
import {
  buildIntegrationSnippet,
  computePercent,
  formatCountdown,
  formatPricePerMillion,
  formatQuota,
  maskAPIKey,
  type IntegrationClient
} from './utils'

type KeyAction = 'copy' | 'reveal' | 'guide'

const keyActionLabels: Record<KeyAction, string> = {
  copy: '确认并复制 Key',
  reveal: '确认并显示 Key',
  guide: '确认并填入指南'
}

const overview = ref<CharityPublicOverview | null>(null)
const loading = ref(false)
const errorMessage = ref('')
const remainingSeconds = ref(0)
const selectedGroupId = ref<number | null>(null)
const revealedKeys = reactive<Record<number, boolean>>({})
const confirmedGroupProtocols = reactive(new Map<number, boolean>())
const keyInstructionsDialog = ref<HTMLDialogElement | null>(null)
const pendingKeyAction = ref<{ groupId: number; action: KeyAction } | null>(null)
const readConfirmed = ref(false)
const expandedModels = reactive<Record<number, boolean>>({})
const selectedClient = ref<IntegrationClient>('claude_code')
const lookupInput = ref('')
const lookupLoading = ref(false)
const lookupResult = ref<CharityKeyLookupResult | null>(null)
const toastMessage = ref('')
const { theme, toggleTheme } = useCharityTheme()

let countdownTimer: number | null = null
let toastTimer: number | null = null

const clientTabs: Array<{ id: IntegrationClient; label: string }> = [
  { id: 'claude_code', label: 'Claude Code' },
  { id: 'codex', label: 'OpenAI Codex' },
  { id: 'python', label: 'Python OpenAI SDK' },
  { id: 'curl', label: 'cURL' },
  { id: 'cherry', label: 'Cherry Studio / 通用' }
]

const siteOrigin = computed(() => {
  if (typeof window !== 'undefined' && window.location?.origin) {
    return window.location.origin
  }
  return 'https://free.xjtu.shop'
})

const poolPercent = computed(() => {
  if (!overview.value) return 0
  return computePercent(overview.value.used_today_usd, overview.value.daily_budget_usd)
})

const ipQuotaExhausted = computed(() => {
  const ip = overview.value?.ip_status
  return !!ip && ip.daily_limit_usd > 0 && ip.used_today_usd >= ip.daily_limit_usd
})

const availableGroups = computed(() => (overview.value?.groups ?? []).filter(canUseGroup))
const activeGroup = computed(() => availableGroups.value.find((group) => group.id === selectedGroupId.value) ?? availableGroups.value[0])

const availableClientTabs = computed(() => (
  activeGroup.value?.responses_only ? clientTabs.filter((tab) => tab.id !== 'claude_code') : clientTabs
))
const activeClient = computed(() => (
  availableClientTabs.value.some((tab) => tab.id === selectedClient.value) ? selectedClient.value : 'curl'
))
const pendingGroup = computed(() => overview.value?.groups.find((group) => group.id === pendingKeyAction.value?.groupId))

const activeSnippet = computed(() => {
  const group = activeGroup.value
  const key = group && hasReadKeyInstructions(group) ? group.public_api_key : ''
  return buildIntegrationSnippet(activeClient.value, siteOrigin.value, key, group?.models[0]?.name ?? '', group?.responses_only)
})

function showToast(msg: string) {
  toastMessage.value = msg
  if (toastTimer !== null) window.clearTimeout(toastTimer)
  toastTimer = window.setTimeout(() => {
    toastMessage.value = ''
  }, 2400)
}

function hasReadKeyInstructions(group: CharityPublicGroup) {
  return confirmedGroupProtocols.get(group.id) === (group.responses_only === true)
}

function isKeyRevealed(group: CharityPublicGroup) {
  return !!(group.public_api_key && revealedKeys[group.id] && hasReadKeyInstructions(group))
}

async function requestKeyAction(group: CharityPublicGroup, action: KeyAction) {
  if (action === 'reveal' && isKeyRevealed(group)) {
    revealedKeys[group.id] = false
    return
  }
  if (action !== 'copy' && hasReadKeyInstructions(group)) {
    performKeyAction(group, action)
    return
  }
  pendingKeyAction.value = { groupId: group.id, action }
  readConfirmed.value = false
  await nextTick()
  const dialog = keyInstructionsDialog.value
  if (dialog && !dialog.open) dialog.showModal()
}

function dismissKeyInstructions() {
  keyInstructionsDialog.value?.close()
  pendingKeyAction.value = null
  readConfirmed.value = false
}

function confirmKeyInstructions() {
  const group = pendingGroup.value
  const action = pendingKeyAction.value?.action
  if (!readConfirmed.value || !group?.public_api_key || !action) return
  confirmedGroupProtocols.set(group.id, group.responses_only === true)
  dismissKeyInstructions()
  performKeyAction(group, action)
}

function performKeyAction(group: CharityPublicGroup, action: KeyAction) {
  if (action === 'reveal') {
    revealedKeys[group.id] = !!group.public_api_key
    return
  }
  if (!canUseGroup(group)) return
  if (action === 'guide') {
    setGuideGroup(group)
    showToast('已将该通道的今日 Key 填入下方接入指南')
    return
  }
  void copyValue(group.public_api_key, `已复制「${group.name}」今日公共 Key`)
}

function toggleModels(id: number) {
  expandedModels[id] = !expandedModels[id]
}

function canUseGroup(group: CharityPublicGroup) {
  return !!(overview.value?.enabled && group.public_api_key && !group.exhausted && !ipQuotaExhausted.value)
}

function groupStatus(group: CharityPublicGroup) {
  if (!overview.value?.enabled) return '服务暂停'
  if (group.exhausted) return group.exhausted_reason === 'group_limit_exhausted' ? '独立额度已用完' : '共享额度已用完'
  if (ipQuotaExhausted.value) return '当前网络额度已用完'
  return group.public_api_key ? '有额度' : '等待公共 Key'
}

function setGuideGroup(group: CharityPublicGroup | undefined) {
  selectedGroupId.value = group?.id ?? null
  selectedClient.value = group?.platform === 'anthropic' && !group.responses_only ? 'claude_code' : 'curl'
}

async function copyValue(value: string, successText: string) {
  if (!value) return
  try {
    await navigator.clipboard.writeText(value)
    showToast(successText)
  } catch {
    showToast('复制失败，请手动选中复制')
  }
}

async function loadOverview() {
  loading.value = true
  errorMessage.value = ''
  try {
    const data = await fetchCharityOverview()
    overview.value = data
    remainingSeconds.value = Math.max(0, Math.floor(data.seconds_until_reset || 0))
    if (data.site_title) {
      document.title = `${data.site_title} · 公益 API`
    }
    if (selectedGroupId.value !== (activeGroup.value?.id ?? null)) {
      setGuideGroup(activeGroup.value)
    }
  } catch (err: unknown) {
    errorMessage.value = err instanceof Error ? err.message : '加载公益池状态失败，请稍后刷新'
  } finally {
    loading.value = false
  }
}

async function handleLookupKey() {
  const key = lookupInput.value.trim()
  if (!key) return
  lookupLoading.value = true
  try {
    lookupResult.value = await lookupCharityKeyStatus(key)
  } catch (err: unknown) {
    showToast(err instanceof Error ? err.message : '查询失败')
  } finally {
    lookupLoading.value = false
  }
}

onMounted(() => {
  void loadOverview()
  countdownTimer = window.setInterval(() => {
    if (remainingSeconds.value > 0) {
      remainingSeconds.value -= 1
    } else if (overview.value) {
      void loadOverview()
    }
  }, 1000)
})

onUnmounted(() => {
  if (countdownTimer !== null) window.clearInterval(countdownTimer)
  if (toastTimer !== null) window.clearTimeout(toastTimer)
})
</script>

<style scoped>
.key-instructions {
  width: min(520px, calc(100% - 32px));
  max-height: calc(100% - 32px);
  color: var(--text);
}

.key-instructions::backdrop {
  background: rgb(0 0 0 / 50%);
}

.key-instructions ul {
  margin: 12px 0;
  padding-inline-start: 1.3em;
}

.key-instructions li + li {
  margin-top: 6px;
}

.instruction-links,
.dialog-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 12px;
}

.instruction-links a,
.panel-sub a {
  color: var(--accent-text);
  text-decoration: underline;
}

.read-confirmation {
  display: flex;
  align-items: baseline;
  gap: 8px;
}

.read-confirmation input {
  accent-color: var(--accent);
}

.dialog-actions {
  justify-content: flex-end;
  margin-top: 16px;
}
</style>
