<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { UiButton, UiProgressBar } from '@/ui'
import PortalDialog from '@/components/portal/PortalDialog.vue'
import { useTeamsStore } from '@/stores/teams'
import { teamsAPI } from '@/api/teams'
import { extractTeamErrorMessage, formatTeamDateTime, formatTeamUsd } from '@/utils/teamFormat'
import type { TeamInvitation } from '@/types/teams'

const { t } = useI18n()
const router = useRouter()
const teams = useTeamsStore()
const pending = computed(() => teams.pendingInvites.filter(item => item.status === 'pending'))
const error = ref('')
const createError = ref('')
const busy = ref(false)
const createOpen = ref(false)
const name = ref('')
const description = ref('')

async function refresh() {
  error.value = ''
  const results = await Promise.allSettled([teams.fetchMyTeams(true), teams.fetchMyInvitations()])
  const failure = results.find(result => result.status === 'rejected')
  if (failure) error.value = extractTeamErrorMessage(failure.reason, t('teams.states.loadFailed'))
}

async function create() {
  if (!name.value.trim() || busy.value) return
  busy.value = true
  createError.value = ''
  try {
    const team = await teamsAPI.createTeam({ name: name.value.trim(), description: description.value.trim() })
    createOpen.value = false
    await router.push(`/teams/${team.id}`)
    void teams.fetchMyTeams(true).catch(() => {})
  } catch (err) {
    createError.value = extractTeamErrorMessage(err, t('teams.messages.createFailed'))
  } finally {
    busy.value = false
  }
}

async function answer(invite: TeamInvitation, accept: boolean) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    if (accept) {
      const member = await teamsAPI.acceptInvitationById(invite.id)
      teams.removeInvitation(invite.id)
      await router.push(`/teams/${member.team_id}`)
      void teams.fetchMyTeams(true).catch(() => {})
    } else {
      await teamsAPI.declineInvitation(invite.id)
      teams.removeInvitation(invite.id)
    }
  } catch (err) {
    error.value = extractTeamErrorMessage(err, t(accept ? 'teams.invitationsInbox.acceptFailed' : 'teams.invitationsInbox.declineFailed'))
  } finally {
    busy.value = false
  }
}
onMounted(refresh)
</script>

