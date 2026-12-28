<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { UiButton, UiSelect } from '@/ui'
import Icon from '@/components/icons/Icon.vue'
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
  <section class="min-w-0 space-y-4">
    <p v-if="loading && !members.length" role="status">{{ t('common.loading') }}</p>
    <div v-if="error" class="flex flex-wrap items-center gap-2 text-sm text-[var(--atelier-err)]">
      <p role="alert" class="min-w-0 [overflow-wrap:anywhere]">{{ error }}</p>
      <UiButton variant="ghost" @click="load()">{{ t('common.tryAgain') }}</UiButton>
    </div>
    <div class="desk-toolbar justify-between">
      <div class="flex flex-wrap items-baseline gap-x-3 gap-y-2">
        <h2 class="font-semibold">{{ t('teams.members.title') }}</h2>
        <span class="text-sm tabular-nums text-[var(--atelier-ink-muted)]">{{ t('teams.members.subtitle', { count: team.member_count, max: team.max_members }) }}</span>
      </div>
      <UiButton v-if="writable" @click="openInvite">{{ t('teams.invitations.createAction') }}</UiButton>
    </div>
    <p v-if="!loading && !error && !members.length" class="text-sm text-[var(--atelier-ink-muted)]">{{ t('teams.members.empty') }}</p>
    <table v-if="members.length" class="desk-table team-records" :aria-label="t('teams.members.title')">
      <thead>
        <tr>
          <th scope="col">{{ t('teams.members.columns.member') }}</th>
          <th scope="col">{{ t('teams.members.columns.role') }}</th>
          <th scope="col">{{ t('common.status') }}</th>
          <th scope="col" class="amount">{{ t('teams.members.columns.quota') }}</th>
          <th v-if="writable" scope="col" class="actions">{{ t('common.actions') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="member in members" :key="member.id">
          <td class="identity">
            <span class="font-medium">{{ memberName(member) }}</span>
            <span v-if="member.username && member.email" class="mt-1 block text-xs text-[var(--atelier-ink-muted)]">{{ member.email }}</span>
          </td>
          <td :data-label="t('teams.members.columns.role')">{{ t(`teams.roles.${member.role}`) }}</td>
          <td :data-label="t('common.status')">
            <span class="team-status" :class="member.status === 'active' ? 'team-status-active' : member.status === 'suspended' ? 'team-status-warning' : 'team-status-muted'">
              <Icon :name="member.status === 'active' ? 'checkCircle' : member.status === 'suspended' ? 'exclamationCircle' : 'xCircle'" size="xs" />
              {{ t(`teams.memberStatus.${member.status}`) }}
            </span>
          </td>
          <td class="amount" :data-label="t('teams.members.columns.quota')">
            <template v-if="member.quota_used != null">
              {{ formatTeamUsd(member.quota_used) }}
              <span class="text-[var(--atelier-ink-muted)]"> / {{ member.quota_limit ? formatTeamUsd(member.quota_limit) : t('teams.common.unlimited') }}</span>
            </template>
            <template v-else>{{ t('common.notAvailable') }}</template>
          </td>
          <td v-if="writable" class="actions">
            <div v-if="canEdit(member)" class="desk-toolbar justify-end">
              <UiButton size="sm" variant="secondary" @click="openMember(member, 'member')">{{ t('common.edit') }}</UiButton>
              <UiButton size="sm" variant="ghost" @click="openMember(member, 'remove')">{{ t('teams.members.remove') }}</UiButton>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
    <div v-if="manager" class="space-y-3 pt-6">
      <h2 class="font-semibold">{{ t('teams.invitations.title') }}</h2>
      <p v-if="!loading && !error && !invitations.length" class="text-sm text-[var(--atelier-ink-muted)]">{{ t('teams.invitations.empty') }}</p>
      <ul class="divide-y divide-[var(--atelier-border)]">
        <li v-for="invite in invitations" :key="invite.id" class="flex flex-wrap items-center justify-between gap-3 py-3 text-sm">
          <div class="min-w-0 flex-1 basis-48 space-y-1 [overflow-wrap:anywhere]">
            <p class="font-medium">{{ invite.invitee_email || invite.token_prefix || t(`teams.inviteTypes.${invite.invite_type}`) }}</p>
            <p class="flex flex-wrap gap-x-3 gap-y-1 text-[var(--atelier-ink-muted)]">
              <span>{{ t(`teams.inviteStatus.${invite.status}`) }}</span>
              <span class="tabular-nums">{{ t('teams.invitations.usageCount', { used: invite.used_count, limit: invite.max_uses }) }}</span>
              <span>{{ t('teams.invitationsInbox.expiresAt', { time: formatTeamDateTime(invite.expires_at) }) }}</span>
            </p>
          </div>
          <UiButton v-if="writable && invite.status === 'pending'" size="sm" variant="secondary" class="ml-auto" @click="revoking = invite; actionError = ''; dialog = 'revoke'">{{ t('teams.invitations.revoke') }}</UiButton>
        </li>
      </ul>
      <Pagination v-if="total > 10" :total="total" :page="page" :page-size="10" :show-page-size-selector="false" @update:page="load" />
    </div>
    <PortalDialog :open="!!dialog" :title="dialog === 'invite' ? t(link ? 'teams.invitations.createdTitle' : 'teams.invitations.createDialogTitle') : dialog === 'revoke' ? t('teams.invitations.revokeConfirmTitle') : dialog === 'remove' ? t('teams.members.removeConfirmTitle') : t('teams.members.editDialogTitle', { name: editing ? memberName(editing) : '' })" @close="!busy && (dialog = undefined)">
      <p v-if="actionError" role="alert" class="mb-3 text-sm text-[var(--atelier-err)] [overflow-wrap:anywhere]">{{ actionError }}</p>
      <form v-if="dialog === 'member' && editing" class="space-y-3" @submit.prevent="act(() => teamsAPI.updateMember(team.id, editing!.user_id, { role, status, quota_limit: quota }), 'teams.members.updateFailed')">
        <div class="min-w-0">
          <label for="team-member-role" class="input-label">{{ t('teams.members.roleLabel') }}</label>
          <UiSelect id="team-member-role" :model-value="role" :options="roles" @update:model-value="role = $event === 'admin' ? 'admin' : 'member'" />
        </div>
        <div class="min-w-0">
          <label for="team-member-status" class="input-label">{{ t('teams.members.statusLabel') }}</label>
          <UiSelect id="team-member-status" :model-value="status" :options="statuses" @update:model-value="status = $event === 'suspended' ? 'suspended' : 'active'" />
        </div>
        <label class="block min-w-0">
          <span class="input-label">{{ t('teams.members.quotaLimitLabel') }}</span>
          <input v-model.number="quota" required min="0" step="0.00000001" type="number" class="atelier-input block" />
          <span class="mt-2 block text-xs text-[var(--atelier-ink-muted)]">{{ t('teams.members.quotaLimitHint') }}</span>
        </label>
        <div class="flex flex-wrap justify-end gap-2">
          <UiButton type="submit" :loading="busy">{{ t('common.save') }}</UiButton>
          <UiButton variant="secondary" :disabled="busy" @click="act(() => teamsAPI.resetMemberQuota(team.id, editing!.user_id), 'teams.members.resetQuotaFailed')">{{ t('teams.members.resetQuota') }}</UiButton>
        </div>
      </form>
      <div v-else-if="dialog === 'invite' && link" class="space-y-3">
        <p class="text-sm">{{ t('teams.invitations.createdOnceHint') }}</p>
        <input :value="link" readonly class="atelier-input w-full" :aria-label="t('teams.invitations.shareLinkLabel')" />
        <div class="flex justify-end">
          <UiButton @click="copyToClipboard(link)">{{ t('common.copy') }}</UiButton>
        </div>
      </div>
      <form v-else-if="dialog === 'invite'" class="space-y-3" @submit.prevent="submitInvite">
        <div class="min-w-0">
          <label for="team-invite-type" class="input-label">{{ t('teams.invitations.typeLabel') }}</label>
          <UiSelect id="team-invite-type" :model-value="inviteType" :options="inviteTypes" @update:model-value="inviteType = $event === 'link' ? 'link' : 'direct'" />
        </div>
        <label v-if="inviteType === 'direct'" class="block min-w-0">
          <span class="input-label">{{ t('teams.invitations.emailLabel') }}</span>
          <input v-model="email" required type="email" class="atelier-input block" />
        </label>
        <label v-else class="block min-w-0">
          <span class="input-label">{{ t('teams.invitations.maxUsesLabel') }}</span>
          <input v-model.number="uses" required type="number" min="1" max="1000" class="atelier-input block" />
        </label>
        <label class="block min-w-0">
          <span class="input-label">{{ t('teams.invitations.expiresHoursLabel') }}</span>
          <input v-model.number="hours" required type="number" min="1" max="720" class="atelier-input block" />
        </label>
        <div class="min-w-0">
          <label for="team-invite-role" class="input-label">{{ t('teams.invitations.roleLabel') }}</label>
          <UiSelect id="team-invite-role" :model-value="role" :options="roles" @update:model-value="role = $event === 'admin' ? 'admin' : 'member'" />
        </div>
        <div class="flex justify-end">
          <UiButton type="submit" :loading="busy">{{ t('teams.invitations.submit') }}</UiButton>
        </div>
      </form>
      <div v-else-if="dialog === 'remove' && editing" class="space-y-3">
        <p>{{ t('teams.members.removeConfirmMessage', { name: memberName(editing) }) }}</p>
        <div class="flex justify-end">
          <UiButton variant="danger" :loading="busy" @click="act(() => teamsAPI.removeMember(team.id, editing!.user_id), 'teams.members.removeFailed')">{{ t('teams.members.remove') }}</UiButton>
        </div>
      </div>
      <div v-else-if="dialog === 'revoke' && revoking" class="space-y-3">
        <p>{{ t('teams.invitations.revokeConfirmMessage') }}</p>
        <div class="flex justify-end">
          <UiButton variant="danger" :loading="busy" @click="act(() => teamsAPI.revokeInvitation(team.id, revoking!.id), 'teams.invitations.revokeFailed')">{{ t('teams.invitations.revoke') }}</UiButton>
        </div>
      </div>
    </PortalDialog>
  </section>
</template>

<style scoped src="./team-records.css"></style>
