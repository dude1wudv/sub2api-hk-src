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
  const payload = { amount: amount.value, ref_id: refId.value, note: note.value.trim() }
  busy.value = true
  actionError.value = ''
  try {
    if (mode === 'deposit') await teamsAPI.depositToTeam(props.team.id, payload)
    else {
      const verification = { password: password.value || undefined, totp_code: totpCode.value || undefined }
      await stepUp.run(() => teamsAPI.withdrawFromTeam(props.team.id, { ...payload, verification }))
    }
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
  <section class="space-y-4">
    <div v-if="!admin" class="atelier-surface flex flex-wrap items-center justify-between gap-4 p-4">
      <dl class="flex flex-wrap gap-5 text-sm">
        <div><dt>{{ t('teams.billing.availableBalance') }}</dt><dd class="text-lg font-semibold tabular-nums">{{ formatTeamUsd(team.balance) }}</dd></div>
        <div><dt>{{ t('teams.billing.frozenBalance') }}</dt><dd class="text-lg font-semibold tabular-nums">{{ formatTeamUsd(team.frozen_balance) }}</dd></div>
      </dl>
      <div v-if="team.status === 'active' && team.my_status === 'active'" class="flex flex-wrap gap-2">
        <UiButton @click="open('deposit')">{{ t('teams.billing.depositAction') }}</UiButton>
        <UiButton v-if="team.my_role === 'owner'" variant="secondary" @click="open('withdraw')">{{ t('teams.billing.withdrawAction') }}</UiButton>
      </div>
    </div>
    <p v-if="loading" role="status">{{ t('common.loading') }}</p>
    <p v-if="error" role="alert" class="text-[var(--atelier-err)]">{{ error }} <UiButton variant="ghost" @click="load()">{{ t('common.tryAgain') }}</UiButton></p>
    <TeamLedger v-if="!error && (!loading || ledger.length)" :items="ledger" :total="total" :page="page" @page="load" />
    <PortalDialog v-if="!admin" :open="!!action && !stepUp.visible.value" :title="t(action === 'withdraw' ? 'teams.billing.withdrawTitle' : 'teams.billing.depositTitle')" @close="!busy && close()">
      <form v-if="action" class="space-y-3" @submit.prevent="transfer">
        <p class="text-sm">{{ t(`teams.billing.${action}Description`) }}</p>
        <label class="block text-sm">{{ t('teams.billing.amountLabel') }}<input v-model.number="amount" required type="number" min="0.00000001" max="1000000000" step="0.00000001" class="atelier-input block w-full" /></label>
        <label class="block text-sm">{{ t('teams.billing.noteLabel') }}<input v-model="note" class="atelier-input block w-full" maxlength="500" /></label>
        <TeamVerificationFields v-if="action === 'withdraw'" v-model:password="password" v-model:totp-code="totpCode" :disabled="busy" @step-up="stepUp.prompt" />
        <p v-if="actionError" role="alert" class="text-[var(--atelier-err)]">{{ actionError }}</p>
        <UiButton type="submit" :loading="busy">{{ t(`teams.billing.${action}Submit`) }}</UiButton>
      </form>
    </PortalDialog>
    <TotpStepUpDialog v-if="!admin" :controller="stepUp" />
  </section>
</template>
