<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Pagination from '@/components/common/Pagination.vue'
import type { TeamWalletLedgerEntry } from '@/types/teams'
import { formatTeamDateTime, formatTeamUsd } from '@/utils/teamFormat'

defineProps<{ items: TeamWalletLedgerEntry[]; page: number; total: number }>()
defineEmits<{ page: [value: number] }>()
const { t } = useI18n()
const columns = ['time', 'action', 'actor', 'amount', 'balanceAfter', 'note']
</script>

<template>
  <section class="atelier-surface min-w-0 space-y-3 p-4">
    <h2 class="font-semibold">{{ t('teams.billing.ledgerTitle') }}</h2>
    <p v-if="!items.length" class="text-sm text-[var(--atelier-ink-muted)]">{{ t('teams.billing.emptyLedger') }}</p>
    <div v-else class="overflow-x-auto" tabindex="0" role="region" :aria-label="t('teams.billing.ledgerTitle')">
      <table class="atelier-table min-w-[36rem]">
        <thead>
          <tr>
            <th v-for="column in columns" :key="column" scope="col" :class="{ '!text-right': column === 'amount' || column === 'balanceAfter' }">
              {{ t(`teams.billing.columns.${column}`) }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="entry in items" :key="entry.id">
            <td class="whitespace-nowrap">{{ formatTeamDateTime(entry.created_at) }}</td>
            <td>{{ t(`teams.ledgerActions.${entry.action}`) }}</td>
            <td><span class="block max-w-48 [overflow-wrap:anywhere]">{{ entry.actor_username || entry.actor_email || `#${entry.actor_user_id}` }}</span></td>
            <td class="whitespace-nowrap text-right tabular-nums">{{ formatTeamUsd(entry.amount, 8) }}</td>
            <td class="whitespace-nowrap text-right tabular-nums">{{ formatTeamUsd(entry.team_balance_after, 8) }}</td>
            <td><span class="block min-w-20 max-w-xs whitespace-pre-wrap [overflow-wrap:anywhere]">{{ entry.note || '—' }}</span></td>
          </tr>
        </tbody>
      </table>
    </div>
    <Pagination v-if="total > 20" :total="total" :page="page" :page-size="20" :show-page-size-selector="false" @update:page="$emit('page', $event)" />
  </section>
</template>

<style scoped>
h2 {
  min-width: 0;
  overflow-wrap: break-word;
  text-wrap: balance;
}
</style>
