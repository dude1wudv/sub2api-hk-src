<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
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
import { extractTeamErrorMessage } from '@/utils/teamFormat'

const props = defineProps<{ team: TeamDetail }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const router = useRouter()
const store = useTeamsStore()
const stepUp = useStepUp()
const isOwner = computed(() => props.team.my_role === 'owner')
const canEdit = computed(() => (isOwner.value || props.team.my_role === 'admin') && props.team.my_status === 'active' && props.team.status === 'active')
const form = reactive({ name: '', description: '', max_members: 20, max_api_keys: 50, daily: '' as number | '', monthly: '' as number | '', allow_member_key_creation: true })
const members = ref<TeamMember[]>([])
const action = ref<'leave' | 'transfer' | 'dissolve'>()
const target = ref<number | null>(null)
const password = ref('')
const totpCode = ref('')
const busy = ref(false)
const error = ref('')
const menuError = ref('')
const saved = ref(false)
const options = computed(() => members.value.filter(member => member.status === 'active' && member.role !== 'owner').map(member => ({ value: member.user_id, label: member.username || member.email || `#${member.user_id}` })))

watch(() => props.team, team => {
  Object.assign(form, {
    name: team.name, description: team.description, max_members: team.max_members, max_api_keys: team.max_api_keys,
    daily: team.daily_limit_usd ?? '', monthly: team.monthly_limit_usd ?? '', allow_member_key_creation: team.allow_member_key_creation,
  })
}, { immediate: true })

async function save() {
  if (busy.value || !form.name.trim()) return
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
  try { members.value = await teamsAPI.listMembers(props.team.id) }
  catch (err) { menuError.value = extractTeamErrorMessage(err, t('teams.members.loadFailed')) }
}
function open(next: NonNullable<typeof action.value>) {
  error.value = ''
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
  if (busy.value || !mode || (mode === 'transfer' && !targetId)) return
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
onMounted(loadMembers)
</script>

<template>
  <section class="min-w-0 space-y-4">
    <form v-if="canEdit" class="atelier-surface space-y-4 p-4" @submit.prevent="save">
      <h2 class="font-semibold">{{ t('teams.settings.profileTitle') }}</h2>
      <label class="block min-w-0">
        <span class="input-label">{{ t('teams.fields.name') }}</span>
        <input v-model="form.name" required maxlength="100" class="atelier-input block" />
      </label>
      <label class="block min-w-0">
        <span class="input-label">{{ t('teams.fields.description') }}</span>
        <textarea v-model="form.description" rows="3" class="atelier-input block" />
      </label>
      <div class="grid gap-3 sm:grid-cols-2">
        <label class="block min-w-0">
          <span class="input-label">{{ t('teams.fields.maxMembers') }}</span>
          <input v-model.number="form.max_members" type="number" required min="1" max="10000" class="atelier-input block" />
        </label>
        <label class="block min-w-0">
          <span class="input-label">{{ t('teams.fields.maxApiKeys') }}</span>
          <input v-model.number="form.max_api_keys" type="number" required min="1" max="10000" class="atelier-input block" />
        </label>
        <label class="block min-w-0">
          <span class="input-label">{{ t('teams.fields.dailyLimitUsd') }}</span>
          <input v-model.number="form.daily" type="number" min="0" step="0.00000001" :placeholder="t('teams.common.unlimited')" class="atelier-input block" />
        </label>
        <label class="block min-w-0">
          <span class="input-label">{{ t('teams.fields.monthlyLimitUsd') }}</span>
          <input v-model.number="form.monthly" type="number" min="0" step="0.00000001" :placeholder="t('teams.common.unlimited')" class="atelier-input block" />
        </label>
      </div>
      <UiSwitch v-model="form.allow_member_key_creation" :label="t('teams.fields.allowMemberKeyCreation')" />
      <p v-if="error && !action" role="alert" class="text-sm text-[var(--atelier-err)] [overflow-wrap:anywhere]">{{ error }}</p>
      <p v-if="saved" role="status">{{ t('teams.settings.saved') }}</p>
      <div class="flex justify-end">
        <UiButton type="submit" :loading="busy">{{ t('common.save') }}</UiButton>
      </div>
    </form>
    <div class="atelier-surface flex flex-wrap gap-3 p-4">
      <UiButton v-if="!isOwner" variant="danger" @click="open('leave')">{{ t('teams.settings.leaveAction') }}</UiButton>
      <UiButton v-if="isOwner && canEdit" variant="secondary" @click="open('transfer')">{{ t('teams.settings.transferAction') }}</UiButton>
      <UiButton v-if="isOwner" variant="danger" @click="open('dissolve')">{{ t('teams.settings.dissolveAction') }}</UiButton>
    </div>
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
  </section>
</template>

<style scoped>
h2 {
  min-width: 0;
  overflow-wrap: break-word;
}
</style>
