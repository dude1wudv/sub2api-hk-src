<template>
  <div class="admin-page admin-page--security space-y-6" data-admin-page="security-penalties">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-semibold text-gray-900 dark:text-white">
          {{ zh ? '分层安全处罚' : 'Security Penalties' }}
        </h1>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
          {{
            zh
              ? '仅对 API 网关调用生效，绝不封禁用户 Web 控制台登录；默认关闭且仅观察模式。'
              : 'Applies to API gateway traffic only and never locks web console login; disabled and observe-only by default.'
          }}
        </p>
      </div>
      <div class="inline-flex rounded-xl border border-gray-200 bg-white p-1 dark:border-dark-700 dark:bg-dark-800">
        <button
          type="button"
          class="rounded-lg px-3 py-1.5 text-sm font-medium transition"
          :class="
            activeTab === 'policy'
              ? 'bg-primary-600 text-white shadow-sm'
              : 'text-gray-600 hover:text-gray-900 dark:text-gray-300 dark:hover:text-white'
          "
          @click="activeTab = 'policy'"
        >
          {{ zh ? '策略配置' : 'Policy' }}
        </button>
        <button
          type="button"
          class="rounded-lg px-3 py-1.5 text-sm font-medium transition"
          :class="
            activeTab === 'events'
              ? 'bg-primary-600 text-white shadow-sm'
              : 'text-gray-600 hover:text-gray-900 dark:text-gray-300 dark:hover:text-white'
          "
          @click="switchToEvents"
        >
          {{ zh ? '处罚记录' : 'Events' }}
        </button>
      </div>
    </div>

    <div
      v-if="banner"
      class="rounded-xl border px-4 py-3 text-sm"
      :class="
        banner.kind === 'error'
          ? 'border-red-200 bg-red-50 text-red-700 dark:border-red-900/40 dark:bg-red-950/30 dark:text-red-300'
          : 'border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-900/40 dark:bg-emerald-950/30 dark:text-emerald-300'
      "
    >
      {{ banner.text }}
    </div>

    <!-- Policy Tab -->
    <section
      v-if="activeTab === 'policy'"
      class="atelier-surface p-6"
    >
      <div v-if="loadingConfig" class="py-12 text-center text-sm text-gray-500">
        {{ zh ? '正在加载配置…' : 'Loading configuration…' }}
      </div>
      <form v-else class="space-y-6" @submit.prevent="handleSave">
        <div class="grid gap-4 sm:grid-cols-2">
          <label
            class="flex items-start justify-between gap-3 rounded-xl border border-gray-200 p-4 dark:border-dark-700"
          >
            <div>
              <div class="text-sm font-medium text-gray-900 dark:text-white">
                {{ zh ? '启用分层安全处罚' : 'Enable Security Penalties' }}
              </div>
              <div class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                {{ zh ? '开启后接管范围内的违规计数与分级网关限制。' : 'Take over scoped violation tracking and tiered API restrictions.' }}
              </div>
            </div>
            <input v-model="config.enabled" type="checkbox" class="mt-1 h-4 w-4 rounded border-gray-300 text-primary-600" />
          </label>

          <label
            class="flex items-start justify-between gap-3 rounded-xl border border-gray-200 p-4 dark:border-dark-700"
          >
            <div>
              <div class="text-sm font-medium text-gray-900 dark:text-white">
                {{ zh ? '仅观察模式 (Observe Only)' : 'Observe-Only Mode' }}
              </div>
              <div class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                {{ zh ? '仅记录命中事件并通知用户自查，不拦截或重路由 API 请求。' : 'Record events without blocking or rerouting API traffic.' }}
              </div>
            </div>
            <input v-model="config.observe_only" type="checkbox" class="mt-1 h-4 w-4 rounded border-gray-300 text-primary-600" />
          </label>
        </div>

        <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <div class="min-w-0 space-y-1">
            <label for="security-penalty-policy" class="block text-xs font-medium text-gray-700 dark:text-gray-300">
              {{ zh ? '处罚策略' : 'Policy Mode' }}
            </label>
            <UiSelect
              id="security-penalty-policy"
              :model-value="config.policy"
              :options="policyOptions"
              @update:model-value="selectPolicy"
            />
          </div>

          <label class="block space-y-1">
            <span class="text-xs font-medium text-gray-700 dark:text-gray-300">
              {{ zh ? '触发阈值（次）' : 'Strike Threshold' }}
            </span>
            <input
              v-model.number="config.threshold"
              type="number"
              min="1"
              max="100"
              class="w-full rounded-xl border border-gray-300 bg-white px-3 py-2 text-sm text-gray-900 dark:border-dark-600 dark:bg-dark-900 dark:text-white"
            />
          </label>

          <label class="block space-y-1">
            <span class="text-xs font-medium text-gray-700 dark:text-gray-300">
              {{ zh ? '统计窗口（小时）' : 'Window (Hours)' }}
            </span>
            <input
              v-model.number="config.window_hours"
              type="number"
              min="1"
              max="8760"
              class="w-full rounded-xl border border-gray-300 bg-white px-3 py-2 text-sm text-gray-900 dark:border-dark-600 dark:bg-dark-900 dark:text-white"
            />
          </label>

          <label class="block space-y-1">
            <span class="text-xs font-medium text-gray-700 dark:text-gray-300">
              {{ zh ? '限制时长（小时）' : 'Duration (Hours)' }}
            </span>
            <input
              v-model.number="config.duration_hours"
              type="number"
              min="1"
              max="8760"
              class="w-full rounded-xl border border-gray-300 bg-white px-3 py-2 text-sm text-gray-900 dark:border-dark-600 dark:bg-dark-900 dark:text-white"
            />
          </label>
        </div>

        <div class="grid gap-4 sm:grid-cols-3">
          <label class="block space-y-1">
            <span class="text-xs font-medium text-gray-700 dark:text-gray-300">
              {{ zh ? '受限目标分组 ID（可选）' : 'Target Group ID (optional)' }}
            </span>
            <input
              v-model="targetGroupText"
              type="text"
              placeholder="e.g. 12"
              class="w-full rounded-xl border border-gray-300 bg-white px-3 py-2 text-sm text-gray-900 dark:border-dark-600 dark:bg-dark-900 dark:text-white"
            />
          </label>

          <label class="block space-y-1">
            <span class="text-xs font-medium text-gray-700 dark:text-gray-300">
              {{ zh ? '适用分组 IDs（逗号分隔；留空且勾选全部生效）' : 'Group IDs (comma-separated)' }}
            </span>
            <input
              v-model="groupIdsText"
              type="text"
              :disabled="config.all_groups"
              placeholder="1, 2, 3"
              class="w-full rounded-xl border border-gray-300 bg-white px-3 py-2 text-sm text-gray-900 disabled:opacity-50 dark:border-dark-600 dark:bg-dark-900 dark:text-white"
            />
          </label>

          <label class="block space-y-1">
            <span class="text-xs font-medium text-gray-700 dark:text-gray-300">
              {{ zh ? '豁免用户 IDs（逗号分隔）' : 'Exempt User IDs (comma-separated)' }}
            </span>
            <input
              v-model="exemptUsersText"
              type="text"
              placeholder="101, 202"
              class="w-full rounded-xl border border-gray-300 bg-white px-3 py-2 text-sm text-gray-900 dark:border-dark-600 dark:bg-dark-900 dark:text-white"
            />
          </label>
        </div>

        <div class="flex items-center justify-between border-t border-gray-100 pt-4 dark:border-dark-700">
          <label class="inline-flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
            <input v-model="config.all_groups" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-primary-600" />
            <span>{{ zh ? '应用于全部分组' : 'Apply to all groups' }}</span>
          </label>
          <button
            type="submit"
            :disabled="saving"
            class="rounded-xl bg-primary-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-primary-700 disabled:opacity-50"
          >
            {{ saving ? (zh ? '保存中…' : 'Saving…') : zh ? '保存策略' : 'Save Policy' }}
          </button>
        </div>
      </form>
    </section>

    <!-- Events Tab -->
    <section
      v-else
      class="atelier-surface space-y-4 p-6"
    >
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2">
          <input
            v-model="filterUserIdText"
            type="text"
            :placeholder="zh ? '按用户 ID 筛选' : 'Filter by User ID'"
            class="w-44 rounded-xl border border-gray-300 bg-white px-3 py-1.5 text-sm text-gray-900 dark:border-dark-600 dark:bg-dark-900 dark:text-white"
          />
          <button
            type="button"
            class="rounded-xl border border-gray-300 px-3 py-1.5 text-sm font-medium text-gray-700 hover:bg-gray-50 dark:border-dark-600 dark:text-gray-200 dark:hover:bg-dark-700"
            @click="loadEvents(1)"
          >
            {{ zh ? '查询' : 'Search' }}
          </button>
        </div>

        <div class="flex items-center gap-2">
          <input
            v-model="releaseUserIdText"
            type="text"
            :placeholder="zh ? '解封用户 ID' : 'Release User ID'"
            class="w-36 rounded-xl border border-gray-300 bg-white px-3 py-1.5 text-sm text-gray-900 dark:border-dark-600 dark:bg-dark-900 dark:text-white"
          />
          <input
            v-model="releaseReason"
            type="text"
            :placeholder="zh ? '解除原因' : 'Release reason'"
            class="w-48 rounded-xl border border-gray-300 bg-white px-3 py-1.5 text-sm text-gray-900 dark:border-dark-600 dark:bg-dark-900 dark:text-white"
          />
          <button
            type="button"
            :disabled="releasing"
            class="rounded-xl bg-amber-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-amber-700 disabled:opacity-50"
            @click="handleRelease"
          >
            {{ zh ? '解除限制' : 'Release' }}
          </button>
        </div>
      </div>

      <div v-if="loadingEvents" class="py-10 text-center text-sm text-gray-500">
        {{ zh ? '正在加载记录…' : 'Loading events…' }}
      </div>
      <div v-else-if="events.length === 0" class="py-10 text-center text-sm text-gray-500">
        {{ zh ? '暂无处罚记录' : 'No penalty events found' }}
      </div>
      <div v-else>
        <div class="grid gap-3 md:hidden">
          <dl v-for="item in events" :key="item.id" class="atelier-surface-subtle min-w-0 space-y-2 p-3.5 text-xs">
            <div class="flex justify-between gap-3">
              <dt class="text-[var(--atelier-ink-muted)]">ID</dt>
              <dd class="font-mono tabular-nums text-[var(--atelier-ink-secondary)]">#{{ item.id }}</dd>
            </div>
            <div class="flex justify-between gap-3">
              <dt class="text-[var(--atelier-ink-muted)]">{{ zh ? '用户' : 'User' }}</dt>
              <dd class="font-mono tabular-nums text-[var(--atelier-ink)]">{{ item.user_id }}</dd>
            </div>
            <div class="flex justify-between gap-3">
              <dt class="text-[var(--atelier-ink-muted)]">{{ zh ? '来源 / 策略' : 'Source / Policy' }}</dt>
              <dd class="min-w-0 break-words text-right text-[var(--atelier-ink-secondary)]">{{ item.source }} · {{ item.policy }}</dd>
            </div>
            <div class="flex justify-between gap-3">
              <dt class="text-[var(--atelier-ink-muted)]">{{ zh ? '模型' : 'Model' }}</dt>
              <dd class="min-w-0 break-words text-right font-mono text-[var(--atelier-ink)]">{{ item.model || '-' }}</dd>
            </div>
            <div class="flex justify-between gap-3">
              <dt class="text-[var(--atelier-ink-muted)]">{{ zh ? '计数' : 'Strikes' }}</dt>
              <dd class="font-mono font-semibold tabular-nums text-[var(--atelier-ink)]">{{ item.count }}</dd>
            </div>
            <div class="space-y-1">
              <dt class="text-[var(--atelier-ink-muted)]">{{ zh ? '原因' : 'Reason' }}</dt>
              <dd class="break-words leading-relaxed text-[var(--atelier-ink)]">{{ item.reason }}</dd>
            </div>
            <div class="flex justify-between gap-3">
              <dt class="text-[var(--atelier-ink-muted)]">{{ zh ? '时间' : 'Time' }}</dt>
              <dd class="text-right font-mono tabular-nums text-[var(--atelier-ink-secondary)]">{{ formatTime(item.created_at) }}</dd>
            </div>
          </dl>
        </div>
        <div class="hidden overflow-x-auto md:block">
        <table class="atelier-table min-w-[760px] text-left text-sm">
          <thead class="text-xs uppercase text-gray-500 dark:text-gray-400">
            <tr>
              <th class="py-2 pr-4">ID</th>
              <th class="py-2 pr-4">{{ zh ? '用户' : 'User' }}</th>
              <th class="py-2 pr-4">{{ zh ? '来源 / 策略' : 'Source / Policy' }}</th>
              <th class="py-2 pr-4">{{ zh ? '模型' : 'Model' }}</th>
              <th class="py-2 pr-4">{{ zh ? '计数' : 'Strikes' }}</th>
              <th class="py-2 pr-4">{{ zh ? '原因' : 'Reason' }}</th>
              <th class="py-2">{{ zh ? '时间' : 'Time' }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in events" :key="item.id">
              <td class="py-2.5 pr-4 font-mono text-xs text-gray-500">#{{ item.id }}</td>
              <td class="py-2.5 pr-4 font-mono text-xs text-gray-900 dark:text-white">{{ item.user_id }}</td>
              <td class="py-2.5 pr-4 text-xs text-gray-700 dark:text-gray-300">{{ item.source }} · {{ item.policy }}</td>
              <td class="py-2.5 pr-4 font-mono text-xs text-gray-700 dark:text-gray-300">{{ item.model || '-' }}</td>
              <td class="py-2.5 pr-4 text-xs font-semibold text-gray-900 dark:text-white">{{ item.count }}</td>
              <td class="max-w-xs truncate py-2.5 pr-4 text-xs text-gray-600 dark:text-gray-300" :title="item.reason">
                {{ item.reason }}
              </td>
              <td class="whitespace-nowrap py-2.5 text-xs text-gray-500 dark:text-gray-400">
                {{ formatTime(item.created_at) }}
              </td>
            </tr>
          </tbody>
        </table>
        </div>
      </div>

      <div v-if="totalEvents > 20" class="flex items-center justify-between pt-2 text-xs text-gray-500">
        <span>{{ zh ? `共 ${totalEvents} 条` : `Total ${totalEvents}` }}</span>
        <div class="flex items-center gap-2">
          <button
            type="button"
            :disabled="page <= 1"
            class="rounded-lg border border-gray-300 px-2.5 py-1 disabled:opacity-40 dark:border-dark-600"
            @click="loadEvents(page - 1)"
          >
            {{ zh ? '上一页' : 'Prev' }}
          </button>
          <span>{{ page }}</span>
          <button
            type="button"
            :disabled="page * 20 >= totalEvents"
            class="rounded-lg border border-gray-300 px-2.5 py-1 disabled:opacity-40 dark:border-dark-600"
            @click="loadEvents(page + 1)"
          >
            {{ zh ? '下一页' : 'Next' }}
          </button>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { UiSelect } from '@/ui'
import {
  adminPenaltyEvents,
  getPenaltyConfig,
  releasePenalty,
  savePenaltyConfig,
  type PenaltyConfig,
  type PenaltyEvent,
} from '@/api/securityPenalties'

const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const policyOptions = computed(() => [
  { value: 'session_block', label: zh.value ? '仅拦截当前会话' : 'Block current session' },
  { value: 'user_block', label: zh.value ? '拦截用户 API 调用' : 'Block user API calls' },
  { value: 'session_route_then_block', label: zh.value ? '先限制到目标分组再拦截' : 'Route to group then block' },
])

const activeTab = ref<'policy' | 'events'>('policy')
const loadingConfig = ref(true)
const saving = ref(false)
const loadingEvents = ref(false)
const releasing = ref(false)
const banner = ref<{ kind: 'ok' | 'error'; text: string } | null>(null)

const config = ref<PenaltyConfig>({
  enabled: false,
  observe_only: true,
  policy: 'session_block',
  threshold: 3,
  window_hours: 720,
  duration_hours: 24,
  target_group_id: null,
  all_groups: true,
  group_ids: [],
  exempt_user_ids: [],
  version: 1,
  risk_control_enabled: false,
})

const targetGroupText = ref('')
const groupIdsText = ref('')
const exemptUsersText = ref('')

const events = ref<PenaltyEvent[]>([])
const totalEvents = ref(0)
const page = ref(1)
const filterUserIdText = ref('')
const releaseUserIdText = ref('')
const releaseReason = ref('')

function selectPolicy(value: unknown) {
  if (value === 'session_block' || value === 'user_block' || value === 'session_route_then_block') config.value.policy = value
}

function parseIdList(input: string): number[] {
  return input
    .split(/[\s,，]+/)
    .map((v) => Number.parseInt(v.trim(), 10))
    .filter((n) => Number.isFinite(n) && n > 0)
}

function formatTime(iso: string): string {
  if (!iso) return '-'
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString()
}

async function loadConfig() {
  loadingConfig.value = true
  banner.value = null
  try {
    const data = await getPenaltyConfig()
    config.value = data
    targetGroupText.value = data.target_group_id ? String(data.target_group_id) : ''
    groupIdsText.value = (data.group_ids ?? []).join(', ')
    exemptUsersText.value = (data.exempt_user_ids ?? []).join(', ')
  } catch (e: unknown) {
    banner.value = { kind: 'error', text: e instanceof Error ? e.message : String(e) }
  } finally {
    loadingConfig.value = false
  }
}

async function handleSave() {
  saving.value = true
  banner.value = null
  try {
    const parsedTarget = Number.parseInt(targetGroupText.value.trim(), 10)
    const payload: PenaltyConfig = {
      ...config.value,
      target_group_id: Number.isFinite(parsedTarget) && parsedTarget > 0 ? parsedTarget : null,
      group_ids: config.value.all_groups ? [] : parseIdList(groupIdsText.value),
      exempt_user_ids: parseIdList(exemptUsersText.value),
    }
    config.value = await savePenaltyConfig(payload)
    banner.value = { kind: 'ok', text: zh.value ? '安全处罚策略已保存' : 'Security penalty policy saved' }
  } catch (e: unknown) {
    banner.value = { kind: 'error', text: e instanceof Error ? e.message : String(e) }
  } finally {
    saving.value = false
  }
}

async function loadEvents(targetPage: number) {
  loadingEvents.value = true
  banner.value = null
  try {
    const uid = Number.parseInt(filterUserIdText.value.trim(), 10)
    const res = await adminPenaltyEvents(targetPage, Number.isFinite(uid) && uid > 0 ? uid : undefined)
    events.value = res.items ?? []
    totalEvents.value = res.total ?? 0
    page.value = res.page ?? targetPage
  } catch (e: unknown) {
    banner.value = { kind: 'error', text: e instanceof Error ? e.message : String(e) }
  } finally {
    loadingEvents.value = false
  }
}

function switchToEvents() {
  activeTab.value = 'events'
  void loadEvents(1)
}

async function handleRelease() {
  const uid = Number.parseInt(releaseUserIdText.value.trim(), 10)
  if (!Number.isFinite(uid) || uid <= 0) {
    banner.value = { kind: 'error', text: zh.value ? '请输入有效的用户 ID' : 'Enter a valid user ID' }
    return
  }
  releasing.value = true
  banner.value = null
  try {
    await releasePenalty(uid, releaseReason.value.trim() || 'manual admin release')
    banner.value = { kind: 'ok', text: zh.value ? `已解除用户 #${uid} 的安全限制` : `Released restrictions for user #${uid}` }
    releaseUserIdText.value = ''
    releaseReason.value = ''
    await loadEvents(page.value)
  } catch (e: unknown) {
    banner.value = { kind: 'error', text: e instanceof Error ? e.message : String(e) }
  } finally {
    releasing.value = false
  }
}

onMounted(() => {
  void loadConfig()
})
</script>
