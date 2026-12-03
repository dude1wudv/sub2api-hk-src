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
  <section class="atelier-surface space-y-3 p-4">
    <h2 class="font-semibold">{{ t('teams.billing.ledgerTitle') }}</h2>
    <p v-if="!items.length" class="text-sm text-[var(--atelier-ink-muted)]">{{ t('teams.billing.emptyLedger') }}</p>
    <div v-else class="overflow-x-auto">
      <table class="w-full text-left text-sm">
        <thead><tr><th v-for="column in columns" :key="column" scope="col" class="whitespace-nowrap py-2 pr-4">{{ t(`teams.billing.columns.${column}`) }}</th></tr></thead>
        <tbody>
          <tr v-for="entry in items" :key="entry.id" class="border-t border-[var(--atelier-border)] align-top">
            <td class="whitespace-nowrap py-2 pr-4">{{ formatTeamDateTime(entry.created_at) }}</td>
            <td class="py-2 pr-4">{{ t(`teams.ledgerActions.${entry.action}`) }}</td>
            <td class="py-2 pr-4">{{ entry.actor_username || entry.actor_email || `#${entry.actor_user_id}` }}</td>
            <td class="py-2 pr-4 tabular-nums">{{ formatTeamUsd(entry.amount, 8) }}</td>
            <td class="py-2 pr-4 tabular-nums">{{ formatTeamUsd(entry.team_balance_after, 8) }}</td>
            <td class="py-2">{{ entry.note || '—' }}</td>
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
