<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { UiButton, UiSelect, UiSwitch } from '@/ui'
import PortalDialog from '@/components/portal/PortalDialog.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import TeamVerificationFields from './TeamVerificationFields.vue'
import { useStepUp, isStepUpCancelled } from '@/composables/useStepUp'
import { teamsAPI } from '@/api/teams'
import { useTeamsStore } from '@/stores/teams'
import type { TeamDetail, TeamMember } from '@/types/teams'
import { extractTeamErrorMessage, formatTeamUsd } from '@/utils/teamFormat'

type TeamAction = 'leave' | 'transfer' | 'dissolve'

const props = defineProps<{ team: TeamDetail; keyCount?: number }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const router = useRouter()
const store = useTeamsStore()
const stepUp = useStepUp()
const isOwner = computed(() => props.team.my_role === 'owner')
const canEdit = computed(() => (isOwner.value || props.team.my_role === 'admin') && props.team.my_status === 'active' && props.team.status === 'active')
const form = reactive({ name: '', description: '', max_members: 20, max_api_keys: 50, daily: '' as number | '', monthly: '' as number | '', allow_member_key_creation: true })
const members = ref<TeamMember[]>([])
const action = ref<TeamAction>()
const target = ref<number | null>(null)
const password = ref('')
const totpCode = ref('')
const busy = ref(false)
const error = ref('')
const menuError = ref('')
const saved = ref(false)
const actions = computed<TeamAction[]>(() => {
  if (!isOwner.value) return ['leave']
  return canEdit.value ? ['transfer', 'dissolve'] : ['dissolve']
})

function usageLabel(period: 'daily' | 'monthly', used: number, limit?: number | null) {
  return t(`teams.billing.${period}LimitStatus`, {
    used: formatTeamUsd(used),
    limit: limit == null ? t('teams.common.unlimited') : formatTeamUsd(limit),
  })
}

const options = computed(() => members.value.filter(member => member.status === 'active' && member.role !== 'owner').map(member => ({ value: member.user_id, label: member.username || member.email || `#${member.user_id}` })))

watch(() => props.team, team => {
  Object.assign(form, {
    name: team.name, description: team.description, max_members: team.max_members, max_api_keys: team.max_api_keys,
    daily: team.daily_limit_usd ?? '', monthly: team.monthly_limit_usd ?? '', allow_member_key_creation: team.allow_member_key_creation,
  })
}, { immediate: true })

