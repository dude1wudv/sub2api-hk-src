<template>
  <div class="card p-5" data-testid="ops-live-balance-outbox-card">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
      <div>
        <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
          {{ zh ? '实时余额 Outbox 与合并结算健康度' : 'Live Balance Outbox & Merge Settlement Health' }}
        </h3>
        <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
          {{
            zh
              ? '监控 PostgreSQL 外部余额变更同步至 Redis 以及合并扣费队列的实时积压与自动降级状态。'
              : 'Monitors PostgreSQL-to-Redis balance outbox convergence and coalesced merge-settlement queue health.'
          }}
        </p>
      </div>
      <div class="flex items-center gap-2">
        <span
          v-if="health"
          class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium"
          :class="
            overallHealthy
              ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
              : 'bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
          "
        >
          <span
            class="h-1.5 w-1.5 rounded-full"
            :class="overallHealthy ? 'bg-emerald-500' : 'bg-amber-500'"
          />
          {{
            overallHealthy
              ? (zh ? '队列健康' : 'Healthy')
              : (zh ? '需关注' : 'Attention')
          }}
        </span>
        <button
          type="button"
          class="btn btn-secondary btn-xs"
          :disabled="loading"
          @click="load"
        >
          {{ loading ? (zh ? '刷新中…' : 'Refreshing…') : (zh ? '刷新' : 'Refresh') }}
        </button>
      </div>
    </div>

    <div
      v-if="error"
      class="rounded-xl border border-red-200 bg-red-50 px-3.5 py-2.5 text-xs text-red-700 dark:border-red-800/60 dark:bg-red-900/20 dark:text-red-300"
    >
      {{ error }}
    </div>

    <div v-else-if="health" class="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <!-- Live Balance Outbox -->
      <div class="rounded-xl border border-gray-200 bg-gray-50/70 p-4 dark:border-dark-700 dark:bg-dark-800/60">
        <div class="mb-3 flex items-center justify-between gap-2">
          <span class="text-xs font-semibold text-gray-800 dark:text-gray-200">
            {{ zh ? '外部余额变更 Outbox' : 'External Balance Outbox' }}
          </span>
          <span
            class="rounded-md px-2 py-0.5 font-mono text-[11px]"
            :class="
              health.running
                ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-900/40 dark:text-emerald-300'
                : 'bg-gray-200 text-gray-700 dark:bg-dark-700 dark:text-gray-300'
            "
          >
            {{ health.running ? 'RUNNING' : 'STOPPED' }}
          </span>
        </div>

        <dl class="grid grid-cols-2 gap-x-4 gap-y-2 text-xs sm:grid-cols-4">
          <div>
            <dt class="text-gray-500 dark:text-gray-400">{{ zh ? '待投递' : 'Pending' }}</dt>
            <dd class="font-mono font-semibold tabular-nums text-gray-900 dark:text-white">{{ health.pending }}</dd>
          </div>
          <div>
            <dt class="text-gray-500 dark:text-gray-400">{{ zh ? '最大延迟' : 'Oldest lag' }}</dt>
            <dd class="font-mono font-semibold tabular-nums text-gray-900 dark:text-white">{{ formatDurationNs(health.oldest_lag) }}</dd>
          </div>
          <div>
            <dt class="text-gray-500 dark:text-gray-400">{{ zh ? '已投递' : 'Delivered' }}</dt>
            <dd class="font-mono font-semibold tabular-nums text-gray-900 dark:text-white">{{ health.delivered }}</dd>
          </div>
          <div>
            <dt class="text-gray-500 dark:text-gray-400">{{ zh ? '失败 / 放弃' : 'Fail / Aband.' }}</dt>
            <dd class="font-mono font-semibold tabular-nums" :class="(health.failures + health.abandoned) > 0 ? 'text-amber-600 dark:text-amber-400' : 'text-gray-900 dark:text-white'">
              {{ health.failures }} / {{ health.abandoned }}
            </dd>
          </div>
          <div>
            <dt class="text-gray-500 dark:text-gray-400">{{ zh ? '冲突自愈' : 'Healed' }}</dt>
            <dd class="font-mono tabular-nums text-gray-800 dark:text-gray-200">{{ health.healed }}</dd>
          </div>
          <div>
            <dt class="text-gray-500 dark:text-gray-400">{{ zh ? '自愈失败' : 'Heal fail' }}</dt>
            <dd class="font-mono tabular-nums text-gray-800 dark:text-gray-200">{{ health.heal_failures }}</dd>
          </div>
          <div>
            <dt class="text-gray-500 dark:text-gray-400">{{ zh ? '累计处理' : 'Processed' }}</dt>
            <dd class="font-mono tabular-nums text-gray-800 dark:text-gray-200">{{ health.processed }}</dd>
          </div>
          <div>
            <dt class="text-gray-500 dark:text-gray-400">{{ zh ? '已清理' : 'Cleaned' }}</dt>
            <dd class="font-mono tabular-nums text-gray-800 dark:text-gray-200">{{ health.cleaned }}</dd>
          </div>
        </dl>

        <p v-if="health.last_error || health.stats_error" class="mt-2.5 truncate font-mono text-[11px] text-amber-700 dark:text-amber-300">
          {{ health.last_error || health.stats_error }}
        </p>
      </div>

      <!-- Coalesced Balance Settlement Queue -->
      <div class="rounded-xl border border-gray-200 bg-gray-50/70 p-4 dark:border-dark-700 dark:bg-dark-800/60">
        <div class="mb-3 flex items-center justify-between gap-2">
          <span class="text-xs font-semibold text-gray-800 dark:text-gray-200">
            {{ zh ? '余额合并结算队列' : 'Merge Balance Settlement Queue' }}
          </span>
          <div class="flex items-center gap-1.5">
            <span
              class="rounded-md px-2 py-0.5 font-mono text-[11px]"
              :class="
                settlement?.merge_enabled
                  ? 'bg-blue-100 text-blue-800 dark:bg-blue-900/40 dark:text-blue-300'
                  : 'bg-gray-200 text-gray-700 dark:bg-dark-700 dark:text-gray-300'
              "
            >
              {{ settlement?.merge_enabled ? 'MERGE ON' : 'SYNC MODE' }}
            </span>
            <span
              v-if="settlement?.fallback_active"
              class="rounded-md bg-amber-100 px-2 py-0.5 font-mono text-[11px] text-amber-800 dark:bg-amber-900/40 dark:text-amber-300"
            >
              FALLBACK
            </span>
          </div>
        </div>

        <dl v-if="settlement" class="grid grid-cols-2 gap-x-4 gap-y-2 text-xs sm:grid-cols-4">
          <div>
            <dt class="text-gray-500 dark:text-gray-400">{{ zh ? '队列深度' : 'Pending' }}</dt>
            <dd class="font-mono font-semibold tabular-nums text-gray-900 dark:text-white">
              {{ settlement.pending }}{{ settlement.pending_capped ? '+' : '' }}
            </dd>
          </div>
          <div>
            <dt class="text-gray-500 dark:text-gray-400">{{ zh ? '最老等待' : 'Oldest age' }}</dt>
            <dd class="font-mono font-semibold tabular-nums text-gray-900 dark:text-white">{{ formatDurationMs(settlement.oldest_age_ms) }}</dd>
          </div>
          <div>
            <dt class="text-gray-500 dark:text-gray-400">{{ zh ? '结算批 / 事件' : 'Flushes / Evts' }}</dt>
            <dd class="font-mono font-semibold tabular-nums text-gray-900 dark:text-white">
              {{ settlement.flushes }} / {{ settlement.events }}
            </dd>
          </div>
          <div>
            <dt class="text-gray-500 dark:text-gray-400">{{ zh ? '失败 / 降级笔数' : 'Fail / Fallbk' }}</dt>
            <dd class="font-mono font-semibold tabular-nums" :class="(settlement.failures + settlement.fallback_charges) > 0 ? 'text-amber-600 dark:text-amber-400' : 'text-gray-900 dark:text-white'">
              {{ settlement.failures }} / {{ settlement.fallback_charges }}
            </dd>
          </div>
        </dl>
        <p v-else class="text-xs text-gray-500 dark:text-gray-400">
          {{ zh ? '未挂载合并结算 worker。' : 'Settlement worker not attached.' }}
        </p>
        <p v-if="settlement?.stats_error" class="mt-2.5 truncate font-mono text-[11px] text-amber-700 dark:text-amber-300">
          {{ settlement.stats_error }}
        </p>
      </div>
    </div>

    <div v-else class="py-4 text-center text-xs text-gray-500 dark:text-gray-400">
      {{ loading ? (zh ? '正在加载队列健康状态…' : 'Loading queue health…') : (zh ? '暂无健康数据' : 'No health data') }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { opsAPI, type OpsLiveBalanceOutboxHealth } from '@/api/admin/ops'

const props = defineProps<{
  refreshToken?: number
}>()

const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))

const health = ref<OpsLiveBalanceOutboxHealth | null>(null)
const loading = ref(false)
const error = ref('')

const settlement = computed(() => health.value?.balance_settlement ?? null)
const overallHealthy = computed(() => {
  if (!health.value) return true
  if (health.value.abandoned > 0 || health.value.heal_failures > 0 || health.value.stats_error) return false
  if (settlement.value?.fallback_active || settlement.value?.stats_error) return false
  return true
})

function formatDurationMs(ms: number): string {
  if (!ms || ms <= 0) return '0ms'
  if (ms < 1000) return `${Math.round(ms)}ms`
  return `${(ms / 1000).toFixed(1)}s`
}

function formatDurationNs(ns: number): string {
  if (!ns || ns <= 0) return '0ms'
  return formatDurationMs(ns / 1_000_000)
}

async function load() {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    health.value = await opsAPI.getLiveBalanceOutboxHealth()
  } catch {
    error.value = zh.value ? '无法读取实时余额 Outbox 健康状态。' : 'Failed to load live balance outbox health.'
  } finally {
    loading.value = false
  }
}

watch(() => props.refreshToken, () => {
  void load()
})

onMounted(() => {
  void load()
})
</script>
