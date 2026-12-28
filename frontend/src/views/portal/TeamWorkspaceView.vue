<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { TabsContent } from 'reka-ui'
import { UiButton, UiSelect, UiTabs } from '@/ui'
import Icon from '@/components/icons/Icon.vue'
import TeamUsagePanel from '@/components/portal/teams/TeamUsagePanel.vue'
import TeamMembersPanel from '@/components/portal/teams/TeamMembersPanel.vue'
import TeamKeysPanel from '@/components/portal/teams/TeamKeysPanel.vue'
import TeamWalletPanel from '@/components/portal/teams/TeamWalletPanel.vue'
import TeamSettingsPanel from '@/components/portal/teams/TeamSettingsPanel.vue'
import { teamsAPI } from '@/api/teams'
import { useTeamsStore } from '@/stores/teams'
import type { TeamDetail } from '@/types/teams'
import { extractTeamErrorMessage, formatTeamUsd } from '@/utils/teamFormat'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const store = useTeamsStore()
const id = computed(() => Number(route.params.id))
const switchError = ref('')
const otherTeams = computed(() => store.myTeams
  .filter(item => item.id !== id.value)
  .map(item => ({ value: item.id, label: `${item.name} (#${item.id})` })))
const team = ref<TeamDetail>()
const keyCount = ref<number>()
const tab = ref('overview')
const error = ref('')
const loading = ref(false)
const canManage = computed(() => team.value?.my_role === 'owner' || team.value?.my_role === 'admin')
const tabs = computed(() => ['overview', 'members', 'keys', 'usage', ...(canManage.value ? ['billing'] : []), 'settings']
  .map(value => ({ value, label: t(`teams.tabs.${value}`) })))
let loadVersion = 0

async function refresh() {
  const currentId = id.value
  const version = ++loadVersion
  error.value = ''
  keyCount.value = undefined
  if (!Number.isSafeInteger(currentId) || currentId <= 0) {
    error.value = t('teams.workspace.invalidId')
    loading.value = false
    return
  }
  loading.value = true
  try {
    const detail = await teamsAPI.getTeamDetail(currentId)
    if (version !== loadVersion) return
    team.value = detail
    store.setActiveTeamId(currentId)
    if (!tabs.value.some(item => item.value === tab.value)) tab.value = 'overview'
    if (canManage.value && detail.status === 'active') {
      void teamsAPI.listTeamAPIKeys(currentId, { page: 1, page_size: 1 }).then(result => {
        if (version === loadVersion) keyCount.value = result.total
      }).catch(() => { /* Key count is optional on the overview. */ })
    }
  } catch (err) {
    if (version === loadVersion) error.value = extractTeamErrorMessage(err, t('teams.workspace.loadFailed'))
  } finally {
    if (version === loadVersion) loading.value = false
  }
}

async function loadTeams() {
  switchError.value = ''
  try {
    await store.fetchMyTeams()
  } catch (err) {
    switchError.value = extractTeamErrorMessage(err, t('teams.states.loadFailed'))
  }
}

onMounted(() => {
  if (!store.loaded && !store.loading) void loadTeams()
})

watch(id, () => {
  team.value = undefined
  tab.value = 'overview'
  void refresh()
}, { immediate: true })
</script>

