<script setup lang="ts">
import { isBranchSite } from '@/hk/branchSite'
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { redeemAPI } from '@/api/redeem'
import { useAuthStore } from '@/stores/auth'
import { useSubscriptionStore } from '@/stores/subscriptions'
import { UiButton } from '@/ui'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatPortalBalance, maskPortalRedeemCode } from '@/utils/portalPurchase'

defineProps<{ embedded?: boolean }>()
const emit = defineEmits<{ redeemed: [] }>()
const { locale } = useI18n()
const auth = useAuthStore()
const subscriptions = useSubscriptionStore()
const copy = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const code = ref('')
const codeVisible = ref(false)
const submitting = ref(false)
const refreshing = ref(false)
const error = ref('')
const completed = ref<{ type: string; value: number } | null>(null)
const refreshProblems = ref<('profile' | 'subscription')[]>([])
let disposed = false

const successDescription = computed(() => {
  if (completed.value?.type === 'balance') return copy(`已兑换 ${formatPortalBalance(completed.value.value, locale.value)} 账户余额。`, `${formatPortalBalance(completed.value.value, locale.value)} has been credited to your account.`)
  if (completed.value?.type === 'subscription') return copy('订阅兑换已完成。', 'Your subscription code has been redeemed.')
  if (completed.value?.type === 'concurrency') return copy('并发额度兑换已完成。', 'Your concurrency code has been redeemed.')
  return copy('兑换已完成。', 'Your code has been redeemed.')
})
const refreshWarning = computed(() => {
  const profile = refreshProblems.value.includes('profile')
  const subscription = refreshProblems.value.includes('subscription')
  if (profile && subscription) return copy('余额和订阅信息暂未刷新。兑换已经成功，无需再次提交兑换码。', 'Balance and subscription details could not be refreshed. Redemption succeeded; do not submit the code again.')
  if (subscription) return copy('订阅信息暂未刷新。兑换已经成功，无需再次提交兑换码。', 'Subscription details could not be refreshed. Redemption succeeded; do not submit the code again.')
  return copy('余额信息暂未刷新。兑换已经成功，无需再次提交兑换码。', 'Balance details could not be refreshed. Redemption succeeded; do not submit the code again.')
})

async function refreshAccount() {
  if (refreshing.value || !completed.value) return
  refreshing.value = true
  refreshProblems.value = []
  const updateSubscription = completed.value.type === 'subscription'
  const results = await Promise.allSettled([
    Promise.resolve().then(() => auth.refreshUser()),
    ...(updateSubscription ? [Promise.resolve().then(() => {
      subscriptions.invalidateCache()
      return subscriptions.fetchActiveSubscriptions(true)
    })] : [])
  ])
  if (!disposed) {
    if (results[0]?.status === 'rejected') refreshProblems.value.push('profile')
    if (updateSubscription && results[1]?.status === 'rejected') refreshProblems.value.push('subscription')
    refreshing.value = false
  }
}

async function submit() {
  if (submitting.value || refreshing.value) return
  const submitted = code.value.trim()
  if (!submitted) {
    error.value = copy('请输入兑换码。', 'Enter a redemption code.')
    return
  }
  submitting.value = true
  error.value = ''
  completed.value = null
  refreshProblems.value = []
  try {
    const result = await redeemAPI.redeem(submitted)
    // Keep only the fields needed for the acknowledgement; the API may include the raw code.
    completed.value = { type: result.type, value: result.value }
    code.value = ''
    codeVisible.value = false
    if (!disposed) emit('redeemed')
    await refreshAccount()
  } catch (cause) {
    if (!disposed) {
      const message = extractApiErrorMessage(cause, copy('兑换失败，请检查兑换码后重试。', 'Redemption failed. Check the code and try again.'))
      error.value = message.split(submitted).join(maskPortalRedeemCode(submitted))
    }
  } finally {
    if (!disposed) submitting.value = false
  }
}

onBeforeUnmount(() => { disposed = true; code.value = '' })
</script>

