<template>
  <div class="space-y-4" data-testid="portal-bark-card">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <div class="flex items-center gap-2">
          <strong class="text-sm font-medium text-[var(--atelier-ink)]">
            {{ copy('Bark 推送通知（iOS / macOS）', 'Bark push notifications (iOS / macOS)') }}
          </strong>
          <span
            class="inline-flex items-center gap-1.5 rounded-full bg-[var(--atelier-subtle)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--atelier-ink-secondary)]"
          >
            <UiStatusDot :tone="status.configured && status.enabled ? 'ok' : 'neutral'" />
            {{
              status.configured && status.enabled
                ? copy('已启用', 'Enabled')
                : status.configured
                  ? copy('已配置（暂停）', 'Configured (paused)')
                  : copy('未配置', 'Not configured')
            }}
          </span>
        </div>
        <p class="mt-1 text-xs text-[var(--atelier-ink-muted)]">
          {{
            copy(
              '接收余额不足提醒、已订阅分组的调价与状态变更通知。设备 Key 仅加密存储，永不回显明文。',
              'Receive low-balance alerts and watched-group price/status notifications. Your device key is encrypted at rest and never displayed again.',
            )
          }}
        </p>
      </div>
    </div>

    <p
      v-if="actionError"
      class="rounded-xl border border-[var(--atelier-err)]/25 bg-[var(--atelier-err-bg)] px-3.5 py-2.5 text-xs text-[var(--atelier-err)]"
      role="alert"
    >
      {{ actionError }}
    </p>
    <p
      v-if="actionSuccess"
      class="rounded-xl border border-[var(--atelier-ok)]/25 bg-[var(--atelier-ok-bg)] px-3.5 py-2.5 text-xs text-[var(--atelier-ok)]"
      role="status"
    >
      {{ actionSuccess }}
    </p>

    <div class="space-y-3.5" @keydown.enter.prevent="save">
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-end">
        <label class="block space-y-1.5">
          <span class="block text-xs font-medium text-[var(--atelier-ink-secondary)]">
            {{ copy('Bark 设备 Key 或推送地址', 'Bark device key or push URL') }}
          </span>
          <input
            v-model="deviceKeyInput"
            type="password"
            autocomplete="off"
            spellcheck="false"
            class="w-full rounded-xl border border-[var(--atelier-border-strong)] bg-[var(--atelier-canvas)] px-3 py-2 font-mono text-xs text-[var(--atelier-ink)] outline-none transition-colors focus:border-[var(--atelier-ink)]"
            :placeholder="
              status.configured
                ? copy('已配置设备 Key（留空保持不变，输入新值覆盖）', 'Device key saved (leave blank to keep, enter new value to rotate)')
                : copy('例如：aBcDeFgHiJkLmN 或 https://api.day.app/你的Key', 'e.g. aBcDeFgHiJkLmN or https://api.day.app/YourKey')
            "
            :disabled="saving || testing"
          />
        </label>

        <label
          class="inline-flex h-9 cursor-pointer select-none items-center gap-2 rounded-xl border border-[var(--atelier-border)] bg-[var(--atelier-canvas)] px-3 text-xs font-medium text-[var(--atelier-ink)]"
        >
          <input
            v-model="enabledInput"
            type="checkbox"
            class="h-3.5 w-3.5 accent-[var(--atelier-ink)]"
            :disabled="saving || testing"
          />
          <span>{{ copy('启用 Bark 推送', 'Enable Bark push') }}</span>
        </label>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-3 pt-1">
        <span class="text-[11px] text-[var(--atelier-ink-muted)]">
          {{ copy('支持标准 Bark App Key；保存修改需要 HTTPS 环境。', 'Works with official Bark app keys; HTTPS is required to update settings.') }}
        </span>
        <div class="flex flex-wrap items-center gap-2">
          <UiButton
            v-if="status.configured && status.enabled"
            variant="secondary"
            size="sm"
            type="button"
            :disabled="saving || testing"
            data-testid="bark-test-btn"
            @click="sendTest"
          >
            {{ testing ? copy('发送中…', 'Sending…') : copy('发送测试推送', 'Send test push') }}
          </UiButton>
          <UiButton
            v-if="status.configured"
            variant="ghost"
            size="sm"
            type="button"
            :disabled="saving || testing"
            data-testid="bark-clear-btn"
            @click="clearKey"
          >
            {{ copy('清除配置', 'Clear key') }}
          </UiButton>
          <UiButton
            variant="primary"
            size="sm"
            type="button"
            :disabled="saving || testing"
            data-testid="bark-save-btn"
            @click="save"
          >
            {{ saving ? copy('保存中…', 'Saving…') : copy('保存 Bark 设置', 'Save Bark settings') }}
          </UiButton>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { barkAPI, type BarkSettingsStatus } from '@/api/bark'
