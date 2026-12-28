<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { UiButton, UiSelect } from '@/ui'
import Icon from '@/components/icons/Icon.vue'
import Pagination from '@/components/common/Pagination.vue'
import PortalDialog from '@/components/portal/PortalDialog.vue'
import UseKeyModal from '@/components/keys/UseKeyModal.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import TeamVerificationFields from './TeamVerificationFields.vue'
import { useAuthStore } from '@/stores/auth'
import { useClipboard } from '@/composables/useClipboard'
import { usePatrickApiBase } from '@/composables/usePatrickApiBase'
import { isStepUpCancelled, useStepUp } from '@/composables/useStepUp'
import { teamsAPI } from '@/api/teams'
import { userGroupsAPI } from '@/api/groups'
import type { Group } from '@/types'
import type { TeamAPIKey, TeamDetail } from '@/types/teams'
import { extractTeamErrorMessage, formatTeamUsd } from '@/utils/teamFormat'

const props = defineProps<{ team: TeamDetail }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const auth = useAuthStore()
const stepUp = useStepUp()
const { copyToClipboard } = useClipboard()
const { apiRoot, openAIBase } = usePatrickApiBase()
const keys = ref<TeamAPIKey[]>([])
const groups = ref<Group[]>([])
const page = ref(1)
const total = ref(0)
const name = ref('')
const groupId = ref<number | null>(null)
const status = ref<'active' | 'inactive'>()
const quota = ref(0)
const password = ref('')
const totpCode = ref('')
const editing = ref<TeamAPIKey>()
const receipt = ref('')
const useKey = ref(false)
const dialog = ref<'edit' | 'delete'>()
const loading = ref(false)
const groupLoading = ref(false)
const busy = ref(false)
const error = ref('')
const actionError = ref('')
const writable = computed(() => props.team.status === 'active' && props.team.my_status === 'active')
const manager = computed(() => props.team.my_role === 'admin' || props.team.my_role === 'owner')
const groupOptions = computed(() => groups.value.map(group => ({ value: group.id, label: group.name })))
const platform = computed(() => groups.value.find(group => group.id === groupId.value)?.platform ?? editing.value?.group?.platform ?? null)
const statusOptions = computed(() => [
  { value: 'active', label: t('teams.status.active') },
  { value: 'inactive', label: t('teams.status.disabled') },
])

async function load(nextPage = 1) {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    const data = await teamsAPI.listTeamAPIKeys(props.team.id, { page: nextPage, page_size: 20 })
    keys.value = data.items ?? []
    total.value = data.total
    page.value = nextPage
  } catch (err) {
    error.value = extractTeamErrorMessage(err, t('teams.keys.loadFailed'))
  } finally {
    loading.value = false
  }
}
async function open(key?: TeamAPIKey) {
  editing.value = key
  name.value = key?.name ?? ''
  groupId.value = key?.group_id ?? null
  status.value = undefined
  quota.value = key?.quota ?? 0
  password.value = ''
  totpCode.value = ''
  receipt.value = ''
  actionError.value = ''
  dialog.value = 'edit'
  groupLoading.value = true
  try {
    groups.value = (await userGroupsAPI.getAvailable()).filter(group => group.subscription_type === 'standard' && group.status === 'active' && !group.charity_enabled)
  } catch (err) {
    actionError.value = extractTeamErrorMessage(err, t('teams.keys.loadFailed'))
  } finally {
    groupLoading.value = false
  }
}
function close() {
  if (busy.value) return
  dialog.value = undefined
  receipt.value = ''
  password.value = ''
  totpCode.value = ''
}
async function save() {
  if (busy.value || !name.value.trim() || groupId.value == null || groupLoading.value) return
  const groupChanged = !editing.value || groupId.value !== editing.value.group_id
  if (groupChanged && !groups.value.some(group => group.id === groupId.value)) return
  busy.value = true
  actionError.value = ''
  try {
    const payload = { name: name.value.trim(), quota: quota.value, group_id: groupChanged ? groupId.value : undefined }
    if (editing.value) {
      await teamsAPI.updateTeamAPIKey(props.team.id, editing.value.id, { ...payload, status: status.value })
      dialog.value = undefined
    } else {
      const verification = { password: password.value || undefined, totp_code: totpCode.value || undefined }
      const result = await stepUp.run(() => teamsAPI.createTeamAPIKey(props.team.id, { ...payload, verification }))
      password.value = ''
      totpCode.value = ''
      receipt.value = result.secret || result.key || ''
      if (!receipt.value) dialog.value = undefined
    }
    await load(page.value)
    emit('changed')
  } catch (err) {
    if (!isStepUpCancelled(err)) actionError.value = extractTeamErrorMessage(err, t('teams.keys.saveFailed'))
  } finally {
    busy.value = false
  }
}
async function remove() {
  if (!editing.value || busy.value) return
  busy.value = true
  actionError.value = ''
  try {
    await teamsAPI.deleteTeamAPIKey(props.team.id, editing.value.id)
    dialog.value = undefined
    await load(keys.value.length === 1 ? Math.max(1, page.value - 1) : page.value)
    emit('changed')
  } catch (err) {
    actionError.value = extractTeamErrorMessage(err, t('teams.keys.deleteFailed'))
  } finally {
    busy.value = false
  }
}
onMounted(() => load())
</script>

