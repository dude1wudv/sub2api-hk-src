<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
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
const sortedMembers = computed(() => [...(summary.value?.members ?? [])].sort((a, b) => b.actual_cost - a.actual_cost))
const memberTokens = (member: TeamUsageSummary['members'][number]) => member.input_tokens + member.output_tokens + member.cache_tokens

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
    <form v-if="!overview" class="desk-toolbar !items-end" @submit.prevent="load()">
      <label class="min-w-0 flex-1 basis-36 sm:max-w-48">
        <span class="input-label">{{ t('teams.usage.startDate') }}</span>
        <input v-model="start" type="date" :max="end || undefined" class="atelier-input block" />
      </label>
      <label class="min-w-0 flex-1 basis-36 sm:max-w-48">
        <span class="input-label">{{ t('teams.usage.endDate') }}</span>
        <input v-model="end" type="date" :min="start || undefined" class="atelier-input block" />
      </label>
      <UiButton type="submit" :loading="loading">{{ t('admin.teams.detail.applyUsageFilter') }}</UiButton>
    </form>
    <p v-if="loading && !summary" role="status">{{ t('common.loading') }}</p>
    <div v-if="error" class="flex flex-wrap items-center gap-2 text-sm text-[var(--atelier-err)]">
      <p role="alert" class="min-w-0 [overflow-wrap:anywhere]">{{ error }}</p>
      <UiButton variant="ghost" @click="load()">{{ t('common.tryAgain') }}</UiButton>
    </div>
    <div v-if="summary" class="space-y-4">
      <dl class="grid grid-cols-2 gap-3 text-sm [overflow-wrap:anywhere] sm:grid-cols-3">
        <div><dt class="text-xs font-medium text-[var(--atelier-ink-muted)]">{{ t('teams.usage.totalRequests') }}</dt><dd class="mt-2 font-medium tabular-nums">{{ summary.requests }}</dd></div>
        <div><dt class="text-xs font-medium text-[var(--atelier-ink-muted)]">{{ t('teams.usage.totalTokens') }}</dt><dd class="mt-2 font-medium tabular-nums">{{ summary.input_tokens + summary.output_tokens + summary.cache_tokens }}</dd></div>
        <div><dt class="text-xs font-medium text-[var(--atelier-ink-muted)]">{{ t('teams.usage.actualCost') }}</dt><dd class="mt-2 font-medium tabular-nums">{{ formatTeamUsd(summary.actual_cost, 4) }}</dd></div>
      </dl>
      <h2 class="pt-2 font-semibold">{{ t('teams.usage.breakdownTitle') }}</h2>
      <p v-if="!summary.members?.length" class="text-sm text-[var(--atelier-ink-muted)]">{{ t('teams.usage.noData') }}</p>
      <div v-else>
        <div class="grid gap-3 md:hidden" :aria-label="t('teams.usage.breakdownTitle')">
          <article
            v-for="member in sortedMembers.slice(0, overview ? 5 : undefined)"
            :key="member.user_id"
            class="atelier-surface-subtle min-w-0 space-y-3 p-3.5"
          >
            <header class="flex min-w-0 items-start justify-between gap-3">
              <div class="min-w-0">
                <p class="break-words font-medium">{{ member.username || member.email || `#${member.user_id}` }}</p>
                <p class="mt-1 font-mono text-[11px] text-[var(--atelier-ink-muted)]">#{{ member.user_id }}</p>
              </div>
              <strong class="shrink-0 font-mono text-sm tabular-nums text-[var(--atelier-accent-text)]">{{ formatTeamUsd(member.actual_cost, 4) }}</strong>
            </header>
            <dl class="grid grid-cols-2 gap-x-4 gap-y-2 border-t border-[var(--atelier-border-subtle)] pt-3 text-xs">
              <div>
                <dt class="text-[var(--atelier-ink-muted)]">{{ t('teams.usage.columns.requests') }}</dt>
                <dd class="mt-1 font-mono font-medium tabular-nums">{{ member.requests }}</dd>
              </div>
              <div>
                <dt class="text-[var(--atelier-ink-muted)]">{{ t('teams.usage.columns.totalTokens') }}</dt>
                <dd class="mt-1 font-mono font-medium tabular-nums">{{ memberTokens(member) }}</dd>
              </div>
            </dl>
          </article>
        </div>
        <div class="hidden overflow-x-auto md:block">
          <table class="desk-table w-full table-fixed tabular-nums [overflow-wrap:anywhere]" :aria-label="t('teams.usage.breakdownTitle')">
            <thead>
              <tr>
                <th scope="col">{{ t('teams.usage.columns.member') }}</th>
                <th scope="col" class="!text-right">{{ t('teams.usage.columns.requests') }}</th>
                <th scope="col" class="!text-right">{{ t('teams.usage.columns.actualCost') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="member in sortedMembers.slice(0, overview ? 5 : undefined)" :key="member.user_id">
                <td class="font-medium">{{ member.username || member.email || `#${member.user_id}` }}</td>
                <td class="text-right">{{ member.requests }}</td>
                <td class="text-right">{{ formatTeamUsd(member.actual_cost, 4) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
    <div v-if="!overview && (summary || logs.length)" class="space-y-4">
      <h2 class="font-semibold">{{ t('teams.usage.logsTitle') }}</h2>
      <p v-if="!logs.length" class="text-sm text-[var(--atelier-ink-muted)]">{{ t('teams.usage.noLogs') }}</p>
      <div v-else>
        <div class="grid gap-3 md:hidden" :aria-label="t('teams.usage.logsTitle')">
          <article v-for="log in logs" :key="log.id" class="atelier-surface-subtle min-w-0 space-y-2.5 p-3.5 text-xs">
            <header class="flex items-start justify-between gap-3">
              <time class="shrink-0 text-[var(--atelier-ink-muted)]">{{ formatTeamDateTime(log.created_at) }}</time>
              <strong class="shrink-0 font-mono tabular-nums">{{ formatTeamUsd(log.actual_cost, 4) }}</strong>
            </header>
            <p class="break-words font-medium">{{ log.model }}</p>
            <p class="font-mono text-[var(--atelier-ink-secondary)]">{{ t('teams.usage.columns.member') }} #{{ log.user_id }}</p>
          </article>
        </div>
        <div class="hidden overflow-x-auto md:block" tabindex="0" role="region" :aria-label="t('teams.usage.logsTitle')">
          <table class="desk-table min-w-[30rem] tabular-nums">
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
