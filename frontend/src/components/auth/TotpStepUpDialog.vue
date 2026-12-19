<template>
  <div v-if="controller.visible.value" class="fixed inset-0 z-[60] overflow-y-auto">
    <div class="flex min-h-full items-center justify-center p-4">
      <div class="fixed inset-0 bg-black/50 transition-opacity" @click="handleCancel"></div>

      <div class="relative w-full max-w-md transform rounded-xl bg-white p-6 shadow-xl transition-all dark:bg-dark-800">
        <div class="mb-5 text-center">
          <div class="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-primary-100 dark:bg-primary-900/30">
            <svg class="h-6 w-6 text-primary-600 dark:text-primary-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="1.5">
              <path stroke-linecap="round" stroke-linejoin="round" d="M16.5 10.5V6.75a4.5 4.5 0 10-9 0v3.75m-.75 11.25h10.5a2.25 2.25 0 002.25-2.25v-6.75a2.25 2.25 0 00-2.25-2.25H6.75a2.25 2.25 0 00-2.25 2.25v6.75a2.25 2.25 0 002.25 2.25z" />
            </svg>
          </div>
          <h3 class="mt-4 text-xl font-semibold text-gray-900 dark:text-white">
            {{ t('stepUp.title') }}
          </h3>
          <p class="mt-2 text-sm text-gray-500 dark:text-gray-400">
            {{ activeMethod === 'passkey' ? t('stepUp.passkeyHint') : t('stepUp.hint') }}
          </p>
        </div>

        <div
          v-if="hasTotp && hasPasskey"
          class="mb-5 grid grid-cols-2 gap-1 rounded-lg bg-gray-100 p-1 dark:bg-dark-700"
          role="tablist"
        >
          <button
            type="button"
            role="tab"
            :aria-selected="activeMethod === 'totp'"
            class="rounded-md px-3 py-1.5 text-sm font-medium transition-colors"
            :class="
              activeMethod === 'totp'
                ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-600 dark:text-white'
                : 'text-gray-600 hover:text-gray-900 dark:text-gray-300 dark:hover:text-white'
            "
            :disabled="verifying"
            @click="switchMethod('totp')"
          >
            {{ t('stepUp.methodTotp') }}
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="activeMethod === 'passkey'"
            class="rounded-md px-3 py-1.5 text-sm font-medium transition-colors"
            :class="
              activeMethod === 'passkey'
                ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-600 dark:text-white'
                : 'text-gray-600 hover:text-gray-900 dark:text-gray-300 dark:hover:text-white'
            "
            :disabled="verifying"
            @click="switchMethod('passkey')"
          >
            {{ t('stepUp.methodPasskey') }}
          </button>
        </div>

        <div v-if="activeMethod === 'passkey'" class="mb-6">
          <button
            type="button"
            class="btn btn-primary w-full"
            :disabled="verifying"
            @click="submitPasskey"
          >
            <span v-if="verifying" class="inline-flex items-center justify-center gap-2">
              <span class="animate-spin rounded-full h-4 w-4 border-b-2 border-white"></span>
              {{ t('common.verifying') }}
            </span>
            <span v-else>{{ t('stepUp.verifyWithPasskey') }}</span>
          </button>
        </div>

        <div v-else class="mb-6">
          <input
            ref="hiddenOtpInputRef"
            type="text"
            inputmode="numeric"
            autocomplete="one-time-code"
            maxlength="6"
            class="pointer-events-none absolute left-0 top-0 h-px w-px opacity-0"
            aria-hidden="true"
            tabindex="-1"
            @input="handleHiddenOtpInput"
          />
          <div class="flex justify-center gap-2">
            <input
              v-for="(_, index) in 6"
              :key="index"
              :ref="(el) => setInputRef(el, index)"
              type="text"
              maxlength="1"
              inputmode="numeric"
              pattern="[0-9]"
              autocomplete="off"
              class="h-12 w-10 rounded-lg border border-gray-300 text-center text-lg font-semibold focus:border-primary-500 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-700"
              :disabled="verifying"
              @input="handleCodeInput($event, index)"
              @keydown="handleKeydown($event, index)"
              @paste="handlePaste"
            />
          </div>
          <div v-if="verifying" class="mt-3 flex items-center justify-center gap-2 text-sm text-gray-500">
            <div class="animate-spin rounded-full h-4 w-4 border-b-2 border-primary-500"></div>
            {{ t('common.verifying') }}
          </div>
        </div>

        <button
          type="button"
          class="btn btn-secondary w-full"
          :disabled="verifying"
          @click="handleCancel"
        >
          {{ t('common.cancel') }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, watch, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores'
import { passkeyAPI, totpAPI } from '@/api'
import { userFacingError } from '@/utils/userFacingError'
import type { StepUpController } from '@/composables/useStepUp'

const props = defineProps<{
  controller: StepUpController
  passwordFallback?: () => void
}>()

const { t, locale } = useI18n()
const appStore = useAppStore()

const verifying = ref(false)
const activeMethod = ref<'totp' | 'passkey'>('totp')
const hasTotp = ref(true)
const hasPasskey = ref(false)
const code = ref<string[]>(['', '', '', '', '', ''])
const inputRefs = ref<(HTMLInputElement | null)[]>([])
const hiddenOtpInputRef = ref<HTMLInputElement | null>(null)

async function loadAvailableMethods() {
  hasTotp.value = true
  hasPasskey.value = false
  activeMethod.value = 'totp'
  try {
    const res = await passkeyAPI.getStepUpMethods()
    if (!props.controller.visible.value) return
    const passkeyReady = Boolean(res.passkey_enabled && passkeyAPI.isSupported())
    hasTotp.value = Boolean(res.totp_enabled)
    hasPasskey.value = passkeyReady
    if (!hasTotp.value && !hasPasskey.value && props.passwordFallback) {
      props.controller.onCancel()
      props.passwordFallback()
      return
    }
    if (!hasTotp.value && hasPasskey.value) {
      activeMethod.value = 'passkey'
    } else {
      activeMethod.value = 'totp'
    }
  } catch {
    // Fallback cleanly to TOTP if method discovery fails.
    hasTotp.value = true
    hasPasskey.value = false
    activeMethod.value = 'totp'
  }
  if (activeMethod.value === 'totp') {
    nextTick(() => inputRefs.value[0]?.focus())
  }
}

function switchMethod(method: 'totp' | 'passkey') {
  if (verifying.value) return
  activeMethod.value = method
  if (method === 'totp') {
    resetInputs()
    nextTick(() => inputRefs.value[0]?.focus())
  }
}

// Discover available factors and focus input whenever the dialog opens.
watch(
  () => props.controller.visible.value,
  (open) => {
    if (open) {
      resetInputs()
      void loadAvailableMethods()
    }
  }
)

// Auto-submit once 6 digits are entered.
watch(
  () => code.value.join(''),
  (newCode) => {
    if (activeMethod.value === 'totp' && newCode.length === 6 && !verifying.value) {
      submit(newCode)
    }
  }
)

async function submit(otp: string) {
  verifying.value = true
  try {
    await totpAPI.stepUp(otp)
    verifying.value = false
    resetInputs()
    props.controller.onVerified()
  } catch (err: any) {
    verifying.value = false
    appStore.showError(userFacingError(err, locale?.value || 'en', t('stepUp.verifyFailed')))
    resetInputs()
    nextTick(() => inputRefs.value[0]?.focus())
  }
}

async function submitPasskey() {
  if (verifying.value) return
  verifying.value = true
  try {
    await passkeyAPI.stepUp()
    verifying.value = false
    props.controller.onVerified()
  } catch (err: any) {
    verifying.value = false
    appStore.showError(userFacingError(err, locale?.value || 'en', t('stepUp.verifyFailed')))
  }
}

function resetInputs() {
  code.value = ['', '', '', '', '', '']
  inputRefs.value.forEach((input) => {
    if (input) input.value = ''
  })
  if (hiddenOtpInputRef.value) hiddenOtpInputRef.value.value = ''
}

function handleCancel() {
  if (verifying.value) return
  props.controller.onCancel()
}

const setInputRef = (el: any, index: number) => {
  inputRefs.value[index] = el as HTMLInputElement | null
}

const handleCodeInput = (event: Event, index: number) => {
  const input = event.target as HTMLInputElement
  const value = input.value.replace(/[^0-9]/g, '')
  code.value[index] = value
  if (value && index < 5) {
    nextTick(() => inputRefs.value[index + 1]?.focus())
  }
}

const handleHiddenOtpInput = (event: Event) => {
  const input = event.target as HTMLInputElement
  const digits = input.value.replace(/[^0-9]/g, '').slice(0, 6).split('')
  for (let i = 0; i < 6; i++) {
    code.value[i] = digits[i] || ''
    if (inputRefs.value[i]) inputRefs.value[i]!.value = digits[i] || ''
  }
}

const handleKeydown = (event: KeyboardEvent, index: number) => {
  if (event.key === 'Backspace') {
    const input = event.target as HTMLInputElement
    if (!input.value && index > 0) {
      event.preventDefault()
      inputRefs.value[index - 1]?.focus()
    }
  }
}

const handlePaste = (event: ClipboardEvent) => {
  event.preventDefault()
  const pastedData = event.clipboardData?.getData('text') || ''
  const digits = pastedData.replace(/[^0-9]/g, '').slice(0, 6).split('')
  for (let i = 0; i < 6; i++) {
    code.value[i] = digits[i] || ''
    if (inputRefs.value[i]) inputRefs.value[i]!.value = digits[i] || ''
  }
  const focusIndex = Math.min(digits.length, 5)
  nextTick(() => inputRefs.value[focusIndex]?.focus())
}
</script>
