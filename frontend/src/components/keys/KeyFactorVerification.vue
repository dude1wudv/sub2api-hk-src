<template>
  <div class="space-y-3 rounded-xl border border-[var(--atelier-border)] bg-[var(--atelier-subtle)] p-3.5" data-test="key-factor-verification">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span class="text-xs font-semibold text-[var(--atelier-ink)]">
        {{ title || text('身份验证', 'Identity verification') }}
      </span>
      <div v-if="methods.length > 1" class="inline-flex rounded-lg border border-[var(--atelier-border)] bg-[var(--atelier-surface)] p-0.5" role="tablist">
        <button
          v-for="m in methods"
          :key="m"
          type="button"
          role="tab"
          :aria-selected="selectedMethod === m"
          class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
          :class="selectedMethod === m ? 'bg-[var(--atelier-ink)] text-[var(--atelier-ink-inverse)]' : 'text-[var(--atelier-ink-secondary)] hover:text-[var(--atelier-ink)]'"
          :disabled="disabled || passkeyBusy"
          @click="selectMethod(m)"
        >
          {{ methodLabel(m) }}
        </button>
      </div>
    </div>

    <p v-if="hint" class="text-xs leading-relaxed text-[var(--atelier-ink-secondary)]">
      {{ hint }}
    </p>

    <div v-if="!methods.length" class="text-xs text-[var(--atelier-ink-muted)]">
      {{ text('当前账号没有可用的验证方式。', 'No verification factor is available on this account.') }}
    </div>

    <div v-else-if="selectedMethod === 'password'" class="space-y-1.5">
      <label class="block space-y-1">
        <span class="text-xs font-medium text-[var(--atelier-ink-secondary)]">
          {{ text('登录密码', 'Login password') }}
        </span>
        <input
          v-model="password"
          type="password"
          autocomplete="current-password"
          class="atelier-input bg-[var(--atelier-surface)] text-xs"
          :placeholder="text('输入当前账号登录密码', 'Enter your account password')"
          :disabled="disabled"
          data-test="verify-password-input"
          @keyup.enter="emitSubmit"
        />
      </label>
    </div>

    <div v-else-if="selectedMethod === 'totp'" class="space-y-1.5">
      <label class="block space-y-1">
        <span class="text-xs font-medium text-[var(--atelier-ink-secondary)]">
          {{ text('6 位动态验证码（TOTP）', '6-digit authenticator code (TOTP)') }}
        </span>
        <input
          v-model="totpCode"
          type="text"
          inputmode="numeric"
          autocomplete="one-time-code"
          maxlength="6"
          class="atelier-input bg-[var(--atelier-surface)] font-mono text-xs tracking-widest"
          :placeholder="text('输入 6 位数字验证码', 'Enter 6-digit code')"
          :disabled="disabled"
          data-test="verify-totp-input"
          @keyup.enter="emitSubmit"
        />
      </label>
    </div>

    <div v-else-if="selectedMethod === 'passkey'" class="space-y-2">
      <div v-if="passkeyToken" class="flex items-center justify-between gap-2 rounded-lg border border-[var(--atelier-ok)]/30 bg-[var(--atelier-ok-bg)] px-3 py-2 text-xs text-[var(--atelier-ok)]">
        <span>{{ text('Passkey 验证已通过（5 分钟内有效）', 'Passkey verified (valid for 5 minutes)') }}</span>
        <button
          type="button"
          class="underline underline-offset-2"
          :disabled="disabled || passkeyBusy"
          @click="clearPasskey"
        >
          {{ text('重新验证', 'Retry') }}
        </button>
      </div>
      <div v-else class="flex flex-wrap items-center gap-2">
        <UiButton
          type="button"
          variant="secondary"
          size="sm"
          :loading="passkeyBusy"
          :disabled="disabled || passkeyBusy"
          data-test="verify-passkey-btn"
          @click="runPasskey"
        >
          {{ passkeyBusy ? text('等待 Passkey 响应…', 'Waiting for Passkey…') : text('使用 Passkey 验证', 'Verify with Passkey') }}
        </UiButton>
        <span class="text-[11px] text-[var(--atelier-ink-muted)]">
          {{ text('将调用浏览器安全密钥或生物识别完成确认。', 'Use your browser passkey or biometric authenticator.') }}
        </span>
      </div>
    </div>

    <p v-if="localError" role="alert" class="text-xs text-[var(--atelier-err)]">
      {{ localError }}
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { UiButton } from '@/ui'
import { keysAPI } from '@/api/keys'
import { passkeyAPI, requestOptionsFromJSON, serializeAssertionCredential } from '@/api/passkey'
import { userFacingError } from '@/utils/userFacingError'
import type {
  ApiKeyVerificationFactors,
  ApiKeyVerificationMethod,
  ApiKeyVerificationPayload
} from '@/types'