<template>
  <div class="desk-page min-w-0 space-y-6">
    <header class="desk-toolbar justify-between">
      <h1 class="desk-heading">{{ t('teams.title') }}</h1>
      <UiButton @click="createError = ''; createOpen = true">{{ t('teams.actions.createTeam') }}</UiButton>
    </header>
    <div v-if="error" class="flex flex-wrap items-center gap-2 text-sm text-[var(--atelier-err)]">
      <p role="alert" class="min-w-0 [overflow-wrap:anywhere]">{{ error }}</p>
      <UiButton variant="ghost" @click="refresh">{{ t('common.tryAgain') }}</UiButton>
    </div>
    <section v-if="pending.length" class="desk-section space-y-3">
      <h2 class="text-base font-semibold">{{ t('teams.invitationsInbox.title') }}</h2>
      <div v-for="invite in pending" :key="invite.id" class="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--atelier-border)] pt-3">
        <div class="min-w-0 flex-1 basis-48 space-y-1">
          <div class="[overflow-wrap:anywhere] font-medium">{{ invite.team_name || t('teams.fallbackName', { id: invite.team_id }) }}</div>
          <p class="text-xs text-[var(--atelier-ink-muted)]">{{ t('teams.invitationsInbox.expiresAt', { time: formatTeamDateTime(invite.expires_at) }) }}</p>
        </div>
        <div class="ml-auto flex flex-wrap justify-end gap-2">
          <UiButton size="sm" variant="secondary" :disabled="busy" @click="answer(invite, false)">{{ t('teams.invitationsInbox.decline') }}</UiButton>
          <UiButton size="sm" variant="secondary" :disabled="busy" @click="answer(invite, true)">{{ t('teams.invitationsInbox.accept') }}</UiButton>
        </div>
      </div>
    </section>
    <p v-if="teams.loading && !teams.loaded" role="status">{{ t('common.loading') }}</p>
    <div v-else-if="!teams.myTeams.length && !error" class="desk-section space-y-2">
      <h2 class="font-semibold">{{ t('teams.empty.title') }}</h2>
      <p class="desk-lead">{{ t('teams.empty.description') }}</p>
    </div>
    <section v-else-if="teams.myTeams.length" :aria-label="t('teams.title')">
      <div class="team-columns team-head" aria-hidden="true">
        <span>{{ t('teams.fields.name') }}</span>
        <span>{{ t('teams.cards.members') }}</span>
        <span>{{ t('teams.cards.balance') }}</span>
        <span>{{ t('teams.cards.mySpend') }}</span>
        <span>{{ t('teams.fields.status') }}</span>
        <span>{{ t('common.actions') }}</span>
      </div>
      <RouterLink v-for="team in teams.myTeams" :key="team.id" :to="`/teams/${team.id}`" class="team-columns team-row">
        <div class="identity">
          <div class="flex flex-wrap items-baseline gap-2">
            <h2 class="font-semibold">{{ team.name }}</h2>
            <span class="text-xs text-[var(--atelier-ink-muted)]">#{{ team.id }}</span>
            <span class="text-xs text-[var(--atelier-ink-secondary)]">{{ t(`teams.roles.${team.my_role}`) }}</span>
          </div>
          <p v-if="team.description" class="mt-2 text-[var(--atelier-ink-muted)]">{{ team.description }}</p>
        </div>
        <div><span class="column-label lg:sr-only">{{ t('teams.cards.members') }}</span>{{ team.member_count }}</div>
        <div><span class="column-label lg:sr-only">{{ t('teams.cards.balance') }}</span>{{ team.balance != null ? formatTeamUsd(team.balance) : '—' }}</div>
        <div>
          <span class="column-label lg:sr-only">{{ t('teams.cards.mySpend') }}</span>
          {{ formatTeamUsd(team.my_quota_used) }} / {{ team.my_quota_limit > 0 ? formatTeamUsd(team.my_quota_limit) : t('teams.common.unlimited') }}
          <UiProgressBar v-if="team.my_quota_limit > 0" class="mt-2" :value="Math.min(100, team.my_quota_used / team.my_quota_limit * 100)" :aria-label="t('teams.cards.myQuota')" />
        </div>
        <div :class="{ 'text-[var(--atelier-err)]': team.status !== 'active' }">
          <span class="column-label lg:sr-only">{{ t('teams.fields.status') }}</span>{{ t(`teams.status.${team.status}`) }}
        </div>
        <span class="open-workspace">{{ t('teams.actions.openWorkspace') }}</span>
      </RouterLink>
    </section>
    <PortalDialog :open="createOpen" :title="t('teams.createDialog.title')" @close="createOpen = false">
      <form class="space-y-4" @submit.prevent="create">
        <label class="block">
          <span class="input-label">{{ t('teams.fields.name') }}</span>
          <input v-model="name" class="atelier-input block" :placeholder="t('teams.createDialog.namePlaceholder')" required maxlength="100" />
        </label>
        <label class="block">
          <span class="input-label">{{ t('teams.fields.description') }}</span>
          <textarea v-model="description" class="atelier-input block" :placeholder="t('teams.createDialog.descriptionPlaceholder')" rows="3" />
        </label>
        <p v-if="createError" role="alert" class="text-sm text-[var(--atelier-err)] [overflow-wrap:anywhere]">{{ createError }}</p>
        <div class="flex justify-end">
          <UiButton type="submit" :loading="busy" :disabled="!name.trim()">{{ t('teams.createDialog.submit') }}</UiButton>
        </div>
      </form>
    </PortalDialog>
  </div>
</template>

<style scoped>
h2 {
  min-width: 0;
  overflow-wrap: anywhere;
  text-wrap: balance;
}
.team-columns {
  display: grid;
  align-items: center;
  grid-template-columns: minmax(0, 2fr) minmax(0, 0.7fr) minmax(0, 1fr) minmax(0, 1.5fr) minmax(0, 0.7fr) auto;
  gap: 16px;
  border-bottom: 1px solid var(--atelier-border);
  overflow-wrap: anywhere;
}
.team-columns > :last-child {
  min-width: 8rem;
  text-align: right;
}
.team-head,
.column-label {
  color: var(--atelier-ink-muted);
  font-size: 12px;
  font-weight: 500;
}
.team-head {
  padding: 12px 0;
}
.team-row {
  padding: 16px 0;
  font-size: 14px;
  font-variant-numeric: tabular-nums;
}
.team-row:hover,
.team-row:focus-visible {
  background: var(--atelier-hover);
}
.team-row:focus-visible {
  outline: 2px solid var(--atelier-focus);
}
.team-row:is(:hover, :focus-visible) .open-workspace {
  text-decoration: underline;
  text-underline-offset: 4px;
}
@media (max-width: 1023px) {
  .team-head {
    display: none;
  }
  .team-row {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: start;
    margin: 10px 0;
    padding: 14px;
    border: 1px solid var(--atelier-border);
    border-radius: var(--radius-card);
    background: var(--atelier-surface);
    box-shadow: var(--atelier-shadow-xs);
  }
  .column-label {
    display: block;
    margin-bottom: 8px;
  }
  .identity,
  .open-workspace {
    grid-column: 1 / -1;
  }
  .team-row .open-workspace {
    padding-top: 11px;
    border-top: 1px solid var(--atelier-border-subtle);
    color: var(--atelier-accent-text);
    text-align: left;
  }
}
</style>
