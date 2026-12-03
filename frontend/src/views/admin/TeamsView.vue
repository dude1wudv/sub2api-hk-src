<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { TabsContent } from 'reka-ui'
import { UiButton, UiCheckbox, UiDrawer, UiSelect, UiTabs } from '@/ui'
import Pagination from '@/components/common/Pagination.vue'
import PortalPageHeader from '@/components/portal/PortalPageHeader.vue'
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
    <PortalPageHeader :title="t('admin.teams.title')" :description="t('admin.teams.description')" />
    <form class="atelier-surface flex flex-wrap items-end gap-3 p-4" @submit.prevent="search">
      <label class="text-sm">{{ t('teams.fields.name') }}<input v-model="filters.search" :placeholder="t('admin.teams.filters.searchPlaceholder')" class="atelier-input mt-1 block" /></label>
      <label class="text-sm">{{ t('admin.teams.filters.ownerId') }}<input v-model.number="filters.owner" type="number" min="1" class="atelier-input mt-1 block" /></label>
      <div class="min-w-36"><label for="admin-team-status" class="text-sm">{{ t('teams.fields.status') }}</label><UiSelect id="admin-team-status" :model-value="filters.status || 'all'" :options="statuses" @update:model-value="filters.status = $event === 'active' || $event === 'disabled' ? $event : ''" /></div>
      <UiCheckbox v-model="filters.includeDeleted" :label="t('admin.teams.filters.includeDeleted')" />
      <UiButton type="submit" class="focus-visible:ring-2 focus-visible:ring-[var(--atelier-accent)] active:translate-y-px disabled:cursor-not-allowed disabled:opacity-60" :loading="loading">{{ t('admin.teams.detail.applyUsageFilter') }}</UiButton>
    </form>
    <p v-if="error" role="alert" class="text-[var(--atelier-err)]">{{ error }} <UiButton variant="ghost" @click="load(page)">{{ t('common.tryAgain') }}</UiButton></p>
    <section class="atelier-surface p-4" :aria-busy="loading">
      <p v-if="!rows.length" class="text-sm text-[var(--atelier-ink-muted)]" role="status">{{ t(loading ? 'common.loading' : 'admin.teams.empty.title') }}</p>
      <div v-else class="overflow-x-auto">
        <table class="w-full text-left text-sm">
          <thead><tr><th v-for="column in ['team', 'owner', 'members', 'keys', 'balance', 'status', 'actions']" :key="column" scope="col" class="py-2 pr-4">{{ t(`admin.teams.columns.${column}`) }}</th></tr></thead>
          <tbody><tr v-for="row in rows" :key="row.id" class="border-t border-[var(--atelier-border)]">
            <td class="break-words py-2 pr-4 font-medium">{{ row.name }}</td><td class="py-2 pr-4">{{ row.owner_email || row.owner_username || `#${row.owner_user_id}` }}</td><td class="pr-4 tabular-nums">{{ row.member_count }}</td><td class="pr-4 tabular-nums">{{ row.api_key_count }}</td><td class="pr-4 tabular-nums">{{ formatTeamUsd(row.balance) }}</td><td class="pr-4">{{ t(row.deleted_at ? 'admin.teams.badges.deleted' : `admin.teams.status.${row.status}`) }}</td><td><UiButton size="sm" variant="secondary" @click="loadDetail(row)">{{ t('admin.teams.actions.detail') }}</UiButton></td>
          </tr></tbody>
        </table>
      </div>
      <Pagination v-if="total > 20" class="mt-3" :total="total" :page="page" :page-size="20" :show-page-size-selector="false" @update:page="load" />
    </section>

    <UiDrawer :open="!!selected && !action" :title="selected?.name" :subtitle="t('admin.teams.detail.title')" width="xl" @close="closeDrawer">
      <p v-if="detailLoading" role="status">{{ t('common.loading') }}</p>
      <p v-if="detailError" role="alert" class="text-[var(--atelier-err)]">{{ detailError }} <UiButton v-if="selected" variant="ghost" @click="loadDetail(selected, false)">{{ t('common.tryAgain') }}</UiButton></p>
      <div v-if="detail && selected" class="space-y-4">
        <dl class="grid grid-cols-2 gap-3 text-sm">
          <div><dt>{{ t('admin.teams.detail.ownerLabel') }}</dt><dd>{{ detail.owner_email || detail.owner_username || `#${detail.team.owner_user_id}` }}</dd></div>
          <div><dt>{{ t('admin.teams.detail.balanceLabel') }}</dt><dd>{{ formatTeamUsd(detail.team.balance) }} / {{ t('admin.teams.frozenShort', { amount: formatTeamUsd(detail.team.frozen_balance) }) }}</dd></div>
        </dl>
        <p v-if="selected.deleted_at" class="text-sm text-[var(--atelier-ink-muted)]">{{ t('admin.teams.detail.deletedReadOnly') }}</p>
        <div v-else class="flex flex-wrap gap-2">
          <UiButton variant="secondary" @click="openAction('balance')">{{ t('admin.teams.actions.adjustBalance') }}</UiButton>
          <UiButton variant="secondary" @click="openAction('status')">{{ t(nextStatus === 'active' ? 'admin.teams.actions.enable' : 'admin.teams.actions.disable') }}</UiButton>
          <UiButton variant="danger" @click="openAction('dissolve')">{{ t('admin.teams.actions.dissolve') }}</UiButton>
        </div>
        <UiTabs v-model="tab" :tabs="tabs" :aria-label="t('admin.teams.detail.tabsLabel')">
          <TabsContent value="members" class="mt-3">
            <p v-if="!detail.members?.length" class="text-sm">{{ t('admin.teams.detail.noMembers') }}</p>
            <ul class="divide-y divide-[var(--atelier-border)]"><li v-for="item in detail.members" :key="item.id" class="flex flex-wrap items-center justify-between gap-3 py-2 text-sm">
              <div><p class="break-all font-medium">{{ item.email || item.username || `#${item.user_id}` }}</p><p>{{ t(`teams.roles.${item.role}`) }} / {{ t(`teams.memberStatus.${item.status}`) }} / {{ formatTeamUsd(item.quota_used) }}</p></div>
              <UiButton v-if="!selected.deleted_at && item.role !== 'owner' && item.status !== 'removed'" size="sm" variant="secondary" @click="openAction('remove', item)">{{ t('teams.members.remove') }}</UiButton>
            </li></ul>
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
          <label class="block text-sm">{{ t('admin.teams.balanceDialog.amountLabel') }}<input v-model.number="amount" required type="number" step="0.00000001" min="-1000000000" max="1000000000" class="atelier-input block w-full" /></label>
          <label class="block text-sm">{{ t('admin.teams.balanceDialog.noteLabel') }}<input v-model="note" required maxlength="500" class="atelier-input block w-full" /></label>
          <label class="block text-sm">{{ t('admin.teams.balanceDialog.refIdLabel') }}<input v-model="refId" maxlength="128" class="atelier-input block w-full" /></label>
        </template>
        <p v-else-if="action === 'status'">{{ t(`admin.teams.statusDialog.${nextStatus === 'active' ? 'enableMessage' : 'disableMessage'}`, { name: selected.name }) }}</p>
        <p v-else-if="action === 'dissolve'">{{ t('teams.settings.dissolveDescription') }}</p>
        <p v-else-if="member">{{ t('teams.members.removeConfirmMessage', { name: member.email || member.username }) }}</p>
        <p v-if="actionError" role="alert" class="text-[var(--atelier-err)]">{{ actionError }}</p>
        <UiButton type="submit" :loading="busy" :variant="action === 'dissolve' || action === 'remove' ? 'danger' : 'primary'">{{ action === 'balance' ? t('admin.teams.balanceDialog.submit') : actionTitle }}</UiButton>
      </form>
    </PortalDialog>
    <TotpStepUpDialog :controller="stepUp" />
  </div>
</template>