const props = withDefaults(
  defineProps<{
    factors: ApiKeyVerificationFactors | null
    lockedMethod?: ApiKeyVerificationMethod | ''
    title?: string
    hint?: string
    disabled?: boolean
  }>(),
  {
    lockedMethod: '',
    title: '',
    hint: '',
    disabled: false
  }
)

const emit = defineEmits<{
  change: [payload: ApiKeyVerificationPayload | null]
  submit: [payload: ApiKeyVerificationPayload]
}>()

const { locale } = useI18n()
const text = (zh: string, en: string) => (locale.value.startsWith('zh') ? zh : en)

const methods = computed<ApiKeyVerificationMethod[]>(() => {
  const available = props.factors?.available_methods ?? []
  if (props.lockedMethod) {
    return available.includes(props.lockedMethod) ? [props.lockedMethod] : []
  }
  return available
})

const selectedMethod = ref<ApiKeyVerificationMethod>('password')
const password = ref('')
const totpCode = ref('')
const passkeyToken = ref('')
const passkeyBusy = ref(false)
const localError = ref('')

watch(
  [methods, () => props.factors?.preferred],
  ([avail, preferred]) => {
    if (!avail.length) return
    if (!avail.includes(selectedMethod.value)) {
      selectedMethod.value = preferred && avail.includes(preferred) ? preferred : avail[0]
    }
  },
  { immediate: true }
)

const currentPayload = computed<ApiKeyVerificationPayload | null>(() => {
  if (!methods.value.includes(selectedMethod.value)) return null
  if (selectedMethod.value === 'password') {
    if (!password.value) return null
    return { method: 'password', password: password.value }
  }
  if (selectedMethod.value === 'totp') {
    const clean = totpCode.value.replace(/\s+/g, '')
    if (!/^\d{6}$/.test(clean)) return null
    return { method: 'totp', totp_code: clean }
  }
  if (selectedMethod.value === 'passkey') {
    if (!passkeyToken.value) return null
    return { method: 'passkey', passkey_session_token: passkeyToken.value }
  }
  return null
})

watch(
  currentPayload,
  (val) => {
    emit('change', val)
  },
  { immediate: true }
)

function methodLabel(method: ApiKeyVerificationMethod): string {
  switch (method) {
    case 'passkey':
      return 'Passkey'
    case 'totp':
      return text('动态码', 'TOTP')
    default:
      return text('登录密码', 'Password')
  }
}

function selectMethod(method: ApiKeyVerificationMethod) {
  selectedMethod.value = method
  localError.value = ''
}

function clearPasskey() {
  passkeyToken.value = ''
  localError.value = ''
}

async function runPasskey() {
  if (passkeyBusy.value) return
  if (!passkeyAPI.isSupported()) {
    localError.value = text('当前浏览器不支持 Passkey。', 'Passkeys are not supported in this browser.')
    return
  }
  passkeyBusy.value = true
  localError.value = ''
  try {
    const begin = await keysAPI.beginKeyPasskeyVerification()
    const credential = await navigator.credentials.get({
      publicKey: requestOptionsFromJSON(begin.options.publicKey)
    })
    if (!(credential instanceof window.PublicKeyCredential)) {
      throw new Error(text('已取消 Passkey 验证。', 'Passkey verification was cancelled.'))
    }
    const ticket = await keysAPI.finishKeyPasskeyVerification(
      begin.session_token,
      serializeAssertionCredential(credential)
    )
    passkeyToken.value = ticket.passkey_session_token
  } catch (err) {
    localError.value = userFacingError(err, locale.value, text('Passkey 验证失败，请重试。', 'Passkey verification failed. Please retry.'))
  } finally {
    passkeyBusy.value = false
  }
}

function emitSubmit() {
  if (currentPayload.value) {
    emit('submit', currentPayload.value)
  }
}

function reset() {
  password.value = ''
  totpCode.value = ''
  passkeyToken.value = ''
  localError.value = ''
}

defineExpose({
  payload: currentPayload,
  selectedMethod,
  reset
})
</script>
