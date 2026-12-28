<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { TabsContent } from 'reka-ui'
import { UiButton, UiCheckbox, UiDrawer, UiSelect, UiTabs } from '@/ui'
import Pagination from '@/components/common/Pagination.vue'
import PortalDialog from '@/components/portal/PortalDialog.vue'
import TeamWalletPanel from '@/components/portal/teams/TeamWalletPanel.vue'
import TeamUsagePanel from '@/components/portal/teams/TeamUsagePanel.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import { adminTeamsAPI } from '@/api/admin/teams'
import { useStepUp, isStepUpCancelled } from '@/composables/useStepUp'
import type { TeamAdminDetail, TeamAdminListItem, TeamDetail, TeamMember, TeamStatus } from '@/types/teams'
import { extractTeamErrorMessage, formatTeamUsd } from '@/utils/teamFormat'

const { t } = useI18n()
const stepUp = useStepUp()
const filters = reactive({ search: '', owner: '' as number | '', status: '' as TeamStatus | '', includeDeleted: false })
const applied = ref({ ...filters })
const rows = ref<TeamAdminListItem[]>([])
const total = ref(0)
const page = ref(1)
const loading = ref(false)
const detailLoading = ref(false)
const busy = ref(false)
const error = ref('')
const detailError = ref('')
const actionError = ref('')
const selected = ref<TeamAdminListItem>()
const detail = ref<TeamAdminDetail>()
const tab = ref('members')
const refreshKey = ref(0)
const action = ref<'balance' | 'status' | 'dissolve' | 'remove'>()
const member = ref<TeamMember>()
const amount = ref<number | ''>('')
const note = ref('')
const refId = ref('')
const lastAdjustment = ref('')
const adjustmentRef = ref('')
let detailVersion = 0
const tabs = computed(() => ['members', 'usage', 'ledger'].map(value => ({ value, label: t(`admin.teams.detail.tabs.${value}`) })))
const statuses = computed(() => [
  { value: 'all', label: t('admin.teams.filters.allStatus') },
  ...['active', 'disabled'].map(value => ({ value, label: t(`admin.teams.status.${value}`) })),
])
const nextStatus = computed(() => selected.value?.status === 'active' ? 'disabled' : 'active')
const ledgerTeam = computed<TeamDetail | undefined>(() => detail.value && ({
  ...detail.value.team, member_count: detail.value.member_count, my_role: 'owner', my_status: 'active', my_quota_limit: 0, my_quota_used: 0,
}))
const actionTitle = computed(() => {
  if (action.value === 'status') return t(`admin.teams.statusDialog.${nextStatus.value === 'active' ? 'enableTitle' : 'disableTitle'}`)
  if (action.value === 'dissolve') return t('admin.teams.actions.dissolve')
  if (action.value === 'remove') return t('teams.members.removeConfirmTitle')
  return t('admin.teams.balanceDialog.title')
})

