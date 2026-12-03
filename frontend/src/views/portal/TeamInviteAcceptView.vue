<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { UiButton } from '@/ui'
import PortalPageHeader from '@/components/portal/PortalPageHeader.vue'
import { teamsAPI } from '@/api/teams'
import { useAuthStore } from '@/stores/auth'
import { useTeamsStore } from '@/stores/teams'
import type { TeamInvitationPreview } from '@/types/teams'
import { extractTeamErrorMessage, formatTeamDateTime } from '@/utils/teamFormat'

const { t } = useI18n()
const auth = useAuthStore()
const teams = useTeamsStore()
const route = useRoute()
const router = useRouter()
const token = computed(() => String(route.params.token ?? ''))
const preview = ref<TeamInvitationPreview>()
const loading = ref(false)
const joining = ref(false)
const error = ref('')

watch([token, () => auth.isAuthenticated], async ([value], _, onCleanup) => {
  let current = true
  onCleanup(() => { current = false })
  preview.value = undefined
  error.value = ''
  if (!value) return
  loading.value = true
  try {
    const result = await teamsAPI.getInvitationPreview(value)
    if (current) preview.value = result
  } catch (err) {
    if (current) error.value = extractTeamErrorMessage(err, t('teams.invitePage.loadFailed'))
  } finally {
    if (current) loading.value = false
  }
}, { immediate: true })

async function join() {
  if (!preview.value?.valid || joining.value) return
  joining.value = true
  error.value = ''
  try {
    const member = await teamsAPI.acceptInvitationByToken(token.value)
    await router.replace(`/teams/${member.team_id}`)
    void Promise.allSettled([teams.fetchMyTeams(true), teams.fetchMyInvitations()])
  } catch (err) {
    error.value = extractTeamErrorMessage(err, t('teams.invitePage.acceptFailed'))
  } finally {
    joining.value = false
  }
}
</script>

<template>
  <div class="mx-auto min-w-0 max-w-xl space-y-4 px-4 py-6 text-[var(--atelier-ink)]">
    <PortalPageHeader class="[&_h1]:text-xl [&_h1]:font-semibold" :title="t('teams.invitePage.title')" />
    <p v-if="loading" role="status">{{ t('common.loading') }}</p>
    <p v-if="error" role="alert" class="text-sm text-[var(--atelier-err)] [overflow-wrap:anywhere]">{{ error }}</p>
    <section v-if="preview" class="atelier-surface space-y-4 p-5">
      <div class="space-y-1">
        <h2 class="text-lg font-semibold [overflow-wrap:anywhere]">{{ preview.team_name }}</h2>
        <p v-if="preview.team_description" class="[overflow-wrap:anywhere] text-sm text-[var(--atelier-ink-muted)]">{{ preview.team_description }}</p>
      </div>
      <dl class="grid gap-3 text-sm [overflow-wrap:anywhere] sm:grid-cols-2">
        <div><dt class="text-[var(--atelier-ink-muted)]">{{ t('teams.invitePage.inviterLabel') }}</dt><dd class="mt-1 font-medium">{{ preview.inviter_name || '—' }}</dd></div>
        <div><dt class="text-[var(--atelier-ink-muted)]">{{ t('teams.invitePage.expiresLabel') }}</dt><dd class="mt-1 font-medium">{{ formatTeamDateTime(preview.expires_at) }}</dd></div>
      </dl>
      <RouterLink v-if="preview.already_member" :to="`/teams/${preview.team_id}`" class="atelier-btn atelier-btn-primary px-4 py-2">{{ t('teams.actions.openWorkspace') }}</RouterLink>
      <p v-else-if="!preview.valid">{{ t('teams.invitePage.invalidDescription') }}</p>
      <RouterLink v-else-if="!auth.isAuthenticated" :to="{ path: '/login', query: { redirect: route.fullPath } }" class="atelier-btn atelier-btn-primary px-4 py-2">{{ t('teams.invitePage.signInToJoin') }}</RouterLink>
      <UiButton v-else :loading="joining" @click="join">{{ t('teams.invitePage.acceptAndJoin') }}</UiButton>
    </section>
  </div>
</template>
