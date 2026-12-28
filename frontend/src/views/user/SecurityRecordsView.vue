<template>
  <div class="mx-auto max-w-5xl space-y-6 py-2">
    <div>
      <h1 class="text-xl font-semibold text-gray-900 dark:text-white">
        {{ zh ? '个人安全记录' : 'My Security Records' }}
      </h1>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
        {{
          zh
            ? '查看与您账户相关的 API 安全限制状态和私密触发记录；安全限制仅作用于 API 调用，不会影响控制台登录。'
            : 'Review your private API security restriction status and event history. Restrictions apply to API calls only and never lock web console login.'
        }}
      </p>
    </div>

    <div
      v-if="errorMsg"
      class="rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-900/40 dark:bg-red-950/30 dark:text-red-300"
    >
      {{ errorMsg }}
    </div>

    <section class="atelier-surface p-5">
      <div v-if="loadingSummary" class="text-sm text-gray-500">{{ zh ? '加载中…' : 'Loading…' }}</div>
      <div v-else-if="summary" class="space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <span
              class="inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium"
              :class="
                summary.restricted
                  ? 'bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-300'
                  : 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
              "
            >
              {{ summary.restricted ? (zh ? '当前存在 API 限制' : 'API Restricted') : zh ? '状态正常' : 'Normal' }}
            </span>
            <span v-if="summary.observe_only" class="text-xs text-gray-500 dark:text-gray-400">
              {{ zh ? '（当前为仅观察模式）' : '(Observe-only mode)' }}
            </span>
          </div>
          <span class="text-xs text-gray-500 dark:text-gray-400">
            {{ zh ? `策略：${summary.policy} · 阈值：${summary.threshold}` : `Policy: ${summary.policy} · Threshold: ${summary.threshold}` }}
          </span>
        </div>

        <div v-if="summary.states?.length" class="space-y-2">
          <div
            v-for="st in summary.states"
            :key="`${st.scope}-${st.subject_key}`"
            class="atelier-surface-subtle flex min-w-0 flex-wrap items-center justify-between gap-2 p-3 text-xs"
          >
            <div>
              <span class="font-medium text-gray-900 dark:text-white">{{ st.scope }}</span>
              <span class="ml-2 text-gray-500 dark:text-gray-400">{{ st.reason || st.action }}</span>
            </div>
            <div class="text-gray-600 dark:text-gray-300">
              {{ zh ? `累计 ${st.count} 次` : `Strikes: ${st.count}` }}
              <span v-if="st.blocked_until" class="ml-2">
                {{ zh ? `限制至 ${formatTime(st.blocked_until)}` : `Blocked until ${formatTime(st.blocked_until)}` }}
              </span>
            </div>
          </div>
        </div>
      </div>
    </section>

    <section class="atelier-surface p-5">
      <h2 class="mb-4 text-sm font-semibold text-gray-900 dark:text-white">
        {{ zh ? '最近记录' : 'Recent Events' }}
      </h2>
      <div v-if="loadingEvents" class="py-8 text-center text-sm text-gray-500">{{ zh ? '加载中…' : 'Loading…' }}</div>
      <div v-else-if="events.length === 0" class="py-8 text-center text-sm text-gray-500">
        {{ zh ? '暂无安全记录' : 'No security events' }}
      </div>
      <div v-else>
        <div class="grid gap-3 md:hidden">
          <dl v-for="ev in events" :key="ev.id" class="atelier-surface-subtle min-w-0 space-y-2 p-3.5 text-xs">
            <div class="flex justify-between gap-3">
              <dt class="text-[var(--atelier-ink-muted)]">{{ zh ? '时间' : 'Time' }}</dt>
              <dd class="text-right font-mono tabular-nums text-[var(--atelier-ink-secondary)]">{{ formatTime(ev.created_at) }}</dd>
            </div>
            <div class="flex justify-between gap-3">
              <dt class="text-[var(--atelier-ink-muted)]">{{ zh ? '模型' : 'Model' }}</dt>
              <dd class="min-w-0 break-words text-right font-mono text-[var(--atelier-ink)]">{{ ev.model || '-' }}</dd>
            </div>
            <div class="flex justify-between gap-3">
              <dt class="text-[var(--atelier-ink-muted)]">{{ zh ? '范围' : 'Scope' }}</dt>
              <dd class="min-w-0 break-words text-right text-[var(--atelier-ink-secondary)]">{{ ev.scope }}</dd>
            </div>
            <div class="space-y-1">
              <dt class="text-[var(--atelier-ink-muted)]">{{ zh ? '说明' : 'Reason' }}</dt>
              <dd class="break-words leading-relaxed text-[var(--atelier-ink)]">{{ ev.reason }}</dd>
            </div>
          </dl>
        </div>
        <div class="hidden overflow-x-auto md:block">
        <table class="atelier-table min-w-[640px] text-left text-sm">
          <thead class="text-xs uppercase text-gray-500 dark:text-gray-400">
            <tr>
              <th class="py-2 pr-4">{{ zh ? '时间' : 'Time' }}</th>
              <th class="py-2 pr-4">{{ zh ? '模型' : 'Model' }}</th>
              <th class="py-2 pr-4">{{ zh ? '范围' : 'Scope' }}</th>
              <th class="py-2">{{ zh ? '说明' : 'Reason' }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="ev in events" :key="ev.id">
              <td class="whitespace-nowrap py-2.5 pr-4 text-xs text-gray-500 dark:text-gray-400">{{ formatTime(ev.created_at) }}</td>
              <td class="py-2.5 pr-4 font-mono text-xs text-gray-900 dark:text-white">{{ ev.model || '-' }}</td>
              <td class="py-2.5 pr-4 text-xs text-gray-600 dark:text-gray-300">{{ ev.scope }}</td>
              <td class="py-2.5 text-xs text-gray-700 dark:text-gray-300">{{ ev.reason }}</td>
            </tr>
          </tbody>
        </table>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  myPenaltyEvents,
  myPenaltySummary,
  type PenaltyEvent,
  type PenaltySummary,
} from '@/api/securityPenalties'

const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))

const loadingSummary = ref(true)
const loadingEvents = ref(true)
const errorMsg = ref('')
const summary = ref<PenaltySummary | null>(null)
const events = ref<PenaltyEvent[]>([])

function formatTime(iso: string): string {
  if (!iso) return '-'
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString()
}

onMounted(async () => {
  try {
    const [sumRes, evRes] = await Promise.all([myPenaltySummary(), myPenaltyEvents(1)])
    summary.value = sumRes
    events.value = evRes.items ?? []
  } catch (e: unknown) {
    errorMsg.value = e instanceof Error ? e.message : String(e)
  } finally {
    loadingSummary.value = false
    loadingEvents.value = false
  }
})
</script>
