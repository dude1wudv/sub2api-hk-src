<template>
  <div class="py-4" data-test="profile-key-verification-card">
    <div class="flex flex-wrap items-start justify-between gap-4">
      <div class="max-w-lg space-y-1">
        <strong class="block text-sm font-medium text-[var(--atelier-ink)]">
          {{ text('创建 API Key 时验证身份', 'Verify identity when creating API keys') }}
        </strong>
        <small class="block text-xs leading-relaxed text-[var(--atelier-ink-muted)]">
          {{ descriptionText }}
        </small>
      </div>

      <div class="flex items-center gap-2">
        <span
          v-if="loading"
          class="text-xs text-[var(--atelier-ink-muted)]"
        >
          {{ text('读取中…', 'Loading…') }}
        </span>
        <template v-else-if="factors">
          <button
            type="button"
            role="switch"
            :aria-checked="effectiveRequired"
            :disabled="!configurable || saving"
            data-test="key-create-verify-switch"
            class="relative inline-flex h-6 w-11 shrink-0 cursor-pointer items-center rounded-full border transition-colors disabled:cursor-not-allowed disabled:opacity-45"
            :class="effectiveRequired ? 'border-[var(--atelier-ink)] bg-[var(--atelier-ink)]' : 'border-[var(--atelier-border-strong)] bg-[var(--atelier-subtle)]'"
            @click="onToggleClick"
          >
            <span
              class="inline-block h-4 w-4 rounded-full bg-[var(--atelier-surface)] shadow-xs transition-transform"
              :class="effectiveRequired ? 'translate-x-5' : 'translate-x-1'"
            />
          </button>
        </template>
      </div>
    </div>

    <p v-if="statusNotice" class="mt-2.5 rounded-lg border border-[var(--atelier-ok)]/25 bg-[var(--atelier-ok-bg)] px-3 py-2 text-xs text-[var(--atelier-ok)]" role="status">
      {{ statusNotice }}
    </p>
    <p v-if="errorMsg" class="mt-2.5 rounded-lg border border-[var(--atelier-err)]/25 bg-[var(--atelier-err-bg)] px-3 py-2 text-xs text-[var(--atelier-err)]" role="alert">
      {{ errorMsg }}
    </p>

    <!-- Step-down verification panel when lowering protection strength (on -> auto/off or auto -> off) -->
    <div v-if="pendingMode" class="mt-3 space-y-3">
      <KeyFactorVerification
        ref="verifyRef"
        :factors="factors"
        :disabled="saving"
        :title="text('降低保护强度前需验证身份', 'Verify identity to lower protection')"
        :hint="text('关闭创建 API Key 时的身份验证属于降级操作，请先完成一次验证。', 'Disabling create-key verification reduces protection; verify your identity to continue.')"
        @change="verifyPayload = $event"
        @submit="confirmPendingMode"
      />
      <div class="flex justify-end gap-2">
        <UiButton variant="secondary" size="sm" :disabled="saving" @click="cancelPending">
          {{ text('取消', 'Cancel') }}
        </UiButton>
        <UiButton
          variant="primary"
          size="sm"
          :loading="saving"
          :disabled="saving || !verifyPayload"
          data-test="key-create-verify-confirm"
          @click="confirmPendingMode"
        >
          {{ text('确认更改', 'Confirm change') }}
        </UiButton>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { UiButton } from '@/ui'
import KeyFactorVerification from '@/components/keys/KeyFactorVerification.vue'
import { keysAPI } from '@/api/keys'
import { userFacingError } from '@/utils/userFacingError'
import type {
  ApiKeyCreateVerificationMode,
  ApiKeyVerificationFactors,
  ApiKeyVerificationPayload
} from '@/types'

const { locale } = useI18n()
const text = (zh: string, en: string) => (locale.value.startsWith('zh') ? zh : en)