async function save() {
  if (!canEdit.value || busy.value || !form.name.trim()) return
  busy.value = true
  saved.value = false
  error.value = ''
  try {
    await teamsAPI.updateTeam(props.team.id, {
      name: form.name.trim(), description: form.description.trim(), max_members: form.max_members,
      max_api_keys: form.max_api_keys, daily_limit_usd: form.daily === '' ? undefined : form.daily,
      monthly_limit_usd: form.monthly === '' ? undefined : form.monthly,
      clear_daily_limit: form.daily === '', clear_monthly_limit: form.monthly === '',
      allow_member_key_creation: form.allow_member_key_creation,
    })
    saved.value = true
    emit('changed')
  } catch (err) {
    error.value = extractTeamErrorMessage(err, t('teams.settings.saveFailed'))
  } finally {
    busy.value = false
  }
}
async function loadMembers() {
  if (!canEdit.value || !isOwner.value) return
  menuError.value = ''
  members.value = []
  try { members.value = await teamsAPI.listMembers(props.team.id) }
  catch (err) { menuError.value = extractTeamErrorMessage(err, t('teams.members.loadFailed')) }
}
function open(next: TeamAction) {
  error.value = ''
  saved.value = false
  password.value = ''
  totpCode.value = ''
  target.value = null
  action.value = next
  if (next === 'transfer') void loadMembers()
}
function close() {
  action.value = undefined
  password.value = ''
  totpCode.value = ''
}
async function confirm() {
  const mode = action.value
  const targetId = target.value
  if (busy.value || !mode || !actions.value.includes(mode) || (mode === 'transfer' && !targetId)) return
  busy.value = true
  error.value = ''
  try {
    const verification = { password: password.value || undefined, totp_code: totpCode.value || undefined }
    if (mode === 'leave') await teamsAPI.leaveTeam(props.team.id)
    else if (mode === 'transfer' && targetId) await stepUp.run(() => teamsAPI.transferOwnership(props.team.id, { target_user_id: targetId, verification }))
    else await stepUp.run(() => teamsAPI.dissolveTeam(props.team.id, { verification }))
    close()
    if (mode === 'transfer') emit('changed')
    else {
      store.setActiveTeamId(null)
      await router.push('/teams')
    }
    if (mode === 'transfer') void store.fetchMyTeams(true).catch(() => {})
  } catch (err) {
    if (!isStepUpCancelled(err)) error.value = extractTeamErrorMessage(err, t(`teams.settings.${mode}Failed`))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="team-settings">
    <form v-if="canEdit" @submit.prevent="save" @input="saved = false">
      <section class="settings-row">
        <h2>{{ t('teams.settings.profileTitle') }}</h2>
        <div class="grid min-w-0 gap-4">
          <label>
            <span class="input-label">{{ t('teams.fields.name') }}</span>
            <input v-model="form.name" required maxlength="100" class="atelier-input" :placeholder="t('teams.createDialog.namePlaceholder')" />
          </label>
          <label>
            <span class="input-label">{{ t('teams.fields.description') }}</span>
            <textarea v-model="form.description" rows="3" class="atelier-input block resize-y" :placeholder="t('teams.createDialog.descriptionPlaceholder')" />
          </label>
        </div>
      </section>

      <section class="settings-row">
        <div>
          <h2>{{ t('admin.teams.detail.capacityLabel') }}</h2>
          <p>{{ t('teams.members.subtitle', { count: team.member_count, max: team.max_members }) }}</p>
          <p v-if="keyCount != null">{{ t('teams.overview.keysLabel') }} {{ keyCount }} / {{ team.max_api_keys }}</p>
        </div>
        <div class="grid min-w-0 gap-4">
          <div class="field-pair">
            <label>
              <span class="input-label">{{ t('teams.fields.maxMembers') }}</span>
              <input v-model.number="form.max_members" name="max_members" type="number" required min="1" max="10000" class="atelier-input" />
            </label>
            <label>
              <span class="input-label">{{ t('teams.fields.maxApiKeys') }}</span>
              <input v-model.number="form.max_api_keys" name="max_api_keys" type="number" required min="1" max="10000" class="atelier-input" />
            </label>
          </div>
          <div>
            <UiSwitch v-model="form.allow_member_key_creation" :label="t('teams.fields.allowMemberKeyCreation')" @change="saved = false" />
            <p>{{ t('teams.createDialog.allowMemberKeyHint') }}</p>
          </div>
        </div>
      </section>

      <section class="settings-row">
        <div>
          <h2>{{ t('admin.teams.detail.spendLabel') }}</h2>
          <p id="team-limit-hint">{{ t('admin.settings.payment.noLimit') }}</p>
        </div>
        <div class="grid min-w-0 gap-4">
          <div class="field-pair">
            <label>
              <span class="input-label">{{ t('teams.fields.dailyLimitUsd') }}</span>
              <input v-model.number="form.daily" name="daily_limit_usd" type="number" min="0" step="0.00000001" aria-describedby="team-limit-hint" :placeholder="t('teams.common.unlimited')" class="atelier-input" />
              <span v-if="team.daily_usage_usd != null" class="usage">{{ usageLabel('daily', team.daily_usage_usd, team.daily_limit_usd) }}</span>
            </label>
            <label>
              <span class="input-label">{{ t('teams.fields.monthlyLimitUsd') }}</span>
              <input v-model.number="form.monthly" name="monthly_limit_usd" type="number" min="0" step="0.00000001" aria-describedby="team-limit-hint" :placeholder="t('teams.common.unlimited')" class="atelier-input" />
              <span v-if="team.monthly_usage_usd != null" class="usage">{{ usageLabel('monthly', team.monthly_usage_usd, team.monthly_limit_usd) }}</span>
            </label>
          </div>
          <div class="desk-toolbar justify-end">
            <span v-if="error && !action" role="alert" class="text-[var(--atelier-err)]">{{ error }}</span>
            <span v-else-if="saved" role="status">{{ t('teams.settings.saved') }}</span>
            <UiButton type="submit" :loading="busy && !action" :disabled="busy || !form.name.trim()">{{ t('common.save') }}</UiButton>
          </div>
        </div>
      </section>
    </form>

    <section class="settings-row" :class="{ 'mt-6 border-t border-[var(--atelier-border)] pt-6': canEdit }">
      <h2>{{ t('teams.settings.dangerTitle') }}</h2>
      <div class="grid gap-6">
        <div v-for="mode in actions" :key="mode" class="flex flex-wrap items-center justify-between gap-3">
          <div class="min-w-0 flex-1 basis-60">
            <h3 class="font-medium">{{ t(`teams.settings.${mode}Title`) }}</h3>
            <p>{{ t(`teams.settings.${mode}Description`) }}</p>
          </div>
          <UiButton variant="secondary" :class="{ 'destructive': mode !== 'transfer' }" :disabled="busy" @click="open(mode)">
            {{ t(`teams.settings.${mode}Action`) }}
          </UiButton>
        </div>
      </div>
    </section>
    <PortalDialog :open="!!action && !stepUp.visible.value" :title="action ? t(`teams.settings.${action}Title`) : ''" @close="!busy && close()">
      <form v-if="action" class="space-y-3" @submit.prevent="confirm">
        <p class="text-sm">{{ t(action === 'leave' ? 'teams.settings.leaveConfirmMessage' : `teams.settings.${action}Description`) }}</p>
        <div v-if="action === 'transfer'" class="min-w-0">
          <label for="team-new-owner" class="input-label">{{ t('teams.settings.targetOwnerLabel') }}</label>
          <UiSelect id="team-new-owner" :model-value="target" :options="options" @update:model-value="target = typeof $event === 'number' ? $event : null" />
          <p v-if="menuError" role="alert" class="text-sm text-[var(--atelier-err)] [overflow-wrap:anywhere]">{{ menuError }}</p>
        </div>
        <TeamVerificationFields v-if="action !== 'leave'" v-model:password="password" v-model:totp-code="totpCode" :disabled="busy" @step-up="stepUp.prompt" />
        <p v-if="error" role="alert" class="text-sm text-[var(--atelier-err)] [overflow-wrap:anywhere]">{{ error }}</p>
        <div class="flex justify-end">
          <UiButton type="submit" :variant="action === 'transfer' ? 'primary' : 'danger'" :loading="busy" :disabled="action === 'transfer' && !target">{{ t(`teams.settings.${action}Action`) }}</UiButton>
        </div>
      </form>
    </PortalDialog>
    <TotpStepUpDialog :controller="stepUp" />
  </div>
</template>

<style scoped>
.team-settings {
  max-width: 58rem;
  font-size: 14px;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}
.settings-row {
  display: grid;
  gap: 16px;
  padding-bottom: 24px;
}
.settings-row + .settings-row {
  border-top: 1px solid var(--atelier-border);
  padding-top: 24px;
}
.settings-row h2 {
  font-size: 16px;
  font-weight: 600;
}
.settings-row p,
.usage {
  display: block;
  margin-top: 8px;
  color: var(--atelier-ink-muted);
  font-size: 13px;
  line-height: 1.5;
}
.field-pair {
  display: grid;
  gap: 16px;
}
.settings-row label {
  min-width: 0;
}
.settings-row .input-label {
  margin-bottom: 8px;
  color: var(--atelier-ink);
}
.settings-row input {
  height: 36px;
  font-variant-numeric: tabular-nums;
}
.settings-row .destructive {
  color: var(--atelier-err);
}
@media (min-width: 640px) {
  .field-pair {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media (min-width: 1024px) {
  .settings-row {
    grid-template-columns: minmax(12rem, 1fr) minmax(0, 2fr);
    gap: 24px;
  }
}
</style>
