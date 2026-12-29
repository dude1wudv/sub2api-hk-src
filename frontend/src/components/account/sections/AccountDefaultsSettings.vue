<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { apiClient } from '@/api/client'
import { useAppStore } from '@/stores/app'
import Toggle from '@/components/common/Toggle.vue'
import Select from '@/components/common/Select.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { createPath, getCreateDefaults, getModelSettings, modelsPath, root, useAccountText, type CreateDefaults, type ModelSettings } from './accountDefaults'

const app = useAppStore()
const text = useAccountText()
const defaults = ref<CreateDefaults>()
const models = ref<ModelSettings>()
const busy = ref(false)
const failed = ref(false)
const reset = ref<'model-whitelist-auto-sync' | 'upstream-billing-probe'>()
function setProbeDefault(value: string | number | boolean | null) {
  if (!defaults.value) return
  defaults.value.upstream_billing_probe_enabled = typeof value === 'boolean' ? value : null
  if (value !== true) defaults.value.upstream_billing_rate_sync_enabled = false
}

function setRateSyncDefault(enabled: boolean) {
  if (!defaults.value) return
  defaults.value.upstream_billing_rate_sync_enabled = enabled
  if (enabled) defaults.value.upstream_billing_probe_enabled = true
}

async function load() {
  failed.value = false
  try {
    const [create, sync] = await Promise.all([getCreateDefaults(), getModelSettings()])
    defaults.value = create
    models.value = sync
  } catch { failed.value = true }
}
onMounted(load)
async function save(kind: 'create' | 'sync' | 'reset') {
  if (busy.value) return
  busy.value = true
  try {
    if (kind === 'reset') {
      const target = reset.value
      reset.value = undefined
      const { data } = await apiClient.post<{affected: number}>(root + target + '/apply-defaults', { reset_overrides: true })
      app.showSuccess(text('已重置账号数 ', 'Accounts reset ') + data.affected)
      return
    }
    if (kind === 'create') {
      defaults.value = (await apiClient.put<CreateDefaults>(createPath, defaults.value)).data
    } else {
      models.value = (await apiClient.put<ModelSettings>(modelsPath, models.value)).data
    }
    app.showSuccess(text('已保存账号设置', 'Account settings saved'))
  } catch { app.showError(text('更新失败，请核对输入并重试。', 'Could not update settings. Check the values and retry.')) }
  finally { busy.value = false }
}
</script>

<template>
  <section class="card" data-testid="account-create-defaults" @keydown.enter.self.prevent>
    <header class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{{ text('上游 API Key 账号默认配置', 'Upstream API key account defaults') }}</h2>
      <p class="input-hint">{{ text('池模式和倍率设置仅用于新建和导入账号，手动指定的值优先。', 'Pool and rate defaults apply to new and imported accounts. Explicit choices take priority.') }}</p>
    </header>
    <div v-if="failed" class="p-6" role="alert">
      {{ text('读取默认配置失败', 'Could not load defaults') }}
      <button type="button" class="btn btn-secondary btn-sm" @click="load">{{ text('重试', 'Retry') }}</button>
    </div>
    <div v-else-if="defaults && models" class="space-y-5 p-6">
      <fieldset :disabled="busy" class="grid min-w-0 gap-4 sm:grid-cols-2">
        <div class="flex items-center justify-between gap-3">
          <span>{{ text('默认开启池模式', 'Pool mode by default') }}</span>
          <Toggle v-model="defaults.pool_mode_enabled" :aria-label="text('池模式', 'Pool mode')" />
        </div>
        <label>
          <span class="input-label">{{ text('同账号重试次数（0–10）', 'Retries per account (0–10)') }}</span>
          <input v-model.number="defaults.pool_mode_retry_count" type="number" min="0" max="10" class="input" @keydown.enter.prevent="save('create')" />
        </label>
        <div>
          <p class="input-label">{{ text('倍率与余额探测', 'Rate and balance probing') }}</p>
          <Select :model-value="defaults.upstream_billing_probe_enabled ?? 'inherit'" :aria-label="text('默认探测', 'Probe by default')" :options="[
            { value: 'inherit', label: text('手工新建开启，API 和导入关闭', 'On for form, off for API and import') },
            { value: true, label: text('开启', 'Enabled') },
            { value: false, label: text('关闭', 'Disabled') }
          ]" @update:model-value="setProbeDefault" />
        </div>
        <div class="flex items-center justify-between gap-3">
          <div>
            <span>{{ text('自动写回上游倍率', 'Sync upstream rate') }}</span>
            <p class="input-hint">{{ text('启用后同时开启探测。手填倍率优先。', 'Also enables probing. Manual rates take priority.') }}</p>
          </div>
          <Toggle :model-value="defaults.upstream_billing_rate_sync_enabled" :aria-label="text('自动写回上游倍率', 'Sync upstream rate')" @update:model-value="setRateSyncDefault" />
        </div>
        <button type="button" class="btn btn-secondary btn-sm justify-self-end sm:col-span-2" @click="save('create')">{{ text('保存创建默认值', 'Save creation defaults') }}</button>
      </fieldset>
      <fieldset :disabled="busy" class="grid min-w-0 gap-4 border-t border-gray-100 pt-4 dark:border-dark-700 sm:grid-cols-2">
        <div class="flex items-center justify-between gap-3">
          <span>{{ text('白名单后台同步总开关', 'Run whitelist sync') }}</span>
          <Toggle v-model="models.enabled" :aria-label="text('白名单后台同步', 'Run whitelist sync')" />
        </div>
        <div class="flex items-center justify-between gap-3">
          <span>{{ text('未单独配置的账号默认开启', 'Enable for accounts without overrides') }}</span>
          <Toggle v-model="models.default_enabled" :aria-label="text('白名单默认同步', 'Sync whitelist by default')" />
        </div>
        <label>
          <span class="input-label">{{ text('默认同步周期（1–720 小时）', 'Default interval (1–720 hours)') }}</span>
          <input v-model.number="models.default_interval_hours" type="number" min="1" max="720" class="input" @keydown.enter.prevent="save('sync')" />
        </label>
        <p class="input-hint">{{ text('已有账号也会跟随全局配置。跳过重定向映射、手选白名单和需要单独核价的 Ollama Cloud。', 'Existing accounts inherit settings. Redirects, manual lists and Ollama Cloud pricing checks are preserved.') }}</p>
        <button type="button" class="btn btn-secondary btn-sm justify-self-end sm:col-span-2" @click="save('sync')">{{ text('保存白名单同步设置', 'Save whitelist settings') }}</button>
      </fieldset>
      <div class="flex flex-wrap gap-3 border-t border-gray-100 pt-4 dark:border-dark-700">
        <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="reset = 'model-whitelist-auto-sync'">{{ text('重置已有账号白名单同步设置', 'Reset whitelist overrides') }}</button>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="reset = 'upstream-billing-probe'">{{ text('重置已有账号探测周期', 'Reset probe intervals') }}</button>
      </div>
    </div>
    <ConfirmDialog :show="!!reset" :title="text('应用已保存的全局设置', 'Apply saved global settings')"
      :message="reset === 'model-whitelist-auto-sync' ? text('清除所有 API Key 账号的白名单同步开关及周期覆写？账号将跟随全局设置。', 'Clear whitelist sync overrides for every API key account and inherit global settings?') : text('清除所有 API Key 账号的倍率和余额探测周期覆写？账号将跟随全局周期。', 'Clear all per-account rate and balance intervals and inherit global settings?')"
      danger @cancel="reset = undefined" @confirm="save('reset')" />
  </section>
</template>
