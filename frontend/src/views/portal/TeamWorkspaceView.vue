<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { TabsContent } from 'reka-ui'
import { UiButton, UiTabs } from '@/ui'
import PortalPageHeader from '@/components/portal/PortalPageHeader.vue'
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
const store = useTeamsStore()
const id = computed(() => Number(route.params.id))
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

watch(id, () => {
  team.value = undefined
  tab.value = 'overview'
  void refresh()
}, { immediate: true })
</script>

<template>
  <div class="min-w-0 space-y-5 text-[var(--atelier-ink)]">
    <PortalPageHeader :title="team?.name ?? t('teams.workspace.title')" :description="team?.description">
      <RouterLink to="/teams" class="atelier-btn atelier-btn-secondary h-9 px-4 text-sm">{{ t('teams.workspace.backToList') }}</RouterLink>
    </PortalPageHeader>
    <p v-if="loading && !team" role="status">{{ t('common.loading') }}</p>
    <p v-if="error" role="alert" class="text-sm text-[var(--atelier-err)]">{{ error }} <UiButton variant="ghost" @click="refresh">{{ t('common.tryAgain') }}</UiButton></p>
    <template v-if="team">
      <p v-if="team.status === 'disabled'" role="status" class="atelier-surface px-4 py-3 text-sm">{{ t('teams.workspace.disabledNotice') }}</p>
      <UiTabs :key="team.id" v-model="tab" :tabs="tabs" :aria-label="t('teams.workspace.tabsLabel')">
        <TabsContent value="overview" class="mt-4 space-y-4">
          <dl class="atelier-surface grid grid-cols-2 gap-4 p-4 text-sm lg:grid-cols-4">
            <div><dt>{{ t('teams.overview.membersLabel') }}</dt><dd class="mt-1 text-lg font-semibold tabular-nums">{{ team.member_count }} / {{ team.max_members }}</dd></div>
            <div><dt>{{ t('teams.members.roleLabel') }}</dt><dd class="mt-1 text-lg font-semibold">{{ t(`teams.roles.${team.my_role}`) }}</dd></div>
            <div v-if="keyCount != null"><dt>{{ t('teams.overview.keysLabel') }}</dt><dd class="mt-1 text-lg font-semibold tabular-nums">{{ keyCount }} / {{ team.max_api_keys }}</dd></div>
            <div v-if="team.balance != null"><dt>{{ t('teams.billing.availableBalance') }}</dt><dd class="mt-1 text-lg font-semibold tabular-nums">{{ formatTeamUsd(team.balance) }}</dd></div>
            <div v-if="team.frozen_balance != null"><dt>{{ t('teams.billing.frozenBalance') }}</dt><dd class="tabular-nums">{{ formatTeamUsd(team.frozen_balance) }}</dd></div>
            <div v-if="team.daily_usage_usd != null"><dt>{{ t('teams.fields.dailyLimitUsd') }}</dt><dd class="tabular-nums">{{ formatTeamUsd(team.daily_usage_usd) }} / {{ team.daily_limit_usd == null ? t('teams.common.unlimited') : formatTeamUsd(team.daily_limit_usd) }}</dd></div>
            <div v-if="team.monthly_usage_usd != null"><dt>{{ t('teams.fields.monthlyLimitUsd') }}</dt><dd class="tabular-nums">{{ formatTeamUsd(team.monthly_usage_usd) }} / {{ team.monthly_limit_usd == null ? t('teams.common.unlimited') : formatTeamUsd(team.monthly_limit_usd) }}</dd></div>
          </dl>
          <TeamUsagePanel v-if="team.status === 'active'" :team-id="team.id" overview />
        </TabsContent>
        <TabsContent value="members" class="mt-4"><TeamMembersPanel :team="team" @changed="refresh" /></TabsContent>
        <TabsContent value="keys" class="mt-4"><TeamKeysPanel :team="team" @changed="refresh" /></TabsContent>
        <TabsContent value="usage" class="mt-4"><TeamUsagePanel :team-id="team.id" /></TabsContent>
        <TabsContent v-if="canManage" value="billing" class="mt-4"><TeamWalletPanel :team="team" @changed="refresh" /></TabsContent>
        <TabsContent value="settings" class="mt-4"><TeamSettingsPanel :team="team" @changed="refresh" /></TabsContent>
      </UiTabs>
    </template>
  </div>
</template>
