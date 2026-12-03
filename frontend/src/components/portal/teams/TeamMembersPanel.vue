<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { UiButton, UiSelect } from '@/ui'
import PortalDialog from '@/components/portal/PortalDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import { useClipboard } from '@/composables/useClipboard'
import { teamsAPI } from '@/api/teams'
import type { TeamDetail, TeamInvitation, TeamMember } from '@/types/teams'
import { extractTeamErrorMessage, formatTeamDateTime, formatTeamUsd } from '@/utils/teamFormat'

const props = defineProps<{ team: TeamDetail }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const members = ref<TeamMember[]>([])
const invitations = ref<TeamInvitation[]>([])
const page = ref(1)
const total = ref(0)
const editing = ref<TeamMember>()
const dialog = ref<'member' | 'invite' | 'remove' | 'revoke'>()
const revoking = ref<TeamInvitation>()
const role = ref<'admin' | 'member'>('member')
const status = ref<'active' | 'suspended'>('active')
const quota = ref(0)
const inviteType = ref<'link' | 'direct'>('direct')
const email = ref('')
const uses = ref(1)
const hours = ref(168)
const link = ref('')
const busy = ref(false)
const loading = ref(false)
const error = ref('')
const actionError = ref('')
const manager = computed(() => props.team.my_role === 'owner' || props.team.my_role === 'admin')
const writable = computed(() => manager.value && props.team.status === 'active' && props.team.my_status === 'active')
const roles = computed(() => (props.team.my_role === 'owner' ? ['member', 'admin'] : ['member']).map(value => ({ value, label: t(`teams.roles.${value}`) })))
const statuses = computed(() => ['active', 'suspended'].map(value => ({ value, label: t(`teams.memberStatus.${value}`) })))
const inviteTypes = computed(() => ['direct', 'link'].map(value => ({ value, label: t(`teams.inviteTypes.${value}`) })))

function canEdit(member: TeamMember) {
  return writable.value && member.status !== 'removed' && member.role !== 'owner' && (props.team.my_role === 'owner' || member.role === 'member')
}
function memberName(member: TeamMember) { return member.username || member.email || `#${member.user_id}` }

async function loadInvites(nextPage = page.value) {
  if (!manager.value) return
  const data = await teamsAPI.listTeamInvitations(props.team.id, { page: nextPage, page_size: 10 })
  invitations.value = data.items ?? []
  total.value = data.total
  page.value = nextPage
}
async function load(nextPage = page.value) {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    await Promise.all([
      teamsAPI.listMembers(props.team.id).then(result => { members.value = result }),
      loadInvites(nextPage),
    ])
  } catch (err) {
    error.value = extractTeamErrorMessage(err, t('teams.members.loadFailed'))
  } finally {
    loading.value = false
  }
}
function openMember(member: TeamMember, action: 'member' | 'remove') {
  editing.value = member
  role.value = member.role === 'admin' ? 'admin' : 'member'
  status.value = member.status === 'suspended' ? 'suspended' : 'active'
  quota.value = member.quota_limit ?? 0
  actionError.value = ''
  dialog.value = action
}
function openInvite() {
  link.value = ''
  email.value = ''
  role.value = 'member'
  inviteType.value = 'direct'
  uses.value = 1
  hours.value = 168
  actionError.value = ''
  dialog.value = 'invite'
}
async function act(action: () => Promise<unknown>, fallback: string, close = true) {
  if (busy.value) return
  busy.value = true
  actionError.value = ''
  try {
    await action()
    if (close) dialog.value = undefined
    await load()
    emit('changed')
  } catch (err) {
    actionError.value = extractTeamErrorMessage(err, t(fallback))
  } finally {
    busy.value = false
  }
}
function submitInvite() {
  return act(async () => {
    const result = await teamsAPI.createInvitation(props.team.id, {
      invite_type: inviteType.value,
      invitee_email: inviteType.value === 'direct' ? email.value.trim() : undefined,
      max_uses: inviteType.value === 'direct' ? 1 : uses.value,
      expires_in_hours: hours.value,
      role: role.value,
    })
    if (result.token) link.value = new URL(`/teams/invite/${encodeURIComponent(result.token)}`, window.location.origin).href
    else dialog.value = undefined
    page.value = 1
  }, 'teams.invitations.createFailed', false)
}
onMounted(() => load())
</script>