async function load(nextPage = 1) {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    const query = applied.value
    const data = await adminTeamsAPI.list({ page: nextPage, page_size: 20, search: query.search.trim() || undefined,
      status: query.status || undefined, owner_user_id: query.owner || undefined, include_deleted: query.includeDeleted })
    rows.value = data.items ?? []
    total.value = data.total
    page.value = nextPage
  } catch (err) {
    error.value = extractTeamErrorMessage(err, t('admin.teams.states.loadFailed'))
  } finally {
    loading.value = false
  }
}
function search() {
  applied.value = { ...filters }
  void load()
}
async function loadDetail(row: TeamAdminListItem, resetTab = true) {
  const version = ++detailVersion
  selected.value = row
  if (resetTab) {
    detail.value = undefined
    tab.value = 'members'
  }
  detailLoading.value = true
  detailError.value = ''
  try {
    const result = await adminTeamsAPI.getById(row.id)
    if (version !== detailVersion) return
    detail.value = result
    selected.value = { ...row, ...result.team }
    refreshKey.value += 1
  } catch (err) {
    if (version === detailVersion) detailError.value = extractTeamErrorMessage(err, t('admin.teams.detail.loadFailed'))
  } finally {
    if (version === detailVersion) detailLoading.value = false
  }
}
function closeDrawer() {
  detailVersion += 1
  selected.value = undefined
  detail.value = undefined
}
function openAction(mode: NonNullable<typeof action.value>, target?: TeamMember) {
  action.value = mode
  member.value = target
  amount.value = ''
  note.value = ''
  refId.value = ''
  lastAdjustment.value = ''
  actionError.value = ''
}
async function submit() {
  const row = selected.value
  const mode = action.value
  const target = member.value
  if (!row || !mode || busy.value) return
  const numericAmount = amount.value
  if (mode === 'balance' && (typeof numericAmount !== 'number' || !Number.isFinite(numericAmount) || numericAmount === 0)) return
  busy.value = true
  actionError.value = ''
  try {
    if (mode === 'balance' && typeof numericAmount === 'number') {
      const memo = note.value.trim()
      if (!memo) return
      const attempt = JSON.stringify([numericAmount, memo])
      if (lastAdjustment.value !== attempt) {
        adjustmentRef.value = crypto.randomUUID()
        lastAdjustment.value = attempt
      }
      const payload = { amount: numericAmount, note: memo, ref_id: refId.value.trim() || adjustmentRef.value }
      await stepUp.run(() => adminTeamsAPI.adjustBalance(row.id, payload))
    } else if (mode === 'status') {
      const status = nextStatus.value
      await stepUp.run(() => adminTeamsAPI.setStatus(row.id, status))
    } else if (mode === 'remove' && target) {
      await stepUp.run(() => adminTeamsAPI.removeMember(row.id, target.user_id))
    } else if (mode === 'dissolve') {
      await stepUp.run(() => adminTeamsAPI.dissolve(row.id))
      closeDrawer()
    }
    action.value = undefined
    await Promise.all([load(page.value), selected.value?.id === row.id ? loadDetail(row, false) : undefined])
  } catch (err) {
    if (!isStepUpCancelled(err)) actionError.value = extractTeamErrorMessage(err, t('admin.teams.states.actionFailed'))
  } finally {
    busy.value = false
  }
}
onMounted(() => load())
</script>

