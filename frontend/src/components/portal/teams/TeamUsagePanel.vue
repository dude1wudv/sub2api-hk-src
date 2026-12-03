<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { UiButton } from '@/ui'
import Pagination from '@/components/common/Pagination.vue'
import { teamsAPI } from '@/api/teams'
import { adminTeamsAPI } from '@/api/admin/teams'
import type { TeamUsageLog, TeamUsageSummary } from '@/types/teams'
import { extractTeamErrorMessage, formatTeamDateTime, formatTeamUsd } from '@/utils/teamFormat'

const props = defineProps<{ teamId: number; overview?: boolean; admin?: boolean }>()
const { t } = useI18n()
const page = ref(1)
const total = ref(0)
const pageSize = 20
const start = ref('')
const end = ref('')
const summary = ref<TeamUsageSummary>()
const logs = ref<TeamUsageLog[]>([])
const loading = ref(false)
const error = ref('')

async function load(nextPage = 1, withSummary = true) {
  if (loading.value) return
  loading.value = true
  error.value = ''
  const params = { start_date: start.value || undefined, end_date: end.value || undefined }
  try {
    const getSummary = props.admin ? adminTeamsAPI.getUsageSummary : teamsAPI.getTeamUsageSummary
    const getLogs = props.admin ? adminTeamsAPI.listUsage : teamsAPI.getTeamUsage
    const [stats, activity] = await Promise.all([
      withSummary ? getSummary(props.teamId, params) : undefined,
      props.overview ? undefined : getLogs(props.teamId, { ...params, page: nextPage, page_size: pageSize }),
    ])
    if (stats) summary.value = stats
    if (activity) {
      logs.value = activity.items ?? []
      total.value = activity.total
      page.value = nextPage
    }
  } catch (err) {
    error.value = extractTeamErrorMessage(err, t('teams.usage.loadFailed'))
  } finally {
    loading.value = false
  }
}
onMounted(() => load())
</script>

<template>
  <section class="min-w-0 space-y-4">
    <form v-if="!overview" class="atelier-surface flex flex-wrap items-end gap-3 p-4" @submit.prevent="load()">
      <label class="min-w-0 flex-1 basis-36 sm:max-w-48">
        <span class="input-label">{{ t('teams.usage.startDate') }}</span>
        <input v-model="start" type="date" :max="end || undefined" class="atelier-input block" />
      </label>
      <label class="min-w-0 flex-1 basis-36 sm:max-w-48">
        <span class="input-label">{{ t('teams.usage.endDate') }}</span>
        <input v-model="end" type="date" :min="start || undefined" class="atelier-input block" />
      </label>
      <UiButton type="submit" class="!h-[38px]" :loading="loading">{{ t('admin.teams.detail.applyUsageFilter') }}</UiButton>
    </form>
    <p v-if="loading && !summary" role="status">{{ t('common.loading') }}</p>
    <div v-if="error" class="flex flex-wrap items-center gap-2 text-sm text-[var(--atelier-err)]">
      <p role="alert" class="min-w-0 [overflow-wrap:anywhere]">{{ error }}</p>
      <UiButton variant="ghost" @click="load()">{{ t('common.tryAgain') }}</UiButton>
    </div>
    <div v-if="summary" class="atelier-surface space-y-3 p-4">
      <dl class="grid grid-cols-2 gap-3 text-sm [overflow-wrap:anywhere] sm:grid-cols-3">
        <div><dt class="text-[var(--atelier-ink-muted)]">{{ t('teams.usage.totalRequests') }}</dt><dd class="mt-1 font-semibold tabular-nums">{{ summary.requests }}</dd></div>
        <div><dt class="text-[var(--atelier-ink-muted)]">{{ t('teams.usage.totalTokens') }}</dt><dd class="mt-1 font-semibold tabular-nums">{{ summary.input_tokens + summary.output_tokens + summary.cache_tokens }}</dd></div>
        <div><dt class="text-[var(--atelier-ink-muted)]">{{ t('teams.usage.actualCost') }}</dt><dd class="mt-1 font-semibold tabular-nums">{{ formatTeamUsd(summary.actual_cost, 4) }}</dd></div>
      </dl>
      <h2 class="font-semibold">{{ t('teams.usage.breakdownTitle') }}</h2>
      <p v-if="!summary.members?.length" class="text-sm text-[var(--atelier-ink-muted)]">{{ t('teams.usage.noData') }}</p>
      <ul v-else class="divide-y divide-[var(--atelier-border)] text-sm">
        <li v-for="member in [...summary.members].sort((a, b) => b.actual_cost - a.actual_cost).slice(0, overview ? 5 : undefined)" :key="member.user_id" class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 py-3">
          <span class="min-w-0 flex-1 basis-40 font-medium [overflow-wrap:anywhere]">{{ member.username || member.email || `#${member.user_id}` }}</span>
          <span class="ml-auto text-right text-[var(--atelier-ink-muted)] tabular-nums">{{ t('teams.usage.requestsCount', { count: member.requests }) }} / {{ formatTeamUsd(member.actual_cost, 4) }}</span>
        </li>
      </ul>
    </div>
    <div v-if="!overview && (summary || logs.length)" class="atelier-surface space-y-3 p-4">
      <h2 class="font-semibold">{{ t('teams.usage.logsTitle') }}</h2>
      <p v-if="!logs.length" class="text-sm text-[var(--atelier-ink-muted)]">{{ t('teams.usage.noLogs') }}</p>
      <div v-else class="overflow-x-auto" tabindex="0" role="region" :aria-label="t('teams.usage.logsTitle')">
        <table class="atelier-table min-w-[30rem]">
          <thead>
            <tr>
              <th scope="col">{{ t('teams.usage.columns.time') }}</th>
              <th scope="col">{{ t('teams.usage.columns.model') }}</th>
              <th scope="col">{{ t('teams.usage.columns.member') }}</th>
              <th scope="col" class="!text-right">{{ t('teams.usage.columns.actualCost') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="log in logs" :key="log.id">
              <td class="whitespace-nowrap">{{ formatTeamDateTime(log.created_at) }}</td>
              <td><span class="block max-w-64 [overflow-wrap:anywhere]">{{ log.model }}</span></td>
              <td class="tabular-nums">{{ log.user_id }}</td>
              <td class="whitespace-nowrap text-right tabular-nums">{{ formatTeamUsd(log.actual_cost, 4) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <Pagination v-if="total > pageSize" :total="total" :page="page" :page-size="pageSize" :show-page-size-selector="false" @update:page="load($event, false)" />
    </div>
  </section>
</template>

<style scoped>
h2 {
  min-width: 0;
  overflow-wrap: break-word;
}
</style>
