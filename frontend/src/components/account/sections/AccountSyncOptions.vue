<script setup lang="ts">
import Select from '@/components/common/Select.vue'
import { useAccountText, useSyncIntervals, type SyncOptions } from './accountDefaults'

defineProps<{ platform: string; probe: boolean; snapshot?: unknown }>()
const form = defineModel<SyncOptions>({ required: true })
const text = useAccountText()
const global = useSyncIntervals()
</script>

<template>
  <div class="space-y-4 border-t border-gray-200 pt-4 dark:border-dark-600" data-testid="account-sync-options">
    <div v-if="platform === 'anthropic'">
      <p class="input-label">{{ text('Anthropic 令牌计数', 'Anthropic token counting') }}</p>
      <Select v-model="form.fallback" aria-label="count_tokens" data-testid="count-tokens-fallback" :options="[
        { value: 'off', label: text('转发至上游（默认）', 'Forward upstream (default)') },
        { value: 'local_estimate', label: text('遇到 429 时本地估算', 'Estimate locally on 429') },
        { value: 'return_404', label: text('遇到 429 时返回 404', 'Return 404 on 429') },
        { value: 'local_only', label: text('始终本地估算', 'Always estimate locally') }
      ]" />
      <p class="input-hint">{{ text('仅影响 count_tokens。限流后冷却 15–60 秒，余额和配额错误照常处理。', 'Only count_tokens is affected. Cooldown lasts 15–60 seconds. Billing errors still apply.') }}</p>
    </div>
    <div v-if="platform !== 'ollama_cloud'" class="grid gap-3 sm:grid-cols-2">
      <div>
        <p class="input-label">{{ text('白名单自动同步', 'Whitelist sync') }}</p>
        <Select v-model="form.whitelist" :aria-label="text('白名单自动同步', 'Whitelist sync')" :options="[
          { value: 'inherit', label: text('跟随全局', 'Use global setting') },
          { value: 'on', label: text('开启', 'Enabled') },
          { value: 'off', label: text('关闭', 'Disabled') }
        ]" />
      </div>
      <label v-if="form.whitelist === 'on'">
        <span class="input-label">{{ text('白名单周期（小时）', 'Whitelist interval (hours)') }}</span>
        <input v-model.number="form.hours" class="input" type="number" min="1" max="720" :placeholder="String(global.models?.default_interval_hours ?? '')" />
      </label>
      <p class="input-hint sm:col-span-2">
        {{ text('跟随全局时保留手选白名单。单独开启后用上游列表替换白名单，跳过重定向映射。', 'Inherit keeps manual lists. Enabling replaces the whitelist from upstream and skips redirects.') }}
        <template v-if="global.models">
          {{ text('全局开关', 'Global runner') }} {{ global.models.enabled ? text('开', 'on') : text('关', 'off') }} ·
          {{ text('默认', 'Default') }} {{ global.models.default_enabled ? text('开', 'on') : text('关', 'off') }} · {{ global.models.default_interval_hours }} h
        </template>
      </p>
    </div>
    <div v-if="probe" class="grid gap-3 sm:grid-cols-2">
      <label>
        <span class="input-label">{{ text('倍率探测（分钟）', 'Rate interval (minutes)') }}</span>
        <input v-model.number="form.rateMinutes" type="number" min="5" max="1440" class="input" :placeholder="String(global.probe?.interval_minutes ?? '')" />
      </label>
      <label>
        <span class="input-label">{{ text('余额同步（分钟）', 'Balance interval (minutes)') }}</span>
        <input v-model.number="form.balanceMinutes" type="number" min="0" max="1440" class="input" :placeholder="String(global.probe?.balance_interval_minutes ?? '')" />
      </label>
      <p class="input-hint sm:col-span-2">{{ text('留空跟随全局，范围 5–1440 分钟。余额填 0 关闭，仅记录上游余额快照。', 'Leave blank to inherit, or enter 5–1440 minutes. Set balance to 0 to disable snapshots.') }}
        <template v-if="global.probe && !global.probe.enabled">{{ text('全局探测已暂停。', 'Global probing is paused.') }}</template>
      </p>
      <p v-if="snapshot && typeof snapshot === 'object' && 'status' in snapshot" class="input-hint sm:col-span-2">
        {{ text('最近一次余额探测', 'Latest balance check') }}
        {{ 'balance' in snapshot ? snapshot.balance : text('未获取到余额', 'Unavailable') }}
        {{ 'unit' in snapshot ? snapshot.unit : '' }}
        {{ 'attempt_unix' in snapshot ? new Date(Number(snapshot.attempt_unix) * 1000).toLocaleString() : '' }}
      </p>
    </div>
    <p v-if="global.failed" role="alert" class="input-hint">{{ text('全局周期读取失败，请重开弹窗重试。', 'Could not load global intervals. Reopen to retry.') }}</p>
  </div>
</template>