<template>
  <div class="min-w-0 space-y-4 text-[var(--atelier-ink)]">
    <form class="atelier-surface flex flex-wrap items-end gap-3 p-4" @submit.prevent="search">
      <label class="min-w-0 basis-full sm:flex-1 sm:basis-56">
        <span class="input-label">{{ t('common.search') }}</span>
        <input v-model="filters.search" :placeholder="t('admin.teams.filters.searchPlaceholder')" class="atelier-input block" />
      </label>
      <label class="min-w-0 flex-1 basis-32 sm:flex-none sm:basis-36">
        <span class="input-label">{{ t('admin.teams.filters.ownerId') }}</span>
        <input v-model.number="filters.owner" type="number" min="1" class="atelier-input block" />
      </label>
      <div class="min-w-0 flex-1 basis-32 sm:flex-none sm:basis-36">
        <label for="admin-team-status" class="input-label">{{ t('teams.fields.status') }}</label>
        <UiSelect id="admin-team-status" :model-value="filters.status || 'all'" :options="statuses" @update:model-value="filters.status = $event === 'active' || $event === 'disabled' ? $event : ''" />
      </div>
      <div class="flex min-w-0 flex-wrap items-center gap-3">
        <UiCheckbox v-model="filters.includeDeleted" :label="t('admin.teams.filters.includeDeleted')" />
        <UiButton type="submit" class="!h-[38px]" :loading="loading">{{ t('admin.teams.detail.applyUsageFilter') }}</UiButton>
      </div>
    </form>
    <div v-if="error" class="flex flex-wrap items-center gap-2 text-sm text-[var(--atelier-err)]">
      <p role="alert" class="min-w-0 [overflow-wrap:anywhere]">{{ error }}</p>
      <UiButton variant="ghost" @click="load(page)">{{ t('common.tryAgain') }}</UiButton>
    </div>
    <section class="atelier-surface min-w-0" :aria-busy="loading">
      <p v-if="!rows.length" class="p-4 text-sm text-[var(--atelier-ink-muted)]" role="status">
        {{ t(loading ? 'common.loading' : 'admin.teams.empty.title') }}
      </p>
      <div v-else class="overflow-x-auto" tabindex="0" role="region" :aria-label="t('admin.teams.title')">
        <table class="atelier-table min-w-[40rem]">
          <thead>
            <tr>
              <th scope="col">{{ t('admin.teams.columns.team') }}</th>
              <th scope="col">{{ t('admin.teams.columns.owner') }}</th>
              <th scope="col" class="!text-right">{{ t('admin.teams.columns.members') }}</th>
              <th scope="col" class="!text-right">{{ t('admin.teams.columns.keys') }}</th>
              <th scope="col" class="!text-right">{{ t('admin.teams.columns.balance') }}</th>
              <th scope="col">{{ t('admin.teams.columns.status') }}</th>
              <th scope="col" class="!text-right">{{ t('admin.teams.columns.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in rows" :key="row.id">
              <td><span class="block max-w-64 font-medium [overflow-wrap:anywhere]">{{ row.name }}</span></td>
              <td><span class="block max-w-64 [overflow-wrap:anywhere]">{{ row.owner_email || row.owner_username || `#${row.owner_user_id}` }}</span></td>
              <td class="text-right tabular-nums">{{ row.member_count }}</td>
              <td class="text-right tabular-nums">{{ row.api_key_count }}</td>
              <td class="whitespace-nowrap text-right tabular-nums">{{ formatTeamUsd(row.balance) }}</td>
              <td>{{ t(row.deleted_at ? 'admin.teams.badges.deleted' : `admin.teams.status.${row.status}`) }}</td>
              <td class="text-right">
                <UiButton size="sm" variant="secondary" @click="loadDetail(row)">{{ t('admin.teams.actions.detail') }}</UiButton>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <Pagination v-if="total > 20" class="p-4" :total="total" :page="page" :page-size="20" :show-page-size-selector="false" @update:page="load" />
    </section>

    <UiDrawer :open="!!selected && !action" :title="t('admin.teams.detail.title')" width="xl" @close="closeDrawer">
      <h3 v-if="selected" class="mb-4 text-lg font-semibold [overflow-wrap:anywhere]">{{ selected.name }}</h3>
      <p v-if="detailLoading" role="status">{{ t('common.loading') }}</p>
      <div v-if="detailError" class="flex flex-wrap items-center gap-2 text-sm text-[var(--atelier-err)]">
        <p role="alert" class="min-w-0 [overflow-wrap:anywhere]">{{ detailError }}</p>
        <UiButton v-if="selected" variant="ghost" @click="loadDetail(selected, false)">{{ t('common.tryAgain') }}</UiButton>
      </div>
      <div v-if="detail && selected" class="min-w-0 space-y-4">
        <dl class="grid gap-3 text-sm [overflow-wrap:anywhere] sm:grid-cols-2">
          <div>
            <dt class="text-[var(--atelier-ink-muted)]">{{ t('admin.teams.detail.ownerLabel') }}</dt>
            <dd class="mt-1 font-medium">{{ detail.owner_email || detail.owner_username || `#${detail.team.owner_user_id}` }}</dd>
          </div>
          <div>
            <dt class="text-[var(--atelier-ink-muted)]">{{ t('admin.teams.detail.balanceLabel') }}</dt>
            <dd class="mt-1 font-medium tabular-nums">{{ formatTeamUsd(detail.team.balance) }}</dd>
            <dd class="text-[var(--atelier-ink-muted)] tabular-nums">{{ t('admin.teams.frozenShort', { amount: formatTeamUsd(detail.team.frozen_balance) }) }}</dd>
          </div>
        </dl>
        <p v-if="selected.deleted_at" class="text-sm text-[var(--atelier-ink-muted)]">{{ t('admin.teams.detail.deletedReadOnly') }}</p>
        <div v-else class="flex flex-wrap gap-2">
          <UiButton variant="secondary" @click="openAction('balance')">{{ t('admin.teams.actions.adjustBalance') }}</UiButton>
          <UiButton variant="secondary" @click="openAction('status')">{{ t(nextStatus === 'active' ? 'admin.teams.actions.enable' : 'admin.teams.actions.disable') }}</UiButton>
          <UiButton variant="danger" @click="openAction('dissolve')">{{ t('admin.teams.actions.dissolve') }}</UiButton>
        </div>
        <UiTabs class="min-w-0 [&_.atelier-tabs-list]:flex-wrap [&_.atelier-tabs-list]:gap-x-4 [&_.atelier-tabs-list]:gap-y-0" v-model="tab" :tabs="tabs" :aria-label="t('admin.teams.detail.tabsLabel')">
          <TabsContent value="members" class="mt-3">
            <p v-if="!detail.members?.length" class="text-sm">{{ t('admin.teams.detail.noMembers') }}</p>
            <ul v-else class="grid gap-3 md:block md:divide-y md:divide-[var(--atelier-border)] md:gap-0">
              <li v-for="item in detail.members" :key="item.id" class="atelier-surface flex flex-col items-stretch gap-3 p-4 text-sm sm:flex-row sm:items-center sm:justify-between md:rounded-none md:border-0 md:bg-transparent md:p-3 md:shadow-none">
                <div class="min-w-0 flex-1 basis-48 space-y-1 [overflow-wrap:anywhere]">
                  <p class="font-medium">{{ item.email || item.username || `#${item.user_id}` }}</p>
                  <p class="text-[var(--atelier-ink-muted)] tabular-nums">{{ t(`teams.roles.${item.role}`) }} / {{ t(`teams.memberStatus.${item.status}`) }} / {{ formatTeamUsd(item.quota_used) }}</p>
                </div>
                <UiButton v-if="!selected.deleted_at && item.role !== 'owner' && item.status !== 'removed'" size="sm" variant="secondary" class="shrink-0 sm:ml-auto" @click="openAction('remove', item)">{{ t('teams.members.remove') }}</UiButton>
              </li>
            </ul>
          </TabsContent>
          <TabsContent value="usage" class="mt-3"><TeamUsagePanel :key="refreshKey" :team-id="selected.id" admin /></TabsContent>
          <TabsContent value="ledger" class="mt-3"><TeamWalletPanel v-if="ledgerTeam" :key="refreshKey" :team="ledgerTeam" admin /></TabsContent>
        </UiTabs>
      </div>
    </UiDrawer>
    <PortalDialog :open="!!action && !stepUp.visible.value" :title="actionTitle" @close="!busy && (action = undefined)">
      <form v-if="action && selected" class="space-y-3" @submit.prevent="submit">
        <template v-if="action === 'balance'">
          <p class="text-sm">{{ t('admin.teams.balanceDialog.amountHint') }}</p>
          <label class="block">
            <span class="input-label">{{ t('admin.teams.balanceDialog.amountLabel') }}</span>
            <input v-model.number="amount" required type="number" step="0.00000001" min="-1000000000" max="1000000000" class="atelier-input block" />
          </label>
          <label class="block">
            <span class="input-label">{{ t('admin.teams.balanceDialog.noteLabel') }}</span>
            <input v-model="note" required maxlength="500" class="atelier-input block" />
          </label>
          <label class="block">
            <span class="input-label">{{ t('admin.teams.balanceDialog.refIdLabel') }}</span>
            <input v-model="refId" maxlength="128" class="atelier-input block" />
          </label>
        </template>
        <p v-else-if="action === 'status'">{{ t(`admin.teams.statusDialog.${nextStatus === 'active' ? 'enableMessage' : 'disableMessage'}`, { name: selected.name }) }}</p>
        <p v-else-if="action === 'dissolve'">{{ t('teams.settings.dissolveDescription') }}</p>
        <p v-else-if="member">{{ t('teams.members.removeConfirmMessage', { name: member.email || member.username }) }}</p>
        <p v-if="actionError" role="alert" class="text-[var(--atelier-err)]">{{ actionError }}</p>
        <div class="flex justify-end">
          <UiButton type="submit" :loading="busy" :variant="action === 'dissolve' || action === 'remove' ? 'danger' : 'primary'">{{ action === 'balance' ? t('admin.teams.balanceDialog.submit') : actionTitle }}</UiButton>
        </div>
      </form>
    </PortalDialog>
    <TotpStepUpDialog :controller="stepUp" />
  </div>
</template>