<template>
  <section
    class="min-w-0"
    :class="embedded ? 'bg-[var(--atelier-header-band)] p-4 sm:p-5' : 'atelier-surface p-4 sm:p-6'"
    aria-labelledby="portal-redeem-title"
  >
    <div v-if="embedded" class="atelier-section-kicker mb-1.5">{{ copy('步骤 2 · 站内兑换', 'Step 2 · Redeem') }}</div>
    <h2 id="portal-redeem-title" class="break-words font-semibold text-[var(--atelier-ink)]" :class="embedded ? 'text-lg' : 'text-base'">
      {{ copy('使用兑换码', 'Redeem your code') }}
    </h2>
    <p v-if="!isBranchSite" class="mt-3 text-sm leading-relaxed text-[var(--atelier-ink-secondary)]">
      {{ copy('购买后，将发卡网提供的兑换码粘贴到这里。', 'After purchase, paste the code provided by the card shop here.') }}
    </p>
    <form class="mt-5 space-y-4" :aria-busy="submitting || refreshing" @submit.prevent="submit">
      <div class="space-y-2">
        <label class="block text-sm font-medium text-[var(--atelier-ink)]" for="portal-redeem-code">
          {{ copy('兑换码', 'Redemption code') }}
        </label>
        <div class="grid grid-cols-[minmax(0,1fr)_auto] items-stretch gap-2">
          <input
            id="portal-redeem-code"
            v-model="code"
            class="atelier-input min-w-0 font-mono disabled:cursor-not-allowed disabled:opacity-60"
            :type="codeVisible ? 'text' : 'password'"
            autocomplete="off"
            autocapitalize="off"
            :spellcheck="false"
            :disabled="submitting || refreshing"
            :placeholder="copy('请输入或粘贴兑换码', 'Enter or paste your code')"
            :aria-invalid="Boolean(error)"
            :aria-describedby="error ? 'portal-redeem-error' : undefined"
          />
          <UiButton
            type="button"
            variant="secondary"
            class="min-h-11 min-w-[6rem] whitespace-nowrap"
            :aria-pressed="codeVisible"
            aria-controls="portal-redeem-code"
            :disabled="submitting || refreshing"
            @click="codeVisible = !codeVisible"
          >
            {{ codeVisible ? copy('隐藏兑换码', 'Hide code') : copy('显示兑换码', 'Show code') }}
          </UiButton>
        </div>
        <p v-if="error" id="portal-redeem-error" class="break-words text-sm text-[var(--atelier-err)]" role="alert">{{ error }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-3">
        <UiButton type="submit" class="min-h-11 sm:min-h-9" :loading="submitting" :disabled="refreshing || !code.trim()">
          {{ submitting ? copy('正在兑换…', 'Redeeming…') : copy('确认兑换', 'Redeem code') }}
        </UiButton>
        <span v-if="!code.trim() && !submitting && !refreshing" class="text-xs text-[var(--atelier-ink-muted)]">
          {{ copy('输入兑换码后即可提交兑换。', 'Enter a redemption code to enable submit.') }}
        </span>
      </div>
    </form>
    <div v-if="completed" class="mt-5 space-y-2 border-t border-[var(--atelier-border)] pt-4 text-sm text-[var(--atelier-ink)]" role="status" aria-live="polite">
      <strong class="block text-[var(--atelier-ok)]">{{ copy('兑换成功', 'Redemption successful') }}</strong>
      <p>{{ successDescription }}</p>
      <p v-if="refreshing" class="text-[var(--atelier-ink-secondary)]">{{ copy('正在更新账户信息…', 'Updating account details…') }}</p>
      <div v-else-if="refreshProblems.length" class="redeem-refresh-warning space-y-2 text-[var(--atelier-err)]">
        <p>{{ refreshWarning }}</p>
        <UiButton type="button" size="sm" variant="secondary" :disabled="refreshing" @click="refreshAccount">
          {{ copy('刷新账户信息', 'Refresh account details') }}
        </UiButton>
      </div>
      <RouterLink to="/orders" class="atelier-btn atelier-btn-ghost min-h-10 px-2.5 text-sm">
        {{ copy('查看兑换记录', 'View redemption history') }}
      </RouterLink>
    </div>
  </section>
</template>
