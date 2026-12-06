<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { UiButton, UiProgressBar } from '@/ui'
import PortalPageHeader from '@/components/portal/PortalPageHeader.vue'
import PortalDialog from '@/components/portal/PortalDialog.vue'
import { useTeamsStore } from '@/stores/teams'
import { teamsAPI } from '@/api/teams'
import { extractTeamErrorMessage, formatTeamDateTime, formatTeamUsd } from '@/utils/teamFormat'
import type { TeamInvitation } from '@/types/teams'

const { t, locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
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
  <div class="min-w-0 space-y-5 text-[var(--atelier-ink)]">
    <PortalPageHeader class="flex flex-wrap items-start justify-between gap-3 [&_.portal-page-header-copy]:min-w-0 [&_.portal-page-header-copy]:flex-1 [&_.portal-page-header-copy]:basis-48 [&_.portal-page-header-copy]:[overflow-wrap:anywhere] [&_h1]:text-xl [&_h1]:font-semibold [&_p]:mt-1 [&_p]:text-sm [&_p]:text-[var(--atelier-ink-muted)]" :title="t('teams.title')" :description="t('teams.description')">
      <UiButton @click="createError = ''; createOpen = true">{{ t('teams.actions.createTeam') }}</UiButton>
    </PortalPageHeader>
    <div v-if="error" class="flex flex-wrap items-center gap-2 text-sm text-[var(--atelier-err)]">
      <p role="alert" class="min-w-0 [overflow-wrap:anywhere]">{{ error }}</p>
      <UiButton variant="ghost" @click="refresh">{{ t('common.tryAgain') }}</UiButton>
    </div>
    <section v-if="pending.length" class="atelier-surface space-y-3 border-l-[3px] border-l-[var(--atelier-accent)] p-4">
      <h2 class="atelier-section-kicker text-sm font-semibold">{{ t('teams.invitationsInbox.title') }}</h2>
      <div v-for="invite in pending" :key="invite.id" class="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--atelier-border)] pt-3">
        <div class="min-w-0 flex-1 basis-48 space-y-1">
          <div class="[overflow-wrap:anywhere] font-medium">{{ invite.team_name || t('teams.fallbackName', { id: invite.team_id }) }}</div>
          <p class="text-xs text-[var(--atelier-ink-muted)]">{{ t('teams.invitationsInbox.expiresAt', { time: formatTeamDateTime(invite.expires_at) }) }}</p>
        </div>
        <div class="ml-auto flex flex-wrap justify-end gap-2">
          <UiButton size="sm" variant="secondary" :disabled="busy" @click="answer(invite, false)">{{ t('teams.invitationsInbox.decline') }}</UiButton>
          <UiButton size="sm" :disabled="busy" @click="answer(invite, true)">{{ t('teams.invitationsInbox.accept') }}</UiButton>
        </div>
      </div>
    </section>
    <p v-if="teams.loading && !teams.loaded" role="status">{{ t('common.loading') }}</p>
    <p v-else-if="!teams.myTeams.length && !error" class="atelier-surface p-5 text-sm text-[var(--atelier-ink-secondary)]">{{ t('teams.empty.title') }}</p>
    <div v-else class="grid gap-4 md:grid-cols-2">
      <RouterLink
        v-for="team in teams.myTeams"
        :key="team.id"
        :to="`/teams/${team.id}`"
        class="atelier-surface group flex min-w-0 flex-col justify-between gap-4 p-4 transition-colors hover:border-[var(--atelier-field-border)] focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--atelier-focus)]"
      >
        <div class="space-y-1.5">
          <div class="flex flex-wrap items-baseline justify-between gap-2">
            <h2 class="min-w-0 flex-1 basis-32 text-base font-semibold [overflow-wrap:anywhere]">{{ team.name }}</h2>
            <span
              class="rounded border px-2 py-0.5 text-xs font-medium"
              :class="team.my_role === 'owner' ? 'border-[var(--atelier-accent)] bg-[var(--atelier-accent-soft)] text-[var(--atelier-accent-text)]' : 'border-[var(--atelier-border)] bg-[var(--atelier-subtle)] text-[var(--atelier-ink-secondary)]'"
            >
              {{ t(`teams.roles.${team.my_role}`) }}
            </span>
          </div>
          <p v-if="team.description" class="[overflow-wrap:anywhere] text-xs leading-relaxed text-[var(--atelier-ink-muted)]">{{ team.description }}</p>
        </div>

        <dl class="grid grid-cols-3 gap-3 border-t border-[var(--atelier-border)] pt-3 text-sm [overflow-wrap:anywhere]">
          <div>
            <dt class="text-xs text-[var(--atelier-ink-muted)]">{{ t('teams.cards.members') }}</dt>
            <dd class="mt-0.5 font-mono font-semibold tabular-nums">{{ team.member_count }}</dd>
          </div>
          <div>
            <dt class="text-xs text-[var(--atelier-ink-muted)]">{{ t('teams.cards.balance') }}</dt>
            <dd class="mt-0.5 font-mono font-semibold tabular-nums">
              {{ team.balance != null ? formatTeamUsd(team.balance) : '—' }}
            </dd>
          </div>
          <div>
            <dt class="text-xs text-[var(--atelier-ink-muted)]">{{ t('teams.cards.mySpend') }}</dt>
            <dd class="mt-0.5 font-mono text-xs font-semibold tabular-nums">
              {{ formatTeamUsd(team.my_quota_used) }} / {{ team.my_quota_limit > 0 ? formatTeamUsd(team.my_quota_limit) : t('teams.common.unlimited') }}
            </dd>
            <UiProgressBar v-if="team.my_quota_limit > 0" class="mt-1.5" :value="Math.min(100, team.my_quota_used / team.my_quota_limit * 100)" :aria-label="t('teams.cards.myQuota')" />
          </div>
        </dl>

        <div class="flex items-center justify-between gap-2 border-t border-[var(--atelier-border-subtle)] pt-3 text-xs">
          <span
            class="rounded border px-2 py-0.5 font-medium"
            :class="team.status === 'active' ? 'border-[var(--atelier-ok-border)] bg-[var(--atelier-ok-bg)] text-[var(--atelier-ok)]' : 'border-[var(--atelier-err-border)] bg-[var(--atelier-err-bg)] text-[var(--atelier-err)]'"
          >
            {{ t(`teams.status.${team.status}`) }}
          </span>
          <span class="font-medium text-[var(--atelier-accent-text)] group-hover:underline">
            {{ zh ? '进入工作区' : 'Open workspace' }}
          </span>
        </div>
      </RouterLink>
    </div>
    <PortalDialog :open="createOpen" :title="t('teams.createDialog.title')" @close="createOpen = false">
      <form class="space-y-4" @submit.prevent="create">
        <label class="block">
          <span class="input-label">{{ t('teams.fields.name') }}</span>
          <input v-model="name" class="atelier-input block" required maxlength="100" />
        </label>
        <label class="block">
          <span class="input-label">{{ t('teams.fields.description') }}</span>
          <textarea v-model="description" class="atelier-input block" rows="3" />
        </label>
        <p v-if="createError" role="alert" class="text-sm text-[var(--atelier-err)] [overflow-wrap:anywhere]">{{ createError }}</p>
        <div class="flex justify-end">
          <UiButton type="submit" :loading="busy" :disabled="!name.trim()">{{ t('teams.createDialog.submit') }}</UiButton>
        </div>
      </form>
    </PortalDialog>
  </div>
</template>
