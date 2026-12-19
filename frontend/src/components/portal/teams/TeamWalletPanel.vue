<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { UiButton } from '@/ui'
import PortalDialog from '@/components/portal/PortalDialog.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import TeamLedger from './TeamLedger.vue'
import TeamVerificationFields from './TeamVerificationFields.vue'
import { useStepUp, isStepUpCancelled } from '@/composables/useStepUp'
import { teamsAPI } from '@/api/teams'
import { adminTeamsAPI } from '@/api/admin/teams'
import type { TeamDetail, TeamWalletLedgerEntry } from '@/types/teams'
import { extractTeamErrorMessage, formatTeamUsd } from '@/utils/teamFormat'

const props = defineProps<{ team: TeamDetail; admin?: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const stepUp = useStepUp()
const ledger = ref<TeamWalletLedgerEntry[]>([])
const total = ref(0)
const page = ref(1)
const loading = ref(false)
const busy = ref(false)
const error = ref('')
const actionError = ref('')
const action = ref<'deposit' | 'withdraw'>()
const amount = ref<number | ''>('')
const note = ref('')
const password = ref('')
const totpCode = ref('')
const refId = ref('')
const attemptedPayload = ref('')

async function load(nextPage = 1) {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    const getLedger = props.admin ? adminTeamsAPI.listLedger : teamsAPI.listWalletLedger
    const data = await getLedger(props.team.id, { page: nextPage, page_size: 20 })
    ledger.value = data.items ?? []
    total.value = data.total
    page.value = nextPage
  } catch (err) {
    error.value = extractTeamErrorMessage(err, t('teams.billing.loadLedgerFailed'))
  } finally {
    loading.value = false
  }
}
function open(mode: 'deposit' | 'withdraw') {
  action.value = mode
  amount.value = ''
  note.value = ''
  password.value = ''
  totpCode.value = ''
  attemptedPayload.value = ''
  actionError.value = ''
}
function close() {
  action.value = undefined
  password.value = ''
  totpCode.value = ''
}
async function transfer() {
  if (busy.value || !action.value || typeof amount.value !== 'number' || !Number.isFinite(amount.value) || amount.value <= 0) return
  const mode = action.value
  const attempt = JSON.stringify([mode, amount.value, note.value.trim()])
  if (attempt !== attemptedPayload.value) {
    refId.value = crypto.randomUUID()
    attemptedPayload.value = attempt
  }
  const teamId = props.team.id
  const submit = mode === 'deposit' ? teamsAPI.depositToTeam : teamsAPI.withdrawFromTeam
  const payload = {
    amount: amount.value,
    ref_id: refId.value,
    note: note.value.trim(),
    verification: { password: password.value || undefined, totp_code: totpCode.value || undefined },
  }
  busy.value = true
  actionError.value = ''
  try {
    await stepUp.run(() => submit(teamId, payload))
    close()
    emit('changed')
    await load()
  } catch (err) {
    if (!isStepUpCancelled(err)) actionError.value = extractTeamErrorMessage(err, t(`teams.billing.${mode}Failed`))
  } finally {
    busy.value = false
  }
}
onMounted(() => load())
</script>

<template>
  <section class="min-w-0 space-y-4">
    <div v-if="!admin" class="flex flex-wrap items-center justify-between gap-4">
      <dl class="grid min-w-0 flex-1 basis-64 gap-x-4 gap-y-3 text-sm [overflow-wrap:anywhere] sm:grid-cols-2">
        <div><dt class="text-xs font-medium text-[var(--atelier-ink-muted)]">{{ t('teams.billing.availableBalance') }}</dt><dd class="mt-2 font-medium tabular-nums">{{ formatTeamUsd(team.balance) }}</dd></div>
        <div><dt class="text-xs font-medium text-[var(--atelier-ink-muted)]">{{ t('teams.billing.frozenBalance') }}</dt><dd class="mt-2 font-medium tabular-nums">{{ formatTeamUsd(team.frozen_balance) }}</dd></div>
      </dl>
      <div v-if="team.status === 'active' && team.my_status === 'active'" class="ml-auto flex flex-wrap justify-end gap-2">
        <UiButton @click="open('deposit')">{{ t('teams.billing.depositAction') }}</UiButton>
        <UiButton v-if="team.my_role === 'owner'" variant="secondary" @click="open('withdraw')">{{ t('teams.billing.withdrawAction') }}</UiButton>
      </div>
    </div>
    <p v-if="loading" role="status">{{ t('common.loading') }}</p>
    <div v-if="error" class="flex flex-wrap items-center gap-2 text-sm text-[var(--atelier-err)]">
      <p role="alert" class="min-w-0 [overflow-wrap:anywhere]">{{ error }}</p>
      <UiButton variant="ghost" @click="load()">{{ t('common.tryAgain') }}</UiButton>
    </div>
    <TeamLedger v-if="!error && (!loading || ledger.length)" :items="ledger" :total="total" :page="page" @page="load" />
    <PortalDialog v-if="!admin" :open="!!action && !stepUp.visible.value" :title="t(action === 'withdraw' ? 'teams.billing.withdrawTitle' : 'teams.billing.depositTitle')" @close="!busy && close()">
      <form v-if="action" class="space-y-3" @submit.prevent="transfer">
        <p class="text-sm">{{ t(`teams.billing.${action}Description`) }}</p>
        <label class="block min-w-0">
          <span class="input-label">{{ t('teams.billing.amountLabel') }}</span>
          <input v-model.number="amount" :disabled="busy" required type="number" min="0.00000001" max="1000000000" step="0.00000001" class="atelier-input block" />
        </label>
        <label class="block min-w-0">
          <span class="input-label">{{ t('teams.billing.noteLabel') }}</span>
          <input v-model="note" :disabled="busy" class="atelier-input block" maxlength="500" />
        </label>
        <TeamVerificationFields v-model:password="password" v-model:totp-code="totpCode" :disabled="busy" @step-up="stepUp.prompt" />
        <p v-if="actionError" role="alert" class="text-sm text-[var(--atelier-err)] [overflow-wrap:anywhere]">{{ actionError }}</p>
        <div class="flex justify-end">
          <UiButton type="submit" :loading="busy">{{ t(`teams.billing.${action}Submit`) }}</UiButton>
        </div>
      </form>
    </PortalDialog>
    <TotpStepUpDialog v-if="!admin" :controller="stepUp" :password-fallback="() => actionError = t('auth.passwordRequired')" />
  </section>
</template>
