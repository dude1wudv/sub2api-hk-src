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
  <section class="min-w-0 space-y-3 pt-2">
    <h2 class="font-semibold">{{ t('teams.billing.ledgerTitle') }}</h2>
    <p v-if="!items.length" class="text-sm text-[var(--atelier-ink-muted)]">{{ t('teams.billing.emptyLedger') }}</p>
    <div v-else>
      <div class="grid gap-3 md:hidden" :aria-label="t('teams.billing.ledgerTitle')">
        <article v-for="entry in items" :key="entry.id" class="ledger-card min-w-0">
          <header class="ledger-card-head">
            <div class="min-w-0">
              <time class="ledger-card-time">{{ formatTeamDateTime(entry.created_at) }}</time>
              <p class="mt-1 break-words font-medium">{{ t(`teams.ledgerActions.${entry.action}`) }}</p>
            </div>
            <strong class="shrink-0 font-mono text-sm tabular-nums" :class="entry.amount >= 0 ? 'text-[var(--atelier-ok)]' : 'text-[var(--atelier-err)]'">
              {{ formatTeamUsd(entry.amount, 8) }}
            </strong>
          </header>
          <dl class="ledger-card-details">
            <div>
              <dt>{{ t('teams.billing.columns.actor') }}</dt>
              <dd class="break-words">{{ entry.actor_username || entry.actor_email || `#${entry.actor_user_id}` }}</dd>
            </div>
            <div>
              <dt>{{ t('teams.billing.columns.balanceAfter') }}</dt>
              <dd class="font-mono tabular-nums">{{ formatTeamUsd(entry.team_balance_after, 8) }}</dd>
            </div>
            <div class="ledger-card-note">
              <dt>{{ t('teams.billing.columns.note') }}</dt>
              <dd class="whitespace-pre-wrap break-words">{{ entry.note || '—' }}</dd>
            </div>
          </dl>
        </article>
      </div>
      <div class="hidden overflow-x-auto md:block" tabindex="0" role="region" :aria-label="t('teams.billing.ledgerTitle')">
      <table class="desk-table min-w-[36rem] tabular-nums">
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

.ledger-card {
  display: grid;
  gap: 12px;
  padding: 14px;
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-card);
  background: var(--atelier-surface);
  box-shadow: inset 0 1px 0 var(--atelier-surface-highlight), var(--atelier-shadow-xs);
}

.ledger-card-head {
  display: flex;
  min-width: 0;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--atelier-border-subtle);
}

.ledger-card-time {
  color: var(--atelier-ink-muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.ledger-card-details {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 12px;
  margin: 0;
  font-size: 13px;
}

.ledger-card-details div {
  min-width: 0;
}

.ledger-card-details dt {
  color: var(--atelier-ink-muted);
  font-size: 12px;
}

.ledger-card-details dd {
  margin: 4px 0 0;
}

.ledger-card-note {
  grid-column: 1 / -1;
  padding-top: 10px;
  border-top: 1px solid var(--atelier-border-subtle);
}
</style>