<template>
  <section class="min-w-0 space-y-4">
    <div class="desk-toolbar justify-between">
      <div class="flex flex-wrap items-baseline gap-x-3 gap-y-2">
        <h2 class="font-semibold">{{ t('teams.tabs.keys') }}</h2>
        <span v-if="manager && !loading && !error" class="text-sm tabular-nums text-[var(--atelier-ink-muted)]">{{ total }} / {{ team.max_api_keys }}</span>
        <span class="text-sm text-[var(--atelier-ink-muted)]">{{ t(team.allow_member_key_creation ? 'teams.cards.memberKeysAllowed' : 'teams.cards.adminKeysOnly') }}</span>
      </div>
      <UiButton v-if="writable && (manager || team.allow_member_key_creation)" @click="open()">{{ t('teams.keys.createAction') }}</UiButton>
    </div>
    <p v-if="loading" role="status">{{ t('common.loading') }}</p>
    <div v-if="error" class="flex flex-wrap items-center gap-2 text-sm text-[var(--atelier-err)]">
      <p role="alert" class="min-w-0 [overflow-wrap:anywhere]">{{ error }}</p>
      <UiButton variant="ghost" @click="load()">{{ t('common.tryAgain') }}</UiButton>
    </div>
    <p v-else-if="!keys.length && !loading" class="text-sm text-[var(--atelier-ink-muted)]">{{ t('teams.keys.emptyTitle') }}</p>
    <table v-if="keys.length" class="desk-table team-records" :aria-label="t('teams.tabs.keys')">
      <thead>
        <tr>
          <th scope="col">{{ t('teams.keys.nameLabel') }}</th>
          <th scope="col">{{ t('teams.keys.columns.group') }}</th>
          <th scope="col">{{ t('teams.keys.statusLabel') }}</th>
          <th scope="col" class="amount">{{ t('teams.members.columns.quota') }}</th>
          <th v-if="writable" scope="col" class="actions">{{ t('common.actions') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="key in keys" :key="key.id">
          <td class="identity">
            <span class="font-medium">{{ key.name }}</span>
            <span class="mt-1 block text-xs text-[var(--atelier-ink-muted)]">#{{ key.id }}</span>
          </td>
          <td :data-label="t('teams.keys.columns.group')">{{ key.group?.name || key.group_id || '—' }}</td>
          <td :data-label="t('teams.keys.statusLabel')">
            <span class="team-status" :class="key.status === 'active' ? 'team-status-active' : 'team-status-muted'">
              <Icon :name="key.status === 'active' ? 'checkCircle' : 'xCircle'" size="xs" />
              {{ t(key.status === 'active' ? 'teams.status.active' : 'teams.status.disabled') }}
            </span>
          </td>
          <td class="amount" :data-label="t('teams.members.columns.quota')">
            {{ formatTeamUsd(key.quota_used) }}
            <span class="text-[var(--atelier-ink-muted)]"> / {{ key.quota > 0 ? formatTeamUsd(key.quota) : t('teams.common.unlimited') }}</span>
          </td>
          <td v-if="writable" class="actions">
            <div v-if="manager || key.user_id === auth.user?.id" class="desk-toolbar justify-end">
              <UiButton size="sm" variant="secondary" @click="open(key)">{{ t('common.edit') }}</UiButton>
              <UiButton size="sm" variant="ghost" @click="editing = key; receipt = ''; actionError = ''; dialog = 'delete'">{{ t('common.delete') }}</UiButton>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
    <Pagination v-if="total > 20" :total="total" :page="page" :page-size="20" :show-page-size-selector="false" @update:page="load" />
    <PortalDialog :open="!!dialog && !useKey && !stepUp.visible.value" :title="t(dialog === 'delete' ? 'teams.keys.deleteConfirmTitle' : receipt ? 'teams.keys.created' : editing ? 'teams.keys.editDialogTitle' : 'teams.keys.createDialogTitle')" @close="close">
      <p v-if="actionError" role="alert" class="mb-3 text-sm text-[var(--atelier-err)] [overflow-wrap:anywhere]">{{ actionError }}</p>
      <div v-if="dialog === 'delete'" class="space-y-3">
        <p>{{ t('teams.keys.deleteConfirmMessage', { name: editing?.name }) }}</p>
        <div class="flex justify-end">
          <UiButton variant="danger" :loading="busy" @click="remove">{{ t('common.delete') }}</UiButton>
        </div>
      </div>
      <div v-else-if="receipt" class="space-y-3">
        <input :value="receipt" readonly class="atelier-input w-full font-mono" :aria-label="t('teams.keys.columns.key')" />
        <div class="flex flex-wrap justify-end gap-2">
          <UiButton variant="secondary" @click="copyToClipboard(receipt)">{{ t('common.copy') }}</UiButton>
          <UiButton @click="useKey = true">{{ t('teams.keys.useAction') }}</UiButton>
        </div>
      </div>
      <form v-else-if="dialog === 'edit'" class="space-y-3" @submit.prevent="save">
        <label class="block min-w-0">
          <span class="input-label">{{ t('teams.keys.nameLabel') }}</span>
          <input v-model="name" required maxlength="100" class="atelier-input block" />
        </label>
        <div class="min-w-0">
          <label for="team-key-group" class="input-label">{{ t('teams.keys.groupLabel') }}</label>
          <UiSelect id="team-key-group" :model-value="groupId" :options="groupOptions" :disabled="groupLoading" :placeholder="editing?.group?.name || t('teams.keys.groupPlaceholder')" @update:model-value="groupId = typeof $event === 'number' ? $event : null" />
        </div>
        <label class="block min-w-0">
          <span class="input-label">{{ t('teams.keys.quotaLabel') }}</span>
          <input v-model.number="quota" required type="number" min="0" step="0.00000001" class="atelier-input block" />
        </label>
        <div v-if="editing" class="min-w-0">
          <label for="team-key-status" class="input-label">{{ t('teams.keys.statusLabel') }}</label>
          <UiSelect id="team-key-status" :model-value="status" :options="statusOptions" :placeholder="t(editing.status === 'active' ? 'teams.status.active' : 'teams.status.disabled')" @update:model-value="status = $event === 'active' ? 'active' : 'inactive'" />
        </div>
        <TeamVerificationFields v-else v-model:password="password" v-model:totp-code="totpCode" :disabled="busy" @step-up="stepUp.prompt" />
        <div class="flex justify-end">
          <UiButton type="submit" :loading="busy" :disabled="groupLoading || groupId == null">{{ t(editing ? 'common.save' : 'teams.keys.createSubmit') }}</UiButton>
        </div>
      </form>
    </PortalDialog>
    <UseKeyModal :show="useKey" :api-key="receipt" :base-url="apiRoot || openAIBase" :platform="platform" @close="useKey = false" />
    <TotpStepUpDialog :controller="stepUp" />
  </section>
</template>

<style scoped src="./team-records.css"></style>