import { UiButton, UiStatusDot } from '@/ui'
import { extractApiErrorMessage } from '@/utils/apiError'

const { locale } = useI18n()
const copy = (zh: string, en: string) => (locale.value.startsWith('zh') ? zh : en)

const status = ref<BarkSettingsStatus>({ configured: false, enabled: false })
const deviceKeyInput = ref('')
const enabledInput = ref(false)
const saving = ref(false)
const testing = ref(false)
const actionError = ref('')
const actionSuccess = ref('')

function normalizeBarkKey(raw: string): string {
  const trimmed = raw.trim()
  if (!trimmed) return ''
  // Allow users to paste a full Bark URL like https://api.day.app/<key>/...
  if (/^https?:\/\//i.test(trimmed)) {
    try {
      const parsed = new URL(trimmed)
      const segments = parsed.pathname.split('/').filter(Boolean)
      if (segments.length > 0) return segments[0]
    } catch {
      return trimmed
    }
  }
  return trimmed
}

async function loadStatus() {
  try {
    const res = await barkAPI.getSettings()
    status.value = {
      configured: Boolean(res?.configured),
      enabled: Boolean(res?.enabled),
    }
    enabledInput.value = status.value.enabled
  } catch {
    // Non-blocking initial load; keep card interactive without polluting account alert banners.
  }
}

async function save() {
  if (saving.value) return
  actionError.value = ''
  actionSuccess.value = ''
  const normalized = normalizeBarkKey(deviceKeyInput.value)
  if (enabledInput.value && !status.value.configured && !normalized) {
    actionError.value = copy('请先输入 Bark 设备 Key 后再启用推送。', 'Enter a Bark device key before enabling push notifications.')
    return
  }
  saving.value = true
  try {
    const payload: { device_key?: string; enabled: boolean } = {
      enabled: enabledInput.value,
    }
    if (normalized) {
      payload.device_key = normalized
    }
    await barkAPI.updateSettings(payload)
    deviceKeyInput.value = ''
    await loadStatus()
    actionSuccess.value = copy('Bark 推送设置已保存。', 'Bark notification settings saved.')
  } catch (err) {
    actionError.value = extractApiErrorMessage(err, copy('保存 Bark 设置失败，请重试。', 'Failed to save Bark settings.'))
  } finally {
    saving.value = false
  }
}

async function clearKey() {
  if (saving.value) return
  actionError.value = ''
  actionSuccess.value = ''
  saving.value = true
  try {
    await barkAPI.updateSettings({ device_key: '', enabled: false })
    deviceKeyInput.value = ''
    enabledInput.value = false
    await loadStatus()
    actionSuccess.value = copy('已清除 Bark 设备 Key 并关闭推送。', 'Bark device key cleared and notifications disabled.')
  } catch (err) {
    actionError.value = extractApiErrorMessage(err, copy('清除 Bark 配置失败。', 'Failed to clear Bark settings.'))
  } finally {
    saving.value = false
  }
}

async function sendTest() {
  if (testing.value) return
  actionError.value = ''
  actionSuccess.value = ''
  testing.value = true
  try {
    await barkAPI.testPush()
    actionSuccess.value = copy('测试推送已发送，请检查您的 Bark 设备。', 'Test push sent. Please check your Bark device.')
  } catch (err) {
    actionError.value = extractApiErrorMessage(err, copy('测试推送发送失败，请检查设备 Key。', 'Test push failed. Please check your device key.'))
  } finally {
    testing.value = false
  }
}

onMounted(() => {
  void loadStatus()
})
</script>