<template>
  <section class="space-y-4">
    <p v-if="loading && !members.length" role="status">{{ t('common.loading') }}</p>
    <p v-if="error" role="alert" class="text-[var(--atelier-err)]">{{ error }} <UiButton variant="ghost" @click="load()">{{ t('common.tryAgain') }}</UiButton></p>
    <div class="atelier-surface space-y-3 p-4">
      <h2 class="font-semibold">{{ t('teams.members.title') }}</h2>
      <p v-if="!loading && !members.length" class="text-sm text-[var(--atelier-ink-muted)]">{{ t('teams.members.empty') }}</p>
      <ul class="divide-y divide-[var(--atelier-border)]">
        <li v-for="member in members" :key="member.id" class="flex flex-wrap items-center justify-between gap-3 py-3 text-sm">
          <div class="min-w-0">
            <p class="break-all font-medium">{{ memberName(member) }}</p>
            <p class="text-xs text-[var(--atelier-ink-muted)]">{{ t(`teams.roles.${member.role}`) }} / {{ t(`teams.memberStatus.${member.status}`) }}</p>
            <p v-if="member.quota_used != null" class="text-xs tabular-nums">{{ formatTeamUsd(member.quota_used) }} / {{ member.quota_limit ? formatTeamUsd(member.quota_limit) : t('teams.common.unlimited') }}</p>
          </div>
          <div v-if="canEdit(member)" class="flex gap-2">
            <UiButton size="sm" variant="secondary" @click="openMember(member, 'member')">{{ t('common.edit') }}</UiButton>
            <UiButton size="sm" variant="ghost" @click="openMember(member, 'remove')">{{ t('teams.members.remove') }}</UiButton>
          </div>
        </li>
      </ul>
    </div>
    <div v-if="manager" class="atelier-surface space-y-3 p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="font-semibold">{{ t('teams.invitations.title') }}</h2>
        <UiButton v-if="writable" size="sm" @click="openInvite">{{ t('teams.invitations.createAction') }}</UiButton>
      </div>
      <p v-if="!loading && !invitations.length" class="text-sm text-[var(--atelier-ink-muted)]">{{ t('teams.invitations.empty') }}</p>
      <ul class="divide-y divide-[var(--atelier-border)]">
        <li v-for="invite in invitations" :key="invite.id" class="flex flex-wrap items-center justify-between gap-3 py-3 text-sm">
          <div class="min-w-0">
            <p class="break-all font-medium">{{ invite.invitee_email || invite.token_prefix || t(`teams.inviteTypes.${invite.invite_type}`) }}</p>
            <p class="text-xs text-[var(--atelier-ink-muted)]">{{ t(`teams.inviteStatus.${invite.status}`) }} / {{ invite.used_count }} / {{ invite.max_uses }} / {{ formatTeamDateTime(invite.expires_at) }}</p>
          </div>
          <UiButton v-if="writable && invite.status === 'pending'" size="sm" variant="secondary" @click="revoking = invite; actionError = ''; dialog = 'revoke'">{{ t('teams.invitations.revoke') }}</UiButton>
        </li>
      </ul>
      <Pagination v-if="total > 10" :total="total" :page="page" :page-size="10" :show-page-size-selector="false" @update:page="load" />
    </div>
    <PortalDialog :open="!!dialog" :title="dialog === 'invite' ? t(link ? 'teams.invitations.createdTitle' : 'teams.invitations.createDialogTitle') : dialog === 'revoke' ? t('teams.invitations.revokeConfirmTitle') : dialog === 'remove' ? t('teams.members.removeConfirmTitle') : t('teams.members.editDialogTitle', { name: editing ? memberName(editing) : '' })" @close="!busy && (dialog = undefined)">
      <p v-if="actionError" role="alert" class="mb-3 text-[var(--atelier-err)]">{{ actionError }}</p>
      <form v-if="dialog === 'member' && editing" class="space-y-3" @submit.prevent="act(() => teamsAPI.updateMember(team.id, editing!.user_id, { role, status, quota_limit: quota }), 'teams.members.updateFailed')">
        <div><label for="team-member-role" class="text-sm">{{ t('teams.members.roleLabel') }}</label><UiSelect id="team-member-role" :model-value="role" :options="roles" @update:model-value="role = $event === 'admin' ? 'admin' : 'member'" /></div>
        <div><label for="team-member-status" class="text-sm">{{ t('teams.members.statusLabel') }}</label><UiSelect id="team-member-status" :model-value="status" :options="statuses" @update:model-value="status = $event === 'suspended' ? 'suspended' : 'active'" /></div>
        <label class="block text-sm">{{ t('teams.members.quotaLimitLabel') }}<input v-model.number="quota" required min="0" step="0.00000001" type="number" class="atelier-input block w-full" /></label>
        <div class="flex flex-wrap gap-2"><UiButton type="submit" :loading="busy">{{ t('common.save') }}</UiButton><UiButton variant="secondary" :disabled="busy" @click="act(() => teamsAPI.resetMemberQuota(team.id, editing!.user_id), 'teams.members.resetQuotaFailed')">{{ t('teams.members.resetQuota') }}</UiButton></div>
      </form>
      <div v-else-if="dialog === 'invite' && link" class="space-y-3">
        <p class="text-sm">{{ t('teams.invitations.createdOnceHint') }}</p>
        <input :value="link" readonly class="atelier-input w-full" :aria-label="t('teams.invitations.shareLinkLabel')" />
        <UiButton @click="copyToClipboard(link)">{{ t('common.copy') }}</UiButton>
      </div>
      <form v-else-if="dialog === 'invite'" class="space-y-3" @submit.prevent="submitInvite">
        <div><label for="team-invite-type" class="text-sm">{{ t('teams.invitations.typeLabel') }}</label><UiSelect id="team-invite-type" :model-value="inviteType" :options="inviteTypes" @update:model-value="inviteType = $event === 'link' ? 'link' : 'direct'" /></div>
        <label v-if="inviteType === 'direct'" class="block text-sm">{{ t('teams.invitations.emailLabel') }}<input v-model="email" required type="email" class="atelier-input block w-full" /></label>
        <label v-else class="block text-sm">{{ t('teams.invitations.maxUsesLabel') }}<input v-model.number="uses" required type="number" min="1" max="1000" class="atelier-input block w-full" /></label>
        <label class="block text-sm">{{ t('teams.invitations.expiresHoursLabel') }}<input v-model.number="hours" required type="number" min="1" max="720" class="atelier-input block w-full" /></label>
        <div><label for="team-invite-role" class="text-sm">{{ t('teams.invitations.roleLabel') }}</label><UiSelect id="team-invite-role" :model-value="role" :options="roles" @update:model-value="role = $event === 'admin' ? 'admin' : 'member'" /></div>
        <UiButton type="submit" :loading="busy">{{ t('teams.invitations.submit') }}</UiButton>
      </form>
      <div v-else-if="dialog === 'remove' && editing" class="space-y-3">
        <p>{{ t('teams.members.removeConfirmMessage', { name: memberName(editing) }) }}</p>
        <UiButton variant="danger" :loading="busy" @click="act(() => teamsAPI.removeMember(team.id, editing!.user_id), 'teams.members.removeFailed')">{{ t('teams.members.remove') }}</UiButton>
      </div>
      <div v-else-if="dialog === 'revoke' && revoking" class="space-y-3">
        <p>{{ t('teams.invitations.revokeConfirmMessage') }}</p>
        <UiButton variant="danger" :loading="busy" @click="act(() => teamsAPI.revokeInvitation(team.id, revoking!.id), 'teams.invitations.revokeFailed')">{{ t('teams.invitations.revoke') }}</UiButton>
      </div>
    </PortalDialog>
  </section>
</template>

<style scoped>
h2 {
  min-width: 0;
  overflow-wrap: break-word;
}
</style>