const loading = ref(false)
const saving = ref(false)
const factors = ref<ApiKeyVerificationFactors | null>(null)
const pendingMode = ref<ApiKeyCreateVerificationMode | null>(null)
const verifyPayload = ref<ApiKeyVerificationPayload | null>(null)
const verifyRef = ref<InstanceType<typeof KeyFactorVerification> | null>(null)
const errorMsg = ref('')
const statusNotice = ref('')

const configurable = computed(() => Boolean(factors.value?.create_verification_configurable))
const effectiveRequired = computed(() => Boolean(factors.value?.create_verification_required))

const descriptionText = computed(() => {
  if (!factors.value) {
    return text('控制创建 API Key 前是否强制完成身份校验（密码 / 动态码 / Passkey）。', 'Control whether creating API keys requires identity verification (password / TOTP / Passkey).')
  }
  if (!configurable.value) {
    return text('当前账号尚未配置登录密码、动态码或 Passkey，暂无法启用创建密钥身份验证。', 'Configure a password, TOTP authenticator, or Passkey first to enable create-key verification.')
  }
  if (effectiveRequired.value) {
    return text('已开启：每次创建新 API Key 前都会要求验证身份，降低会话被盗后密钥泄漏风险。', 'Enabled: creating a new API key requires identity verification to protect against hijacked sessions.')
  }
  return text('未强制：当前可直接创建 API Key。建议开启以提升密钥创建安全性。', 'Optional: API keys can currently be created without re-verification. Enable for stronger protection.')
})

function modeRank(mode: ApiKeyCreateVerificationMode): number {
  if (mode === 'on') return 2
  if (mode === 'auto') return 1
  return 0
}

function nextModeForToggle(): ApiKeyCreateVerificationMode {
  if (!effectiveRequired.value) return 'on'
  // If default rule (auto) already does not require verification, reset to auto instead of persisting an explicit off.
  if (factors.value?.create_verification_default_required === false) return 'auto'
  return 'off'
}

async function loadFactors() {
  loading.value = true
  errorMsg.value = ''
  try {
    factors.value = await keysAPI.getVerificationFactors()
  } catch (err) {
    errorMsg.value = userFacingError(err, locale.value, text('无法读取验证配置。', 'Could not load verification preferences.'))
  } finally {
    loading.value = false
  }
}

async function onToggleClick() {
  if (!factors.value || !configurable.value || saving.value) return
  statusNotice.value = ''
  errorMsg.value = ''
  const targetMode = nextModeForToggle()
  const currentMode: ApiKeyCreateVerificationMode = factors.value.create_verification_mode ?? 'auto'
  if (modeRank(targetMode) < modeRank(currentMode)) {
    pendingMode.value = targetMode
    verifyPayload.value = null
    verifyRef.value?.reset()
    return
  }
  await applyMode(targetMode)
}

function cancelPending() {
  pendingMode.value = null
  verifyPayload.value = null
  errorMsg.value = ''
}

async function confirmPendingMode() {
  if (!pendingMode.value || !verifyPayload.value) return
  await applyMode(pendingMode.value, verifyPayload.value)
}

async function applyMode(mode: ApiKeyCreateVerificationMode, verification?: ApiKeyVerificationPayload) {
  saving.value = true
  errorMsg.value = ''
  try {
    factors.value = await keysAPI.setCreateVerificationMode(mode, verification)
    pendingMode.value = null
    verifyPayload.value = null
    statusNotice.value = factors.value.create_verification_required
      ? text('已开启创建 API Key 身份验证。', 'API key creation verification enabled.')
      : text('已关闭创建 API Key 强制身份验证。', 'API key creation verification turned off.')
  } catch (err) {
    errorMsg.value = userFacingError(err, locale.value, text('保存失败，请重试。', 'Failed to update setting. Please retry.'))
  } finally {
    saving.value = false
  }
}

onMounted(() => {
  void loadFactors()
})
</script>