<template>
  <div class="desk-page min-w-0 space-y-6">
    <header class="flex flex-wrap items-start justify-between gap-4">
      <div class="min-w-0 flex-1 basis-72 [overflow-wrap:anywhere]">
        <div class="flex flex-wrap items-baseline gap-x-3 gap-y-2">
          <h1 class="desk-heading">{{ team?.name ?? t('teams.workspace.title') }}</h1>
          <template v-if="team">
            <span class="text-sm tabular-nums text-[var(--atelier-ink-muted)]">#{{ team.id }}</span>
            <span class="text-sm text-[var(--atelier-ink-secondary)]">{{ t(`teams.roles.${team.my_role}`) }}</span>
            <span v-if="team.my_status !== 'active'" class="text-sm text-[var(--atelier-err)]">{{ t(`teams.memberStatus.${team.my_status}`) }}</span>
          </template>
        </div>
        <p v-if="team?.description" class="desk-lead mt-2">{{ team.description }}</p>
      </div>
      <div class="desk-toolbar">
        <RouterLink to="/teams" class="atelier-btn atelier-btn-ghost h-9 px-3 text-sm">{{ t('teams.workspace.backToList') }}</RouterLink>
        <div v-if="team && otherTeams.length" class="w-40 max-w-full">
          <UiSelect
            :model-value="null"
            :options="otherTeams"
            :placeholder="t('teams.workspace.switchTeam')"
            :aria-label="t('teams.workspace.switchTeam')"
            @update:model-value="typeof $event === 'number' && router.push(`/teams/${$event}`)"
          />
        </div>
      </div>
    </header>
    <div v-if="switchError" class="desk-toolbar text-sm text-[var(--atelier-err)]">
      <p role="alert">{{ switchError }}</p>
      <UiButton variant="ghost" @click="loadTeams">{{ t('common.tryAgain') }}</UiButton>
    </div>
    <p v-if="loading && !team" role="status">{{ t('common.loading') }}</p>
    <div v-if="error" class="flex flex-wrap items-center gap-2 text-sm text-[var(--atelier-err)]">
      <p role="alert" class="min-w-0 [overflow-wrap:anywhere]">{{ error }}</p>
      <UiButton variant="ghost" @click="refresh">{{ t('common.tryAgain') }}</UiButton>
    </div>
    <template v-if="team">
      <p v-if="team.status === 'disabled'" role="status" class="text-sm text-[var(--atelier-err)]">{{ t('teams.workspace.disabledNotice') }}</p>
      <UiTabs class="workspace-tabs min-w-0" :key="team.id" v-model="tab" :tabs="tabs" :aria-label="t('teams.workspace.tabsLabel')">
        <TabsContent value="overview" class="mt-6 space-y-6">
          <dl class="team-summary atelier-surface p-5">
            <div data-metric="members">
              <dt><Icon name="users" size="sm" aria-hidden="true" />{{ t('teams.overview.membersLabel') }}</dt>
              <dd>{{ team.member_count }} / {{ team.max_members }}</dd>
            </div>
            <div v-if="keyCount != null" data-metric="keys">
              <dt><Icon name="key" size="sm" aria-hidden="true" />{{ t('teams.overview.keysLabel') }}</dt>
              <dd>{{ keyCount }} / {{ team.max_api_keys }}</dd>
            </div>
            <div v-if="team.balance != null" data-metric="balance">
              <dt><Icon name="creditCard" size="sm" aria-hidden="true" />{{ t('teams.billing.availableBalance') }}</dt>
              <dd>{{ formatTeamUsd(team.balance) }}</dd>
            </div>
            <div v-if="team.frozen_balance != null" data-metric="frozen">
              <dt><Icon name="lock" size="sm" aria-hidden="true" />{{ t('teams.billing.frozenBalance') }}</dt>
              <dd>{{ formatTeamUsd(team.frozen_balance) }}</dd>
            </div>
            <div v-if="team.daily_usage_usd != null" data-metric="daily">
              <dt><Icon name="chart" size="sm" aria-hidden="true" />{{ t('teams.fields.dailyLimitUsd') }}</dt>
              <dd>{{ formatTeamUsd(team.daily_usage_usd) }} / {{ team.daily_limit_usd == null ? t('teams.common.unlimited') : formatTeamUsd(team.daily_limit_usd) }}</dd>
            </div>
            <div v-if="team.monthly_usage_usd != null" data-metric="monthly">
              <dt><Icon name="trendingUp" size="sm" aria-hidden="true" />{{ t('teams.fields.monthlyLimitUsd') }}</dt>
              <dd>{{ formatTeamUsd(team.monthly_usage_usd) }} / {{ team.monthly_limit_usd == null ? t('teams.common.unlimited') : formatTeamUsd(team.monthly_limit_usd) }}</dd>
            </div>
          </dl>
          <TeamUsagePanel v-if="team.status === 'active'" class="desk-section" :team-id="team.id" overview />
        </TabsContent>
        <TabsContent value="members" class="atelier-surface mt-4 p-4"><TeamMembersPanel :team="team" @changed="refresh" /></TabsContent>
        <TabsContent value="keys" class="atelier-surface mt-4 p-4"><TeamKeysPanel :team="team" @changed="refresh" /></TabsContent>
        <TabsContent value="usage" class="atelier-surface mt-4 p-4"><TeamUsagePanel :team-id="team.id" /></TabsContent>
        <TabsContent v-if="canManage" value="billing" class="atelier-surface mt-4 p-4"><TeamWalletPanel :team="team" @changed="refresh" /></TabsContent>
        <TabsContent value="settings" class="atelier-surface mt-4 p-4"><TeamSettingsPanel :team="team" :key-count="keyCount" @changed="refresh" /></TabsContent>
      </UiTabs>
    </template>
  </div>
</template>

<style scoped>
h1 {
  min-width: 0;
  overflow-wrap: anywhere;
  text-wrap: balance;
}
.workspace-tabs :deep(.atelier-tabs-list) {
  flex-wrap: nowrap;
  max-width: 100%;
  gap: 0 24px;
}
.team-summary {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 24px;
  overflow-wrap: anywhere;
}
.team-summary dt {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--atelier-ink-muted);
  font-size: 12px;
  font-weight: 500;
}
.team-summary dd {
  margin-top: 8px;
  font-size: 18px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.team-summary dt :deep(svg) { color: var(--atelier-accent-text); }
.team-summary [data-metric='balance'] dd { color: var(--atelier-accent-text); }
.team-summary [data-metric='frozen'] dd { color: var(--atelier-warn); }
@media (max-width: 767px) {
  .workspace-tabs :deep(.atelier-tabs-list) {
    gap: 0 12px;
  }
  .team-summary {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 16px;
  }
}
</style>
